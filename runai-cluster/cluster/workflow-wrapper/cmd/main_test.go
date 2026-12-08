// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

func TestCommandHandoff(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		code int
		text string
	}{
		{name: "hello without command", text: "Hello from Run:ai workflow wrapper!"},
		{name: "command arguments stay intact", args: []string{"--", "/bin/sh", "-c", "printf '%s' \"$1\"", "sh", "argument with spaces"}, text: "argument with spaces"},
		{name: "nonzero application exit is preserved", args: []string{"--", "/bin/sh", "-c", "exit 7"}, code: 7},
		{name: "missing command fails", args: []string{"--", "/no-such-workflow-wrapper-command"}, code: 1, text: "find user command"},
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

func TestWrapperProcess(t *testing.T) {
	if os.Getenv("RUNAI_WRAPPER_TEST_PROCESS") != "1" {
		t.Skip("runs in a child process because command handoff replaces the process")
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
