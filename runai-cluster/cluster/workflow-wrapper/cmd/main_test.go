// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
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

func TestPrepareInputs(t *testing.T) {
	for _, tc := range []struct {
		name string
		// files are created in the input, with their modes. A path that ends with / is a folder.
		files map[string]fs.FileMode
		// link is a symbolic link in the input to a file outside of it, readable only by its owner.
		link bool
		want map[string]fs.FileMode
	}{
		{
			name: "missing input",
			want: map[string]fs.FileMode{".": 0755},
		},
		{
			name: "folders and files readable only by their owner",
			files: map[string]fs.FileMode{
				"logs/":                 0700,
				"logs/epoch-1/":         0700,
				"logs/epoch-1/loss.csv": 0600,
				"model.pt":              0600,
				"run.sh":                0700,
			},
			want: map[string]fs.FileMode{
				".":                     0755,
				"logs":                  0755,
				"logs/epoch-1":          0755,
				"logs/epoch-1/loss.csv": 0644,
				"model.pt":              0644,
				"run.sh":                0755,
			},
		},
		{
			name: "symbolic link not followed",
			link: true,
			want: map[string]fs.FileMode{".": 0755, "../outside": 0600},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := filepath.Join(t.TempDir(), "in", "prepare")
			if len(tc.files) > 0 || tc.link {
				if err := os.MkdirAll(input, 0700); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range slices.Sorted(maps.Keys(tc.files)) {
				file := filepath.Join(input, name)
				var err error
				if strings.HasSuffix(name, "/") {
					err = os.MkdirAll(file, 0700)
				} else {
					err = os.WriteFile(file, []byte(name), 0600)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			// The modes are set once all the files exist, since a folder that isn't writable can't get files.
			for name, mode := range tc.files {
				if err := os.Chmod(filepath.Join(input, name), mode); err != nil {
					t.Fatal(err)
				}
			}
			if tc.link {
				outside := filepath.Join(input, "..", "outside")
				if err := os.WriteFile(outside, nil, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, filepath.Join(input, "link")); err != nil {
					t.Fatal(err)
				}
			}

			if err := prepareInputs([]string{input}); err != nil {
				t.Fatal(err)
			}
			for name, want := range tc.want {
				info, err := os.Stat(filepath.Join(input, name))
				if err != nil {
					t.Fatal(err)
				}
				if got := info.Mode().Perm(); got != want {
					t.Errorf("%s: mode = %o, want %o", name, got, want)
				}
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
		{name: "application exit status", args: []string{"--", "/bin/sh", "-c", "echo application-failed; exit 7"}, code: 7, text: "application-failed"},
		{name: "application killed by a signal", args: []string{"--", "/bin/sh", "-c", "kill -TERM $$"}, code: 143},
		{name: "application arguments", args: []string{"--", "/bin/sh", "-c", `printf 'application:%s' "$1"`, "sh", "two words"}, text: "application:two words"},
		{name: "command from PATH", args: []string{"sh", "-c", "echo application-from-path"}, text: "application-from-path"},
		{name: "missing executable", args: []string{"--", "/no-such-workflow-wrapper-command"}, code: 1, text: `level=ERROR msg="the wrapper failed" runai=true error="find application command`},
		{name: "missing command after separator", args: []string{"--"}, code: 1, text: "application command is required"},
		{name: "missing command after options", args: []string{"--complete", "1"}, code: 1, text: "application command is required"},
		{name: "option without a value", args: []string{"--exit-markers-dir"}, code: 1, text: "requires a value"},
		{name: "reversed exit code range", args: []string{"--complete", "3-1", "--", "true"}, code: 1, text: "invalid exit code range"},
		{name: "exit code out of range", args: []string{"--reschedule", "256", "--", "true"}, code: 1, text: "invalid exit code range"},
		{name: "negative retries", args: []string{"--retries", "-1", "--", "true"}, code: 1, text: "invalid number of retries"},
		{name: "retries that aren't a number", args: []string{"--retries", "two", "--", "true"}, code: 1, text: "invalid number of retries"},
		{name: "group port out of range", args: []string{"--group-port", "65536", "--", "true"}, code: 1, text: "invalid port"},
		{name: "sync timeout of 0", args: []string{"--group-port", "9900", "--sync-timeout", "0", "--", "true"}, code: 1, text: "invalid number of seconds"},
		{name: "group stop without a group port", args: []string{"--stop-group", "--", "true"}, code: 1, text: "require --group-port"},
		{name: "group port without Argo's node name", args: []string{"--group-port", "9900", "--", "true"}, code: 1, text: "isn't Argo's node name"},
		{name: "install verifies command handover support", args: []string{"--install", filepath.Join(t.TempDir(), "runai-wrapper"), "--require-command-handover"}, text: `msg="Installed the wrapper" runai=true`},
		{name: "install rejects an unknown option", args: []string{"--install", filepath.Join(t.TempDir(), "runai-wrapper"), "--unknown"}, code: 1, text: "usage:"},
		{name: "install requires a destination", args: []string{"--install"}, code: 1, text: "usage:"},
		{name: "install requires a destination before its options", args: []string{"--install", "--require-command-handover"}, code: 1, text: "usage:"},
		{name: "install prepares the inputs", args: []string{"--install", filepath.Join(t.TempDir(), "runai-wrapper"), "--require-command-handover",
			"--input", filepath.Join(t.TempDir(), "in", "prepare"), "--input", filepath.Join(t.TempDir(), "in", "train")}, text: `msg="Prepared the inputs" runai=true`},
		{name: "install requires the input's path", args: []string{"--install", filepath.Join(t.TempDir(), "runai-wrapper"), "--input"}, code: 1, text: "usage:"},
		{name: "install rejects a relative input", args: []string{"--install", filepath.Join(t.TempDir(), "runai-wrapper"), "--input", "in/prepare"}, code: 1, text: "usage:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output, err := wrapperCommand(tc.args...).CombinedOutput()
			if code := exitCode(t, err); code != tc.code || !strings.Contains(string(output), tc.text) {
				t.Fatalf("exit=%d, want %d; output=%q, want text %q", code, tc.code, output, tc.text)
			}
		})
	}
}

// TestHello checks that the hello goes to standard output, where the CI integration test looks for the platform.
func TestHello(t *testing.T) {
	output, err := wrapperCommand().Output()
	want := fmt.Sprintf(`level=INFO msg="Hello from Run:ai workflow wrapper!" runai=true platform=%s/%s go=`,
		runtime.GOOS, runtime.GOARCH)
	if err != nil || !strings.Contains(string(output), want) || strings.Contains(string(output), "time=") {
		t.Fatalf("output=%q, err=%v, want %q without a time", output, err, want)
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

func TestResult(t *testing.T) {
	for _, tc := range []struct {
		name           string
		args           []string
		code           int
		result         string
		dontReschedule bool
	}{
		{name: "zero completes", args: []string{"--", "/bin/sh", "-c", "exit 0"}, result: "0:COMPLETE", dontReschedule: true},
		{name: "success exit code completes", args: []string{"--complete", "1-2,9", "--", "/bin/sh", "-c", "exit 9"}, result: "9:COMPLETE", dontReschedule: true},
		{name: "retry exit code reschedules", args: []string{"--reschedule", "5-7", "--", "/bin/sh", "-c", "exit 6"}, result: "6:RESCHEDULE"},
		{name: "other exit code fails", args: []string{"--complete", "1", "--reschedule", "5-7", "--", "/bin/sh", "-c", "exit 4"}, code: 4, result: "4:FAIL", dontReschedule: true},
		{name: "missing executable fails", args: []string{"--reschedule", "1", "--", "/no-such-workflow-wrapper-command"}, code: 1, result: "1:FAIL", dontReschedule: true},
		{name: "command that signals its own group isn't stopped", args: []string{"--", "/bin/sh", "-c", "trap '' TERM; kill 0; exit 0"}, result: "0:COMPLETE", dontReschedule: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			directory := t.TempDir()
			output, err := wrapperCommand(append([]string{"--exit-markers-dir", directory}, tc.args...)...).CombinedOutput()
			if code := exitCode(t, err); code != tc.code {
				t.Fatalf("exit=%d, want %d; output=%q", code, tc.code, output)
			}
			checkMarkers(t, directory, tc.result, tc.dontReschedule)
		})
	}
}

// TestRetriesInPlace checks the task that the wrapper retries itself: it runs the command again in the same process
// tree on each exit code that retries the task, up to its retries, and then fails the task.
func TestRetriesInPlace(t *testing.T) {
	for _, tc := range []struct {
		name    string
		retries string
		// succeedOnRun is the run on which the command exits with 0, while it exits with exitCode before it.
		succeedOnRun int
		exitCode     int
		code         int
		result       string
		runs         int
		text         string
		// message is the container's termination message, which Argo adds to the task's message.
		message string
	}{
		{name: "runs the command again until it succeeds", retries: "2", succeedOnRun: 3, exitCode: 5, result: "0:COMPLETE", runs: 3, text: `level=INFO msg="running the command again" runai=true exitCode=5 retry=2 retries=2`},
		{name: "fails the task once it runs out of retries", retries: "2", exitCode: 5, code: 5, result: "5:FAIL", runs: 3,
			text: `level=WARN msg="the command ran out of retries" runai=true exitCode=5 retries=2`, message: "after 2 retries"},
		{name: "fails the task once it runs out of its single retry", retries: "1", exitCode: 5, code: 5, result: "5:FAIL", runs: 2, message: "after 1 retry"},
		{name: "fails the task without retries", retries: "0", exitCode: 5, code: 5, result: "5:FAIL", runs: 1},
		{name: "doesn't run the command again on a failure", retries: "2", exitCode: 4, code: 4, result: "4:FAIL", runs: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			directory := t.TempDir()
			runsFile := filepath.Join(t.TempDir(), "runs")
			terminationLog := filepath.Join(t.TempDir(), "termination-log")
			if err := os.WriteFile(terminationLog, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			script := fmt.Sprintf(`echo run >> "$1"; [ "$(wc -l < "$1")" -eq %d ] && exit 0; exit %d`, tc.succeedOnRun, tc.exitCode)
			command := wrapperCommand("--exit-markers-dir", directory, "--reschedule", "5", "--retries", tc.retries,
				"--", "/bin/sh", "-c", script, "sh", runsFile)
			command.Env = append(command.Env, "RUNAI_WRAPPER_TEST_TERMINATION_LOG="+terminationLog)
			output, err := command.CombinedOutput()
			if code := exitCode(t, err); code != tc.code || !strings.Contains(string(output), tc.text) {
				t.Fatalf("exit=%d, want %d; output=%q, want text %q", code, tc.code, output, tc.text)
			}
			checkMarkers(t, directory, tc.result, true)
			runs, err := os.ReadFile(runsFile)
			if err != nil || strings.Count(string(runs), "run\n") != tc.runs {
				t.Fatalf("runs=%q, err=%v, want %d runs", runs, err, tc.runs)
			}
			if message, err := os.ReadFile(terminationLog); err != nil || string(message) != tc.message {
				t.Fatalf("termination message=%q, err=%v, want %q", message, err, tc.message)
			}
		})
	}
}

func TestAddTerminationMessage(t *testing.T) {
	for _, tc := range []struct {
		name string
		// existing is the termination message that the command wrote.
		existing string
		missing  bool
		want     string
	}{
		{name: "writes the message", want: "after 3 retries"},
		{name: "adds the message after the command's own", existing: "disk full", want: "disk full; after 3 retries"},
		{name: "skips a process without a termination message", missing: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "termination-log")
			if !tc.missing {
				if err := os.WriteFile(path, []byte(tc.existing), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := addTerminationMessage(path, "after 3 retries"); err != nil {
				t.Fatal(err)
			}
			message, err := os.ReadFile(path)
			if tc.missing {
				if !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("termination message=%q, err=%v, want no file", message, err)
				}
				return
			}
			if err != nil || string(message) != tc.want {
				t.Fatalf("termination message=%q, err=%v, want %q", message, err, tc.want)
			}
		})
	}
}

// TestSignals sends signals to the wrapper's process group, as Argo's emissary does, and checks that the wrapper
// forwards them to the command, which has a group of its own, and reschedules the task on the stop signal.
func TestSignals(t *testing.T) {
	for _, tc := range []struct {
		name           string
		options        []string
		signal         syscall.Signal
		trap           string
		output         string
		result         string
		dontReschedule bool
	}{
		{name: "stop signal reschedules", signal: syscall.SIGTERM, trap: "trap 'echo stopped; exit 3' TERM", output: "stopped\n", result: "3:RESCHEDULE"},
		{name: "other signals are forwarded", signal: syscall.SIGUSR1, trap: "trap 'echo forwarded; exit 0' USR1", output: "forwarded\n", result: "0:COMPLETE", dontReschedule: true},
		{
			name:           "stop signal doesn't run the command again when the wrapper retries the task",
			options:        []string{"--reschedule", "3", "--retries", "2"},
			signal:         syscall.SIGTERM,
			trap:           "trap 'echo stopped; exit 3' TERM",
			output:         "stopped\n",
			result:         "3:RESCHEDULE",
			dontReschedule: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			directory := t.TempDir()
			args := append([]string{"--exit-markers-dir", directory}, tc.options...)
			command := wrapperCommand(append(args, "--", "/bin/sh", "-c", tc.trap+"; echo ready; while :; do sleep 0.1; done")...)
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
			if err := syscall.Kill(-command.Process.Pid, tc.signal); err != nil {
				t.Fatal(err)
			}
			output, err := io.ReadAll(reader)
			if err != nil {
				t.Fatal(err)
			}
			if code := exitCode(t, command.Wait()); code != 0 || string(output) != tc.output {
				t.Fatalf("exit=%d, output=%q, want exit code 0 and output %q", code, output, tc.output)
			}
			checkMarkers(t, directory, tc.result, tc.dontReschedule)
		})
	}
}

// wrapperCommand runs the wrapper in a session of its own, without a controlling terminal, as in a task without a tty.
func wrapperCommand(args ...string) *exec.Cmd {
	command := exec.Command(os.Args[0], append([]string{"-test.run=^TestWrapperProcess$", "--"}, args...)...)
	command.Env = append(os.Environ(), "RUNAI_WRAPPER_TEST_PROCESS=1")
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return command
}

func exitCode(t *testing.T, err error) int {
	t.Helper()
	if err == nil {
		return 0
	}
	var exitError *exec.ExitError
	if !errors.As(err, &exitError) {
		t.Fatalf("run wrapper process: %v", err)
	}
	return exitError.ExitCode()
}

func checkMarkers(t *testing.T, directory, result string, dontReschedule bool) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(directory, exitCodeFile))
	if err != nil || string(got) != result {
		t.Fatalf("exit-code=%q, err=%v, want %q", got, err, result)
	}
	if _, err := os.Stat(filepath.Join(directory, dontRescheduleFile)); (err == nil) != dontReschedule {
		t.Fatalf("dont-reschedule exists=%v, want %v", err == nil, dontReschedule)
	}
}

func TestWrapperProcess(t *testing.T) {
	if os.Getenv("RUNAI_WRAPPER_TEST_PROCESS") != "1" {
		t.Skip("runs main in a child process to check output and exit status")
	}
	terminationLogPath = os.Getenv("RUNAI_WRAPPER_TEST_TERMINATION_LOG")
	// The wrappers of a test's group share one loopback address, so each listens on a port of its own, and the DNS names
	// of its group's other tasks resolve to their addresses, as name=address|address;name=address.
	listenHost = os.Getenv("RUNAI_WRAPPER_TEST_LISTEN_HOST")
	if peers := os.Getenv("RUNAI_WRAPPER_TEST_PEERS"); peers != "" {
		addresses := map[string][]string{}
		for _, item := range strings.Split(peers, ";") {
			name, list, _ := strings.Cut(item, "=")
			addresses[name] = strings.Split(list, "|")
		}
		peerAddresses = func(_ context.Context, peer string, _ int) ([]string, error) {
			if list, found := addresses[peer]; found {
				return list, nil
			}
			return nil, fmt.Errorf("no such host %s", peer)
		}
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
