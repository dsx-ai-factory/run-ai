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

type nodeTelemetryFixture struct {
	client   *openapi.APIClient
	cluster1 string
	cluster2 string
	cluster3 string
}

func TestNodeTelemetryFromDatabase_ReadyGpuNodes(t *testing.T) {
	t.Parallel()
	f := nodeTelemetrySetup(t)
	assertNodeTelemetry(t, f.readyNodes(), map[string]string{nodeTelemetryKey(): "3"})
}

func TestNodeTelemetryFromDatabase_TotalGpuNodes(t *testing.T) {
	t.Parallel()
	f := nodeTelemetrySetup(t)
	assertNodeTelemetry(t, f.telemetry(openapi.NODETELEMETRYTYPE_TOTAL_GPU_NODES), map[string]string{nodeTelemetryKey(): "4"})
}

func TestNodeTelemetryFromDatabase_ReadyGpus(t *testing.T) {
	t.Parallel()
	f := nodeTelemetrySetup(t)
	assertNodeTelemetry(t, f.telemetry(openapi.NODETELEMETRYTYPE_READY_GPUS), map[string]string{nodeTelemetryKey(): "5"})
}

func TestNodeTelemetryFromDatabase_TotalGpus(t *testing.T) {
	t.Parallel()
	f := nodeTelemetrySetup(t)
	assertNodeTelemetry(t, f.telemetry(openapi.NODETELEMETRYTYPE_TOTAL_GPUS), map[string]string{nodeTelemetryKey(): "6"})
}

func TestNodeTelemetryFromDatabase_ReadyGpuNodesOfClusterByNodePool(t *testing.T) {
	t.Parallel()
	f := nodeTelemetrySetup(t)
	assertNodeTelemetry(t, f.readyNodes().ClusterId(f.cluster1).GroupBy([]string{"Nodepool"}),
		map[string]string{nodeTelemetryKey("Nodepool=default"): "1", nodeTelemetryKey("Nodepool=pool2"): "1"})
}

func TestNodeTelemetryFromDatabase_ReadyGpuNodesByNodePoolAndCluster(t *testing.T) {
	t.Parallel()
	f := nodeTelemetrySetup(t)
	assertNodeTelemetry(t, f.readyNodes().GroupBy([]string{"Nodepool", "ClusterId"}), map[string]string{
		nodeTelemetryKey("Nodepool=default", "ClusterId="+f.cluster1): "1",
		nodeTelemetryKey("Nodepool=pool2", "ClusterId="+f.cluster1):   "1",
		nodeTelemetryKey("Nodepool=pool3", "ClusterId="+f.cluster2):   "1",
	})
}

func TestNodeTelemetryFromDatabase_ReadyGpuNodesByNode(t *testing.T) {
	t.Parallel()
	f := nodeTelemetrySetup(t)
	assertNodeTelemetry(t, f.readyNodes().GroupBy([]string{"Node"}),
		map[string]string{nodeTelemetryKey("Node=node2"): "1", nodeTelemetryKey("Node=node4"): "1", nodeTelemetryKey("Node=node5"): "1"})
}

func TestNodeTelemetryFromDatabase_ReadyGpuNodesOfClusterByNodeAndNodePool(t *testing.T) {
	t.Parallel()
	f := nodeTelemetrySetup(t)
	assertNodeTelemetry(t, f.readyNodes().ClusterId(f.cluster1).GroupBy([]string{"Node", "Nodepool"}), map[string]string{
		nodeTelemetryKey("Node=node2", "Nodepool=default"): "1",
		nodeTelemetryKey("Node=node4", "Nodepool=pool2"):   "1",
	})
}

func TestNodeTelemetryFromDatabase_ReadyGpuNodesOfClusterWithoutNodes(t *testing.T) {
	t.Parallel()
	f := nodeTelemetrySetup(t)
	assertNodeTelemetry(t, f.readyNodes().ClusterId(f.cluster3), map[string]string{nodeTelemetryKey(): "0"})
}

func TestNodeTelemetryFromDatabase_ReadyGpusOfNodePool(t *testing.T) {
	t.Parallel()
	f := nodeTelemetrySetup(t)
	assertNodeTelemetry(t, f.telemetry(openapi.NODETELEMETRYTYPE_READY_GPUS).ClusterId(f.cluster1).NodepoolName("default"),
		map[string]string{nodeTelemetryKey(): "1"})
}

func TestNodeTelemetryFromDatabase_TotalGpusOfNodePool(t *testing.T) {
	t.Parallel()
	f := nodeTelemetrySetup(t)
	assertNodeTelemetry(t, f.telemetry(openapi.NODETELEMETRYTYPE_TOTAL_GPUS).ClusterId(f.cluster1).NodepoolName("default"),
		map[string]string{nodeTelemetryKey(): "2"})
}

func TestNodeTelemetryFromDatabase_TotalGpusByCluster(t *testing.T) {
	t.Parallel()
	f := nodeTelemetrySetup(t)
	assertNodeTelemetry(t, f.telemetry(openapi.NODETELEMETRYTYPE_TOTAL_GPUS).GroupBy([]string{"ClusterId"}),
		map[string]string{nodeTelemetryKey("ClusterId=" + f.cluster1): "3", nodeTelemetryKey("ClusterId=" + f.cluster2): "3"})
}

func TestNodeTelemetryFromDatabase_RejectsNodePoolFilterWithoutCluster(t *testing.T) {
	t.Parallel()
	f := nodeTelemetrySetup(t)
	_, resp, err := f.readyNodes().NodepoolName("default").Execute()
	require.Equal(t, http.StatusBadRequest, statusOf(t, resp, err))
}

func TestNodeTelemetryFromDatabase_IgnoresAnotherTenantsNodes(t *testing.T) {
	t.Parallel()
	f := nodeTelemetrySetup(t)
	otherTenant, _ := tenantClient(t)
	otherCluster := nodeCluster(t, otherTenant)
	nodeSync(t, otherTenant, otherCluster, nodeForSync("other", nodeWithGpu(nodeInfo("default", "Ready", nil), "A100", 8)))

	readyGpus := otherTenant.NodesAPI.GetNodeTelemetry(context.Background()).TelemetryType(openapi.NODETELEMETRYTYPE_READY_GPUS)
	require.Equal(t, map[string]string{nodeTelemetryKey(): "8"}, nodeTelemetry(t, readyGpus))

	_, resp, err := readyGpus.ClusterId(f.cluster1).Execute()
	require.Equal(t, http.StatusBadRequest, statusOf(t, resp, err))
}

func TestNodeTelemetryFromDatabase_ManagementTenantSeesTenantCluster(t *testing.T) {
	t.Parallel()
	f := nodeTelemetrySetup(t)
	mgmt := nodeMgmtClient(t)
	ready := mgmt.NodesAPI.GetNodeTelemetry(context.Background()).TelemetryType(openapi.NODETELEMETRYTYPE_READY_GPU_NODES)

	require.Equal(t, map[string]string{nodeTelemetryKey(): "2"}, nodeTelemetry(t, ready.ClusterId(f.cluster1)))
	require.Equal(t, map[string]string{nodeTelemetryKey("ClusterId=" + f.cluster2): "1"}, nodeTelemetry(t, ready.ClusterId(f.cluster2).GroupBy([]string{"ClusterId"})))
}

func TestNodeTelemetryIgnoresClustersWithoutVersion(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	clusterID := nodeCluster(t, client)
	nodeSync(t, client, clusterID, nodeForSync("node1", nodeWithGpu(nodeInfo("default", "Ready", nil), "A100", 2)))

	unversioned, resp, err := client.ClustersAPI.CreateCluster(context.Background()).
		ClusterCreationRequest(openapi.ClusterCreationRequest{Name: uniqueName("no-version")}).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	t.Cleanup(func() {
		_, resp, err := client.ClustersAPI.DeleteCluster(context.Background(), unversioned.Uuid).Execute()
		if err != nil && (resp == nil || resp.StatusCode != http.StatusNotFound) {
			t.Errorf("delete cluster %s during cleanup: %v", unversioned.Uuid, err)
		}
	})
	require.Empty(t, unversioned.GetVersion())

	got := nodeTelemetry(t, client.NodesAPI.GetNodeTelemetry(context.Background()).TelemetryType(openapi.NODETELEMETRYTYPE_READY_GPU_NODES))
	require.Equal(t, map[string]string{nodeTelemetryKey(): "1"}, got)
}

func TestNodeTelemetryRejectsDatabaseOnlyTypeForOldClusters(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	clusterID := nodeClusterWithVersion(t, client, "2.14")

	_, resp, err := client.NodesAPI.GetNodeTelemetry(context.Background()).
		TelemetryType(openapi.NODETELEMETRYTYPE_READY_GPU_NODES).ClusterId(clusterID).Execute()
	require.Equal(t, http.StatusBadRequest, statusOf(t, resp, err))
}

func nodeTelemetrySetup(t *testing.T) nodeTelemetryFixture {
	t.Helper()
	client, _ := tenantClient(t)
	f := nodeTelemetryFixture{
		client:   client,
		cluster1: nodeClusterWithVersion(t, client, "2.16"),
		cluster2: nodeClusterWithVersion(t, client, "0.0.0-1001030.master-982a2c2"),
		cluster3: nodeClusterWithVersion(t, client, "2.15.1"),
	}
	nodeSync(t, client, f.cluster1,
		nodeForSync("node1", nodeWithGpu(nodeInfo("default", "Ready", nil), "A100", 0)),
		nodeForSync("node2", nodeWithGpu(nodeInfo("default", "Ready", nil), "A100", 1)),
		nodeForSync("node3", nodeWithGpu(nodeInfo("default", "NotReady", nil), "A100", 1)),
		nodeForSync("node4", nodeWithGpu(nodeInfo("pool2", "Ready", nil), "A100", 1)),
	)
	nodeSync(t, client, f.cluster2, nodeForSync("node5", nodeWithGpu(nodeInfo("pool3", "Ready", nil), "H100", 3)))
	return f
}

func (f nodeTelemetryFixture) telemetry(telemetryType openapi.NodeTelemetryType) openapi.ApiGetNodeTelemetryRequest {
	return f.client.NodesAPI.GetNodeTelemetry(context.Background()).TelemetryType(telemetryType)
}

func (f nodeTelemetryFixture) readyNodes() openapi.ApiGetNodeTelemetryRequest {
	return f.telemetry(openapi.NODETELEMETRYTYPE_READY_GPU_NODES)
}

func assertNodeTelemetry(t *testing.T, req openapi.ApiGetNodeTelemetryRequest, want map[string]string) {
	t.Helper()
	require.Equal(t, want, nodeTelemetry(t, req))
}
