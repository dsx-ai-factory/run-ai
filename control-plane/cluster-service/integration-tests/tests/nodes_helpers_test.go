/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"testing"
	"time"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/stretchr/testify/require"
)

const nodeClusterVersion = "2.16"

func nodeCluster(t *testing.T, client *openapi.APIClient) string {
	t.Helper()
	return nodeClusterWithVersion(t, client, nodeClusterVersion)
}

func nodeClusterWithVersion(t *testing.T, client *openapi.APIClient, version string) string {
	t.Helper()
	cluster := createCluster(t, client, uniqueName("nodes"), version)
	t.Cleanup(func() {
		resp, err := client.NodesAPI.SyncNodes(context.Background(), cluster.Uuid).
			NodesSyncRequest(openapi.NodesSyncRequest{NodesForSync: []openapi.NodeForSync{}}).Execute()
		if err != nil {
			t.Errorf("delete nodes of cluster %s during cleanup: %v (response %v)", cluster.Uuid, err, resp)
		}
	})
	return cluster.Uuid
}

func nodeMgmtClient(t *testing.T) *openapi.APIClient {
	t.Helper()
	cfg := &openapi.Configuration{
		Servers:       openapi.ServerConfigurations{{URL: hostURL}},
		DefaultHeader: map[string]string{},
	}
	cfg.AddDefaultHeader("X-Runai-Tenant-Id", fmt.Sprintf("%d", nextTenantID.Add(1)))
	cfg.AddDefaultHeader("X-Runai-Is-Management-Tenant", "true")
	cfg.AddDefaultHeader("X-Runai-Subject-Id", "integration-test-admin")
	cfg.AddDefaultHeader("X-Runai-Subject-Type", "user")
	return openapi.NewAPIClient(cfg)
}

func nodeInfo(pool, status string, labels map[string]string) openapi.NodeInfo {
	info := openapi.NodeInfo{Status: status, NodePool: pool, CreatedAt: time.Now().UTC()}
	if labels != nil {
		info.Labels = &labels
	}
	return info
}

func nodeWithGpu(info openapi.NodeInfo, gpuType string, gpuCount int32) openapi.NodeInfo {
	info.GpuInfo = *openapi.NewNullableGpuInfo(&openapi.GpuInfo{GpuType: gpuType, GpuCount: gpuCount})
	return info
}

func nodeForSync(name string, info openapi.NodeInfo) openapi.NodeForSync {
	return openapi.NodeForSync{Name: name, NodeInfo: info}
}

func nodeSync(t *testing.T, client *openapi.APIClient, clusterID string, nodes ...openapi.NodeForSync) {
	t.Helper()
	if nodes == nil {
		nodes = []openapi.NodeForSync{}
	}
	resp, err := client.NodesAPI.SyncNodes(context.Background(), clusterID).
		NodesSyncRequest(openapi.NodesSyncRequest{NodesForSync: nodes}).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
}

func nodeUpsert(t *testing.T, client *openapi.APIClient, clusterID, name string, info openapi.NodeInfo) {
	t.Helper()
	resp, err := client.NodesAPI.UpsertNode(context.Background(), clusterID, name).NodeInfo(info).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
}

func nodeLabelKeys(t *testing.T, req openapi.ApiGetNodeLabelKeysRequest) []string {
	t.Helper()
	keys, resp, err := req.Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.NotNil(t, keys)
	return keys
}

func nodeLabelValues(t *testing.T, req openapi.ApiGetNodeLabelValuesRequest) []string {
	t.Helper()
	values, resp, err := req.Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.NotNil(t, values)
	return values
}

func nodeList(t *testing.T, req openapi.ApiGetTenantNodesRequest) []openapi.Node {
	t.Helper()
	nodes, resp, err := req.Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return nodes.Nodes
}

func nodeNames(nodes []openapi.Node) []string {
	names := make([]string, 0, len(nodes))
	for _, node := range nodes {
		names = append(names, node.Name)
	}
	return names
}

func nodeClusterNodes(t *testing.T, client *openapi.APIClient, clusterID string) map[string]openapi.Node {
	t.Helper()
	nodes := nodeList(t, client.NodesAPI.GetTenantNodes(context.Background()).FilterBy([]string{"clusterUuid==" + clusterID}).Limit(500))
	byName := make(map[string]openapi.Node, len(nodes))
	for _, node := range nodes {
		byName[node.Name] = node
	}
	return byName
}

func nodeID(t *testing.T, client *openapi.APIClient, clusterID, name string) string {
	t.Helper()
	node, found := nodeClusterNodes(t, client, clusterID)[name]
	require.True(t, found, "node %s not found in cluster %s", name, clusterID)
	require.NotNil(t, node.Id)
	return *node.Id
}

func nodeTelemetry(t *testing.T, req openapi.ApiGetNodeTelemetryRequest) map[string]string {
	t.Helper()
	telemetry, resp, err := req.Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	byGroups := make(map[string]string, len(telemetry.Values))
	for _, value := range telemetry.Values {
		groups := make([]string, 0, len(value.Groups))
		for _, group := range value.Groups {
			groups = append(groups, group.Key+"="+group.Value)
		}
		sort.Strings(groups)
		key := fmt.Sprint(groups)
		require.NotContains(t, byGroups, key)
		byGroups[key] = value.Value
	}
	return byGroups
}

func nodeTelemetryKey(groups ...string) string {
	sorted := append([]string{}, groups...)
	sort.Strings(sorted)
	return fmt.Sprint(sorted)
}

func clusterNodeLabels(t *testing.T, client *openapi.APIClient, clusterID string) map[string][]string {
	t.Helper()
	labels := map[string][]string{}
	for _, key := range nodeLabelKeys(t, client.NodesAPI.GetNodeLabelKeys(context.Background(), clusterID)) {
		labels[key] = nodeLabelValues(t, client.NodesAPI.GetNodeLabelValues(context.Background(), clusterID).Key(key))
	}
	return labels
}
