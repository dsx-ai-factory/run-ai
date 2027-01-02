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
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cli"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cli/structs"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cmdtxn"
	commonconfig "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/consts"
	tasklist "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workflow/task/list"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/helper"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/helper/validators"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	"github.com/spf13/cobra"
)

func newTaskCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "task",
		Short: taskShortMsg,
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newTaskListCommand())
	return cmd
}

func newTaskListCommand() *cobra.Command {
	var options tasklist.Options
	var output list.Output

	cmd := &cobra.Command{
		Use:     "list",
		Short:   taskListShortMsg,
		Example: taskListExample,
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
			if !cmd.Flags().Changed(consts.ProjectStr) {
				listOptions.Project = instance.GetConfigValue(config.ClusterProjectName)
			}
			if msg, err := validators.NewProjectValidator(listOptions.Project).Execute(); err != nil {
				return cmdtxn.CmdErrorValidationMessage(cmd, msg, err)
			}

			outputOptions := output
			if err := commonconfig.SetOutput(&outputOptions); err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, consts.ErrorOutputType, err)
			}
			if _, err := tasklist.ParseColumns(outputOptions.GetColumns()); err != nil {
				return err
			}
			tasks, err := tasklist.List(instance, listOptions)
			if err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, failedToListWorkflowTasks, err)
			}
			result, err := outputOptions.Generate(tasks)
			if err != nil {
				return cmdtxn.CmdErrorPrintAndSet(cmd, failedToListWorkflowTasks, err)
			}
			cmd.Println(result)
			return nil
		},
	}

	cmd.Flags().BoolVar(&options.Deleted, consts.DeletedWorkload, false, consts.AttributeDeletedWorkloads)
	cmd.Flags().Int32Var(&options.Page.MaxItems, taskListMaxItemsFlag, 0, taskListMaxItemsFlagUsage)
	cmd.Flags().Var(cli.NewNextTokenFlag(&options.Page.NextToken), listNextTokenFlag, taskListNextTokenFlagUsage)
	cmd.Flags().StringVarP(&options.Project, consts.ProjectStr, consts.ProjectShort, "", consts.ProjectAttributeExplanation)
	cmd.Flags().StringVar(&options.Status, listStatusFlag, "", taskListStatusFlagUsage)
	cmd.Flags().StringVar(&options.Workflow, taskListWorkflowFlag, "", taskListWorkflowFlagUsage)
	list.FlagOutputType(cmd, &output)
	list.FlagOutputTypeWithColumns(cmd, &output)
	// This command exposes only the flags in its specification; the shared
	// output helpers also register table/raw/default-column flags.
	for _, flag := range []string{list.TableStr, list.TableNoHeadersStr, list.RawStr, list.SetDefaultColumnsStr} {
		_ = cmd.Flags().MarkHidden(flag)
	}
	if flag := cmd.Flags().Lookup(list.ColumnsStr); flag != nil {
		flag.Usage = taskListColumnsFlagUsage
	}
	if flag := cmd.Flags().Lookup(list.JsonStr); flag != nil {
		flag.Usage = taskListJsonFlagUsage
	}
	if flag := cmd.Flags().Lookup(list.YamlStr); flag != nil {
		flag.Usage = taskListYamlFlagUsage
	}
	_ = cmd.RegisterFlagCompletionFunc(consts.ProjectStr, project.GetProjectNamesForFlag)
	_ = cmd.RegisterFlagCompletionFunc(listStatusFlag, workloadcompletion.StatusFlagCompletion)
	_ = cmd.RegisterFlagCompletionFunc(list.ColumnsStr, workflowcompletion.TaskColumnsFlagCompletion)

	return cmd
}
