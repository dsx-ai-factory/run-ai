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

const unknownClusterUUID = "3f2b1c9e-0000-4000-8000-000000000000"

func statusOf(t *testing.T, resp *http.Response, err error) int {
	t.Helper()
	require.Error(t, err)
	require.NotNil(t, resp)
	return resp.StatusCode
}

func TestClusterNotFound(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	ctx := context.Background()

	_, resp, err := client.ClustersAPI.GetClusterByUuid(ctx, unknownClusterUUID).Execute()
	require.Equal(t, http.StatusNotFound, statusOf(t, resp, err))

	_, resp, err = client.ClustersAPI.DeleteCluster(ctx, unknownClusterUUID).Execute()
	require.Equal(t, http.StatusNotFound, statusOf(t, resp, err))

	resp, err = client.ClustersAPI.UpdateClusterInfo(ctx, unknownClusterUUID).
		ClusterInfoSyncRequest(openapi.ClusterInfoSyncRequest{Domain: "d", Version: "v"}).Execute()
	require.Equal(t, http.StatusNotFound, statusOf(t, resp, err))
}

func TestMalformedClusterUUID(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	ctx := context.Background()

	_, resp, err := client.ClustersAPI.GetClusterByUuid(ctx, "not-a-uuid").Execute()
	require.Equal(t, http.StatusBadRequest, statusOf(t, resp, err))

	resp, err = client.ClustersAPI.UpdateCluster(ctx, "not-a-uuid").
		ClusterUpdateRequest(openapi.ClusterUpdateRequest{Name: "renamed"}).Execute()
	require.Equal(t, http.StatusBadRequest, statusOf(t, resp, err))
}

func TestCreateClusterDuplicateName(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	existing := createCluster(t, client, uniqueName("dup"), "1.0.0")

	_, resp, err := client.ClustersAPI.CreateCluster(context.Background()).
		ClusterCreationRequest(openapi.ClusterCreationRequest{Name: existing.Name}).Execute()
	require.Equal(t, http.StatusConflict, statusOf(t, resp, err))

	otherClient, _ := tenantClient(t)
	createCluster(t, otherClient, existing.Name, "1.0.0")
}

func TestRenameClusterToTakenName(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	taken := createCluster(t, client, uniqueName("taken"), "1.0.0")
	other := createCluster(t, client, uniqueName("other"), "1.0.0")

	resp, err := client.ClustersAPI.UpdateCluster(context.Background(), other.Uuid).
		ClusterUpdateRequest(openapi.ClusterUpdateRequest{Name: taken.Name}).Execute()
	require.Equal(t, http.StatusConflict, statusOf(t, resp, err))
}

func TestRequestWithoutIdentityIsForbidden(t *testing.T) {
	t.Parallel()
	bare := openapi.NewAPIClient(&openapi.Configuration{Servers: openapi.ServerConfigurations{{URL: hostURL}}})
	ctx := context.Background()

	_, resp, err := bare.ClustersAPI.GetClusters(ctx).Execute()
	require.Equal(t, http.StatusForbidden, statusOf(t, resp, err))

	_, resp, err = bare.ClustersAPI.CreateCluster(ctx).
		ClusterCreationRequest(openapi.ClusterCreationRequest{Name: uniqueName("anon")}).Execute()
	require.Equal(t, http.StatusForbidden, statusOf(t, resp, err))
}

func TestClusterTenantIsolation(t *testing.T) {
	t.Parallel()
	owner, _ := tenantClient(t)
	intruder, _ := tenantClient(t)
	ctx := context.Background()
	cluster := createCluster(t, owner, uniqueName("isolated"), "1.0.0")

	_, resp, err := intruder.ClustersAPI.GetClusterByUuid(ctx, cluster.Uuid).Execute()
	require.Equal(t, http.StatusNotFound, statusOf(t, resp, err))

	_, resp, err = intruder.ClustersAPI.DeleteCluster(ctx, cluster.Uuid).Execute()
	require.Equal(t, http.StatusNotFound, statusOf(t, resp, err))

	clusters, _, err := intruder.ClustersAPI.GetClusters(ctx).Execute()
	require.NoError(t, err)
	require.Empty(t, clusters)

	resp, err = intruder.ClustersAPI.UpdateCluster(ctx, cluster.Uuid).
		ClusterUpdateRequest(openapi.ClusterUpdateRequest{Name: "taken-over"}).Execute()
	if err != nil {
		require.NotNil(t, resp, "update failed before reaching the service: %v", err)
		require.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, resp.StatusCode)
	}
	got, _, err := owner.ClustersAPI.GetClusterByUuid(ctx, cluster.Uuid).Execute()
	require.NoError(t, err)
	require.Equal(t, cluster.Name, got.Name)
}

func TestGetClustersCount(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	createCluster(t, client, uniqueName("count-a"), "1.0.0")
	createCluster(t, client, uniqueName("count-b"), "1.0.0")

	counts, resp, err := client.ClustersAPI.GetClustersCount(context.Background()).GroupBy("subdomain").Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var total int32
	for _, c := range counts {
		total += c.Count
	}
	require.EqualValues(t, 2, total)
}

func TestGetClustersMinimalData(t *testing.T) {
	t.Parallel()
	client, tenantID := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("minimal"), "1.0.0")
	ctx := context.Background()

	list, resp, err := client.ClustersAPI.GetClustersMinimalData(ctx).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Len(t, list.Clusters, 1)
	require.Equal(t, cluster.Uuid, list.Clusters[0].Uuid)
	require.Equal(t, cluster.Name, list.Clusters[0].Name)
	require.Equal(t, tenantID, list.Clusters[0].TenantId)

	one, resp, err := client.ClustersAPI.GetClusterMinimalDataById(ctx, cluster.Uuid).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, cluster.Name, one.Name)
}
