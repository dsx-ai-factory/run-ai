// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The actions that the command's exit code maps to.
const (
	actionComplete   = "COMPLETE"
	actionFail       = "FAIL"
	actionReschedule = "RESCHEDULE"
)

// errorExitCode is the wrapper's exit code on its own errors, such as a command that can't run, which it also records
// as the code of the task that it fails.
const errorExitCode = 1

// The exit markers, which the task's outputs read.
const (
	exitCodeFile       = "exit-code"
	dontRescheduleFile = "dont-reschedule"
)

// terminationLogPath is the container's termination message, which Argo adds to the message of a task that failed. The
// tests change it, so that they don't write the termination message of the container that they run in.
var terminationLogPath = "/dev/termination-log"

// logger writes the wrapper's own lines to standard error, in the format of Argo's lines in the container's log, and
// marks them with runai=true, as Argo marks its own lines with argo=true.
var logger = slog.New(slog.NewTextHandler(os.Stderr, nil)).With("runai", true)

// stopSignals stop a container: SIGTERM, or the image's own stop signal, which some images set to SIGINT, SIGHUP or
// SIGQUIT.
var stopSignals = []os.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP, syscall.SIGQUIT}

const wrapperOptionsEnv = "RUNAI_WRAPPER_OPTIONS"

// options configures the wrapper from the command line or the task environment.
type options struct {
	// complete are the exit codes that end the task as succeeded, in addition to 0.
	complete []exitCodeRange
	// reschedule are the exit codes that retry the task.
	reschedule []exitCodeRange
	// markersDir is the folder of the exit markers. Without it, the wrapper writes none.
	markersDir string
	// retriesInPlace is whether the wrapper retries the task itself (--retries), rather than Argo: it runs the command
	// again in the same container, up to retries times. The composer sets it on the other tasks of a group with a
	// leader, which Argo doesn't retry, and stops once the leader ends.
	retriesInPlace bool
	retries        int
	// groupPort is the port on which the wrappers of a group's tasks reach each other (--group-port), and groupPeers are
	// the DNS names of the group's other tasks. The composer passes them only to the tasks of a group of several tasks
	// that has a synchronized start (syncTimeout, the barrier's timeout), or whose tasks stop each other (stopGroupEnabled).
	groupPort  int
	groupPeers []string

	// syncTimeout is the timeout for the group's other tasks to pass the "barrier". a zero duration indicates
	// no synchronized start is required.
	syncTimeout time.Duration

	// stopGroupEnabled indicates that the stop-group mechanism of the wrapper is needed for this workflow.
	stopGroupEnabled bool
}

// taskResult is the task's result, which the wrapper records as <code>:<action>[:<tasks>[:<cause>]]. The code is empty when
// the command didn't run. A task that the wrapper rescheduled for its group also gets the tasks of the group that caused
// it: the task whose STOP stopped it, followed by "stopped" when that task got a stop signal, or the tasks that didn't
// answer at the barrier, followed by "timeout".
type taskResult struct {
	code    int
	action  string
	skipped bool
	tasks   []string
	cause   string
}

func (r taskResult) String() string {
	code := strconv.Itoa(r.code)
	if r.skipped {
		code = ""
	}
	fields := []string{code, r.action}
	if len(r.tasks) > 0 {
		fields = append(fields, strings.Join(r.tasks, ","))
		if r.cause != "" {
			fields = append(fields, r.cause)
		}
	}
	return strings.Join(fields, ":")
}

// exitCodeRange is a range of exit codes, including both ends.
type exitCodeRange struct {
	from int
	to   int
}

func main() {
	code, err := run(os.Args[1:])
	if err != nil {
		logger.Error("the wrapper failed", "error", err)
		os.Exit(errorExitCode)
	}
	os.Exit(code)
}

func run(args []string) (int, error) {
	// Argo supplies the entire application command in this mode, even if its
	// first argument looks like an installer or wrapper option.
	if encoded, configured := os.LookupEnv(wrapperOptionsEnv); configured {
		if len(args) == 0 {
			return 0, errors.New("resolved application command is required")
		}
		opts, err := parseEnvironmentOptions(encoded)
		if err != nil {
			return 0, err
		}
		return runApplication(opts, args)
	}

	if len(args) > 0 && args[0] == "--install" {
		destination, inputs, err := parseInstallArgs(args[1:])
		if err != nil {
			return 0, err
		}
		if err := install(destination); err != nil {
			return 0, err
		}
		return 0, prepareInputs(inputs)
	}

	if len(args) == 0 {
		// The hello is the wrapper's output without a command, rather than a log line, so it goes to standard output,
		// where the CI integration test looks for the platform, and has no time.
		withoutTime := func(groups []string, attr slog.Attr) slog.Attr {
			if attr.Key == slog.TimeKey && len(groups) == 0 {
				return slog.Attr{}
			}
			return attr
		}
		hello := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{ReplaceAttr: withoutTime}))
		hello.Info("Hello from Run:ai workflow wrapper!", "runai", true, "platform", runtime.GOOS+"/"+runtime.GOARCH,
			"go", runtime.Version())
		return 0, nil
	}
	opts, command, err := parseOptions(args)
	if err != nil {
		return 0, err
	}
	if len(command) > 0 && command[0] == "--" {
		command = command[1:]
	}
	if len(command) == 0 {
		return 0, errors.New("application command is required after --")
	}
	return runApplication(opts, command)
}

func runApplication(opts options, command []string) (int, error) {
	// Every signal is caught, as Argo's emissary does, so that no signal ends the wrapper before the command, nor
	// between its runs.
	signals := make(chan os.Signal, 16)
	signal.Notify(signals)
	defer signal.Stop(signals)

	res, runErr := opts.runTask(command, signals)
	if err := writeMarkers(opts.markersDir, res, opts.retriesInPlace); err != nil {
		return 0, errors.Join(runErr, err)
	}
	if runErr != nil {
		return 0, runErr
	}
	if res.action == actionFail {
		return res.code, nil
	}
	// A RESCHEDULE also exits with 0. When Argo retries the task, the attempt then ends by its missing dont-reschedule,
	// as Error. When the wrapper retries it, a RESCHEDULE is only a stopped container, which then ends as succeeded,
	// like the other tasks that Argo stops once their leader ends.
	return 0, nil
}

// runTask runs the task. A task of a group whose tasks reach each other first listens on the group's port, and, with a
// synchronized start, holds back the command's first run until the group's other tasks are up. Once a task whose
// tasks stop each other is rescheduled, it stops the group's other tasks, so that Argo restarts the group right away.
func (o *options) runTask(command []string, signals chan os.Signal) (taskResult, error) {
	if o.groupPort == 0 {
		return o.runWithRetries(command, signals, nil)
	}
	g, err := listenGroup(o)
	if err != nil {
		if err := addTerminationMessage(terminationLogPath, err.Error()); err != nil {
			logger.Warn("the error is missing from the task's message", "error", err)
		}
		return taskResult{code: errorExitCode, action: actionFail}, err
	}
	defer g.close()

	if o.syncTimeout > 0 {
		if res := g.barrier(o.syncTimeout, signals); res != nil {
			g.stopOthers(stopRescheduled)
			g.end()
			return *res, nil
		}
	}
	res, err := o.runWithRetries(command, signals, g)
	if res.action == actionReschedule {
		g.stopOthers(stopRescheduled)
	}
	g.end()
	return res, err
}

// runWithRetries runs the command, and returns the task's result. When the wrapper retries the task itself, it runs the
// command again on each exit code that retries the task, and fails the task once it runs out of retries. A stopped
// container never runs the command again, since its pod is ending.
func (o *options) runWithRetries(command []string, signals chan os.Signal, g *group) (taskResult, error) {
	for retry := 1; ; retry++ {
		exit, err := runCommand(command, signals, g)
		if err != nil {
			// A command that can't run fails its task, rather than retrying it.
			return taskResult{code: errorExitCode, action: actionFail}, err
		}
		if exit.stop != nil {
			return *exit.stop.result(exit.code, false), nil
		}
		action := o.action(exit.code, exit.stopped)
		if !o.retriesInPlace || exit.stopped || action != actionReschedule {
			return taskResult{code: exit.code, action: action}, nil
		}
		if retry > o.retries {
			if o.retries > 0 {
				logger.Warn("the command ran out of retries", "exitCode", exit.code, "retries", o.retries)
				if err := addTerminationMessage(terminationLogPath, retriesMessage(o.retries)); err != nil {
					logger.Warn("the retries are missing from the task's message", "error", err)
				}
			}
			return taskResult{code: exit.code, action: actionFail}, nil
		}
		logger.Info("running the command again", "exitCode", exit.code, "retry", retry, "retries", o.retries)
	}
}

// retriesMessage tells, in the task's message, that the command failed also on each of its retries.
func retriesMessage(retries int) string {
	if retries == 1 {
		return "after 1 retry"
	}
	return fmt.Sprintf("after %d retries", retries)
}

// addTerminationMessage adds the message to the container's termination message, after the one that the command wrote,
// if any. Argo adds the termination message to the task's message, as in "Error (exit code 5): after 3 retries". A
// container without a termination message, or a process outside of a container, has no file to add to.
func addTerminationMessage(path, message string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0) // #nosec G304 -- The path is the container's termination message.
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open termination message %s: %w", path, err)
	}
	info, err := file.Stat()
	if err == nil {
		if info.Size() > 0 {
			message = "; " + message
		}
		_, err = file.WriteString(message)
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return fmt.Errorf("add to termination message %s: %w", path, err)
	}
	return nil
}

func parseEnvironmentOptions(encoded string) (options, error) {
	var values []string
	if err := json.Unmarshal([]byte(encoded), &values); err != nil {
		return options{}, fmt.Errorf("parse %s: %w", wrapperOptionsEnv, err)
	}
	if len(values) == 0 {
		return options{}, errors.New("RUNAI_WRAPPER_OPTIONS must contain wrapper settings")
	}
	opts, remaining, err := parseOptions(values)
	if err != nil {
		return options{}, err
	}
	if len(remaining) != 0 {
		return options{}, errors.New("RUNAI_WRAPPER_OPTIONS must contain only wrapper options")
	}
	return opts, nil
}

// parseOptions leaves the separator and command for the CLI. Environment settings
// must contain only options, so the caller rejects any remaining arguments.
func parseOptions(args []string) (options, []string, error) {
	var opts options
	valueOptions := []string{
		"--complete",
		"--reschedule",
		"--exit-markers-dir",
		"--retries",
		"--group-port",
		"--group-peers",
		"--sync-timeout",
	}
	for len(args) > 0 {
		if args[0] == "--stop-group" {
			opts.stopGroupEnabled = true
			args = args[1:]
			continue
		}
		if !slices.Contains(valueOptions, args[0]) {
			break
		}
		if len(args) < 2 {
			return options{}, nil, fmt.Errorf("option %s requires a value", args[0])
		}
		option, value := args[0], args[1]
		args = args[2:]

		var err error
		switch option {
		case "--complete":
			opts.complete, err = parseExitCodeRanges(value)
		case "--reschedule":
			opts.reschedule, err = parseExitCodeRanges(value)
		case "--retries":
			opts.retriesInPlace = true
			opts.retries, err = strconv.Atoi(value)
			if err != nil || opts.retries < 0 {
				err = fmt.Errorf("invalid number of retries %q", value)
			}
		case "--group-port":
			opts.groupPort, err = strconv.Atoi(value)
			if err != nil || opts.groupPort < 1 || opts.groupPort > 65535 {
				err = fmt.Errorf("invalid port %q", value)
			}
		case "--group-peers":
			opts.groupPeers = slices.DeleteFunc(strings.Split(value, ","), func(peer string) bool { return peer == "" })
		case "--sync-timeout":
			var seconds int
			seconds, err = strconv.Atoi(value)
			if err != nil || seconds < 1 {
				err = fmt.Errorf("invalid number of seconds %q", value)
			}
			opts.syncTimeout = time.Duration(seconds) * time.Second
		default:
			opts.markersDir = value
		}
		if err != nil {
			return options{}, nil, fmt.Errorf("option %s: %w", option, err)
		}
	}
	if opts.groupPort == 0 && (len(opts.groupPeers) > 0 || opts.syncTimeout > 0 || opts.stopGroupEnabled) {
		return options{}, nil, fmt.Errorf("options --group-peers, --sync-timeout and --stop-group require --group-port")
	}

	return opts, args, nil
}

// parseExitCodeRanges parses exit codes and ranges of them, separated by commas, such as "0-2,5".
func parseExitCodeRanges(value string) ([]exitCodeRange, error) {
	var ranges []exitCodeRange
	for _, item := range strings.Split(value, ",") {
		fromText, toText, isRange := strings.Cut(item, "-")
		if !isRange {
			toText = fromText
		}
		from, fromErr := strconv.ParseUint(fromText, 10, 8)
		to, toErr := strconv.ParseUint(toText, 10, 8)
		if fromErr != nil || toErr != nil || from > to {
			return nil, fmt.Errorf("invalid exit code range %q", item)
		}
		ranges = append(ranges, exitCodeRange{
			from: int(from),
			to:   int(to),
		})
	}
	return ranges, nil
}

// action is the action that the command's exit code maps to. A stopped container is rescheduled whatever the exit
// code, since its command didn't get to finish.
func (o *options) action(code int, stopped bool) string {
	inRanges := func(ranges []exitCodeRange) bool {
		return slices.ContainsFunc(ranges, func(r exitCodeRange) bool { return r.from <= code && code <= r.to })
	}
	switch {
	case stopped:
		return actionReschedule
	case code == 0 || inRanges(o.complete):
		return actionComplete
	case inRanges(o.reschedule):
		return actionReschedule
	default:
		return actionFail
	}
}

// writeMarkers writes the task's result to the exit markers. The task's outputs require dont-reschedule, which is
// written for every action but RESCHEDULE: on a RESCHEDULE, Argo's wait container fails on the missing file, so Argo
// ends the attempt as Error, which the task's retry strategy retries, rather than as Failed. A task that the wrapper
// retries itself always gets it, since Argo doesn't retry it.
func writeMarkers(dir string, res taskResult, retriesInPlace bool) error {
	if dir == "" {
		return nil
	}
	// Readable by all users, since Argo's wait container, which reads them, can run as another user.
	if err := os.WriteFile(filepath.Join(dir, exitCodeFile), []byte(res.String()), 0644); err != nil { // #nosec G306,G703 -- The composer supplies the markers folder, which Argo's wait container must read.
		return fmt.Errorf("write %s: %w", exitCodeFile, err)
	}
	if res.action == actionReschedule && !retriesInPlace {
		return nil
	}
	if err := os.WriteFile(filepath.Join(dir, dontRescheduleFile), nil, 0644); err != nil { // #nosec G306,G703 -- The composer supplies the markers folder, which Argo's wait container must read.
		return fmt.Errorf("write %s: %w", dontRescheduleFile, err)
	}
	return nil
}

// commandExit is how the command ended: its exit code, whether the container was stopped while the command ran, such
// as when its pod was deleted, and the STOP of another task of the group that stopped it, if any.
type commandExit struct {
	code    int
	stopped bool
	stop    *stopMessage
}

// runCommand runs the task's command as a child process, rather than in place of the wrapper, so that the wrapper is
// still running when the command ends. signals are all the signals that the wrapper gets. In a group whose tasks stop
// each other, a stop signal stops the group's other tasks right away, since the pod's grace period may end before the
// command does, and a STOP from another task stops the command, as a stop signal does, and kills it once the pod's
// grace period passes.
func runCommand(args []string, signals chan os.Signal, g *group) (commandExit, error) {
	executable, err := exec.LookPath(args[0])
	if err != nil {
		return commandExit{}, fmt.Errorf("find application command %q: %w", args[0], err)
	}
	command := &exec.Cmd{Path: executable, Args: args, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	// Like Argo's emissary, the wrapper runs the command in a process group of its own and forwards each signal to it,
	// so that the command gets each signal once, and a command that signals its own group, as a script with
	// `trap 'kill 0' EXIT` does, doesn't signal the wrapper. Under a terminal, the command stays in the wrapper's group,
	// which gets each signal directly, since only the terminal's foreground group can read from it.
	ownGroup := !hasTerminal()
	if ownGroup {
		command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	}

	if err := command.Start(); err != nil { // #nosec G204 -- Executing the explicit application command is the wrapper's purpose.
		return commandExit{}, fmt.Errorf("start application command %q: %w", args[0], err)
	}
	// The command's process group has the command's process ID.
	signalCommand := func(sig syscall.Signal) {
		if ownGroup {
			_ = syscall.Kill(-command.Process.Pid, sig)
		} else {
			_ = command.Process.Signal(sig)
		}
	}
	var stops <-chan stopMessage
	if g != nil {
		stops = g.stops
	}
	var exit commandExit
	var kill *time.Timer
	done := make(chan struct{})
	handled := make(chan struct{})
	go func() {
		defer close(handled)
		for {
			select {
			case <-done:
				return
			case received := <-signals:
				if slices.Contains(stopSignals, received) {
					exit.stopped = true
					if g != nil {
						g.stopOthers(stopStopped)
					}
				}
				if sig, ok := received.(syscall.Signal); ok && ownGroup && sig != syscall.SIGCHLD && sig != syscall.SIGURG {
					_ = syscall.Kill(-command.Process.Pid, sig)
				}
			case stop := <-stops:
				exit.stop = &stop
				signalCommand(syscall.SIGTERM)
				kill = time.AfterFunc(gracePeriod(), func() { signalCommand(syscall.SIGKILL) })
			}
		}
	}()
	err = command.Wait()
	close(done)
	<-handled
	if kill != nil {
		kill.Stop()
	}
	// A stop signal that the wrapper's group got together with the command can still be waiting.
	for len(signals) > 0 {
		if slices.Contains(stopSignals, <-signals) {
			exit.stopped = true
		}
	}

	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		// A command killed by a signal gets the code that a shell, and Argo, give it.
		if status, ok := exitError.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			exit.code = 128 + int(status.Signal())
		} else {
			exit.code = exitError.ExitCode()
		}
		return exit, nil
	}
	if err != nil {
		return exit, fmt.Errorf("wait for application command %q: %w", args[0], err)
	}
	return exit, nil
}

// hasTerminal is whether the wrapper has a controlling terminal, which Argo gives it when the task has a tty.
func hasTerminal() bool {
	terminal, err := os.Open("/dev/tty")
	if err != nil {
		return false
	}
	_ = terminal.Close()
	return true
}

// installUsage is the installer's usage, which an invalid installer argument returns.
const installUsage = "usage: runai-wrapper --install <destination> [--require-command-handover] [--require-pod-injection] [--input <path> ...]"

// parseInstallArgs returns the installer's destination, and the task's inputs (--input), which the installer prepares
// after it installs the wrapper. Older hello-world installers reject --require-command-handover, so a newer composer
// cannot silently run a wrapper that discards the application command.
func parseInstallArgs(args []string) (string, []string, error) {
	if len(args) == 0 || strings.HasPrefix(args[0], "--") {
		return "", nil, errors.New(installUsage)
	}
	destination := args[0]
	args = args[1:]
	var inputs []string
	for len(args) > 0 {
		switch {
		case args[0] == "--require-pod-injection":
			if os.Getenv("RUNAI_WRAPPER_INJECTED") != "true" {
				return "", nil, errors.New("workflow wrapper injection is missing; upgrade the cluster admission controller")
			}
			args = args[1:]
		case args[0] == "--require-command-handover":
			args = args[1:]
		case args[0] == "--input" && len(args) > 1 && filepath.IsAbs(args[1]):
			inputs = append(inputs, args[1])
			args = args[2:]
		default:
			return "", nil, errors.New(installUsage)
		}
	}
	return destination, inputs, nil
}

// prepareInputs creates the folder of each of the task's inputs, and makes the inputs readable by all users, as
// chmod -R a+rX does. Argo skips an input whose task wrote nothing, without creating its folder, and downloads the
// other inputs readable only by its own user, root, so a task that runs as another user couldn't read them. The inputs
// stay read-only: only read permission is added, and execute permission to folders and to files that a user can already
// execute. Symbolic links aren't followed, and the input is opened as a root that no path can leave, so that nothing
// outside of the inputs changes.
func prepareInputs(inputs []string) error {
	for _, input := range inputs {
		if err := os.MkdirAll(input, 0755); err != nil { // #nosec G301,G703 -- The composer supplies the input's folder, which tasks of any user must read.
			return fmt.Errorf("create input folder %s: %w", input, err)
		}
		root, err := os.OpenRoot(input) // #nosec G703 -- The composer supplies the input's folder.
		if err != nil {
			return fmt.Errorf("open input %s: %w", input, err)
		}
		err = fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !entry.IsDir() && !entry.Type().IsRegular() {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			mode := info.Mode().Perm() | 0444
			if entry.IsDir() || mode&0111 != 0 {
				mode |= 0111
			}
			return root.Chmod(path, mode)
		})
		if err = errors.Join(err, root.Close()); err != nil {
			return fmt.Errorf("make input %s readable: %w", input, err)
		}
	}
	if len(inputs) > 0 {
		logger.Info("Prepared the inputs", "inputs", inputs)
	}
	return nil
}

func install(destination string) error {
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate wrapper executable: %w", err)
	}
	binary, err := os.ReadFile(self) // #nosec G304 -- os.Executable supplies this process's own executable path.
	if err != nil {
		return fmt.Errorf("read wrapper executable: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil { // #nosec G301,G703 -- The installer chooses this shared path, which non-root tasks must traverse.
		return fmt.Errorf("create wrapper directory: %w", err)
	}
	if err := os.WriteFile(destination, binary, 0755); err != nil { // #nosec G306,G703 -- The init container supplies the destination of the shared executable.
		return fmt.Errorf("install wrapper at %s: %w", destination, err)
	}
	if err := os.Chmod(destination, 0755); err != nil { // #nosec G302,G703 -- Tasks must be able to read and execute the shared wrapper regardless of the installer's umask or existing file mode.
		return fmt.Errorf("set wrapper permissions at %s: %w", destination, err)
	}
	logger.Info("Installed the wrapper", "destination", destination, "platform", runtime.GOOS+"/"+runtime.GOARCH)
	return nil
}
