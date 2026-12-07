/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"k8s.io/utils/ptr"

	authorization_api "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
)

const maxBlockingOrgUnitsInMessage = 10

// validateSchedulingCapabilitiesChangeAndResetOrgUnits refuses turning quota or ranks off while org units still use
// them, and resets the org units' CPU quotas when cpuQuota is turned off, their limits when limits is turned off,
// the departments' negative weights when weights start to divide the nodepool without quota, and every weight to the
// one derived from quota when weights become adjustable on a nodepool with quota.
func (s *NodePoolsApiService) validateSchedulingCapabilitiesChangeAndResetOrgUnits(ctx context.Context,
	before, after models.Nodepool,
) ([]string, *api.Error) {
	// with the flag off a PUT can still change cpuQuota and weights from the tenant settings, unchecked as before
	if !isEditableNodepoolCapabilitiesOn() || !schedulingCapabilitiesChanged(before, after) {
		return nil, nil
	}

	if before.AllowQuota && !after.AllowQuota {
		if apiErr := s.validateCanTurnOffSchedulingCapability(ctx, after, "quota",
			openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_QUOTA, "QUOTAS_TO_DEFAULT"); apiErr != nil {
			return nil, apiErr
		}
	}

	if before.AllowRanks && !after.AllowRanks {
		if apiErr := s.validateCanTurnOffSchedulingCapability(ctx, after, "ranks",
			openapi.ORGUNITSNODEPOOLSUMMARYTYPE_NON_DEFAULT_RANK, "RANKS_TO_DEFAULT"); apiErr != nil {
			return nil, apiErr
		}
	}

	resetLimits := false
	if before.AllowLimits && !after.AllowLimits {
		withLimits, apiErr := s.orgUnitsUsingSchedulingCapability(ctx, after, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_LIMIT)
		if apiErr != nil {
			return nil, apiErr
		}
		if len(withLimits) > 0 {
			if apiErr := s.validateCallerCanResetOrgUnits(ctx, after, fmt.Sprintf(
				"Cannot turn off limits on nodepool %s. It resets %d org units: %s.",
				after.Name, len(withLimits), describeOrgUnits(withLimits))); apiErr != nil {
				return nil, apiErr
			}
			resetLimits = true
		}
	}

	resetWeights := weightsStartDividingWithoutQuota(before, after)
	if resetWeights {
		if apiErr := s.validateCallerCanResetOrgUnits(ctx, after, fmt.Sprintf(
			"Cannot divide nodepool %s by weights without quota. It sets every negative department and project weight to the default.",
			after.Name)); apiErr != nil {
			return nil, apiErr
		}
	}

	resetWeightsFromQuota := weightsBecomeAdjustableWithQuota(before, after)
	if resetWeightsFromQuota {
		if apiErr := s.validateCallerCanResetOrgUnits(ctx, after, fmt.Sprintf(
			"Cannot turn on custom weights on nodepool %s. It sets every department and project weight from its quota.",
			after.Name)); apiErr != nil {
			return nil, apiErr
		}
	}

	var completedResets []string
	if before.AllowCpuQuota && !after.AllowCpuQuota {
		if apiErr := s.resetOrgUnits(ctx, after, openapi.NODEPOOLRESOURCESRESETACTION_CPU_QUOTAS_TO_DEFAULT); apiErr != nil {
			return nil, apiErr
		}
		completedResets = append(completedResets, string(openapi.NODEPOOLRESOURCESRESETACTION_CPU_QUOTAS_TO_DEFAULT))
	}
	if resetLimits {
		if apiErr := s.resetOrgUnits(ctx, after, openapi.NODEPOOLRESOURCESRESETACTION_LIMITS_TO_DEFAULT); apiErr != nil {
			apiErr.Message += describeCompletedResets(completedResets)
			return nil, apiErr
		}
		completedResets = append(completedResets, string(openapi.NODEPOOLRESOURCESRESETACTION_LIMITS_TO_DEFAULT))
	}
	if resetWeights {
		if apiErr := s.resetOrgUnits(ctx, after, openapi.NODEPOOLRESOURCESRESETACTION_NEGATIVE_WEIGHTS_TO_DEFAULT); apiErr != nil {
			apiErr.Message += describeCompletedResets(completedResets)
			return nil, apiErr
		}
		completedResets = append(completedResets, string(openapi.NODEPOOLRESOURCESRESETACTION_NEGATIVE_WEIGHTS_TO_DEFAULT))
	}
	if resetWeightsFromQuota {
		if apiErr := s.resetOrgUnits(ctx, after, openapi.NODEPOOLRESOURCESRESETACTION_WEIGHTS_FROM_QUOTA); apiErr != nil {
			apiErr.Message += describeCompletedResets(completedResets)
			return nil, apiErr
		}
		completedResets = append(completedResets, string(openapi.NODEPOOLRESOURCESRESETACTION_WEIGHTS_FROM_QUOTA))
	}

	return completedResets, nil
}

// weightsStartDividingWithoutQuota is the point where a department's stored weight becomes its whole share of the
// nodepool: with quota on it only divides what is left above quota, and with weights off it is not sent to the cluster.
func weightsStartDividingWithoutQuota(before, after models.Nodepool) bool {
	dividesWithoutQuota := func(nodepool models.Nodepool) bool {
		return !nodepool.AllowQuota && nodepool.AllowAdjustableWeights
	}
	return dividesWithoutQuota(after) && !dividesWithoutQuota(before)
}

// weightsBecomeAdjustableWithQuota is the point where the stored weights replace the ones derived from quota. Until
// then a department stores its quota as its weight and a project the default, so they are reset to weights derived
// from quota. The reset runs before the nodepool is saved: while weights are derived, stored ones are ignored.
func weightsBecomeAdjustableWithQuota(before, after models.Nodepool) bool {
	return after.AllowQuota && after.AllowAdjustableWeights && !before.AllowAdjustableWeights
}

// notifyOrgUnitsOfWeightsMode runs after the nodepool is saved. org-unit-service derives the weights it syncs to the
// cluster from the saved capabilities, and a weights switch changes no org unit row, so the agent would never re-pull
// them. A request that names adjustableWeights notifies even without a switch: it may be the retry of a request whose
// notification failed after the save.
func (s *NodePoolsApiService) notifyOrgUnitsOfWeightsMode(ctx context.Context, before, after models.Nodepool, requested *bool) *api.Error {
	if requested == nil && before.AllowAdjustableWeights == after.AllowAdjustableWeights {
		return nil
	}
	if err := s.orgUnitClient.NodePoolUpdated(ctx, after.ClusterId.String(), strconv.Itoa(int(after.ID))); err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to notify org-unit-service that nodepool %s was updated. error: %v", after.Name, err)
		return api.NewError(http.StatusServiceUnavailable,
			fmt.Sprintf("Nodepool %s was saved, but its departments and projects were not synced to the cluster. Send the request again", after.Name), err)
	}
	return nil
}

func (s *NodePoolsApiService) resetOrgUnits(ctx context.Context, nodepool models.Nodepool,
	resetAction openapi.NodepoolResourcesResetAction,
) *api.Error {
	err := s.orgUnitClient.NodePoolResetResources(ctx, nodepool.ClusterId.String(), strconv.Itoa(int(nodepool.ID)), resetAction)
	if err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to reset %s on nodepool %s. error: %v", resetAction, nodepool.Name, err)
		return api.NewError(http.StatusServiceUnavailable,
			fmt.Sprintf("failed to reset %s on the org units of nodepool %s", resetAction, nodepool.Name), err)
	}
	return nil
}

// validateCallerCanResetOrgUnits is needed because resets go through org-unit-service's internal API, which doesn't
// authorize the caller. It requires department and project update at cluster scope or wider. Unlike the public reset
// endpoints, per-org-unit grants don't count even when they cover every org unit in the cluster: a reset also covers
// org units created after the check.
func (s *NodePoolsApiService) validateCallerCanResetOrgUnits(ctx context.Context, nodepool models.Nodepool, refused string) *api.Error {
	for _, resourceType := range []authorization_api.ResourceType{authorization_api.RESOURCETYPE_DEPARTMENT, authorization_api.RESOURCETYPE_PROJECT} {
		scopes, _, err := s.authorizationClient.GetPermittedScopes(ctx, resourceType, ptr.To(authorization_api.ACTION_UPDATE))
		if err != nil {
			logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to get %s permitted scopes. error: %v", resourceType, err)
			return api.NewError(http.StatusServiceUnavailable, "failed to check the caller's permissions", err)
		}
		if scopes == nil || !permittedScopesCoverCluster(scopes.Update, nodepool.TenantId, nodepool.ClusterId.String()) {
			return api.NewError(http.StatusForbidden,
				refused+" That requires permission to update departments and projects at the cluster scope or wider.", nil)
		}
	}
	return nil
}

func permittedScopesCoverCluster(scopes authorization_api.PermittedScopes, tenantId int32, clusterId string) bool {
	return ptr.Deref(scopes.System, false) ||
		slices.Contains(scopes.Tenants, strconv.Itoa(int(tenantId))) ||
		slices.Contains(scopes.Clusters, clusterId)
}

func (s *NodePoolsApiService) validateCanTurnOffSchedulingCapability(ctx context.Context, nodepool models.Nodepool,
	capability string, summaryType openapi.OrgUnitsNodepoolSummaryType, resetAction string,
) *api.Error {
	blocking, apiErr := s.orgUnitsUsingSchedulingCapability(ctx, nodepool, summaryType)
	if apiErr != nil || len(blocking) == 0 {
		return apiErr
	}
	return api.NewError(http.StatusBadRequest, fmt.Sprintf(
		"Cannot turn off %s on nodepool %s. %d org units use it: %s. Reset them with the org-unit resources reset action %s, then try again.",
		capability, nodepool.Name, len(blocking), describeOrgUnits(blocking), resetAction), nil)
}

func (s *NodePoolsApiService) orgUnitsUsingSchedulingCapability(ctx context.Context, nodepool models.Nodepool,
	summaryType openapi.OrgUnitsNodepoolSummaryType,
) ([]openapi.OrgUnitsNodepoolSummaryInner, *api.Error) {
	orgUnits, err := s.orgUnitClient.NodePoolSummary(ctx, strconv.Itoa(int(nodepool.ID)), summaryType)
	if err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to get %s summary of nodepool %s. error: %v", summaryType, nodepool.Name, err)
		return nil, api.NewError(http.StatusServiceUnavailable,
			fmt.Sprintf("failed to check the org units of nodepool %s", nodepool.Name), err)
	}
	return orgUnits, nil
}

func schedulingCapabilitiesChanged(before, after models.Nodepool) bool {
	return before.AllowQuota != after.AllowQuota ||
		before.AllowRanks != after.AllowRanks ||
		before.AllowCpuQuota != after.AllowCpuQuota ||
		before.AllowAdjustableWeights != after.AllowAdjustableWeights ||
		before.AllowLimits != after.AllowLimits
}

func describeOrgUnits(orgUnits []openapi.OrgUnitsNodepoolSummaryInner) string {
	names := make([]string, 0, min(len(orgUnits), maxBlockingOrgUnitsInMessage))
	for _, orgUnit := range orgUnits[:min(len(orgUnits), maxBlockingOrgUnitsInMessage)] {
		names = append(names, strings.TrimSpace(ptr.Deref(orgUnit.Type, "")+" "+ptr.Deref(orgUnit.Name, "")))
	}
	if len(orgUnits) > maxBlockingOrgUnitsInMessage {
		names = append(names, fmt.Sprintf("and %d more", len(orgUnits)-maxBlockingOrgUnitsInMessage))
	}
	return strings.Join(names, ", ")
}

func describeCompletedResets(completedResets []string) string {
	if len(completedResets) == 0 {
		return ""
	}
	return fmt.Sprintf(". Already reset: %s. Fix the error, then send the request again", strings.Join(completedResets, ", "))
}
