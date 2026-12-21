/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflow

import (
	commAttr "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/cmd/common/attributes"
	token "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/auth"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cmdtxn"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/consts"
	workflowclient "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workflow"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/helper"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/helper/validators"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	"github.com/spf13/cobra"
)

func NewCommand() *cobra.Command {
	var instance *config.Instance
	command := &cobra.Command{
		Use:     "workflow",
		Short:   "Manage workflows submitted through the workflows API",
		Args:    cobra.NoArgs,
		GroupID: consts.GroupWorkloadID,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			instance = config.GetInstance()
			cmdHelper := helper.Cmd{}
			cmdHelper.AddValidation(validators.NewCpValidator(instance.GetConfigValue(config.ControlPlaneUrl)))
			if message, err := cmdHelper.Check(); err != nil {
				return cmdtxn.CmdErrorValidationMessage(cmd, message, err)
			}
			tokenStr, err := token.GetToken(instance.GetTxn().GetCtx())
			if err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, consts.ReLoginMsg, err)
			}
			instance.SetToken(tokenStr)
			if instance.GetOptions().Quiet {
				return commAttr.EnableQuietMode(cmd)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.HelpFunc()(cmd, args)
			return cmdtxn.CmdErrorSetMissingParams(cmd)
		},
	}
	command.AddCommand(&cobra.Command{
		Use:   "stop WORKFLOW_ID",
		Short: "Stop a workflow and preserve its history",
		Long:  "Terminate a workflow submitted through the workflows API. A stopped workflow cannot be resumed.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := workflowclient.NewClient(instance.GetConfigValue(config.ControlPlaneUrl), instance.GetToken())
			if err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, "Failed to stop workflow", err)
			}
			if err := client.Stop(instance.GetTxn().GetCtx(), args[0]); err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, "Failed to stop workflow", err)
			}
			cmd.Printf("Stop requested for workflow %s\n", args[0])
			return nil
		},
	})
	return command
}
