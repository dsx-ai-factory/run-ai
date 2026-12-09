/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"context"
	"net/http"
	"regexp"
	"testing"
	"time"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/stretchr/testify/require"
)

func TestCreateCluster(t *testing.T) {
	t.Parallel()
	client, tenantID := tenantClient(t)
	name := uniqueName("create")

	cluster := createCluster(t, client, name, "1.0.0")

	require.Equal(t, name, cluster.Name)
	require.Equal(t, tenantID, cluster.TenantId)
	require.Equal(t, "1.0.0", cluster.GetVersion())
	require.NotEmpty(t, cluster.Uuid)
}

func TestDeleteCluster(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("delete"), "1.0.0")

	_, resp, err := client.ClustersAPI.DeleteCluster(context.Background(), cluster.Uuid).Execute()
	require.NoError(t, err)
	require.Contains(t, []int{http.StatusNoContent, http.StatusAccepted}, resp.StatusCode)
}

func TestGetClusterInstallInfo(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("install-info"), "v2.100")

	info, resp, err := client.ClustersAPI.GetClusterInstallInfoByUuid(context.Background(), cluster.Uuid).
		Version("v2.100").Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Contains(t, info.InstallationStr, "v2.100")
	require.NotEmpty(t, info.RepositoryName)
	require.Equal(t, "https://helm.example.invalid/runai", info.ChartRepoURL)
	require.Equal(t, "bootstrap-token-"+cluster.Uuid, info.BootstrapToken)
	// v2.100 is below 3.1, so no guided installation is returned.
	require.Empty(t, info.GetGuidedInstallationStr())
}

func TestGetClusterInstallInfoGuidedInstallation(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("install-info-guided"), "3.1.0")

	info, resp, err := client.ClustersAPI.GetClusterInstallInfoByUuid(context.Background(), cluster.Uuid).
		Version("3.1.0").Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Contains(t, info.InstallationStr, "3.1.0")
	require.Contains(t, info.GetGuidedInstallationStr(), "./runai-installer install")
	require.NotContains(t, info.GetGuidedInstallationStr(), info.BootstrapToken)
}

func TestGetClusterVersions(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)

	versions, resp, err := client.ClustersAPI.GetClusterVersions(context.Background()).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	versionKey := regexp.MustCompile(`^\d+\.\d+`)
	for key, value := range versions {
		require.Regexp(t, versionKey, key)
		require.NotEmpty(t, value)
	}
}

func TestUpdateClusterLiveness(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("liveness"), "1.0.0")
	require.False(t, cluster.LastLiveness.IsSet() && cluster.LastLiveness.Get() != nil)

	timeTag := time.Now().UnixMilli()
	resp, err := client.ClustersAPI.UpdateClusterLiveness(context.Background(), cluster.Uuid).
		ClusterLivenessSyncRequest(openapi.ClusterLivenessSyncRequest{TimeTag: timeTag}).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	got, _, err := client.ClustersAPI.GetClusterByUuid(context.Background(), cluster.Uuid).Execute()
	require.NoError(t, err)
	require.NotNil(t, got.LastLiveness.Get())
	require.Equal(t, timeTag, got.LastLiveness.Get().UnixMilli())
}

func TestUpdateClusterInfo(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("cluster-info"), "1.0.0")

	transition := time.Now().UTC().Truncate(time.Second)
	platformType, kubeVersion, ingressClass := "ocp", "v1.30.0", "nginx"
	operands := map[string]openapi.ClusterReportedStatusOperandsValue{
		"runai-agent": {Ready: true, LastTransitionTime: &transition},
	}
	dependencies := openapi.ClusterDependenciesStatus{
		Required: map[string]openapi.ClusterDependencyStatus{"prometheus": {Available: true}},
		Optional: map[string]openapi.ClusterDependencyStatus{"knative": {Available: false}},
	}
	status := openapi.ClusterReportedStatus{
		Conditions: []openapi.ClusterReportedStatusConditionsInner{{
			Type: "Available", Status: "True", Reason: "AllGood", Message: "all operands ready", LastTransitionTime: transition,
		}},
		Operands: &operands,
		Platform: *openapi.NewNullableClusterReportedStatusPlatform(&openapi.ClusterReportedStatusPlatform{
			Type:        *openapi.NewNullableString(&platformType),
			KubeVersion: *openapi.NewNullableString(&kubeVersion),
		}),
		Config: *openapi.NewNullableClusterReportedConfig(&openapi.ClusterReportedConfig{
			IngressClass: *openapi.NewNullableString(&ingressClass),
		}),
		Dependencies: &dependencies,
	}

	resp, err := client.ClustersAPI.UpdateClusterInfo(context.Background(), cluster.Uuid).
		ClusterInfoSyncRequest(openapi.ClusterInfoSyncRequest{
			Domain:  "synced.example.com",
			Version: "2.5.0",
			Status:  *openapi.NewNullableClusterReportedStatus(&status),
		}).Execute()
	require.NoError(t, err)
	require.Contains(t, []int{http.StatusOK, http.StatusNoContent}, resp.StatusCode)

	got, _, err := client.ClustersAPI.GetClusterByUuid(context.Background(), cluster.Uuid).Execute()
	require.NoError(t, err)
	require.Equal(t, "synced.example.com", got.GetDomain())
	require.Equal(t, "2.5.0", got.GetVersion())

	reported := got.GetStatus()
	require.Len(t, reported.Conditions, 1)
	require.Equal(t, "Available", reported.Conditions[0].Type)
	require.Equal(t, "True", reported.Conditions[0].Status)
	require.Contains(t, reported.GetOperands(), "runai-agent")
	require.True(t, reported.GetOperands()["runai-agent"].Ready)
	require.Equal(t, platformType, reported.Platform.Get().GetType())
	require.Equal(t, kubeVersion, reported.Platform.Get().GetKubeVersion())
	require.Equal(t, ingressClass, reported.Config.Get().GetIngressClass())
	require.Contains(t, reported.Dependencies.Required, "prometheus")
	require.True(t, reported.Dependencies.Required["prometheus"].Available)
	require.Contains(t, reported.Dependencies.Optional, "knative")
	require.False(t, reported.Dependencies.Optional["knative"].Available)
}

func TestGetClusters(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)

	first := createCluster(t, client, uniqueName("list-a"), "1.0.0")
	second := createCluster(t, client, uniqueName("list-b"), "2.0.0")

	clusters, resp, err := client.ClustersAPI.GetClusters(context.Background()).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	byUUID := map[string]*openapi.DisplayedCluster{}
	for i := range clusters {
		byUUID[clusters[i].Uuid] = &clusters[i]
	}
	require.Len(t, clusters, 2)
	require.Contains(t, byUUID, first.Uuid)
	require.Equal(t, first.Name, byUUID[first.Uuid].Name)
	require.Equal(t, "1.0.0", byUUID[first.Uuid].GetVersion())
	require.Contains(t, byUUID, second.Uuid)
	require.Equal(t, "2.0.0", byUUID[second.Uuid].GetVersion())
}

func TestUpdateCluster(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("update"), "1.0.0")
	newName := uniqueName("renamed")

	resp, err := client.ClustersAPI.UpdateCluster(context.Background(), cluster.Uuid).
		ClusterUpdateRequest(openapi.ClusterUpdateRequest{Name: newName}).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	got, _, err := client.ClustersAPI.GetClusterByUuid(context.Background(), cluster.Uuid).Execute()
	require.NoError(t, err)
	require.Equal(t, newName, got.Name)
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
