/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflow

import "github.com/spf13/cobra"

func newTaskCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "task",
		Short: taskShortMsg,
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newTaskExecCommand())
	return cmd
}
