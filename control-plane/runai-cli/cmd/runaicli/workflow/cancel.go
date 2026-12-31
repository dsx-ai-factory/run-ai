/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflow

import (
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/cmd/runaicli/project"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cmdtxn"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/consts"
	workflowservice "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workflow"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/helper"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/helper/validators"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	"github.com/spf13/cobra"
)

func newCancelCommand() *cobra.Command {
	var projectFlag string

	cmd := &cobra.Command{
		Use:     "cancel WORKFLOW_NAME",
		Short:   cancelShortMsg,
		Example: cancelExample,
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

			match, workloads, err := workflowservice.GetByName(instance, args[0], projectName, workflowservice.FullWorkloads)
			if err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, failedToCancelWorkflow, err)
			}
			if err := workloads.CancelWorkflow(instance.GetTxn().GetCtx(), match.Id); err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, failedToCancelWorkflow, err)
			}

			cmd.Printf(cancelSuccessMsg, match.Name)
			cmd.Printf(followingWorkflow+"\n", match.Name, projectName)
			return nil
		},
	}

	cmd.Flags().StringVarP(&projectFlag, consts.ProjectStr, consts.ProjectShort, "", consts.ProjectAttributeExplanation)
	_ = cmd.RegisterFlagCompletionFunc(consts.ProjectStr, project.GetProjectNamesForFlag)
	return cmd
}
