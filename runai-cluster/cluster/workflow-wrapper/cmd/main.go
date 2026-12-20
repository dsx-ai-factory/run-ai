// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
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
)

// The actions that the command's exit code maps to.
const (
	actionComplete   = "COMPLETE"
	actionFail       = "FAIL"
	actionReschedule = "RESCHEDULE"
)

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

// options are the wrapper's options, which come before the command.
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
		os.Exit(1)
	}
	os.Exit(code)
}

func run(args []string) (int, error) {
	if len(args) > 0 && args[0] == "--install" {
		// Older hello-world installers reject the extra argument, so a newer composer
		// cannot silently run a wrapper that discards the application command.
		if len(args) != 2 && (len(args) != 3 || args[2] != "--require-command-handover") {
			return 0, fmt.Errorf("usage: runai-wrapper --install <destination> [--require-command-handover]")
		}
		return 0, install(args[1])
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
	opts, command, err := parseArgs(args)
	if err != nil {
		return 0, err
	}

	// Every signal is caught, as Argo's emissary does, so that no signal ends the wrapper before the command, nor
	// between its runs.
	signals := make(chan os.Signal, 16)
	signal.Notify(signals)
	defer signal.Stop(signals)

	code, action, runErr := opts.runWithRetries(command, signals)
	if err := writeMarkers(opts.markersDir, code, action, opts.retriesInPlace); err != nil {
		return 0, errors.Join(runErr, err)
	}
	if runErr != nil {
		return 0, runErr
	}
	if action == actionFail {
		return code, nil
	}
	// A RESCHEDULE also exits with 0. When Argo retries the task, the attempt then ends by its missing dont-reschedule,
	// as Error. When the wrapper retries it, a RESCHEDULE is only a stopped container, which then ends as succeeded,
	// like the other tasks that Argo stops once their leader ends.
	return 0, nil
}

// runWithRetries runs the command, and returns its exit code and its action. When the wrapper retries the task itself,
// it runs the command again on each exit code that retries the task, and fails the task once it runs out of retries.
// A stopped container never runs the command again, since its pod is ending.
func (o *options) runWithRetries(command []string, signals chan os.Signal) (int, string, error) {
	for retry := 1; ; retry++ {
		code, stopped, err := runCommand(command, signals)
		if err != nil {
			// A command that can't run fails its task, rather than retrying it.
			return 1, actionFail, err
		}
		action := o.action(code, stopped)
		if !o.retriesInPlace || stopped || action != actionReschedule {
			return code, action, nil
		}
		if retry > o.retries {
			if o.retries > 0 {
				logger.Warn("the command ran out of retries", "exitCode", code, "retries", o.retries)
				if err := addTerminationMessage(terminationLogPath, retriesMessage(o.retries)); err != nil {
					logger.Warn("the retries are missing from the task's message", "error", err)
				}
			}
			return code, actionFail, nil
		}
		logger.Info("running the command again", "exitCode", code, "retry", retry, "retries", o.retries)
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

// parseArgs returns the wrapper's options and the command that follows them, after an optional --.
func parseArgs(args []string) (options, []string, error) {
	var opts options
	for len(args) > 0 && slices.Contains([]string{"--complete", "--reschedule", "--exit-markers-dir", "--retries"}, args[0]) {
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
		default:
			opts.markersDir = value
		}
		if err != nil {
			return options{}, nil, fmt.Errorf("option %s: %w", option, err)
		}
	}

	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		return options{}, nil, fmt.Errorf("application command is required after --")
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

// writeMarkers writes the command's exit code and its action to the exit markers. The task's outputs require
// dont-reschedule, which is written for every action but RESCHEDULE: on a RESCHEDULE, Argo's wait container fails on
// the missing file, so Argo ends the attempt as Error, which the task's retry strategy retries, rather than as Failed.
// A task that the wrapper retries itself always gets it, since Argo doesn't retry it.
func writeMarkers(dir string, code int, action string, retriesInPlace bool) error {
	if dir == "" {
		return nil
	}
	// Readable by all users, since Argo's wait container, which reads them, can run as another user.
	content := fmt.Appendf(nil, "%d:%s", code, action)
	if err := os.WriteFile(filepath.Join(dir, exitCodeFile), content, 0644); err != nil { // #nosec G306,G703 -- The composer supplies the markers folder, which Argo's wait container must read.
		return fmt.Errorf("write %s: %w", exitCodeFile, err)
	}
	if action == actionReschedule && !retriesInPlace {
		return nil
	}
	if err := os.WriteFile(filepath.Join(dir, dontRescheduleFile), nil, 0644); err != nil { // #nosec G306,G703 -- The composer supplies the markers folder, which Argo's wait container must read.
		return fmt.Errorf("write %s: %w", dontRescheduleFile, err)
	}
	return nil
}

// runCommand runs the task's command as a child process, rather than in place of the wrapper, so that the wrapper is
// still running when the command ends. It returns the command's exit code, and whether the container was stopped while
// the command ran, such as when its pod was deleted. signals are all the signals that the wrapper gets.
func runCommand(args []string, signals chan os.Signal) (int, bool, error) {
	executable, err := exec.LookPath(args[0])
	if err != nil {
		return 0, false, fmt.Errorf("find application command %q: %w", args[0], err)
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
		return 0, false, fmt.Errorf("start application command %q: %w", args[0], err)
	}
	stopped := false
	done := make(chan struct{})
	handled := make(chan struct{})
	go func() {
		defer close(handled)
		for {
			select {
			case <-done:
				return
			case received := <-signals:
				stopped = stopped || slices.Contains(stopSignals, received)
				// The command's process group has the command's process ID.
				if sig, ok := received.(syscall.Signal); ok && ownGroup && sig != syscall.SIGCHLD && sig != syscall.SIGURG {
					_ = syscall.Kill(-command.Process.Pid, sig)
				}
			}
		}
	}()
	err = command.Wait()
	close(done)
	<-handled
	// A stop signal that the wrapper's group got together with the command can still be waiting.
	for len(signals) > 0 {
		if slices.Contains(stopSignals, <-signals) {
			stopped = true
		}
	}

	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		// A command killed by a signal gets the code that a shell, and Argo, give it.
		if status, ok := exitError.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return 128 + int(status.Signal()), stopped, nil
		}
		return exitError.ExitCode(), stopped, nil
	}
	if err != nil {
		return 0, stopped, fmt.Errorf("wait for application command %q: %w", args[0], err)
	}
	return 0, stopped, nil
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
