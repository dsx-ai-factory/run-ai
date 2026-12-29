/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_utils

import (
	"context"
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
)

const ArgoWorkflowsNotInstalledMsg = "Workflow can't be created because Argo Workflows is not installed on the selected cluster. Contact your administrator."

// CanCancelWorkflow uses native submission provenance independently of Karta suspend/resume support.
func CanCancelWorkflow(workload *models.WorkloadView, native bool) bool {
	return native && workload.SourceApi != nil && *workload.SourceApi == api.SOURCEAPI_WORKLOADS_V2 &&
		workload.Type == commonconstants.ArgoWorkflowKind && convutils.Deref(workload.K8sObjectGroup, "") == commonconstants.ArgoWorkflowGroup
}

// ValidateArgoWorkflowsInstalled rejects a workflow for a cluster that reports that Argo Workflows isn't installed. The
// cached configuration can be older than an installation of Argo, so the cluster is read again before the rejection.
func ValidateArgoWorkflowsInstalled(ctx context.Context, clusterId string) *workloadsApi.SubmissionErrorV2 {
	config, err := checker.NewClusterCapabilitiesChecker(clusterId).ClusterConfiguration(ctx)
	if err == nil && !config.ArgoWorkflowsAvailable {
		config, err = checker.FetchClusterConfigurationSyncAndStore(ctx, clusterId)
	}
	if err != nil {
		return workloadsApi.NewSubmissionErrorV2(http.StatusServiceUnavailable, err.Error())
	}
	if !config.ArgoWorkflowsAvailable {
		return workloadsApi.NewSubmissionErrorV2(http.StatusBadRequest, ArgoWorkflowsNotInstalledMsg)
	}
	return nil
}
