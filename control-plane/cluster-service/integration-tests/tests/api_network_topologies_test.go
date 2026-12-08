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
	"github.com/stretchr/testify/require"
)

func getTopology(t *testing.T, client *openapi.APIClient, id string) *openapi.NetworkTopology {
	t.Helper()
	topology, resp, err := client.NetworkTopologiesAPI.GetNetworkTopologyById(context.Background(), id).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return topology
}

func listTopologies(t *testing.T, client *openapi.APIClient, clusterID string) map[string]openapi.NetworkTopology {
	t.Helper()
	list, resp, err := client.NetworkTopologiesAPI.GetNetworkTopologies(context.Background()).FilterBy(clusterFilter(clusterID)).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	byName := map[string]openapi.NetworkTopology{}
	for _, topology := range list.NetworkTopologies {
		require.Equal(t, clusterID, topology.ClusterId)
		byName[topology.Name] = topology
	}
	return byName
}

func syncTopologies(t *testing.T, client *openapi.APIClient, clusterID string, fullSync bool, fields ...openapi.NetworkTopologySyncFields) {
	t.Helper()
	request := openapi.NetworkTopologySyncRequest{NetworkTopologies: fields}
	request.SetFullSync(fullSync)
	resp, err := client.NetworkTopologiesAPI.SyncNetworkTopologies(context.Background(), clusterID).NetworkTopologySyncRequest(request).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
}

func clusterTopology(name string, action *openapi.NetworkTopologySyncAction) openapi.NetworkTopologySyncFields {
	fields := openapi.NewNetworkTopologySyncFields("Cluster", name, []string{"zone", "rack"})
	if action != nil {
		fields.SetAction(*action)
	}
	return *fields
}

func countTopologies(t *testing.T, client *openapi.APIClient) int64 {
	t.Helper()
	count, resp, err := client.NetworkTopologiesAPI.GetNetworkTopologiesCount(context.Background()).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return count.Count
}

func setupTopologyInNewCluster(t *testing.T) (*openapi.APIClient, string, *openapi.NetworkTopology) {
	t.Helper()
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("nt-view"), "3.0.0")
	return client, cluster.Uuid, createTestTopology(t, client, cluster.Uuid, uniqueName("nt"))
}

func TestNetworkTopologyNodepools_AggregatesNodepoolsInNameOrder(t *testing.T) {
	t.Parallel()
	client, clusterID, topology := setupTopologyInNewCluster(t)
	second := createTestNodepool(t, client, clusterID, uniqueName("np-b"), &topology.Id)
	first := createTestNodepool(t, client, clusterID, uniqueName("np-a"), &topology.Id)
	createTestNodepool(t, client, clusterID, uniqueName("np-none"), nil)

	require.Equal(t, []string{first.Name, second.Name}, getTopology(t, client, topology.Id).NodePools)
}

func TestNetworkTopologyNodepools_AddsNodepoolCreatedLater(t *testing.T) {
	t.Parallel()
	client, clusterID, topology := setupTopologyInNewCluster(t)
	first := createTestNodepool(t, client, clusterID, uniqueName("np-a"), &topology.Id)
	require.Equal(t, []string{first.Name}, getTopology(t, client, topology.Id).NodePools)

	second := createTestNodepool(t, client, clusterID, uniqueName("np-b"), &topology.Id)
	require.Equal(t, []string{first.Name, second.Name}, getTopology(t, client, topology.Id).NodePools)
}

func TestNetworkTopologyNodepools_DropsDeletedNodepool(t *testing.T) {
	t.Parallel()
	client, clusterID, topology := setupTopologyInNewCluster(t)
	deleted := createTestNodepool(t, client, clusterID, uniqueName("np-a"), &topology.Id)
	kept := createTestNodepool(t, client, clusterID, uniqueName("np-b"), &topology.Id)
	require.Equal(t, []string{deleted.Name, kept.Name}, getTopology(t, client, topology.Id).NodePools)

	_, resp, err := client.NodePoolsAPI.DeleteNodepool(context.Background(), deleted.Id).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	require.Equal(t, []string{kept.Name}, getTopology(t, client, topology.Id).NodePools)
}

func TestNetworkTopologyNodepools_ListsTopologiesWithTheirNodepools(t *testing.T) {
	t.Parallel()
	client, clusterID, topology := setupTopologyInNewCluster(t)
	empty := createTestTopology(t, client, clusterID, uniqueName("nt-empty"))
	first := createTestNodepool(t, client, clusterID, uniqueName("np-a"), &topology.Id)
	second := createTestNodepool(t, client, clusterID, uniqueName("np-b"), &topology.Id)

	topologies := listTopologies(t, client, clusterID)
	require.Len(t, topologies, 2)
	require.Equal(t, []string{first.Name, second.Name}, topologies[topology.Name].NodePools)
	require.Empty(t, topologies[empty.Name].NodePools)
}

func TestNetworkTopologyNodepools_ReturnsNoNodepoolsForUnusedTopology(t *testing.T) {
	t.Parallel()
	client, _, topology := setupTopologyInNewCluster(t)

	require.Empty(t, getTopology(t, client, topology.Id).NodePools)
}

func TestNetworkTopologyNodepools_RemovesDeletedTopologyAndClearsItFromNodepools(t *testing.T) {
	t.Parallel()
	client, clusterID, topology := setupTopologyInNewCluster(t)
	nodepool := createTestNodepool(t, client, clusterID, uniqueName("np-a"), &topology.Id)
	require.Equal(t, topology.Id, nodepool.GetNetworkTopologyId())
	ctx := context.Background()

	resp, err := client.NetworkTopologiesAPI.DeleteNetworkTopology(ctx, topology.Id).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	_, resp, err = client.NetworkTopologiesAPI.GetNetworkTopologyById(ctx, topology.Id).Execute()
	require.Equal(t, http.StatusNotFound, statusOf(t, resp, err))
	require.NotContains(t, listTopologies(t, client, clusterID), topology.Name)

	got, _, err := client.NodePoolsAPI.GetNodepool(ctx, nodepool.Id).Execute()
	require.NoError(t, err)
	require.Empty(t, got.GetNetworkTopologyId())
	require.Empty(t, got.GetNetworkTopologyName())
}

func TestNetworkTopologyNameUniqueness(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("nt-unique"), "3.0.0")
	other := createCluster(t, client, uniqueName("nt-unique-other"), "3.0.0")
	existing := createTestTopology(t, client, cluster.Uuid, uniqueName("nt"))
	ctx := context.Background()

	_, resp, err := client.NetworkTopologiesAPI.CreateNetworkTopology(ctx).
		NetworkTopologyCreateRequest(openapi.NetworkTopologyCreateRequest{Name: existing.Name, Levels: []string{"rack"}, ClusterId: cluster.Uuid}).Execute()
	require.Equal(t, http.StatusConflict, statusOf(t, resp, err))

	createTestTopology(t, client, other.Uuid, existing.Name)

	resp, err = client.NetworkTopologiesAPI.DeleteNetworkTopology(ctx, existing.Id).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	createTestTopology(t, client, cluster.Uuid, existing.Name)
}

func TestNetworkTopologiesAcrossClusters(t *testing.T) {
	t.Parallel()
	client, tenantID := tenantClient(t)
	clusters := make([]*openapi.DisplayedCluster, 3)
	topologies := make([]*openapi.NetworkTopology, 3)
	for i := range clusters {
		clusters[i] = createCluster(t, client, uniqueName("nt-multi"), "3.0.0")
		topologies[i] = createTestTopology(t, client, clusters[i].Uuid, uniqueName("nt"))
	}

	require.EqualValues(t, 3, countTopologies(t, client))
	for i, cluster := range clusters {
		listed := listTopologies(t, client, cluster.Uuid)
		require.Len(t, listed, 1)
		got := listed[topologies[i].Name]
		require.Equal(t, topologies[i].Id, got.Id)
		require.Equal(t, tenantID, got.TenantId)
		require.Equal(t, "Run.ai", got.GetSource())
	}

	resp, err := client.NetworkTopologiesAPI.DeleteNetworkTopology(context.Background(), topologies[1].Id).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	require.EqualValues(t, 2, countTopologies(t, client))
	require.Empty(t, listTopologies(t, client, clusters[1].Uuid))
	require.Len(t, listTopologies(t, client, clusters[0].Uuid), 1)
	require.Len(t, listTopologies(t, client, clusters[2].Uuid), 1)
}

func TestNetworkTopologySync_StoresClusterTopologiesAsReadyWithClusterSource(t *testing.T) {
	t.Parallel()
	add := openapi.NETWORKTOPOLOGYSYNCACTION_ADD
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("nt-sync"), "3.0.0")
	name := uniqueName("nt")

	syncTopologies(t, client, cluster.Uuid, false, clusterTopology(name, &add))

	got := listTopologies(t, client, cluster.Uuid)[name]
	require.Equal(t, "Cluster", got.GetSource())
	require.Equal(t, "Ready", got.GetPhase())
	require.Equal(t, []string{"zone", "rack"}, got.Levels)
}

func TestNetworkTopologySync_RejectsTopologyWithoutSource(t *testing.T) {
	t.Parallel()
	add := openapi.NETWORKTOPOLOGYSYNCACTION_ADD
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("nt-sync"), "3.0.0")
	fields := openapi.NewNetworkTopologySyncFields("", uniqueName("nt"), []string{"rack"})
	fields.SetAction(add)

	resp, err := client.NetworkTopologiesAPI.SyncNetworkTopologies(context.Background(), cluster.Uuid).
		NetworkTopologySyncRequest(openapi.NetworkTopologySyncRequest{NetworkTopologies: []openapi.NetworkTopologySyncFields{*fields}}).Execute()
	require.Equal(t, http.StatusBadRequest, statusOf(t, resp, err))
}

func TestNetworkTopologySync_FullSyncDeletesMissingClusterTopologiesKeepsRunAi(t *testing.T) {
	t.Parallel()
	add := openapi.NETWORKTOPOLOGYSYNCACTION_ADD
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("nt-full"), "3.0.0")
	runai := createTestTopology(t, client, cluster.Uuid, uniqueName("nt-runai"))
	kept, dropped := uniqueName("nt-kept"), uniqueName("nt-dropped")
	syncTopologies(t, client, cluster.Uuid, false, clusterTopology(kept, &add), clusterTopology(dropped, &add))
	require.Len(t, listTopologies(t, client, cluster.Uuid), 3)

	syncTopologies(t, client, cluster.Uuid, true, clusterTopology(kept, &add))

	topologies := listTopologies(t, client, cluster.Uuid)
	require.Len(t, topologies, 2)
	require.Contains(t, topologies, kept)
	require.Contains(t, topologies, runai.Name)
}

func TestNetworkTopologySync_FullSyncWithNoTopologiesDeletesEveryClusterTopology(t *testing.T) {
	t.Parallel()
	add := openapi.NETWORKTOPOLOGYSYNCACTION_ADD
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("nt-full-empty"), "3.0.0")
	runai := createTestTopology(t, client, cluster.Uuid, uniqueName("nt-runai"))
	syncTopologies(t, client, cluster.Uuid, false, clusterTopology(uniqueName("nt-a"), &add), clusterTopology(uniqueName("nt-b"), &add))

	syncTopologies(t, client, cluster.Uuid, true)

	topologies := listTopologies(t, client, cluster.Uuid)
	require.Len(t, topologies, 1)
	require.Contains(t, topologies, runai.Name)
}

func TestNetworkTopologySync_SyncWithoutFullSyncDeletesNothing(t *testing.T) {
	t.Parallel()
	add := openapi.NETWORKTOPOLOGYSYNCACTION_ADD
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("nt-partial"), "3.0.0")
	first, second := uniqueName("nt-a"), uniqueName("nt-b")
	syncTopologies(t, client, cluster.Uuid, false, clusterTopology(first, &add))

	syncTopologies(t, client, cluster.Uuid, false, clusterTopology(second, &add))
	syncTopologies(t, client, cluster.Uuid, false)

	topologies := listTopologies(t, client, cluster.Uuid)
	require.Len(t, topologies, 2)
	require.Contains(t, topologies, first)
	require.Contains(t, topologies, second)
}

func TestNetworkTopologySync_DeletingFromOneClusterKeepsSameNamedTopologyInAnother(t *testing.T) {
	t.Parallel()
	add := openapi.NETWORKTOPOLOGYSYNCACTION_ADD
	del := openapi.NETWORKTOPOLOGYSYNCACTION_DELETE
	client, _ := tenantClient(t)
	cluster1 := createCluster(t, client, uniqueName("nt-iso-1"), "3.0.0")
	cluster2 := createCluster(t, client, uniqueName("nt-iso-2"), "3.0.0")
	shared, only1, only2 := uniqueName("nt-shared"), uniqueName("nt-one"), uniqueName("nt-two")
	syncTopologies(t, client, cluster1.Uuid, false, clusterTopology(shared, &add), clusterTopology(only1, &add))
	syncTopologies(t, client, cluster2.Uuid, false, clusterTopology(shared, &add), clusterTopology(only2, &add))

	syncTopologies(t, client, cluster1.Uuid, true, clusterTopology(only1, &add))
	require.Len(t, listTopologies(t, client, cluster1.Uuid), 1)
	cluster2Topologies := listTopologies(t, client, cluster2.Uuid)
	require.Len(t, cluster2Topologies, 2)
	require.Contains(t, cluster2Topologies, shared)

	syncTopologies(t, client, cluster1.Uuid, false, clusterTopology(only1, &del))
	require.Empty(t, listTopologies(t, client, cluster1.Uuid))
	require.Len(t, listTopologies(t, client, cluster2.Uuid), 2)
}
