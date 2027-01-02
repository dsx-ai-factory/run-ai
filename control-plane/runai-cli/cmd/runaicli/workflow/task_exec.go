/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflow

import (
	"fmt"

	commonexec "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/cmd/common/exec"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/cmd/runaicli/project"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cmdtxn"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/consts"
	workflowtask "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workflow/task"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/helper"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/helper/validators"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	"github.com/spf13/cobra"
)

// mainContainer is the container a workflow task runs its command in.
const mainContainer = "main"

func newTaskExecCommand() *cobra.Command {
	var taskName, group, projectFlag string
	var stdin, tty bool

	cmd := &cobra.Command{
		Use:     "exec WORKFLOW_NAME --task TASK_NAME [flags] -- COMMAND [COMMAND_ARGS...]",
		Short:   taskExecShortMsg,
		Example: taskExecExample,
		Args:    cobra.MinimumNArgs(2),
		PreRunE: func(cmd *cobra.Command, _ []string) error {
			return helper.InitControlPlaneInstance(cmd)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			workflowName, command, err := parseTaskExecArgs(cmd, args)
			if err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, consts.ExecInvalidArgument, err)
			}

			instance := config.GetInstance()
			projectName := projectFlag
			if !cmd.Flags().Changed(consts.ProjectStr) {
				projectName = instance.GetConfigValue(config.ClusterProjectName)
			}
			if msg, err := validators.NewProjectValidator(projectName).Execute(); err != nil {
				return cmdtxn.CmdErrorValidationMessage(cmd, msg, err)
			}

			attempt, err := workflowtask.ResolveLatestRunning(instance, projectName, workflowName, taskName, group)
			if err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, consts.ExecCommandError, err)
			}
			options, err := taskExecOptions(attempt, projectName, stdin, tty, command)
			if err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, consts.ExecCommandError, err)
			}
			return commonexec.Run(cmd, options, instance.GetTxn())
		},
	}

	cmd.Flags().StringVar(&taskName, taskFlag, "", taskFlagUsage)
	cmd.Flags().StringVar(&group, groupFlag, "", groupFlagUsage)
	cmd.Flags().StringVarP(&projectFlag, consts.ProjectStr, consts.ProjectShort, "", consts.ProjectAttributeExplanation)
	cmd.Flags().BoolVarP(&stdin, consts.AttributeNameStdin, "i", false, taskExecStdinUsage)
	cmd.Flags().BoolVarP(&tty, consts.AttributeNameTTY, "t", false, taskExecTTYUsage)
	_ = cmd.MarkFlagRequired(taskFlag)
	_ = cmd.RegisterFlagCompletionFunc(consts.ProjectStr, project.GetProjectNamesForFlag)
	return cmd
}

// parseTaskExecArgs splits the positional arguments into the workflow name
// and the command after the "--" separator.
func parseTaskExecArgs(cmd *cobra.Command, args []string) (string, []string, error) {
	dash := cmd.Flags().ArgsLenAtDash()
	if dash < 0 {
		return "", nil, fmt.Errorf("missing command separator: put the command after '--', for example 'runai workflow task exec WORKFLOW_NAME --task TASK_NAME -- COMMAND'")
	}
	if dash != 1 {
		return "", nil, fmt.Errorf("expected exactly one workflow name before '--', got %d arguments", dash)
	}
	if len(args) < 2 {
		return "", nil, fmt.Errorf("missing command after '--'")
	}
	return args[0], args[1:], nil
}

// taskExecOptions addresses the attempt's external workload through the
// cluster API exec stream, in the task's main container.
func taskExecOptions(attempt *workflowtask.Attempt, projectName string, stdin, tty bool, command []string) (*commonexec.Options, error) {
	externalName := attempt.ExternalWorkloadName()
	if externalName == "" {
		return nil, fmt.Errorf("task %q in workflow %q has no external workload name to exec into", attempt.Task, attempt.Workflow)
	}
	return &commonexec.Options{
		WorkloadName:      externalName,
		Container:         mainContainer,
		Project:           projectName,
		WorkloadType:      api.Training,
		WorkloadFramework: api.UndefinedFramework,
		Stdin:             stdin,
		TTY:               tty,
		Command:           command,
	}, nil
}
