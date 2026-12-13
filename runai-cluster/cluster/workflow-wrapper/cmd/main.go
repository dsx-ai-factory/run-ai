// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 0 && args[0] == "--install" {
		// Older hello-world installers reject the extra argument, so a newer composer
		// cannot silently run a wrapper that discards the application command.
		if len(args) != 2 && (len(args) != 3 || args[2] != "--require-command-handover") {
			return fmt.Errorf("usage: runai-wrapper --install <destination> [--require-command-handover]")
		}
		return install(args[1])
	}

	fmt.Printf("Hello from Run:ai workflow wrapper! platform=%s/%s go=%s\n", runtime.GOOS, runtime.GOARCH, runtime.Version())
	if len(args) == 0 {
		return nil
	}
	if args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		return fmt.Errorf("application command is required after --")
	}
	executable, err := exec.LookPath(args[0])
	if err != nil {
		return fmt.Errorf("find application command %q: %w", args[0], err)
	}
	// Replace the wrapper so the application receives signals and retains its own exit status.
	if err := syscall.Exec(executable, args, os.Environ()); err != nil { // #nosec G204,G702 -- Executing the explicit application command is the wrapper's purpose.
		return fmt.Errorf("execute application command %q: %w", args[0], err)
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
	fmt.Printf("Installed %s (%s/%s)\n", destination, runtime.GOOS, runtime.GOARCH)
	return nil
}
