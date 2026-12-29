// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEnvironmentOptions(t *testing.T) {
	encoded := `["--complete","7","--exit-markers-dir","/runai","--retries","2","--group-port","9900",` +
		`"--group-peers","peer","--sync-timeout","60","--stop-group"]`
	opts, err := parseEnvironmentOptions(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if opts.markersDir != "/runai" || opts.retries != 2 || !opts.stopGroupEnabled || opts.syncTimeout.Seconds() != 60 {
		t.Fatalf("unexpected configuration: %+v", opts)
	}
}

func TestInvalidEnvironmentOptions(t *testing.T) {
	for _, tc := range []struct {
		name, value string
	}{
		{"invalid JSON", `not-json`},
		{"invalid option value", `["--retries","-1"]`},
		{"missing option value", `["--exit-markers-dir"]`},
		{"unexpected command", `["app"]`},
		{"separator", `["--"]`},
		{"separator and command", `["--","app"]`},
		{"null settings", `null`},
		{"empty settings", `[]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseEnvironmentOptions(tc.value); err == nil {
				t.Fatalf("accepted invalid settings %s", tc.value)
			}
		})
	}
}

func TestEnvironmentCommand(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv(wrapperOptionsEnv, `["--complete","7"]`)
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"missing command", nil, "resolved application command is required"},
		{"option as executable", []string{"--complete", "argument with spaces"}, `find application command "--complete"`},
		{"installer flag as executable", []string{"--install"}, `find application command "--install"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := run(tc.args); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
		})
	}
}

func TestInjectionRequiredForInstallation(t *testing.T) {
	t.Setenv("RUNAI_WRAPPER_INJECTED", "")
	if _, _, err := parseInstallArgs([]string{"/runai/bin/runai-wrapper", "--require-pod-injection"}); err == nil {
		t.Fatal("accepted missing injection")
	}
	t.Setenv("RUNAI_WRAPPER_INJECTED", "true")
	if _, _, err := parseInstallArgs([]string{"/runai/bin/runai-wrapper", "--require-pod-injection"}); err != nil {
		t.Fatal(err)
	}
}

func TestEnvironmentInvocationResult(t *testing.T) {
	for _, tc := range []struct {
		name, script, result string
		dontReschedule       bool
		exit                 int
		output               string
	}{
		{name: "success", script: `printf '%s' "$1"`, result: "0:COMPLETE", dontReschedule: true, output: "two words"},
		{name: "mapped success", script: "exit 7", result: "7:COMPLETE", dontReschedule: true},
		{name: "failure", script: "exit 8", result: "8:FAIL", dontReschedule: true, exit: 8},
		{name: "reschedule", script: "exit 9", result: "9:RESCHEDULE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			directory := t.TempDir()
			encoded, err := json.Marshal([]string{"--complete", "7", "--reschedule", "9", "--exit-markers-dir", directory})
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv(wrapperOptionsEnv, string(encoded))
			command := wrapperCommand("/bin/sh", "-c", tc.script, "sh", "two words")
			output, err := command.CombinedOutput()
			if code := exitCode(t, err); code != tc.exit {
				t.Fatalf("exit=%d output=%s", code, output)
			}
			if tc.output != "" && !strings.Contains(string(output), tc.output) {
				t.Fatalf("arguments changed: %s", output)
			}
			checkMarkers(t, directory, tc.result, tc.dontReschedule)
		})
	}
}
