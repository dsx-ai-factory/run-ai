// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/dsx-ai-factory/run-ai/runai-application-packages/datastructs"
)

// The messages between the wrappers of a group's tasks, each a line from the task that connects, with a line back.
// HELLO <attempt> <task> tells that the task is up, at the barrier. STOP <attempt> <task> <reason> stops the group's
// other tasks, so that Argo restarts the group.
const (
	messageHello = "HELLO"
	messageStop  = "STOP"
	answerOK     = "OK"
	answerNo     = "NO"
)

// The indexes of a message's fields.
const (
	fieldMessage = iota
	fieldAttempt
	fieldTask
	fieldReason
)

const (
	// helloFields is the number of fields of a HELLO: HELLO <attempt> <task>.
	helloFields = 3
	// stopFields is the number of fields of a STOP: STOP <attempt> <task> <reason>.
	stopFields = 4
	// maxMessageLength and maxAnswerLength bound the lines that the wrapper reads, so that another process on the
	// group's port can't make it read without end. A message carries Argo's node name and a task's name, and an answer
	// is OK or NO.
	maxMessageLength = 512
	maxAnswerLength  = 64
)

// The reasons of a STOP: the task that sent it was rescheduled, or got a stop signal.
const (
	stopRescheduled = "rescheduled"
	stopStopped     = "stopped"
)

// causeTimeout follows the tasks that didn't answer at the barrier in the task's result.
const causeTimeout = "timeout"

// argoNodeNameEnvVar is Argo's node name of the task's pod, such as wf.hil(1).sim, which the composer passes from the
// pod's annotation.
const argoNodeNameEnvVar = "RUNAI_ARGO_NODE_NAME"

// gracePeriodEnvVar is the pod's termination grace period, which Argo sets on every container when the task sets one.
const gracePeriodEnvVar = "ARGO_TERMINATION_GRACE_PERIOD_SECONDS"

const (
	// helloInterval is how often the wrapper says HELLO to the tasks that it doesn't know yet.
	helloInterval = time.Second
	// messageTimeout bounds each connection and its answer, so that a task that doesn't answer won't hold back the
	// others.
	messageTimeout = 3 * time.Second
	// stopTimeout bounds how long the wrapper waits for the answers to its STOPs before it exits. It doesn't wait for
	// the others' commands to stop, since Argo does.
	stopTimeout = 5 * time.Second
	// defaultGracePeriod is Kubernetes' default termination grace period.
	defaultGracePeriod = 30 * time.Second
)

// taskNamePattern is the API's pattern of a task's name, which the wrapper records in its result, so a name from a
// message can't add fields to it.
var taskNamePattern = regexp.MustCompile(`^[a-z]([-a-z0-9]{0,61}[a-z0-9])?$`)

// listenHost is the host that the wrapper listens on: every address, IPv4 and IPv6, whichever the pod has. The tests
// listen on a loopback address.
var listenHost = ""

// peerAddresses returns the addresses, as host:port, of the DNS name of another task of the group, on the group's port.
// The name can have several addresses: after a group with a leader restarts, a task's name can also have its pod of the
// previous attempt, which is still stopping. The tests replace it, since their wrappers share one loopback address.
var peerAddresses = func(ctx context.Context, peer string, port int) ([]string, error) {
	hosts, err := net.DefaultResolver.LookupHost(ctx, peer)
	if err != nil {
		return nil, fmt.Errorf("look up %s: %w", peer, err)
	}
	addresses := make([]string, len(hosts))
	for index, host := range hosts {
		addresses[index] = net.JoinHostPort(host, strconv.Itoa(port))
	}
	return addresses, nil
}

// group is the wrapper's part in the group of its task: it listens on the group's port from its start until it exits,
// answers the other tasks' messages, and sends its own.
type group struct {
	port int
	// peers are the DNS names of the group's other tasks, <task>.<workflow>-<group>.
	peers []string
	// stopGroup is whether the task stops the group's other tasks when it's rescheduled, and is stopped by theirs.
	stopGroup bool
	// attempt is the group's attempt, Argo's node name up to its last dot, such as wf.hil(1), and task is the rest.
	// Every message carries the attempt, so that a task's pod of the previous attempt, which can still be stopping,
	// won't pass for the task.
	attempt  string
	task     string
	listener net.Listener

	mu sync.Mutex
	// known are the group's other tasks that the wrapper knows are up: they answered its HELLO, or it got theirs.
	known datastructs.Set[string]
	// helloErrors are the last errors of the HELLOs to each of the group's other tasks, by DNS name. The barrier logs
	// them only when it times out, since a task that is still starting fails them anyway.
	helloErrors map[string]error
	// ending is whether the task is already ending: it got a STOP or a stop signal, it's rescheduled, or its command
	// ended. A STOP is then ignored, so that a STOP is never forwarded, and a workflow that is stopped, whose tasks
	// all get a stop signal and send STOP, won't show them as stopped for the group's restart.
	ending bool
	// stopsSent is closed once the wrapper's own STOPs are answered, or timed out.
	stopsSent chan struct{}
	// knownChanged gets a value when a task becomes known, so that the barrier won't wait for the next round.
	knownChanged chan struct{}
	// stops gets the STOP that stops the task, at most one.
	stops chan stopMessage
}

// stopMessage is a STOP from another task of the group.
type stopMessage struct {
	task   string
	reason string
}

// listenGroup listens on the group's port, before anything else, so that the group's other tasks can reach the task
// as soon as its name resolves.
func listenGroup(opts *options) (*group, error) {
	nodeName := os.Getenv(argoNodeNameEnvVar)
	separator := strings.LastIndex(nodeName, ".")
	if separator <= 0 || separator == len(nodeName)-1 {
		return nil, fmt.Errorf("%s %q isn't Argo's node name of a task of a group", argoNodeNameEnvVar, nodeName)
	}
	var config net.ListenConfig
	listener, err := config.Listen(context.Background(), "tcp", net.JoinHostPort(listenHost, strconv.Itoa(opts.groupPort)))
	if errors.Is(err, syscall.EADDRINUSE) {
		return nil, fmt.Errorf("the group's port %d is already in use", opts.groupPort)
	}
	if err != nil {
		return nil, fmt.Errorf("listen on the group's port %d: %w", opts.groupPort, err)
	}
	g := &group{
		port:         opts.groupPort,
		peers:        opts.groupPeers,
		stopGroup:    opts.stopGroupEnabled,
		attempt:      nodeName[:separator],
		task:         nodeName[separator+1:],
		listener:     listener,
		known:        datastructs.NewSet[string](),
		helloErrors:  make(map[string]error),
		knownChanged: make(chan struct{}, 1),
		stops:        make(chan stopMessage, 1),
	}
	logger.Info("listening on the group's port", "port", opts.groupPort, "attempt", g.attempt, "task", g.task)
	go g.serve()
	return g, nil
}

func (g *group) close() {
	_ = g.listener.Close()
}

// serve answers the messages of the group's other tasks until the listener is closed.
func (g *group) serve() {
	for {
		conn, err := g.listener.Accept()
		if err != nil {
			return
		}
		go g.answer(conn)
	}
}

func (g *group) answer(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(messageTimeout))
	line, err := bufio.NewReader(io.LimitReader(conn, maxMessageLength)).ReadString('\n')
	if err != nil {
		return
	}
	answer, stop := g.handle(strings.Fields(line))
	_, _ = io.WriteString(conn, answer+"\n")
	// Answered first, so that the sender won't wait for the command to stop.
	if stop != nil {
		g.stops <- *stop
	}
}

// handle answers a message, and returns the STOP that stops the task, if it does. A message of another attempt gets NO.
func (g *group) handle(fields []string) (string, *stopMessage) {
	switch {
	case len(fields) == helloFields && fields[fieldMessage] == messageHello && fields[fieldAttempt] == g.attempt &&
		taskNamePattern.MatchString(fields[fieldTask]):
		g.markKnown(fields[fieldTask])
		return answerOK, nil
	case len(fields) == stopFields && fields[fieldMessage] == messageStop && fields[fieldAttempt] == g.attempt &&
		g.stopGroup && taskNamePattern.MatchString(fields[fieldTask]) &&
		(fields[fieldReason] == stopRescheduled || fields[fieldReason] == stopStopped):
		stop := &stopMessage{task: fields[fieldTask], reason: fields[fieldReason]}
		g.mu.Lock()
		ignored := g.ending
		g.ending = true
		g.mu.Unlock()
		if ignored {
			logger.Info("ignoring a STOP, since the task is already ending", "from", stop.task, "reason", stop.reason)
			return answerOK, nil
		}
		logger.Info("stopping for the group's restart", "from", stop.task, "reason", stop.reason)
		return answerOK, stop
	default:
		return answerNo, nil
	}
}

func (g *group) markKnown(task string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.known.Has(task) {
		return
	}
	g.known.Add(task)
	select {
	case g.knownChanged <- struct{}{}:
	default:
	}
}

func (g *group) setHelloError(peer string, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.helloErrors[peer] = err
}

func (g *group) helloError(peer string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.helloErrors[peer]
}

// unknownPeers returns the DNS names of the group's other tasks that the wrapper doesn't know yet.
func (g *group) unknownPeers() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	var unknown []string
	for _, peer := range g.peers {
		if !g.known.Has(peerTask(peer)) {
			unknown = append(unknown, peer)
		}
	}
	return unknown
}

// barrier holds back the command until the wrapper knows that the wrapper of every other task of the group is up, in
// the same attempt. It returns the task's result when the command mustn't run: the timeout passed, a STOP arrived, or
// a stop signal.
func (g *group) barrier(timeout time.Duration, signals <-chan os.Signal) *taskResult {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go g.helloRounds(ctx)
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	logger.Info("waiting for the group's other tasks", "tasks", peerTasks(g.unknownPeers()), "timeout", timeout)
	for {
		unknown := g.unknownPeers()
		if len(unknown) == 0 {
			logger.Info("the group's other tasks are up")
			return nil
		}
		select {
		case <-g.knownChanged:
		case <-timer.C:
			logger.Warn("the group's other tasks didn't answer in time", "tasks", peerTasks(unknown), "timeout", timeout)
			for _, peer := range unknown {
				if err := g.helloError(peer); err != nil {
					logger.Warn("the last HELLO failed", "to", peerTask(peer), "error", err)
				}
			}
			return &taskResult{action: actionReschedule, skipped: true, tasks: peerTasks(unknown), cause: causeTimeout}
		case stop := <-g.stops:
			return stop.result(0, true)
		case received := <-signals:
			if slices.Contains(stopSignals, received) {
				g.stopOthers(stopStopped)
				return &taskResult{action: actionReschedule, skipped: true}
			}
		}
	}
}

// helloRounds says HELLO, about every second, to the tasks that the wrapper doesn't know yet. A name that doesn't
// resolve yet, since its pod has no IP address yet, or an address that refuses the connection, since its wrapper isn't
// listening yet, is tried again in the next round. The last task to listen says HELLO to all the others right away,
// so their commands all start at about the same moment.
func (g *group) helloRounds(ctx context.Context) {
	for {
		var wg sync.WaitGroup
		for _, peer := range g.unknownPeers() {
			wg.Go(func() {
				addresses, err := g.addresses(ctx, peer)
				if err != nil {
					g.setHelloError(peer, err)
					return
				}
				// HELLO goes to each of the name's addresses, rather than to the name, which would stop at the first
				// address that accepts the connection, such as the task's pod of the previous attempt.
				for _, address := range addresses {
					wg.Go(func() {
						answer, err := g.send(ctx, address, messageHello, g.attempt, g.task)
						switch {
						case err != nil:
							g.setHelloError(peer, fmt.Errorf("HELLO to %s: %w", address, err))
						case answer == answerOK:
							g.markKnown(peerTask(peer))
						}
					})
				}
			})
		}
		wg.Wait()
		select {
		case <-ctx.Done():
			return
		case <-time.After(helloInterval):
		}
	}
}

// stopOthers marks the task as ending, and, with --stop-group, sends STOP to every address of every other task of the
// group in parallel, unless the task was already ending.
func (g *group) stopOthers(reason string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ending {
		return
	}
	g.ending = true
	if !g.stopGroup {
		return
	}
	logger.Info("stopping the group's other tasks", "reason", reason)
	g.stopsSent = make(chan struct{})
	go func(sent chan struct{}) {
		defer close(sent)
		ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
		defer cancel()
		var wg sync.WaitGroup
		for _, peer := range g.peers {
			wg.Go(func() {
				addresses, err := g.addresses(ctx, peer)
				if err != nil {
					logger.Warn("couldn't send STOP", "to", peerTask(peer), "error", err)
					return
				}
				for _, address := range addresses {
					wg.Go(func() {
						answer, err := g.send(ctx, address, messageStop, g.attempt, g.task, reason)
						if err != nil {
							logger.Warn("couldn't send STOP", "to", peerTask(peer), "address", address, "error", err)
							return
						}
						logger.Info("sent STOP", "to", peerTask(peer), "address", address, "answer", answer)
					})
				}
			})
		}
		wg.Wait()
	}(g.stopsSent)
}

// end marks the task as ending, once its command ended, and waits for the answers to the wrapper's own STOPs.
func (g *group) end() {
	g.mu.Lock()
	g.ending = true
	sent := g.stopsSent
	g.mu.Unlock()
	if sent != nil {
		<-sent
	}
}

func (g *group) addresses(ctx context.Context, peer string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, messageTimeout)
	defer cancel()
	return peerAddresses(ctx, peer, g.port)
}

// send sends a message to an address, and returns its answer.
func (g *group) send(ctx context.Context, address string, fields ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, messageTimeout)
	defer cancel()
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return "", fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if _, err := io.WriteString(conn, strings.Join(fields, " ")+"\n"); err != nil {
		return "", fmt.Errorf("send the message: %w", err)
	}
	answer, err := bufio.NewReader(io.LimitReader(conn, maxAnswerLength)).ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("read the answer: %w", err)
	}
	return strings.TrimSpace(answer), nil
}

// result is the task's result when a STOP stopped it, with the exit code of its command, if it ran.
func (s stopMessage) result(code int, skipped bool) *taskResult {
	r := &taskResult{code: code, action: actionReschedule, skipped: skipped, tasks: []string{s.task}}
	if s.reason == stopStopped {
		r.cause = stopStopped
	}
	return r
}

// peerTask is the task of another task's DNS name, the name's first label.
func peerTask(peer string) string {
	task, _, _ := strings.Cut(peer, ".")
	return task
}

func peerTasks(peers []string) []string {
	tasks := make([]string, len(peers))
	for index, peer := range peers {
		tasks[index] = peerTask(peer)
	}
	return tasks
}

// gracePeriod is how long a command that a STOP stopped gets to end after SIGTERM, before SIGKILL: the pod's
// termination grace period.
func gracePeriod() time.Duration {
	if seconds, err := strconv.Atoi(os.Getenv(gracePeriodEnvVar)); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}
	return defaultGracePeriod
}
