/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/database/dao"
	"github.com/google/uuid"
)

const maxQuotaResetConflictsInMessage = 5

// QUOTAS_TO_DEFAULT keeps the quota checks of an ordinary update, so it can't lower a GPU quota that an update would
// refuse to lower.
func ResetOrgUnitResources(ctx context.Context, tenantId, clusterId, departmentId string, nodePoolIds []string,
	action api.ResourcesResetAction, projects bool,
) api.ImplResponse {
	orgUnits := "departments"
	if projects {
		orgUnits = "projects"
	}

	if action == api.RESOURCESRESETACTION_QUOTAS_TO_DEFAULT {
		check, apiErr := shouldCheckQuotaReset(ctx, clusterId, projects)
		if apiErr != nil {
			return HandleApiError(*apiErr)
		}
		if check {
			conflicts, err := dao.ResetQuotasToDefaultIfAllowed(ctx, tenantId, clusterId, departmentId, nodePoolIds, projects)
			if err != nil {
				return HandleDbError(ctx, err, fmt.Sprintf("failed to reset %s resources", orgUnits))
			}
			if len(conflicts) > 0 {
				return HandleApiError(*quotaResetConflictsError(conflicts, projects))
			}
			return api.Response(http.StatusNoContent, nil)
		}
	}

	if err := dao.ResetResources(ctx, tenantId, clusterId, departmentId, nodePoolIds, action, projects); err != nil {
		return HandleDbError(ctx, err, fmt.Sprintf("failed to reset %s resources", orgUnits))
	}
	return api.Response(http.StatusNoContent, nil)
}

// shouldCheckQuotaReset mirrors when an ordinary update runs the same checks: the non-preemptible usage of a
// project is only known on clusters that report quota statuses.
func shouldCheckQuotaReset(ctx context.Context, clusterId string, projects bool) (bool, *api.Error) {
	shouldValidate, err := ShouldValidateOQSubscription(ctx)
	if err != nil {
		return false, api.NewError(http.StatusInternalServerError, "Failed to validate the resources reset", err)
	}
	if !shouldValidate || !projects {
		return shouldValidate, nil
	}

	clusterUuid, err := uuid.Parse(clusterId)
	if err != nil {
		return false, api.NewError(http.StatusBadRequest, fmt.Sprintf("failed to parse cluster id %s", clusterId), err)
	}
	return isProjectQuotaStatusesSupportedInCluster(ctx, clusterUuid)
}

func quotaResetConflictsError(conflicts []dao.QuotaResetConflict, projects bool) *api.Error {
	shown := conflicts
	if len(shown) > maxQuotaResetConflictsInMessage {
		shown = shown[:maxQuotaResetConflictsInMessage]
	}

	described := make([]string, 0, len(shown)+1)
	for _, conflict := range shown {
		if projects {
			described = append(described, fmt.Sprintf("project '%s' on node pool '%s' (%.2f GPUs)",
				conflict.OrgUnitName, conflict.NodePoolName, conflict.NonPreemptibleGpu))
		} else {
			described = append(described, fmt.Sprintf("department '%s' on node pool '%s' (projects: %s)",
				conflict.OrgUnitName, conflict.NodePoolName, conflict.Projects))
		}
	}
	if len(conflicts) > len(shown) {
		described = append(described, fmt.Sprintf("and %d more", len(conflicts)-len(shown)))
	}

	if projects {
		return api.NewError(http.StatusBadRequest, fmt.Sprintf(
			"Cannot reset the GPU quotas because non-preemptive workloads use them: %s. Stop those workloads, then try again.",
			strings.Join(described, ", ")), nil)
	}
	return api.NewError(http.StatusBadRequest, fmt.Sprintf(
		"Cannot reset the GPU quotas because the departments' projects still have GPU quota: %s. Reset the projects' quotas first, then try again.",
		strings.Join(described, ", ")), nil)
}
