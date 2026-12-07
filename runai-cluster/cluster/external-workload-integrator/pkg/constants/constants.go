/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package constants

import (
	clustercommonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
)

const (
	RunaiQueueLabel    = "runai/queue"
	RunaiSchedulerName = "runai-scheduler"

	ExternalWorkloadByOriginalUIDIndexerName = "externalWorkloadByOriginalUIDIndexer"
	SchedulerNameIndexerName                 = "spec.schedulerName"

	GpuResourceName       = clustercommonconstants.NvidiaGpuResourceName
	AmdGpuResourceName    = clustercommonconstants.AmdGpuResourceName
	GpuMemoryResourceName = "run.ai/gpu.memory"

	ManagedByLabelKey                 = "app.kubernetes.io/managed-by"
	HelmReleaseAnnotationKey          = "meta.helm.sh/release-name"
	DynamoGraphDeploymentNameLabelKey = "nvidia.com/dynamo-graph-deployment-name"

	WorkflowLabelKey          = "run.ai/workflow"
	WorkflowGroupLabelKey     = "run.ai/workflow-group"
	WorkflowTaskLabelKey      = "run.ai/workflow-task"
	ArgoWorkflowLabelKey      = "workflows.argoproj.io/workflow"
	ArgoNodeNameAnnotationKey = "workflows.argoproj.io/node-name"
	ArgoNodeIdAnnotationKey   = "workflows.argoproj.io/node-id"
	// WorkflowFailureAnnotationKey is set on a Workflow that the integrator terminates, with the reason, so that the
	// workflow fails with the reason rather than being stopped as on a cancel.
	WorkflowFailureAnnotationKey = "run.ai/workflow-failure"
)
