// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
)

func main() {
	code, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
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
		fmt.Printf("Hello from Run:ai workflow wrapper! platform=%s/%s go=%s\n", runtime.GOOS, runtime.GOARCH, runtime.Version())
		return 0, nil
	}
	if args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		return 0, fmt.Errorf("application command is required after --")
	}
	return runCommand(args)
}

// runCommand runs the task's command as a child process, rather than in place of the wrapper, so that the wrapper is
// still running when the command ends, and returns the command's exit code.
func runCommand(args []string) (int, error) {
	executable, err := exec.LookPath(args[0])
	if err != nil {
		return 0, fmt.Errorf("find application command %q: %w", args[0], err)
	}
	command := &exec.Cmd{Path: executable, Args: args, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}

	// Argo's emissary sends each signal to the wrapper's process group, which the command shares, so the command gets
	// the signal directly, and the wrapper only has to outlive it. The signals are caught rather than ignored, since the
	// command would inherit ignored signals.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP, syscall.SIGQUIT)
	defer signal.Stop(signals)

	if err := command.Start(); err != nil { // #nosec G204 -- Executing the explicit application command is the wrapper's purpose.
		return 0, fmt.Errorf("start application command %q: %w", args[0], err)
	}
	err = command.Wait()
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		// A command killed by a signal gets the code that a shell, and Argo, give it.
		if status, ok := exitError.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return 128 + int(status.Signal()), nil
		}
		return exitError.ExitCode(), nil
	}
	if err != nil {
		return 0, fmt.Errorf("wait for application command %q: %w", args[0], err)
	}
	return 0, nil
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
	fmt.Printf("Installed %s (%s/%s)\n", destination, runtime.GOOS, runtime.GOARCH)
	return nil
}
