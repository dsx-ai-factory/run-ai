/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"fmt"

	cluster_openapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/database/models"
	"k8s.io/utils/ptr"
	"strconv"
)

func mapModelNodePoolResources(nodePoolResources models.ResourcesPerNodePool, nodePoolId string, nodePoolsMetadata map[string]cluster_openapi.NodepoolMinimal) (api.ResourcesPerNodePool, error) {
	capabilities, err := GetSchedulingCapabilitiesPerNodePoolId(nodePoolsMetadata, nodePoolId)
	if err != nil {
		return api.ResourcesPerNodePool{}, err
	}
	adjustableWeightsFlag := capabilities.AdjustableWeights
	resources := api.ResourcesPerNodePool{
		Gpu: api.ResourcesPerNodePoolGpu{
			Deserved:        nodePoolResources.GpuDeserved,
			Limit:           nodePoolResources.GpuLimit,
			OverQuotaWeight: nodePoolResources.GpuOverQuotaWeight,
		},
	}
	if !adjustableWeightsFlag {
		resources.Gpu.OverQuotaWeight = PtrOrNil(nodePoolResources.GpuDeserved)
	}
	if nodePoolResources.CpuDeserved != nil || nodePoolResources.CpuLimit != nil || nodePoolResources.CpuOverQuotaWeight != nil {
		resources.Cpu = &api.ResourcesCpu{
			Deserved:        nodePoolResources.CpuDeserved,
			Limit:           nodePoolResources.CpuLimit,
			OverQuotaWeight: nodePoolResources.CpuOverQuotaWeight,
		}
		if !adjustableWeightsFlag {
			resources.Cpu.OverQuotaWeight = PtrOrNil(nodePoolResources.CpuDeserved)
		}
	}
	if nodePoolResources.MemoryDeserved != nil || nodePoolResources.MemoryLimit != nil || nodePoolResources.MemoryOverQuotaWeight != nil {
		resources.Memory = &api.ResourcesMemory{
			Deserved:        nodePoolResources.MemoryDeserved,
			Limit:           nodePoolResources.MemoryLimit,
			OverQuotaWeight: nodePoolResources.MemoryOverQuotaWeight,
			Units:           ModelUnitsToApi(nodePoolResources.MemoryUnits),
		}
		if !adjustableWeightsFlag {
			resources.Memory.OverQuotaWeight = PtrOrNil(nodePoolResources.MemoryDeserved)
		}
	}
	return resources, nil
}

func quotaPeerSnapshot(tenant, cluster, kind, objectID, poolID string, existing models.ResourcesPerNodePool) (models.ResourcesPerNodePool, api.QuotaManagement) {
	id, _ := strconv.ParseInt(objectID, 10, 64)
	resources, management := QuotaObjectSnapshot(context.Background(), tenant, cluster, kind, id, nil)
	for _, r := range resources {
		if r.NodePoolId == poolID {
			return models.ResourcesPerNodePool{
				GpuDeserved: r.GpuDeserved, GpuLimit: r.GpuLimit, GpuOverQuotaWeight: r.GpuOverQuotaWeight,
				CpuDeserved: r.CpuDeserved, CpuLimit: r.CpuLimit, CpuOverQuotaWeight: r.CpuOverQuotaWeight,
				MemoryDeserved: r.MemoryDeserved, MemoryLimit: r.MemoryLimit, MemoryOverQuotaWeight: r.MemoryOverQuotaWeight,
				MemoryUnits: r.MemoryUnits,
			}, management
		}
	}
	if id != 0 && resources != nil {
		management.CanEditQuotas = false
	}
	return existing, management
}

func MapModelProjectNodePoolResourcesToApi(nodePoolResources models.ProjectNodePoolResources, nodePoolsMetadata map[string]cluster_openapi.NodepoolMinimal) *api.ProjectNodePoolResources {
	var management api.QuotaManagement
	nodePoolResources.ResourcesPerNodePool, management = quotaPeerSnapshot(
		nodePoolResources.TenantId, nodePoolResources.ClusterId.String(), orgUnitTypeProject,
		nodePoolResources.OrgUnitId, nodePoolResources.NodePoolId, nodePoolResources.ResourcesPerNodePool)
	if id, err := strconv.ParseInt(nodePoolResources.OrgUnitId, 10, 64); err == nil {
		nodePoolsMetadata = QuotaNodePoolsMetadata(nodePoolResources.TenantId, nodePoolResources.ClusterId.String(), "project", id, nodePoolsMetadata)
	}
	resources, _ := mapModelNodePoolResources(nodePoolResources.ResourcesPerNodePool, nodePoolResources.NodePoolId, nodePoolsMetadata)
	response := &api.ProjectNodePoolResources{
		QuotaManagement: management,
		Id:              nodePoolResources.ID.String(),
		OrgUnitId:       nodePoolResources.OrgUnitId,
		OrgUnitName:     nodePoolResources.OrgUnitName,
		ParentId:        nodePoolResources.ParentId,
		ClusterId:       nodePoolResources.ClusterId.String(),
		NodePoolId:      nodePoolResources.NodePoolId,
		NodePoolName:    nodePoolResources.NodePoolName,
		Rank:            models.SchedulerRank(nodePoolResources.Rank),
		Resources:       resources,
		QuotaStatus:     resourcesStatusToQuotaStatus(nodePoolResources.ResourcesStatus),
	}
	return response
}

func resourcesStatusToQuotaStatus(status models.ResourcesStatus) api.QuotaStatus {
	return api.QuotaStatus{
		Allocated: api.QuotaStatusResource{
			Gpu:    ptr.Deref(status.AllocatedGpu, 0),
			Cpu:    ptr.Deref(status.AllocatedCpu, 0),
			Memory: ptr.Deref(status.AllocatedMemory, 0),
		},
		AllocatedNonPreemptible: api.QuotaStatusResource{
			Gpu:    ptr.Deref(status.AllocatedNonPreemptibleGpu, 0),
			Cpu:    ptr.Deref(status.AllocatedNonPreemptibleCpu, 0),
			Memory: ptr.Deref(status.AllocatedNonPreemptibleMemory, 0),
		},
		Requested: api.QuotaStatusResource{
			Gpu:    ptr.Deref(status.RequestedGpu, 0),
			Cpu:    ptr.Deref(status.RequestedCpu, 0),
			Memory: ptr.Deref(status.RequestedMemory, 0),
		},
	}
}

func MapModelDepartmentNodePoolResourcesToApi(nodePoolResources models.DepartmentNodePoolResources, nodePoolsMetadata map[string]cluster_openapi.NodepoolMinimal) *api.DepartmentNodePoolResources {
	var management api.QuotaManagement
	nodePoolResources.ResourcesPerNodePool, management = quotaPeerSnapshot(
		nodePoolResources.TenantId, nodePoolResources.ClusterId.String(), orgUnitTypeDepartment,
		nodePoolResources.OrgUnitId, nodePoolResources.NodePoolId, nodePoolResources.ResourcesPerNodePool)
	if id, err := strconv.ParseInt(nodePoolResources.OrgUnitId, 10, 64); err == nil {
		nodePoolsMetadata = QuotaNodePoolsMetadata(nodePoolResources.TenantId, nodePoolResources.ClusterId.String(), "department", id, nodePoolsMetadata)
	}
	resources, _ := mapModelNodePoolResources(nodePoolResources.ResourcesPerNodePool, nodePoolResources.NodePoolId, nodePoolsMetadata)
	response := &api.DepartmentNodePoolResources{
		QuotaManagement: management,
		Id:              nodePoolResources.ID.String(),
		OrgUnitId:       nodePoolResources.OrgUnitId,
		OrgUnitName:     nodePoolResources.OrgUnitName,
		ClusterId:       nodePoolResources.ClusterId.String(),
		NodePoolId:      nodePoolResources.NodePoolId,
		NodePoolName:    nodePoolResources.NodePoolName,
		Rank:            models.SchedulerRank(nodePoolResources.Rank),
		Resources:       resources,
	}
	return response
}

const NodePoolResourcesSumGroupByRank = "rank"

// GroupedSumResponse is the sum response of a grouped request. It always carries ranks, also when no row
// matches, where the generated responses leave an empty list out.
type GroupedSumResponse struct {
	WeightsSum  float64                        `json:"weightsSum"`
	DeservedSum float64                        `json:"deservedSum"`
	Ranks       []api.NodePoolResourcesRankSum `json:"ranks"`
}

func ValidateNodePoolResourcesSumGroupBy(groupBy string) error {
	if groupBy == "" || groupBy == NodePoolResourcesSumGroupByRank {
		return nil
	}
	return fmt.Errorf("unsupported value %q, supported value: %s", groupBy, NodePoolResourcesSumGroupByRank)
}

// RankSumsResponse maps sums per rank and adds them up into the total, so a grouped request needs one query.
func RankSumsResponse(rankSums []dao.NodePoolResourcesRankSums) GroupedSumResponse {
	response := GroupedSumResponse{Ranks: make([]api.NodePoolResourcesRankSum, 0, len(rankSums))}
	for _, sums := range rankSums {
		response.Ranks = append(response.Ranks, api.NodePoolResourcesRankSum{
			Rank:        sums.Rank,
			Count:       sums.Count,
			WeightsSum:  sums.WeightsSum,
			DeservedSum: sums.DeservedSum,
		})
		response.WeightsSum += sums.WeightsSum
		if response.DeservedSum < 0 || sums.DeservedSum < 0 {
			response.DeservedSum = -1
		} else {
			response.DeservedSum += sums.DeservedSum
		}
	}
	return response
}
