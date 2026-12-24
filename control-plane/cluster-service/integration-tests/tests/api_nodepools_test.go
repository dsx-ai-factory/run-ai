/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"context"
	"net/http"
	"testing"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

const (
	v100GPU        = "Tesla-V100"
	h100GPU        = "NVIDIA-H100-80GB-HBM3"
	v100Memory     = int64(34359738368)
	h100Memory     = int64(85899345920)
	halfH100Memory = int64(42949672960)

	gpuPoolHomogeneous   = "gpu-homogeneous"
	gpuPoolHeterogeneous = "gpu-heterogeneous"
	gpuPoolMixedMemory   = "gpu-mixed-memory"
	gpuPoolUnknownMemory = "gpu-unknown-memory"
	gpuPoolNoMemory      = "gpu-no-memory"
	gpuPoolCPUOnly       = "cpu-only"
	gpuPoolSharedName    = "shared-name"
)

var (
	gpuPoolHomogeneousTypes   = []openapi.NodepoolGpuTypeDetails{gpuTypeEntry(h100GPU, h100Memory, 12, 8)}
	gpuPoolHeterogeneousTypes = []openapi.NodepoolGpuTypeDetails{gpuTypeEntry(h100GPU, h100Memory, 8, 8), gpuTypeEntry(v100GPU, v100Memory, 2, 2)}
)

func TestNodepoolRecreateAfterDeletion(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("np-recreate"), "3.0.0")
	name := uniqueName("np")
	nodepool := createTestNodepool(t, client, cluster.Uuid, name, nil)

	syncPoolPhases(t, client, cluster.Uuid, false, map[string]openapi.NodepoolPhase{name: openapi.NODEPOOLPHASE_READY})
	deleteTestNodepool(t, client, nodepool.Id, http.StatusAccepted)
	syncPoolPhases(t, client, cluster.Uuid, false, map[string]openapi.NodepoolPhase{name: openapi.NODEPOOLPHASE_DELETED})
	requireNodepoolGone(t, client, nodepool.Id)

	recreated := createTestNodepool(t, client, cluster.Uuid, name, nil)
	require.NotEqual(t, nodepool.Id, recreated.Id)
	require.Contains(t, poolNames(t, client, cluster.Uuid), name)
}

func TestNodepoolSyncDeleteMissing_KeepsMissingNodepoolsNotBeingDeleted(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("np-sync"), "3.0.0")
	reported := createTestNodepool(t, client, cluster.Uuid, uniqueName("np-a"), nil)
	missing := createTestNodepool(t, client, cluster.Uuid, uniqueName("np-b"), nil)

	syncPoolPhases(t, client, cluster.Uuid, true, map[string]openapi.NodepoolPhase{reported.Name: openapi.NODEPOOLPHASE_READY})

	require.ElementsMatch(t, []string{"default", reported.Name, missing.Name}, poolNames(t, client, cluster.Uuid))
	got, _, err := client.NodePoolsAPI.GetNodepool(context.Background(), missing.Id).Execute()
	require.NoError(t, err)
	require.Equal(t, openapi.NODEPOOLPHASE_CREATING, got.GetPhase())
}

func TestNodepoolSyncDeleteMissing_DeletesMissingNodepoolsBeingDeleted(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("np-sync"), "3.0.0")
	reported := createTestNodepool(t, client, cluster.Uuid, uniqueName("np-a"), nil)
	missing := createTestNodepool(t, client, cluster.Uuid, uniqueName("np-b"), nil)
	syncPoolPhases(t, client, cluster.Uuid, false, map[string]openapi.NodepoolPhase{
		reported.Name: openapi.NODEPOOLPHASE_READY, missing.Name: openapi.NODEPOOLPHASE_READY,
	})
	deleteTestNodepool(t, client, missing.Id, http.StatusAccepted)

	syncPoolPhases(t, client, cluster.Uuid, true, map[string]openapi.NodepoolPhase{reported.Name: openapi.NODEPOOLPHASE_READY})

	require.ElementsMatch(t, []string{"default", reported.Name}, poolNames(t, client, cluster.Uuid))
	requireNodepoolGone(t, client, missing.Id)
}

func TestNodepoolMinimalOfDeletedNodepool_DeletedWhileStillCreating(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("np-deleted"), "3.0.0")
	nodepool := createTestNodepool(t, client, cluster.Uuid, uniqueName("np"), nil)

	deleteTestNodepool(t, client, nodepool.Id, http.StatusNoContent)

	requireNodepoolGone(t, client, nodepool.Id)
	require.NotContains(t, minimalPoolsByName(t, client, cluster.Uuid), nodepool.Name)
}

func TestNodepoolMinimalOfDeletedNodepool_DeletedByClusterAfterDeleteRequest(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("np-deleted"), "3.0.0")
	nodepool := createTestNodepool(t, client, cluster.Uuid, uniqueName("np"), nil)
	syncPoolPhases(t, client, cluster.Uuid, false, map[string]openapi.NodepoolPhase{nodepool.Name: openapi.NODEPOOLPHASE_READY})
	deleteTestNodepool(t, client, nodepool.Id, http.StatusAccepted)

	syncPoolPhases(t, client, cluster.Uuid, false, map[string]openapi.NodepoolPhase{nodepool.Name: openapi.NODEPOOLPHASE_DELETED})

	requireNodepoolGone(t, client, nodepool.Id)
	require.NotContains(t, minimalPoolsByName(t, client, cluster.Uuid), nodepool.Name)
}

func TestNodepoolsMinimalAcrossClusters_ReturnsNothingForUnknownCluster(t *testing.T) {
	t.Parallel()
	client, _, _, _ := setupNodepoolsAcrossClusters(t)

	require.Empty(t, minimalPoolsByName(t, client, uuid.NewString()))
}

func TestNodepoolsMinimalAcrossClusters_FiltersByCluster(t *testing.T) {
	t.Parallel()
	client, cluster1, cluster2, created := setupNodepoolsAcrossClusters(t)

	cluster1Pools := minimalPoolsByName(t, client, cluster1.Uuid)
	require.Len(t, cluster1Pools, 3)
	require.Contains(t, cluster1Pools, "default")
	require.Contains(t, cluster1Pools, created[0].Name)
	require.Contains(t, cluster1Pools, created[1].Name)

	cluster2Pools := minimalPoolsByName(t, client, cluster2.Uuid)
	require.Len(t, cluster2Pools, 2)
	require.Contains(t, cluster2Pools, "default")
	require.Contains(t, cluster2Pools, created[2].Name)
	for _, nodepool := range cluster2Pools {
		capabilities := nodepool.GetSchedulingCapabilities()
		require.True(t, capabilities.Quota)
		require.True(t, capabilities.Ranks)
		require.False(t, capabilities.AdjustableWeights)
		require.False(t, capabilities.CpuQuota)
	}
}

func TestNodepoolsMinimalAcrossClusters_ReturnsRequestedNodepoolByIdFromAnyCluster(t *testing.T) {
	t.Parallel()
	client, _, _, created := setupNodepoolsAcrossClusters(t)
	ctx := context.Background()

	for _, nodepool := range created {
		got, resp, err := client.NodePoolsAPI.GetNodepoolMinimal(ctx, nodepool.Id).Execute()
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Equal(t, nodepool.Id, got.Id)
		require.Equal(t, nodepool.Name, got.Name)
		require.Equal(t, nodepool.ClusterId, got.ClusterId)
		require.Equal(t, openapi.NODEPOOLPHASE_CREATING, *got.Phase)
		capabilities := got.GetSchedulingCapabilities()
		require.True(t, capabilities.Quota)
		require.True(t, capabilities.Ranks)
		require.False(t, capabilities.AdjustableWeights)
		require.False(t, capabilities.CpuQuota)
	}
}

func TestNodepoolsMinimalAcrossClusters_ReturnsClusterOfNodepoolFoundThroughPagedList(t *testing.T) {
	t.Parallel()
	client, _, cluster2, _ := setupNodepoolsAcrossClusters(t)
	ctx := context.Background()

	page, resp, err := client.NodePoolsAPI.GetNodepoolsMinimal(ctx).FilterBy(clusterFilter(cluster2.Uuid)).Limit(1).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Len(t, page.Nodepools, 1)

	got, _, err := client.NodePoolsAPI.GetNodepoolMinimal(ctx, page.Nodepools[0].Id).Execute()
	require.NoError(t, err)
	require.Equal(t, cluster2.Uuid, got.ClusterId)
}

type nodepoolGpuTypesFixture struct {
	client       *openapi.APIClient
	cluster      *openapi.DisplayedCluster
	otherCluster *openapi.DisplayedCluster
	ids          map[string]string
}

func TestNodepoolGpuTypes_SumsDevicesKeepsLargestCountOnOneNode(t *testing.T) {
	t.Parallel()
	requireMinimalPoolGpuTypes(t, gpuPoolHomogeneous, gpuPoolHomogeneousTypes)
}

func TestNodepoolGpuTypes_ReportsEntryPerGpuType(t *testing.T) {
	t.Parallel()
	requireMinimalPoolGpuTypes(t, gpuPoolHeterogeneous, gpuPoolHeterogeneousTypes)
}

func TestNodepoolGpuTypes_SplitsOneGpuTypePerMemorySize(t *testing.T) {
	t.Parallel()
	requireMinimalPoolGpuTypes(t, gpuPoolMixedMemory, []openapi.NodepoolGpuTypeDetails{
		gpuTypeEntry(h100GPU, h100Memory, 8, 8), gpuTypeEntry(h100GPU, halfH100Memory, 1, 1),
	})
}

func TestNodepoolGpuTypes_KeepsDevicesWithUnknownMemoryApart(t *testing.T) {
	t.Parallel()
	requireMinimalPoolGpuTypes(t, gpuPoolUnknownMemory, []openapi.NodepoolGpuTypeDetails{
		gpuTypeEntry(h100GPU, h100Memory, 8, 8), gpuTypeEntry(h100GPU, 0, 4, 4),
	})
}

func TestNodepoolGpuTypes_ReportsModelAndCountWhenNoMemoryReported(t *testing.T) {
	t.Parallel()
	requireMinimalPoolGpuTypes(t, gpuPoolNoMemory, []openapi.NodepoolGpuTypeDetails{gpuTypeEntry(v100GPU, 0, 6, 4)})
}

func TestNodepoolGpuTypes_ReportsNothingForPoolWithoutGpuNodes(t *testing.T) {
	t.Parallel()
	requireMinimalPoolGpuTypes(t, gpuPoolCPUOnly, nil)
}

func TestNodepoolGpuTypes_IgnoresGpusOfSameNamedPoolInAnotherCluster(t *testing.T) {
	t.Parallel()
	requireMinimalPoolGpuTypes(t, gpuPoolSharedName, nil)
}

func TestNodepoolGpuTypes_ReportsGpusOfSameNamedPoolInItsOwnCluster(t *testing.T) {
	t.Parallel()
	f := setupNodepoolGpuTypes(t)

	require.ElementsMatch(t, []openapi.NodepoolGpuTypeDetails{gpuTypeEntry(v100GPU, v100Memory, 3, 3)},
		minimalPoolsByName(t, f.client, f.otherCluster.Uuid)[gpuPoolSharedName].GpuTypes)
}

func TestNodepoolGpuTypes_ReturnsGpuTypesForSingleNodepool(t *testing.T) {
	t.Parallel()
	f := setupNodepoolGpuTypes(t)

	got, _, err := f.client.NodePoolsAPI.GetNodepoolMinimal(context.Background(), f.ids[gpuPoolHomogeneous]).Execute()
	require.NoError(t, err)
	require.ElementsMatch(t, gpuPoolHomogeneousTypes, got.GpuTypes)
}

func TestNodepoolGpuTypes_FullListReturnsSameGpuTypes(t *testing.T) {
	t.Parallel()
	f := setupNodepoolGpuTypes(t)

	list, _, err := f.client.NodePoolsAPI.GetNodepools(context.Background()).FilterBy(clusterFilter(f.cluster.Uuid)).Execute()
	require.NoError(t, err)
	byName := map[string][]openapi.NodepoolGpuTypeDetails{}
	for _, nodepool := range list.Nodepools {
		byName[nodepool.Name] = nodepool.GpuTypes
	}
	require.ElementsMatch(t, gpuPoolHomogeneousTypes, byName[gpuPoolHomogeneous])
	require.ElementsMatch(t, gpuPoolHeterogeneousTypes, byName[gpuPoolHeterogeneous])
	require.Empty(t, byName[gpuPoolCPUOnly])
}

func TestInternalNodesSkipDeletingNodepools(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("np-internal"), "3.0.0")
	deleting := createTestNodepool(t, client, cluster.Uuid, uniqueName("np-deleting"), nil)
	kept := createTestNodepool(t, client, cluster.Uuid, uniqueName("np-kept"), nil)
	const key = "vendor.example/model"
	putTestNode(t, client, cluster.Uuid, "worker-1", deleting.Name, nil, map[string]string{key: "H100"})
	putTestNode(t, client, cluster.Uuid, "worker-2", kept.Name, nil, map[string]string{key: "H100"})
	syncPoolPhases(t, client, cluster.Uuid, false, map[string]openapi.NodepoolPhase{
		deleting.Name: openapi.NODEPOOLPHASE_READY, kept.Name: openapi.NODEPOOLPHASE_READY,
	})
	list := func() []openapi.NodeSummary {
		nodes, resp, err := client.NodesAPI.GetNodesInternal(context.Background(), cluster.Uuid).
			NodePoolIds([]string{deleting.Id, kept.Id}).LabelKey(key).LabelValue("H100").Limit(100).Execute()
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		return nodes.Nodes
	}
	require.Equal(t, []openapi.NodeSummary{{Name: "worker-1", NodePoolId: deleting.Id}, {Name: "worker-2", NodePoolId: kept.Id}}, list())

	deleteTestNodepool(t, client, deleting.Id, http.StatusAccepted)

	require.Equal(t, []openapi.NodeSummary{{Name: "worker-2", NodePoolId: kept.Id}}, list())
}

func minimalPoolsByName(t *testing.T, client *openapi.APIClient, clusterID string) map[string]openapi.NodepoolMinimal {
	t.Helper()
	list, resp, err := client.NodePoolsAPI.GetNodepoolsMinimal(context.Background()).FilterBy(clusterFilter(clusterID)).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	byName := map[string]openapi.NodepoolMinimal{}
	for _, nodepool := range list.Nodepools {
		require.Equal(t, clusterID, nodepool.ClusterId)
		byName[nodepool.Name] = nodepool
	}
	return byName
}

func poolNames(t *testing.T, client *openapi.APIClient, clusterID string) []string {
	t.Helper()
	list, resp, err := client.NodePoolsAPI.GetNodepools(context.Background()).FilterBy(clusterFilter(clusterID)).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	names := []string{}
	for _, nodepool := range list.Nodepools {
		names = append(names, nodepool.Name)
	}
	return names
}

func requireNodepoolGone(t *testing.T, client *openapi.APIClient, nodepoolID string) {
	t.Helper()
	ctx := context.Background()
	_, resp, err := client.NodePoolsAPI.GetNodepool(ctx, nodepoolID).Execute()
	require.Equal(t, http.StatusNotFound, statusOf(t, resp, err))
	_, resp, err = client.NodePoolsAPI.GetNodepoolMinimal(ctx, nodepoolID).Execute()
	require.Equal(t, http.StatusNotFound, statusOf(t, resp, err))
}

func deleteTestNodepool(t *testing.T, client *openapi.APIClient, nodepoolID string, wantStatus int) {
	t.Helper()
	_, resp, err := client.NodePoolsAPI.DeleteNodepool(context.Background(), nodepoolID).Execute()
	require.NoError(t, err)
	require.Equal(t, wantStatus, resp.StatusCode)
}

func nodeGpu(model string, count int32, memory int64) *openapi.GpuInfo {
	info := openapi.NewGpuInfo(model, count)
	if memory != 0 {
		info.SetGpuMemoryBytes(memory)
	}
	return info
}

func gpuTypeEntry(model string, memory int64, total int32, maxPerNode int64) openapi.NodepoolGpuTypeDetails {
	details := openapi.NodepoolGpuTypeDetails{Type: model, TotalDevices: total, MaxDevicesPerNode: openapi.PtrInt64(maxPerNode)}
	if memory != 0 {
		details.GpuMemoryBytes = openapi.PtrInt64(memory)
	}
	return details
}

func setupNodepoolsAcrossClusters(t *testing.T) (*openapi.APIClient, *openapi.DisplayedCluster, *openapi.DisplayedCluster, []*openapi.Nodepool) {
	t.Helper()
	client, _ := tenantClient(t)
	cluster1 := createCluster(t, client, uniqueName("np-minimal-1"), "3.0.0")
	cluster2 := createCluster(t, client, uniqueName("np-minimal-2"), "3.0.0")
	created := []*openapi.Nodepool{
		createTestNodepool(t, client, cluster1.Uuid, uniqueName("np-1"), nil),
		createTestNodepool(t, client, cluster1.Uuid, uniqueName("np-2"), nil),
		createTestNodepool(t, client, cluster2.Uuid, uniqueName("np-3"), nil),
	}
	return client, cluster1, cluster2, created
}

func setupNodepoolGpuTypes(t *testing.T) nodepoolGpuTypesFixture {
	t.Helper()
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("np-gpu"), "3.0.0")
	otherCluster := createCluster(t, client, uniqueName("np-gpu-other"), "3.0.0")

	ids := map[string]string{}
	for _, name := range []string{gpuPoolHomogeneous, gpuPoolHeterogeneous, gpuPoolMixedMemory, gpuPoolUnknownMemory, gpuPoolNoMemory, gpuPoolCPUOnly, gpuPoolSharedName} {
		ids[name] = createTestNodepool(t, client, cluster.Uuid, name, nil).Id
	}
	createTestNodepool(t, client, otherCluster.Uuid, gpuPoolSharedName, nil)

	putTestNode(t, client, cluster.Uuid, "homogeneous-a", gpuPoolHomogeneous, nodeGpu(h100GPU, 8, h100Memory), nil)
	putTestNode(t, client, cluster.Uuid, "homogeneous-b", gpuPoolHomogeneous, nodeGpu(h100GPU, 4, h100Memory), nil)
	putTestNode(t, client, cluster.Uuid, "heterogeneous-a", gpuPoolHeterogeneous, nodeGpu(h100GPU, 8, h100Memory), nil)
	putTestNode(t, client, cluster.Uuid, "heterogeneous-b", gpuPoolHeterogeneous, nodeGpu(v100GPU, 2, v100Memory), nil)
	putTestNode(t, client, cluster.Uuid, "mixed-memory-a", gpuPoolMixedMemory, nodeGpu(h100GPU, 8, h100Memory), nil)
	putTestNode(t, client, cluster.Uuid, "mixed-memory-b", gpuPoolMixedMemory, nodeGpu(h100GPU, 1, halfH100Memory), nil)
	putTestNode(t, client, cluster.Uuid, "unknown-memory-a", gpuPoolUnknownMemory, nodeGpu(h100GPU, 8, h100Memory), nil)
	putTestNode(t, client, cluster.Uuid, "unknown-memory-b", gpuPoolUnknownMemory, nodeGpu(h100GPU, 4, 0), nil)
	putTestNode(t, client, cluster.Uuid, "no-memory-a", gpuPoolNoMemory, nodeGpu(v100GPU, 4, 0), nil)
	putTestNode(t, client, cluster.Uuid, "no-memory-b", gpuPoolNoMemory, nodeGpu(v100GPU, 2, 0), nil)
	putTestNode(t, client, cluster.Uuid, "cpu-only-a", gpuPoolCPUOnly, nil, nil)
	putTestNode(t, client, otherCluster.Uuid, "other-cluster-a", gpuPoolSharedName, nodeGpu(v100GPU, 3, v100Memory), nil)

	return nodepoolGpuTypesFixture{client: client, cluster: cluster, otherCluster: otherCluster, ids: ids}
}

func requireMinimalPoolGpuTypes(t *testing.T, nodepool string, want []openapi.NodepoolGpuTypeDetails) {
	t.Helper()
	f := setupNodepoolGpuTypes(t)
	require.ElementsMatch(t, want, minimalPoolsByName(t, f.client, f.cluster.Uuid)[nodepool].GpuTypes)
}
