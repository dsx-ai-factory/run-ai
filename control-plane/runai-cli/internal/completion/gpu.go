/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package completion

import (
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/consts"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/nodepool"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/helper"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	"github.com/spf13/cobra"
)

func GPUTypeCompletion() CompletionFn {
	return GetFlagCompletionFn(Project, helper.InitInstance, func(cmd *cobra.Command) ([]string, error) {
		pools, err := cmd.Flags().GetStringArray(consts.AttributeNameNodePools)
		if err != nil {
			return nil, err
		}
		options := nodepool.GPUModelOptions{
			NodePools:      pools,
			Accelerator:    cmd.Flag("accelerator").Value.String(),
			DeviceLabelKey: cmd.Flag("device-label-key").Value.String(),
		}
		if flag := cmd.Flag("project"); flag != nil && flag.Changed {
			name := flag.Value.String()
			options.ProjectName = &name
		}
		return nodepool.GetGPUModels(config.GetInstance(), options)
	})
}
