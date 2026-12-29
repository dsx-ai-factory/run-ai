/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package constants

const (
	WorkflowWrapperMountPath = "/runai"
	WorkflowWrapperPath      = WorkflowWrapperMountPath + "/bin/runai-wrapper"

	WorkflowTaskWrapperLabel          = "run.ai/task-wrapper"
	WorkflowWrapperOptionsEnv         = "RUNAI_WRAPPER_OPTIONS"
	WorkflowWrapperInjectedAnnotation = "run.ai/task-wrapper-injected"
)
