/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_utils

import (
	"context"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
)

// CanCancelWorkflow also covers rows created before workflow cancellation was supported.
func CanCancelWorkflow(ctx context.Context, workload *models.WorkloadView, native bool) bool {
	if !native || workload.SourceApi == nil || *workload.SourceApi != api.SOURCEAPI_WORKLOADS_V2 ||
		workload.Type != "Workflow" || convutils.Deref(workload.K8sObjectGroup, "") != "argoproj.io" {
		return false
	}
	supported, err := checker.NewClusterCapabilitiesChecker(workload.ClusterID.String()).
		ValidateClusterCapability(ctx, checker.MinVersionOfAnyWorkloadSuspendResume)
	if err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Warnf("failed to check workflow cancellation support for cluster %s: %v", workload.ClusterID, err)
		return false
	}
	return supported
}
