/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package composer

import (
	"strings"

	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
)

func (fc *FieldsComposer) ComposeWorkflowWrapperImage(target any, setter FnStringSetter, cookie any) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if fc.ClusterStorageConfig == nil {
			return ErrClusterValueMissing("workflowWrapperImage")
		}
		image := fc.ClusterStorageConfig.WorkflowWrapperImage()
		if strings.TrimSpace(image) == "" {
			return ErrClusterValueMissing("workflowWrapperImage")
		}
		return fc.ComposeImage(&image, target, setter, cookie)()
	}
}
