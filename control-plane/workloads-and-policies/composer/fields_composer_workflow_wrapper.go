/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package composer

import (
	"strings"

	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
)

// ComposeWorkflowWrapper composes the workflow wrapper that runs a task's command, with the image that the cluster
// reports and the wrapper's options for the task's exit codes.
func (fc *FieldsComposer) ComposeWorkflowWrapper(exitCodeOptions []string, target any, setter FnWorkflowWrapperSetter, cookie any,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if fc.ClusterStorageConfig == nil {
			return ErrClusterValueMissing("workflowWrapperImage")
		}
		image := fc.ClusterStorageConfig.WorkflowWrapperImage()
		if strings.TrimSpace(image) == "" {
			return ErrClusterValueMissing("workflowWrapperImage")
		}
		return setter(&WorkflowWrapperInfo{Image: image, ExitCodeOptions: exitCodeOptions}, target, cookie)
	}
}
