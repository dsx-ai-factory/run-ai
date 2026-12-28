/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflow

import (
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cli/completion"
	workflowlist "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workflow/list"
	"github.com/spf13/cobra"
)

// ColumnsFlagCompletion completes comma-separated workflow column names.
func ColumnsFlagCompletion(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	current, previous, split := completion.ParseColumnsForCompletion(toComplete)
	selected := completion.CreateSelectedColumnsMap(split)
	columns := workflowlist.AvailableColumns()
	names := make(map[string]string, len(columns))
	for _, column := range columns {
		names[column] = column
	}
	return completion.CreateSortedColumnsCompletions(current, previous, selected, columns, names), cobra.ShellCompDirectiveNoSpace
}
