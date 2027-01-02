/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflow

import (
	"slices"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api"
	workflowtask "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workflow/task"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/spf13/cobra"
)

func TestParseTaskExecArgs(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		wantWorkflow string
		wantCommand  []string
		wantErr      bool
	}{
		{
			name:         "workflow and command",
			args:         []string{"train-v1", "--", "hostname"},
			wantWorkflow: "train-v1",
			wantCommand:  []string{"hostname"},
		},
		{
			name:         "command arguments keep their flags",
			args:         []string{"train-v1", "--", "ls", "-la", "/tmp"},
			wantWorkflow: "train-v1",
			wantCommand:  []string{"ls", "-la", "/tmp"},
		},
		{
			name:    "missing separator",
			args:    []string{"train-v1", "hostname"},
			wantErr: true,
		},
		{
			name:    "missing command",
			args:    []string{"train-v1", "--"},
			wantErr: true,
		},
		{
			name:    "extra argument before separator",
			args:    []string{"train-v1", "extra", "--", "hostname"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &cobra.Command{Use: "exec"}
			if err := cmd.Flags().Parse(tt.args); err != nil {
				t.Fatalf("parse flags: %v", err)
			}
			workflowName, command, err := parseTaskExecArgs(cmd, cmd.Flags().Args())
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got workflow %q command %v", workflowName, command)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseTaskExecArgs: %v", err)
			}
			if workflowName != tt.wantWorkflow || !slices.Equal(command, tt.wantCommand) {
				t.Fatalf("got workflow %q command %v, want %q %v", workflowName, command, tt.wantWorkflow, tt.wantCommand)
			}
		})
	}
}

func TestTaskExecOptions(t *testing.T) {
	externalName := "ew-train-2"
	attempt := &workflowtask.Attempt{
		Workflow: "train-v1",
		Group:    "training",
		Task:     "train",
		Attempt:  2,
		Workload: openapi.Workload{ExternalWorkloadName: &externalName},
	}

	options, err := taskExecOptions(attempt, "robotics", true, true, []string{"hostname"})
	if err != nil {
		t.Fatalf("taskExecOptions: %v", err)
	}
	if options.WorkloadName != externalName || options.Container != "main" || options.Project != "robotics" {
		t.Fatalf("options address %q container %q project %q, want %q main robotics",
			options.WorkloadName, options.Container, options.Project, externalName)
	}
	// UndefinedFramework routes the cluster API call through
	// external/external/{externalWorkloadName}/exec.
	if options.WorkloadFramework != api.UndefinedFramework {
		t.Fatalf("framework = %v, want UndefinedFramework", options.WorkloadFramework)
	}
	if !options.Stdin || !options.TTY || !slices.Equal(options.Command, []string{"hostname"}) {
		t.Fatalf("options stdin %v tty %v command %v, want true true [hostname]", options.Stdin, options.TTY, options.Command)
	}
}

func TestTaskExecOptionsWithoutExternalName(t *testing.T) {
	attempt := &workflowtask.Attempt{Workflow: "train-v1", Task: "train"}
	if _, err := taskExecOptions(attempt, "robotics", false, false, []string{"hostname"}); err == nil {
		t.Fatal("expected an error for an attempt without an external workload name")
	}
}
