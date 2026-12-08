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

func reportClusterVersion(t *testing.T, client *openapi.APIClient, clusterID, version string) {
	t.Helper()
	resp, err := client.ClustersAPI.UpdateClusterInfo(context.Background(), clusterID).
		ClusterInfoSyncRequest(openapi.ClusterInfoSyncRequest{Domain: "histories.example.com", Version: version}).Execute()
	require.NoError(t, err)
	require.Contains(t, []int{http.StatusOK, http.StatusNoContent}, resp.StatusCode)
}

func clusterHistories(t *testing.T, client *openapi.APIClient, clusterIDs ...string) []openapi.ClusterHistory {
	t.Helper()
	histories, resp, err := client.InternalAPI.GetClustersHistories(context.Background()).ClusterId(clusterIDs).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return histories
}

func historyVersions(histories []openapi.ClusterHistory, clusterID string) []string {
	versions := []string{}
	for _, history := range histories {
		if history.ClusterId == clusterID {
			versions = append(versions, history.Version)
		}
	}
	return versions
}

func TestClusterHistories_RecordsReportedVersion(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("history"), "2.10")

	reportClusterVersion(t, client, cluster.Uuid, "2.11")

	histories := clusterHistories(t, client, cluster.Uuid)
	require.Len(t, histories, 1)
	require.Equal(t, cluster.Uuid, histories[0].ClusterId)
	require.Equal(t, "2.11", histories[0].Version)
	require.Positive(t, histories[0].UpdateTimestamp)
}

func TestClusterHistories_AddsEntryPerNewVersionNoneForRepeated(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("history"), "2.10")

	reportClusterVersion(t, client, cluster.Uuid, "2.11")
	reportClusterVersion(t, client, cluster.Uuid, "2.11")
	reportClusterVersion(t, client, cluster.Uuid, "2.12")

	require.ElementsMatch(t, []string{"2.11", "2.12"}, historyVersions(clusterHistories(t, client, cluster.Uuid), cluster.Uuid))
}

func TestClusterHistories_ReturnsHistoriesOfEveryRequestedCluster(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	first := createCluster(t, client, uniqueName("history-a"), "2.10")
	second := createCluster(t, client, uniqueName("history-b"), "2.10")
	reportClusterVersion(t, client, first.Uuid, "2.11")
	reportClusterVersion(t, client, second.Uuid, "2.12")

	histories := clusterHistories(t, client, first.Uuid+","+second.Uuid)
	require.Len(t, histories, 2)
	require.Equal(t, []string{"2.11"}, historyVersions(histories, first.Uuid))
	require.Equal(t, []string{"2.12"}, historyVersions(histories, second.Uuid))
}

func TestClusterHistories_HidesHistoriesOfAnotherTenant(t *testing.T) {
	t.Parallel()
	owner, _ := tenantClient(t)
	intruder, _ := tenantClient(t)
	cluster := createCluster(t, owner, uniqueName("history"), "2.10")
	reportClusterVersion(t, owner, cluster.Uuid, "2.11")

	require.Empty(t, clusterHistories(t, intruder, cluster.Uuid))
}
