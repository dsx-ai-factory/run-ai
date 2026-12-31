/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflow

import (
	cmdfactory "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cmd/factory"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/consts"
	"github.com/spf13/cobra"
)

var Cmd = &cobra.Command{
	Use:     "workflow",
	Short:   "workflow management",
	Args:    cobra.NoArgs,
	GroupID: consts.GroupWorkloadID,

	PreRunE: cmdfactory.WorkloadsPreRunE,
}

func init() {
	Cmd.AddCommand(newListCommand(), newSubmitCommand(), newDescribeCommand(), newDeleteCommand(), newCancelCommand())
}
