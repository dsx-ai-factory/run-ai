// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestInstall(t *testing.T) {
	for _, tc := range []struct {
		name     string
		existing bool
	}{
		{name: "new file"},
		{name: "existing non-executable file", existing: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			destination := filepath.Join(t.TempDir(), "bin", "runai-wrapper")
			if tc.existing {
				if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(destination, []byte("old wrapper"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if err := install(destination); err != nil {
				t.Fatal(err)
			}
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(self)
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(destination)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatal("installed executable differs from the running executable")
			}
			info, err := os.Stat(destination)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0755 {
				t.Fatalf("installed mode = %o, want 755", info.Mode().Perm())
			}
		})
	}
}

func TestRun(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		code int
		text string
	}{
		{name: "hello without command", text: "Hello from Run:ai workflow wrapper!"},
		{name: "application exit status", args: []string{"--", "/bin/sh", "-c", "echo application-failed; exit 7"}, code: 7, text: "application-failed"},
		{name: "application killed by a signal", args: []string{"--", "/bin/sh", "-c", "kill -TERM $$"}, code: 143},
		{name: "application arguments", args: []string{"--", "/bin/sh", "-c", `printf 'application:%s' "$1"`, "sh", "two words"}, text: "application:two words"},
		{name: "command from PATH", args: []string{"sh", "-c", "echo application-from-path"}, text: "application-from-path"},
		{name: "missing executable", args: []string{"--", "/no-such-workflow-wrapper-command"}, code: 1, text: "find application command"},
		{name: "missing command after separator", args: []string{"--"}, code: 1, text: "application command is required"},
		{name: "install verifies command handover support", args: []string{"--install", filepath.Join(t.TempDir(), "runai-wrapper"), "--require-command-handover"}, text: "Installed"},
		{name: "install rejects an unknown option", args: []string{"--install", filepath.Join(t.TempDir(), "runai-wrapper"), "--unknown"}, code: 1, text: "usage:"},
		{name: "install requires a destination", args: []string{"--install"}, code: 1, text: "usage:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"-test.run=^TestWrapperProcess$", "--"}, tc.args...)
			command := exec.Command(os.Args[0], args...)
			command.Env = append(os.Environ(), "RUNAI_WRAPPER_TEST_PROCESS=1")
			output, err := command.CombinedOutput()
			code := 0
			if err != nil {
				var exitError *exec.ExitError
				if !errors.As(err, &exitError) {
					t.Fatalf("run wrapper process: %v", err)
				}
				code = exitError.ExitCode()
			}
			if code != tc.code || !strings.Contains(string(output), tc.text) {
				t.Fatalf("exit=%d, want %d; output=%q, want text %q", code, tc.code, output, tc.text)
			}
		})
	}
}

func TestApplicationContext(t *testing.T) {
	directory := t.TempDir()
	command := exec.Command(os.Args[0], "-test.run=^TestWrapperProcess$", "--", "--", "/bin/sh", "-c", `printf '%s:%s' "$PWD" "$WRAPPER_APPLICATION_VALUE"`)
	command.Dir = directory
	command.Env = append(os.Environ(), "RUNAI_WRAPPER_TEST_PROCESS=1", "WRAPPER_APPLICATION_VALUE=inherited")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("run application: %v; output=%s", err, output)
	}
	// macOS resolves /var and /tmp symlinks when the shell initializes PWD.
	resolved, err := filepath.EvalSymlinks(directory)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(output), resolved+":inherited") {
		t.Fatalf("application did not inherit directory and environment: %s", output)
	}
}

// TestStopSignal sends the stop signal to the wrapper's process group, as Argo's emissary does, and checks that the
// wrapper outlives the command and returns the command's exit code.
func TestStopSignal(t *testing.T) {
	command := exec.Command(os.Args[0], "-test.run=^TestWrapperProcess$", "--", "--", "/bin/sh", "-c",
		`trap 'echo stopped; exit 3' TERM; echo ready; while :; do sleep 0.1; done`)
	command.Env = append(os.Environ(), "RUNAI_WRAPPER_TEST_PROCESS=1")
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(stdout)
	if line, err := reader.ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatalf("read the command's readiness: line=%q, err=%v", line, err)
	}
	if err := syscall.Kill(-command.Process.Pid, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	err = command.Wait()
	var exitError *exec.ExitError
	if !errors.As(err, &exitError) || exitError.ExitCode() != 3 || string(output) != "stopped\n" {
		t.Fatalf("wrapper result: err=%v, output=%q, want exit code 3 and the command's output", err, output)
	}
}

func TestWrapperProcess(t *testing.T) {
	if os.Getenv("RUNAI_WRAPPER_TEST_PROCESS") != "1" {
		t.Skip("runs main in a child process to check output and exit status")
	}
	for index, argument := range os.Args {
		if argument == "--" {
			os.Args = append(os.Args[:1], os.Args[index+1:]...)
			main()
			return
		}
	}
	t.Fatal("missing test argument separator")
}
