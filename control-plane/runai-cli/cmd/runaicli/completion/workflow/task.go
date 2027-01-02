/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflow

import (
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cli/completion"
	tasklist "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workflow/task/list"
	"github.com/spf13/cobra"
)

// TaskColumnsFlagCompletion completes comma-separated workflow task column names.
func TaskColumnsFlagCompletion(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	current, previous, split := completion.ParseColumnsForCompletion(toComplete)
	selected := completion.CreateSelectedColumnsMap(split)
	columns := tasklist.AvailableColumns()
	names := make(map[string]string, len(columns))
	for _, column := range columns {
		names[column] = column
	}
	return completion.CreateSortedColumnsCompletions(current, previous, selected, columns, names), cobra.ShellCompDirectiveNoSpace
}
