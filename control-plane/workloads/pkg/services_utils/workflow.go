/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_utils

import (
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
)

// CanCancelWorkflow uses native submission provenance independently of Karta suspend/resume support.
func CanCancelWorkflow(workload *models.WorkloadView, native bool) bool {
	return native && workload.SourceApi != nil && *workload.SourceApi == api.SOURCEAPI_WORKLOADS_V2 &&
		workload.Type == commonconstants.ArgoWorkflowKind && convutils.Deref(workload.K8sObjectGroup, "") == commonconstants.ArgoWorkflowGroup
}
