/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"context"
	"net/http"
	"testing"
	"time"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/stretchr/testify/require"
)

func TestCreateClusterWithNameOfDeletedCluster(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	deleted := createCluster(t, client, uniqueName("reused"), "1.0.0")

	_, resp, err := client.ClustersAPI.DeleteCluster(context.Background(), deleted.Uuid).Execute()
	require.NoError(t, err)
	require.Contains(t, []int{http.StatusNoContent, http.StatusAccepted}, resp.StatusCode)

	recreated := createCluster(t, client, deleted.Name, "1.0.0")
	require.NotEqual(t, deleted.Uuid, recreated.Uuid)
}

func createClustersForNameFilter(t *testing.T) (*openapi.APIClient, *openapi.DisplayedCluster) {
	t.Helper()
	client, _ := tenantClient(t)
	createCluster(t, client, uniqueName("by-name-a"), "1.0.0")
	wanted := createCluster(t, client, uniqueName("by-name-b"), "2.0.0")
	return client, wanted
}

func TestGetClustersMinimalDataByName_ReturnsOnlyClusterWithThatName(t *testing.T) {
	t.Parallel()
	client, wanted := createClustersForNameFilter(t)
	ctx := context.Background()

	list, resp, err := client.ClustersAPI.GetClustersMinimalData(ctx).FilterBy([]string{"name==" + wanted.Name}).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Len(t, list.Clusters, 1)
	require.Equal(t, wanted.Uuid, list.Clusters[0].Uuid)
	require.Equal(t, "2.0.0", list.Clusters[0].GetVersion())
}

func TestGetClustersMinimalDataByName_ReturnsNothingForUnknownName(t *testing.T) {
	t.Parallel()
	client, _ := createClustersForNameFilter(t)
	ctx := context.Background()

	list, resp, err := client.ClustersAPI.GetClustersMinimalData(ctx).FilterBy([]string{"name==" + uniqueName("missing")}).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Empty(t, list.Clusters)
}

func TestUpdateLivenessOfUnknownCluster(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)

	resp, err := client.ClustersAPI.UpdateClusterLiveness(context.Background(), unknownClusterUUID).
		ClusterLivenessSyncRequest(openapi.ClusterLivenessSyncRequest{TimeTag: time.Now().UnixMilli()}).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
}
