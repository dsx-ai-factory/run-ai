/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var nextTenantID atomic.Int32

func init() { nextTenantID.Store(1000) }

func tenantClient(t *testing.T) (*openapi.APIClient, int32) {
	t.Helper()
	tenantID := nextTenantID.Add(1)
	cfg := &openapi.Configuration{
		Servers:       openapi.ServerConfigurations{{URL: hostURL}},
		DefaultHeader: map[string]string{},
	}
	cfg.AddDefaultHeader("X-Runai-Tenant-Id", fmt.Sprintf("%d", tenantID))
	cfg.AddDefaultHeader("X-Runai-Subject-Id", "integration-test-user")
	cfg.AddDefaultHeader("X-Runai-Subject-Type", "user")
	return openapi.NewAPIClient(cfg), tenantID
}

func uniqueName(prefix string) string {
	return fmt.Sprintf("%s-%s", prefix, uuid.NewString()[:8])
}

func createCluster(t *testing.T, client *openapi.APIClient, name, version string) *openapi.DisplayedCluster {
	t.Helper()
	req := openapi.ClusterCreationRequest{Name: name, Version: &version}
	cluster, resp, err := client.ClustersAPI.CreateCluster(context.Background()).ClusterCreationRequest(req).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	t.Cleanup(func() {
		_, resp, err := client.ClustersAPI.DeleteCluster(context.Background(), cluster.Uuid).Execute()
		if err != nil && (resp == nil || resp.StatusCode != http.StatusNotFound) {
			t.Errorf("delete cluster %s during cleanup: %v", cluster.Uuid, err)
		}
	})
	return cluster
}

func cleanupResult(t *testing.T, what string, resp *http.Response, err error, tolerated ...int) {
	t.Helper()
	if err == nil {
		return
	}
	if resp != nil {
		for _, code := range tolerated {
			if resp.StatusCode == code {
				return
			}
		}
	}
	t.Errorf("delete %s during cleanup: %v", what, err)
}

func createTestNodepool(t *testing.T, client *openapi.APIClient, clusterID, name string, topologyID *string) *openapi.Nodepool {
	t.Helper()
	fields := openapi.NewNodepoolCreateFields(name, "pool", name, clusterID)
	if topologyID != nil {
		fields.SetNetworkTopologyId(*topologyID)
	}
	nodepool, resp, err := client.NodePoolsAPI.CreateNodepool(context.Background()).NodepoolCreateFields(*fields).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	t.Cleanup(func() {
		_, resp, err := client.NodePoolsAPI.DeleteNodepool(context.Background(), nodepool.Id).Execute()
		cleanupResult(t, "nodepool "+nodepool.Id, resp, err, http.StatusBadRequest, http.StatusNotFound)
	})
	return nodepool
}

func syncPoolPhases(t *testing.T, client *openapi.APIClient, clusterID string, deleteMissing bool, phases map[string]openapi.NodepoolPhase) {
	t.Helper()
	request := openapi.SyncNodepoolsStatusRequest{Nodepools: []openapi.NodepoolSyncFields{}}
	request.SetDeleteMissing(deleteMissing)
	for name, phase := range phases {
		request.Nodepools = append(request.Nodepools, openapi.NodepoolSyncFields{
			Name:   name,
			Phase:  phase.Ptr(),
			Status: &openapi.NodepoolSyncFieldsStatus{Nodes: []string{}},
		})
	}
	resp, err := client.NodePoolsAPI.SyncNodepoolsStatus(context.Background(), clusterID).SyncNodepoolsStatusRequest(request).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
}

func putTestNode(t *testing.T, client *openapi.APIClient, clusterID, nodeName, nodepoolName string, gpu *openapi.GpuInfo, labels map[string]string) {
	t.Helper()
	info := openapi.NewNodeInfo("Ready", nodepoolName, time.Now().UTC())
	if gpu != nil {
		info.SetGpuInfo(*gpu)
	}
	if labels != nil {
		info.SetLabels(labels)
	}
	resp, err := client.NodesAPI.UpsertNode(context.Background(), clusterID, nodeName).NodeInfo(*info).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	t.Cleanup(func() {
		resp, err := client.NodesAPI.DeleteNode(context.Background(), clusterID, nodeName).Execute()
		cleanupResult(t, "node "+nodeName, resp, err, http.StatusNotFound)
	})
}

func createTestTopology(t *testing.T, client *openapi.APIClient, clusterID, name string) *openapi.NetworkTopology {
	t.Helper()
	request := openapi.NetworkTopologyCreateRequest{Name: name, Levels: []string{"rack", "host"}, ClusterId: clusterID}
	topology, resp, err := client.NetworkTopologiesAPI.CreateNetworkTopology(context.Background()).NetworkTopologyCreateRequest(request).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	t.Cleanup(func() {
		resp, err := client.NetworkTopologiesAPI.DeleteNetworkTopology(context.Background(), topology.Id).Execute()
		cleanupResult(t, "network topology "+topology.Id, resp, err, http.StatusNotFound)
	})
	return topology
}

func clusterFilter(clusterID string) []string {
	return []string{"clusterId==" + clusterID}
}
