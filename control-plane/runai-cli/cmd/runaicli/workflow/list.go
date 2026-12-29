/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflow

import (
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/cmd/common/list"
	workflowcompletion "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/cmd/runaicli/completion/workflow"
	workloadcompletion "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/cmd/runaicli/completion/workload"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/cmd/runaicli/project"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cli/structs"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cmdtxn"
	commonconfig "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/consts"
	apilist "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/api/list"
	workflowlist "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workflow/list"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/helper"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/helper/validators"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/settings"
	"github.com/spf13/cobra"
)

func newListCommand() *cobra.Command {
	var options workflowlist.Options
	var output list.Output
	var allProjects bool

	cmd := &cobra.Command{
		Use:     "list",
		Short:   listShortMsg,
		Example: listExample,
		Aliases: []string{"ls"},
		Args:    cobra.NoArgs,
		PreRunE: func(cmd *cobra.Command, _ []string) error {
			return helper.InitControlPlaneInstance(cmd)
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			instance := config.GetInstance()
			listOptions := options
			if !cmd.Flags().Changed(listNextTokenFlag) {
				listOptions.Page.NextToken = structs.NextToken{}
			}

			if allProjects {
				listOptions.Project = ""
			} else {
				if !cmd.Flags().Changed(consts.ProjectStr) {
					listOptions.Project = instance.GetConfigValue(config.ClusterProjectName)
				}
				if msg, err := validators.NewProjectValidator(listOptions.Project).Execute(); err != nil {
					return cmdtxn.CmdErrorValidationMessage(cmd, msg, err)
				}
			}

			outputOptions := output
			if err := commonconfig.SetOutput(&outputOptions); err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, consts.ErrorOutputType, err)
			}
			if err := outputOptions.RawFlagValidator(); err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, consts.InvalidFlags, err)
			}
			columns, err := workflowlist.ParseColumns(outputOptions.GetColumns())
			if err != nil {
				return err
			}
			workflows, err := workflowlist.List(instance, listOptions)
			if err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, failedToListWorkflows, err)
			}
			if outputOptions.IsSetDefaultColumns() {
				if err := saveListColumns(cmd, columns); err != nil {
					return err
				}
			}
			result, err := outputOptions.Generate(workflows)
			if err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, failedToListWorkflows, err)
			}
			cmd.Println(result)
			return nil
		},
	}

	cmd.Flags().BoolVarP(&allProjects, consts.ProjectAll, "A", false, listAllFlagUsage)
	cmd.Flags().StringVarP(&options.Project, consts.ProjectStr, consts.ProjectShort, "", consts.ProjectAttributeExplanation)
	cmd.Flags().StringVar(&options.Status, listStatusFlag, "", listStatusFlagUsage)
	cmd.Flags().BoolVar(&options.Deleted, consts.DeletedWorkload, false, consts.AttributeDeletedWorkloads)
	apilist.SetPaginationFlags(cmd, &options.Page)
	list.FlagOutputType(cmd, &output)
	list.FlagOutputTypeWithColumns(cmd, &output)
	cmd.MarkFlagsMutuallyExclusive(consts.ProjectAll, consts.ProjectStr)
	_ = cmd.RegisterFlagCompletionFunc(consts.ProjectStr, project.GetProjectNamesForFlag)
	_ = cmd.RegisterFlagCompletionFunc(listStatusFlag, workloadcompletion.StatusFlagCompletion)
	_ = cmd.RegisterFlagCompletionFunc(list.ColumnsStr, workflowcompletion.ColumnsFlagCompletion)

	return cmd
}

func saveListColumns(cmd *cobra.Command, columns []string) error {
	if err := settings.GetInstance().SetWorkflowColumns(columns); err != nil {
		return err
	}
	if len(columns) == 0 {
		columns = workflowlist.DefaultColumns()
	}
	if !config.GetInstance().GetOptions().Quiet {
		cmd.PrintErrf(defaultWorkflowColumnsSet, columns)
	}
	return nil
}
