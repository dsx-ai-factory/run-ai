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

const nodeGiB = int64(1024 * 1024 * 1024)

func nodeNumaSetup(t *testing.T) (*openapi.APIClient, string, map[string]string) {
	t.Helper()
	client, _ := tenantClient(t)
	clusterID := nodeCluster(t, client)
	policy := openapi.TOPOLOGYMANAGERPOLICY_RESTRICTED
	ids := map[string]string{}
	for _, name := range []string{"node-a", "node-b", "node-c"} {
		info := nodeInfo("default", "Ready", nil)
		info.Numa = *openapi.NewNullableNumaInfo(&openapi.NumaInfo{TopologyManagerPolicy: *openapi.NewNullableTopologyManagerPolicy(&policy)})
		nodeUpsert(t, client, clusterID, name, info)
		ids[name] = nodeID(t, client, clusterID, name)
	}
	return client, clusterID, ids
}

func nodeNumaDetails(name string, cpu float64, memory int64, gpus int32) openapi.NumaNodeDetails {
	return openapi.NumaNodeDetails{
		Name:                    name,
		TotalCpuCores:           cpu,
		AllocatedCpuCores:       1,
		TotalCpuMemoryBytes:     memory,
		AllocatedCpuMemoryBytes: 1024,
		TotalGpus:               gpus,
		AllocatedGpus:           0,
	}
}

func nodeNumaSync(client *openapi.APIClient, clusterID string, request openapi.NumaNodesSyncRequest) (*http.Response, error) {
	return client.NodesAPI.SyncNumaNodes(context.Background(), clusterID).NumaNodesSyncRequest(request).Execute()
}

func nodeNumaSyncOne(t *testing.T, client *openapi.APIClient, clusterID, nodeName string, numaNodes ...openapi.NumaNodeDetails) {
	t.Helper()
	if numaNodes == nil {
		numaNodes = []openapi.NumaNodeDetails{}
	}
	resp, err := nodeNumaSync(client, clusterID, openapi.NumaNodesSyncRequest{Nodes: []openapi.NodeNumaForSync{{Name: nodeName, NumaNodes: numaNodes}}})
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
}

func nodeNuma(t *testing.T, client *openapi.APIClient, nodeID string) *openapi.NumaInfoExtended {
	t.Helper()
	node, resp, err := client.NodesAPI.GetNode(context.Background(), nodeID).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.NotNil(t, node.Numa)
	return node.Numa
}

func nodeNumaNames(numa *openapi.NumaInfoExtended) []string {
	names := make([]string, 0, len(numa.Nodes))
	for _, numaNode := range numa.Nodes {
		names = append(names, numaNode.Name)
	}
	return names
}

func TestNodeNumaSyncReturnsDetails(t *testing.T) {
	t.Parallel()
	client, clusterID, ids := nodeNumaSetup(t)
	nodeNumaSyncOne(t, client, clusterID, "node-a", nodeNumaDetails("node-0", 24.5, 64*nodeGiB, 4), nodeNumaDetails("node-1", 24.5, 64*nodeGiB, 2))

	numa := nodeNuma(t, client, ids["node-a"])
	require.Equal(t, openapi.TOPOLOGYMANAGERPOLICY_RESTRICTED, *numa.TopologyManagerPolicy.Get())
	require.Equal(t, []string{"node-0", "node-1"}, nodeNumaNames(numa))
	require.Equal(t, 24.5, numa.Nodes[0].TotalCpuCores)
	require.Equal(t, 64*nodeGiB, numa.Nodes[0].TotalCpuMemoryBytes)
	require.EqualValues(t, 4, numa.Nodes[0].TotalGpus)
	require.EqualValues(t, 2, numa.Nodes[1].TotalGpus)
}

func TestNodeNumaNeverSynced(t *testing.T) {
	t.Parallel()
	client, _, ids := nodeNumaSetup(t)

	numa := nodeNuma(t, client, ids["node-a"])
	require.Equal(t, openapi.TOPOLOGYMANAGERPOLICY_RESTRICTED, *numa.TopologyManagerPolicy.Get())
	require.Empty(t, numa.Nodes)
}

func TestNodeNumaSnapshotReplacesPreviousSnapshot(t *testing.T) {
	t.Parallel()
	client, clusterID, ids := nodeNumaSetup(t)

	nodeNumaSyncOne(t, client, clusterID, "node-a", nodeNumaDetails("kept", 8, 16*nodeGiB, 1), nodeNumaDetails("stale", 4, 8*nodeGiB, 0))
	require.Equal(t, []string{"kept", "stale"}, nodeNumaNames(nodeNuma(t, client, ids["node-a"])))

	nodeNumaSyncOne(t, client, clusterID, "node-a", nodeNumaDetails("kept", 12, 32*nodeGiB, 2), nodeNumaDetails("new", 6, 8*nodeGiB, 0))
	numa := nodeNuma(t, client, ids["node-a"])
	require.Equal(t, []string{"kept", "new"}, nodeNumaNames(numa))
	require.Equal(t, 12.0, numa.Nodes[0].TotalCpuCores)
	require.Equal(t, 32*nodeGiB, numa.Nodes[0].TotalCpuMemoryBytes)
	require.EqualValues(t, 2, numa.Nodes[0].TotalGpus)

	nodeNumaSyncOne(t, client, clusterID, "node-a")
	require.Empty(t, nodeNuma(t, client, ids["node-a"]).Nodes)
}

func TestNodeNumaSyncKeepsSuccessfulNodesWhenOneFails(t *testing.T) {
	t.Parallel()
	client, clusterID, ids := nodeNumaSetup(t)

	resp, err := nodeNumaSync(client, clusterID, openapi.NumaNodesSyncRequest{Nodes: []openapi.NodeNumaForSync{
		{Name: "node-b", NumaNodes: []openapi.NumaNodeDetails{nodeNumaDetails("node-0", 8, 16*nodeGiB, 1)}},
		{Name: "missing-node", NumaNodes: []openapi.NumaNodeDetails{}},
	}})
	require.Equal(t, http.StatusInternalServerError, statusOf(t, resp, err))

	require.Equal(t, []string{"node-0"}, nodeNumaNames(nodeNuma(t, client, ids["node-b"])))
}

func TestNodeNumaSyncRejectsInvertedRange(t *testing.T) {
	t.Parallel()
	client, clusterID, ids := nodeNumaSetup(t)
	deleteMissing, from, to := true, "node-z", "node-a"

	resp, err := nodeNumaSync(client, clusterID, openapi.NumaNodesSyncRequest{
		Nodes:         []openapi.NodeNumaForSync{{Name: "node-c", NumaNodes: []openapi.NumaNodeDetails{nodeNumaDetails("not-synced", 8, 16*nodeGiB, 1)}}},
		DeleteMissing: &deleteMissing,
		From:          &from,
		To:            &to,
	})
	require.Equal(t, http.StatusBadRequest, statusOf(t, resp, err))

	require.Empty(t, nodeNuma(t, client, ids["node-c"]).Nodes)
}

func TestNodeNumaFullSyncDeletesMissingNodesInRange(t *testing.T) {
	t.Parallel()
	client, clusterID, ids := nodeNumaSetup(t)
	for _, name := range []string{"node-a", "node-b", "node-c"} {
		nodeNumaSyncOne(t, client, clusterID, name, nodeNumaDetails("node-0", 4, 8*nodeGiB, 0))
	}
	deleteMissing, from, to := true, "node-a", "node-b"

	resp, err := nodeNumaSync(client, clusterID, openapi.NumaNodesSyncRequest{
		Nodes:         []openapi.NodeNumaForSync{{Name: "node-b", NumaNodes: []openapi.NumaNodeDetails{nodeNumaDetails("new-node-0", 6, 8*nodeGiB, 0)}}},
		DeleteMissing: &deleteMissing,
		From:          &from,
		To:            &to,
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	require.Empty(t, nodeNuma(t, client, ids["node-a"]).Nodes)
	require.Equal(t, []string{"new-node-0"}, nodeNumaNames(nodeNuma(t, client, ids["node-b"])))
	require.Equal(t, []string{"node-0"}, nodeNumaNames(nodeNuma(t, client, ids["node-c"])))
}

func TestNodeNumaTenantIsolation(t *testing.T) {
	t.Parallel()
	client, clusterID, ids := nodeNumaSetup(t)
	nodeNumaSyncOne(t, client, clusterID, "node-a", nodeNumaDetails("node-0", 4, 8*nodeGiB, 0))
	otherTenant, _ := tenantClient(t)

	resp, err := nodeNumaSync(otherTenant, clusterID, openapi.NumaNodesSyncRequest{Nodes: []openapi.NodeNumaForSync{{Name: "node-a", NumaNodes: []openapi.NumaNodeDetails{}}}})
	require.Equal(t, http.StatusInternalServerError, statusOf(t, resp, err))

	require.Equal(t, []string{"node-0"}, nodeNumaNames(nodeNuma(t, client, ids["node-a"])))
}
