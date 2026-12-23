// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/dsx-ai-factory/run-ai/runai-application-packages/datastructs"
)

// TestGroupBarrier runs the wrappers of a group of three tasks with a synchronized start: the first two hold back their
// commands until the third is up, and then all three run them.
func TestGroupBarrier(t *testing.T) {
	for _, host := range loopbackHosts(t) {
		t.Run(host, func(t *testing.T) {
			tasks := []string{"train", "sim", "monitor"}
			addresses := map[string]string{}
			for _, task := range tasks {
				addresses[task] = freeAddress(t, host)
			}
			directory := t.TempDir()
			wrappers := make([]*groupWrapper, len(tasks))
			for index, task := range tasks {
				peers := map[string][]string{}
				for _, other := range tasks {
					if other != task {
						peers[other+".wf-hil"] = []string{addresses[other]}
					}
				}
				wrappers[index] = startLater(t, host, "wf.hil(0)."+task, addresses[task], peers,
					[]string{"--sync-timeout", "30"}, `touch "$1"`, filepath.Join(directory, task))
			}

			wrappers[0].start(t)
			wrappers[1].start(t)
			time.Sleep(1500 * time.Millisecond)
			for _, wrapper := range wrappers[:2] {
				if wrapper.commandRan() {
					t.Fatalf("the command of %s ran before the group's other tasks were up", wrapper.nodeName)
				}
			}
			wrappers[2].start(t)
			for _, wrapper := range wrappers {
				wrapper.wait(t, 0)
				checkMarkers(t, wrapper.markers, "0:COMPLETE", true)
				if !wrapper.commandRan() {
					t.Fatalf("the command of %s didn't run", wrapper.nodeName)
				}
			}
		})
	}
}

// TestGroupBarrierAttempts checks a task's DNS name that also resolves to its pod of the previous attempt, which
// answers NO: only the new pod's answer lets the barrier pass, and without it the barrier times out.
func TestGroupBarrierAttempts(t *testing.T) {
	for _, host := range loopbackHosts(t) {
		t.Run(host, func(t *testing.T) {
			oldSim, oldSimMessages := fakePeer(t, host, answerNo, nil)
			train, sim := freeAddress(t, host), freeAddress(t, host)
			directory := t.TempDir()

			trainWrapper := startLater(t, host, "wf.hil(1).train", train, map[string][]string{"sim.wf-hil": {oldSim, sim}},
				[]string{"--sync-timeout", "30"}, `touch "$1"`, filepath.Join(directory, "train"))
			simWrapper := startLater(t, host, "wf.hil(1).sim", sim, map[string][]string{"train.wf-hil": {train}},
				[]string{"--sync-timeout", "30"}, `touch "$1"`, filepath.Join(directory, "sim"))
			trainWrapper.start(t)
			// The new pod starts once the old one got HELLO, since the new pod's own HELLO would let the barrier pass
			// before train says HELLO to the old pod.
			waitForMessage(t, oldSimMessages, "HELLO wf.hil(1) train")
			simWrapper.start(t)
			for _, wrapper := range []*groupWrapper{trainWrapper, simWrapper} {
				wrapper.wait(t, 0)
				checkMarkers(t, wrapper.markers, "0:COMPLETE", true)
			}

			// Without the new pod, the barrier times out, and the task stops the group's other tasks.
			alone := startLater(t, host, "wf.hil(1).train", freeAddress(t, host), map[string][]string{"sim.wf-hil": {oldSim}},
				[]string{"--sync-timeout", "1", "--stop-group"}, `touch "$1"`, filepath.Join(directory, "alone"))
			alone.start(t)
			alone.wait(t, 0)
			checkMarkers(t, alone.markers, ":RESCHEDULE:sim:timeout", false)
			if alone.commandRan() {
				t.Fatal("the command ran after the barrier timed out")
			}
			if !slices.Contains(drain(oldSimMessages), "STOP wf.hil(1) train rescheduled") {
				t.Fatal("the group's other tasks didn't get STOP after the timeout")
			}
		})
	}
}

// TestGroupStopReceived sends a STOP to a task, which stops it for the group's restart, unless it's of another attempt,
// or the task doesn't stop for its group.
func TestGroupStopReceived(t *testing.T) {
	const (
		waitForStop     = `touch "$1"; while :; do sleep 0.1; done`
		endAfterASecond = `touch "$1"; sleep 1`
	)
	for _, tc := range []struct {
		name    string
		options []string
		// script is the command, which touches its argument once it runs.
		script      string
		gracePeriod string
		message     string
		answer      string
		result      string
		// atBarrier is whether the STOP arrives before the command runs.
		atBarrier bool
	}{
		{name: "at the barrier", options: []string{"--sync-timeout", "30", "--stop-group"}, script: `touch "$1"`,
			message: "STOP wf.hil(0) sim rescheduled", answer: answerOK, result: ":RESCHEDULE:sim", atBarrier: true},
		{name: "at the barrier, from a task that got a stop signal", options: []string{"--sync-timeout", "30", "--stop-group"},
			script: `touch "$1"`, message: "STOP wf.hil(0) sim stopped", answer: answerOK, result: ":RESCHEDULE:sim:stopped", atBarrier: true},
		{name: "during the command", options: []string{"--stop-group"}, script: "trap 'exit 3' TERM; " + waitForStop,
			message: "STOP wf.hil(0) sim rescheduled", answer: answerOK, result: "3:RESCHEDULE:sim"},
		{name: "during a command that ignores SIGTERM, which is killed after the grace period", options: []string{"--stop-group"},
			script: "trap '' TERM; " + waitForStop, gracePeriod: "1", message: "STOP wf.hil(0) sim rescheduled", answer: answerOK,
			result: "137:RESCHEDULE:sim"},
		{name: "of another attempt", options: []string{"--stop-group"}, script: endAfterASecond,
			message: "STOP wf.hil(1) sim rescheduled", answer: answerNo, result: "0:COMPLETE"},
		{name: "in a task that doesn't stop for its group", script: endAfterASecond,
			message: "STOP wf.hil(0) sim rescheduled", answer: answerNo, result: "0:COMPLETE"},
	} {
		for _, host := range loopbackHosts(t) {
			t.Run(tc.name+"/"+host, func(t *testing.T) {
				address := freeAddress(t, host)
				wrapper := startLater(t, host, "wf.hil(0).train", address, map[string][]string{"sim.wf-hil": {closedAddress(t, host)}},
					tc.options, tc.script, filepath.Join(t.TempDir(), "train"))
				if tc.gracePeriod != "" {
					wrapper.command.Env = append(wrapper.command.Env, gracePeriodEnvVar+"="+tc.gracePeriod)
				}
				wrapper.start(t)
				if !tc.atBarrier {
					waitForFile(t, wrapper.started)
				}
				if answer := sendMessage(t, address, tc.message); answer != tc.answer {
					t.Fatalf("answer=%q, want %q", answer, tc.answer)
				}
				wrapper.wait(t, 0)
				checkMarkers(t, wrapper.markers, tc.result, !strings.Contains(tc.result, actionReschedule))
				if tc.atBarrier && wrapper.commandRan() {
					t.Fatal("the command ran after a STOP at the barrier")
				}
			})
		}
	}
}

// TestGroupStopSent checks the STOP that a task sends to the group's other tasks when it's rescheduled or stopped, and
// that it ignores their STOP while it's already stopping. A task that fails doesn't stop them.
func TestGroupStopSent(t *testing.T) {
	for _, tc := range []struct {
		name    string
		options []string
		script  string
		// signal is sent to the wrapper once the command runs.
		signal syscall.Signal
		code   int
		result string
		sent   string
	}{
		{name: "a RESCHEDULE", options: []string{"--reschedule", "6"}, script: `touch "$1"; exit 6`, result: "6:RESCHEDULE",
			sent: "STOP wf.hil(0) train rescheduled"},
		{name: "a stop signal", script: `trap 'exit 3' TERM; touch "$1"; while :; do sleep 0.1; done`, signal: syscall.SIGTERM,
			result: "3:RESCHEDULE", sent: "STOP wf.hil(0) train stopped"},
		{name: "a FAIL", script: `touch "$1"; exit 4`, code: 4, result: "4:FAIL"},
	} {
		for _, host := range loopbackHosts(t) {
			t.Run(tc.name+"/"+host, func(t *testing.T) {
				address := freeAddress(t, host)
				// The other task answers the STOP after its own STOP, as a task that is rescheduled at the same moment.
				stopAnswers := make(chan string, 1)
				sim, simMessages := fakePeer(t, host, answerOK, func(message string) {
					if strings.HasPrefix(message, messageStop) {
						answer, _ := send(address, "STOP wf.hil(0) sim rescheduled")
						stopAnswers <- answer
					}
				})
				options := append([]string{"--stop-group"}, tc.options...)
				wrapper := startLater(t, host, "wf.hil(0).train", address, map[string][]string{"sim.wf-hil": {sim}},
					options, tc.script, filepath.Join(t.TempDir(), "train"))
				wrapper.start(t)
				if tc.signal != 0 {
					waitForFile(t, wrapper.started)
					if err := syscall.Kill(-wrapper.command.Process.Pid, tc.signal); err != nil {
						t.Fatal(err)
					}
				}
				wrapper.wait(t, tc.code)
				checkMarkers(t, wrapper.markers, tc.result, tc.sent == "")
				messages := drain(simMessages)
				if tc.sent == "" {
					if len(messages) > 0 {
						t.Fatalf("messages=%q, want none", messages)
					}
					return
				}
				if !slices.Contains(messages, tc.sent) {
					t.Fatalf("messages=%q, want %q", messages, tc.sent)
				}
				if answer := <-stopAnswers; answer != answerOK {
					t.Fatalf("answer to the other task's STOP=%q, want %q", answer, answerOK)
				}
			})
		}
	}
}

// TestGroupPortInUse checks that a task whose group's port is taken fails without running its command, with a message
// that names the port.
// TestGroupFailuresLogged has a task's HELLOs and STOPs fail, to a task that doesn't listen and to one whose name doesn't
// resolve. Each failed STOP is logged right away, and the last failed HELLO to each task once the barrier times out.
func TestGroupFailuresLogged(t *testing.T) {
	for _, tc := range []struct {
		name    string
		options []string
		script  string
		// logged are the log lines' beginnings, with %s for the address of the task that doesn't listen.
		logged []string
	}{
		{name: "HELLO", options: []string{"--sync-timeout", "1"}, script: `touch "$1"`, logged: []string{
			`msg="the last HELLO failed" runai=true to=sim error="HELLO to %s: connect:`,
			`msg="the last HELLO failed" runai=true to=monitor error="no such host monitor.wf-hil"`,
		}},
		{name: "STOP", options: []string{"--stop-group", "--reschedule", "5"}, script: "exit 5", logged: []string{
			`msg="couldn't send STOP" runai=true to=sim address=%s error="connect:`,
			`msg="couldn't send STOP" runai=true to=monitor error="no such host monitor.wf-hil"`,
		}},
	} {
		for _, host := range loopbackHosts(t) {
			t.Run(tc.name+"/"+host, func(t *testing.T) {
				sim := closedAddress(t, host)
				wrapper := startLater(t, host, "wf.hil(0).train", freeAddress(t, host),
					map[string][]string{"sim.wf-hil": {sim}, "monitor.wf-hil": nil}, tc.options, tc.script,
					filepath.Join(t.TempDir(), "train"))
				wrapper.start(t)
				wrapper.wait(t, 0)
				for _, line := range tc.logged {
					if want := strings.ReplaceAll(line, "%s", sim); !strings.Contains(wrapper.output.String(), want) {
						t.Errorf("the log is missing %s; output=%s", want, wrapper.output.String())
					}
				}
			})
		}
	}
}

func TestGroupPortInUse(t *testing.T) {
	for _, host := range loopbackHosts(t) {
		t.Run(host, func(t *testing.T) {
			taken, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = taken.Close() }()
			terminationLog := filepath.Join(t.TempDir(), "termination-log")
			if err := os.WriteFile(terminationLog, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			wrapper := startLater(t, host, "wf.hil(0).train", taken.Addr().String(), nil, nil, `touch "$1"`,
				filepath.Join(t.TempDir(), "train"))
			wrapper.command.Env = append(wrapper.command.Env, "RUNAI_WRAPPER_TEST_TERMINATION_LOG="+terminationLog)
			wrapper.start(t)
			wrapper.wait(t, 1)
			checkMarkers(t, wrapper.markers, "1:FAIL", true)
			_, port, _ := net.SplitHostPort(taken.Addr().String())
			want := fmt.Sprintf("the group's port %s is already in use", port)
			if message, err := os.ReadFile(terminationLog); err != nil || string(message) != want {
				t.Fatalf("termination message=%q, err=%v, want %q", message, err, want)
			}
			if wrapper.commandRan() {
				t.Fatal("the command ran without the group's port")
			}
		})
	}
}

// TestGroupMessages checks the answers to the group's messages, and which STOP stops the task.
func TestGroupMessages(t *testing.T) {
	for _, tc := range []struct {
		name      string
		message   string
		stopGroup bool
		ending    bool
		answer    string
		stops     bool
		known     []string
	}{
		{name: "HELLO of the attempt", message: "HELLO wf.hil(1) sim", answer: answerOK, known: []string{"sim"}},
		{name: "HELLO of another attempt", message: "HELLO wf.hil(0) sim", answer: answerNo},
		{name: "STOP of the attempt", message: "STOP wf.hil(1) sim rescheduled", stopGroup: true, answer: answerOK, stops: true},
		{name: "STOP while the task is already ending", message: "STOP wf.hil(1) sim stopped", stopGroup: true, ending: true, answer: answerOK},
		{name: "STOP of another attempt", message: "STOP wf.hil(0) sim rescheduled", stopGroup: true, answer: answerNo},
		{name: "STOP of a task that doesn't stop for its group", message: "STOP wf.hil(1) sim rescheduled", answer: answerNo},
		{name: "STOP with an unknown reason", message: "STOP wf.hil(1) sim preempted", stopGroup: true, answer: answerNo},
		{name: "a task's name that isn't a task's", message: "HELLO wf.hil(1) sim:6", answer: answerNo},
		{name: "an unknown message", message: "PING", answer: answerNo},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := &group{attempt: "wf.hil(1)", task: "train", stopGroup: tc.stopGroup, ending: tc.ending,
				known: datastructs.NewSet[string](), knownChanged: make(chan struct{}, 1), stops: make(chan stopMessage, 1)}
			answer, stop := g.handle(strings.Fields(tc.message))
			if answer != tc.answer || (stop != nil) != tc.stops || !g.known.EqualTo(datastructs.NewSet(tc.known...)) {
				t.Fatalf("answer=%q, stops=%v, known=%q, want %q, %v, %q", answer, stop != nil, g.known.Keys(), tc.answer, tc.stops, tc.known)
			}
		})
	}
}

// TestPeerAddresses checks the addresses of a task's name on the group's port, for an IPv4 and an IPv6 address.
func TestPeerAddresses(t *testing.T) {
	for _, tc := range []struct {
		host string
		want string
	}{
		{host: "127.0.0.1", want: "127.0.0.1:9900"},
		{host: "::1", want: "[::1]:9900"},
	} {
		t.Run(tc.host, func(t *testing.T) {
			addresses, err := peerAddresses(context.Background(), tc.host, 9900)
			if err != nil || !slices.Equal(addresses, []string{tc.want}) {
				t.Fatalf("addresses=%q, err=%v, want %q", addresses, err, tc.want)
			}
		})
	}
}

// groupWrapper is the wrapper of a task of a test's group, whose command touches started once it runs.
type groupWrapper struct {
	nodeName string
	command  *exec.Cmd
	markers  string
	started  string
	// pid gets the PID of the wrapper's command, which is also its process group, since the wrapper starts the command
	// in a process group of its own.
	pid    string
	output bytes.Buffer
	exited chan error
	// done is closed once the wrapper exited.
	done chan struct{}
}

// startLater prepares the wrapper of a task, which listens on address, and whose group's other tasks' DNS names resolve
// to peers. A name without addresses doesn't resolve.
func startLater(t *testing.T, host, nodeName, address string, peers map[string][]string, options []string, script,
	directory string,
) *groupWrapper {
	t.Helper()
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatal(err)
	}
	var names, items []string
	for name, addresses := range peers {
		names = append(names, name)
		if len(addresses) > 0 {
			items = append(items, name+"="+strings.Join(addresses, "|"))
		}
	}
	wrapper := &groupWrapper{
		nodeName: nodeName,
		markers:  directory,
		started:  filepath.Join(directory, "started"),
		pid:      filepath.Join(directory, "pid"),
	}
	args := []string{"--exit-markers-dir", directory, "--group-port", port}
	if len(names) > 0 {
		args = append(args, "--group-peers", strings.Join(names, ","))
	}
	args = append(append(args, options...), "--", "/bin/sh", "-c", `echo $$ > "$2"; `+script, "sh", wrapper.started, wrapper.pid)
	wrapper.command = wrapperCommand(args...)
	wrapper.command.Env = append(wrapper.command.Env, argoNodeNameEnvVar+"="+nodeName,
		"RUNAI_WRAPPER_TEST_LISTEN_HOST="+host, "RUNAI_WRAPPER_TEST_PEERS="+strings.Join(items, ";"))
	wrapper.command.Stdout = &wrapper.output
	wrapper.command.Stderr = &wrapper.output
	return wrapper
}

func (w *groupWrapper) start(t *testing.T) {
	t.Helper()
	if err := w.command.Start(); err != nil {
		t.Fatal(err)
	}
	w.exited = make(chan error, 1)
	w.done = make(chan struct{})
	go func() {
		w.exited <- w.command.Wait()
		close(w.done)
	}()
	t.Cleanup(func() {
		running := true
		select {
		case <-w.done:
			running = false
		default:
		}
		_ = w.command.Process.Kill()
		// A killed wrapper can't stop its command, which runs in a process group of its own and writes its PID first. A
		// wrapper that was still running, for example after the test failed early, may have started the command just
		// before it was killed, so the cleanup waits a moment for the PID.
		deadline := time.Now().Add(time.Second)
		for {
			if pid, err := os.ReadFile(w.pid); err == nil {
				if group, err := strconv.Atoi(strings.TrimSpace(string(pid))); err == nil && group > 0 {
					_ = syscall.Kill(-group, syscall.SIGKILL)
					return
				}
			}
			if !running || time.Now().After(deadline) {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
}

func (w *groupWrapper) wait(t *testing.T, code int) {
	t.Helper()
	select {
	case err := <-w.exited:
		if got := exitCode(t, err); got != code {
			t.Fatalf("%s: exit=%d, want %d; output=%s", w.nodeName, got, code, w.output.String())
		}
	case <-time.After(30 * time.Second):
		t.Fatalf("%s didn't exit; output=%s", w.nodeName, w.output.String())
	}
}

func (w *groupWrapper) commandRan() bool {
	_, err := os.Stat(w.started)
	return err == nil
}

// loopbackHosts are the loopback addresses that the tests' wrappers listen on: IPv4, and IPv6 when the host has it.
func loopbackHosts(t *testing.T) []string {
	hosts := []string{"127.0.0.1"}
	if listener, err := net.Listen("tcp", "[::1]:0"); err == nil {
		_ = listener.Close()
		hosts = append(hosts, "::1")
	} else {
		t.Log("skipping IPv6, which the host doesn't have")
	}
	return hosts
}

// freeAddress returns an address on the host whose port is free, for a wrapper to listen on.
func freeAddress(t *testing.T, host string) string {
	t.Helper()
	listener, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	return address
}

// closedAddress returns an address that refuses connections, as a task's address before its wrapper listens.
func closedAddress(t *testing.T, host string) string {
	return freeAddress(t, host)
}

// fakePeer listens like the wrapper of another task of the group, records the messages that it gets, and answers each
// with answer, after onMessage, if any.
func fakePeer(t *testing.T, host, answer string, onMessage func(string)) (string, <-chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	messages := make(chan string, 1000)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				line, err := bufio.NewReader(conn).ReadString('\n')
				if err != nil {
					return
				}
				message := strings.TrimSpace(line)
				select {
				case messages <- message:
				default:
				}
				if onMessage != nil {
					onMessage(message)
				}
				_, _ = io.WriteString(conn, answer+"\n")
			}()
		}
	}()
	return listener.Addr().String(), messages
}

func drain(messages <-chan string) []string {
	var drained []string
	for {
		select {
		case message := <-messages:
			drained = append(drained, message)
		default:
			return drained
		}
	}
}

// waitForMessage waits until a fake peer gets the message.
func waitForMessage(t *testing.T, messages <-chan string, want string) {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case message := <-messages:
			if message == want {
				return
			}
		case <-timeout:
			t.Fatalf("the fake peer didn't get %q", want)
		}
	}
}

// sendMessage sends a message to a wrapper, once it listens, and returns its answer.
func sendMessage(t *testing.T, address, message string) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		answer, err := send(address, message)
		if err == nil {
			return answer
		}
		if time.Now().After(deadline) {
			t.Fatalf("send %q to %s: %v", message, address, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func send(address, message string) (string, error) {
	conn, err := net.DialTimeout("tcp", address, time.Second)
	if err != nil {
		return "", err
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(conn, message+"\n"); err != nil {
		return "", err
	}
	answer, err := bufio.NewReader(conn).ReadString('\n')
	return strings.TrimSpace(answer), err
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s wasn't created", path)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
