/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflow

import (
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/cmd/common/list"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/cmd/runaicli/project"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cli"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cmdtxn"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/consts"
	workflowdescribe "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workflow/describe"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/helper"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/helper/validators"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	"github.com/spf13/cobra"
)

func newDescribeCommand() *cobra.Command {
	var projectFlag, format string
	var columns []string

	cmd := &cobra.Command{
		Use:     "describe WORKFLOW_NAME",
		Short:   describeShortMsg,
		Example: describeExample,
		Args:    cobra.ExactArgs(1),
		PreRunE: func(cmd *cobra.Command, _ []string) error {
			return helper.InitControlPlaneInstance(cmd)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			instance := config.GetInstance()
			projectName := projectFlag
			if !cmd.Flags().Changed(consts.ProjectStr) {
				projectName = instance.GetConfigValue(config.ClusterProjectName)
			}
			if msg, err := validators.NewProjectValidator(projectName).Execute(); err != nil {
				return cmdtxn.CmdErrorValidationMessage(cmd, msg, err)
			}

			output, err := workflowdescribe.NewOutput(format, columns)
			if err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, consts.InvalidFlags, err)
			}

			details, err := workflowdescribe.Describe(instance, args[0], projectName)
			if err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, failedToDescribeWorkflow, err)
			}
			if err := output.Render(cmd.OutOrStdout(), details); err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, failedToDescribeWorkflow, err)
			}
			return nil
		},
	}

	cmd.Flags().StringSliceVar(&columns, list.ColumnsStr, nil, describeColumnsUsage)
	cmd.Flags().StringVarP(&format, describeOutputFlag, "o", cli.TableOutput, consts.DescribeOutputUsage)
	cmd.Flags().StringVarP(&projectFlag, consts.ProjectStr, consts.ProjectShort, "", consts.ProjectAttributeExplanation)
	_ = cmd.RegisterFlagCompletionFunc(describeOutputFlag, cobra.FixedCompletions([]string{cli.TableOutput, cli.JsonOutput, cli.YamlOutput}, cobra.ShellCompDirectiveNoFileComp))
	_ = cmd.RegisterFlagCompletionFunc(consts.ProjectStr, project.GetProjectNamesForFlag)
	return cmd
}
