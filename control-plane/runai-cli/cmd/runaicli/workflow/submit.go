/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflow

import (
	"fmt"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/cmd/runaicli/project"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cmdtxn"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/consts"
	workflowsubmit "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workflow/submit"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/helper"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/helper/validators"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	"github.com/spf13/cobra"
)

func newSubmitCommand() *cobra.Command {
	var manifestPath, projectFlag string

	cmd := &cobra.Command{
		Use:     "submit NAME",
		Short:   submitShortMsg,
		Example: submitExample,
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

			submittedWorkflow, err := workflowsubmit.Submit(instance, args[0], projectName, manifestPath)
			if err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, "Failed to submit workflow", err)
			}

			tracking := fmt.Sprintf(followingWorkflow, submittedWorkflow.Name, projectName)
			cmd.Println(fmt.Sprintf(consts.SuccessSubmit, "workflow", submittedWorkflow.Name, tracking))
			return nil
		},
	}

	cmd.Flags().StringVarP(&manifestPath, flagFile, consts.FileShort, "", flagFileUsage)
	cmd.Flags().StringVarP(&projectFlag, consts.ProjectStr, consts.ProjectShort, "", consts.ProjectAttributeExplanation)
	_ = cmd.MarkFlagRequired(flagFile)
	_ = cmd.MarkFlagFilename(flagFile, "yaml", "yml")
	_ = cmd.RegisterFlagCompletionFunc(consts.ProjectStr, project.GetProjectNamesForFlag)
	return cmd
}
