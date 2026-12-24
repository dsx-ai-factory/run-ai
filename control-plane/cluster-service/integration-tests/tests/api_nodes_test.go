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

type nodeSearchFixture struct {
	client   *openapi.APIClient
	cluster0 string
	cluster1 string
}

func TestGetTenantNodes_ListsAcrossClusters(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeNames(t, f.list(), []string{"alpha", "beta", "gamma"})
}

func TestGetTenantNodes_FiltersOutCluster(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeNames(t, f.list().FilterBy([]string{"clusterUuid!=" + f.cluster1}), []string{"alpha", "gamma"})
}

func TestGetTenantNodes_FiltersByCluster(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeNames(t, f.list().FilterBy([]string{"clusterUuid==" + f.cluster1}), []string{"beta"})
}

func TestGetTenantNodes_SkipsByOffset(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeNames(t, f.list().Offset(1), []string{"beta", "gamma"})
}

func TestGetTenantNodes_LimitsPage(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeNames(t, f.list().Offset(1).Limit(1), []string{"beta"})
}

func TestGetTenantNodes_ReturnsRestPastOffset(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeNames(t, f.list().Offset(2).Limit(5), []string{"gamma"})
}

func TestGetTenantNodes_LimitsFilteredPage(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeNames(t, f.list().FilterBy([]string{"gpuType!=Tesla-V100"}).Limit(1), []string{"beta"})
}

func TestGetTenantNodes_SearchesByNodeName(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeNames(t, f.list().Search("alpha"), []string{"alpha"})
}

func TestGetTenantNodes_SearchesByNodePool(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeNames(t, f.list().Search("cpupool"), []string{"beta", "gamma"})
}

func TestGetTenantNodes_SearchesByGpuType(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeNames(t, f.list().Search("Navi"), []string{"beta"})
}

func TestGetTenantNodes_SearchesByStatus(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeNames(t, f.list().Search("Unknown"), []string{"gamma"})
}

func TestGetTenantNodes_ReturnsNothingForUnknownTerm(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeNames(t, f.list().Search("sfdsfhjkdsfhskjhfbes"), []string{})
}

func TestGetTenantNodes_CombinesFilterSearchAndLimit(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeNames(t, f.list().FilterBy([]string{"gpuType==Tesla-V100"}).Search("gpupool").Limit(1), []string{"alpha"})
}

func TestGetTenantNodes_CombinesFilterSearchAndOffset(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeNames(t, f.list().FilterBy([]string{"gpuType==Tesla-V100"}).Search("gpupool").Offset(1).Limit(2), []string{})
}

func TestGetTenantNodes_ReturnsNodeDetails(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	nodes := nodeList(t, f.list().Search("alpha"))
	require.Len(t, nodes, 1)
	require.Equal(t, f.cluster0, nodes[0].ClusterUuid)
	require.Equal(t, "gpupool", nodes[0].NodePool)
	require.Equal(t, "Ready", nodes[0].Status)
	require.Equal(t, "Tesla-V100", nodes[0].GpuInfo.Get().GpuType)
	require.EqualValues(t, 2, nodes[0].GpuInfo.Get().GpuCount)
	require.Equal(t, "DOMAIN-X", nodes[0].GetNvLinkDomainUid())
}

func TestGetTenantNodes_RejectsUnknownFilterField(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	_, resp, err := f.client.NodesAPI.GetTenantNodes(context.Background()).FilterBy([]string{"nonexistent-field==value"}).Execute()
	require.Equal(t, http.StatusBadRequest, statusOf(t, resp, err))
}

func TestCountTenantNodes_CountsAllTenantNodes(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeCount(t, f.countTenant(), 3)
}

func TestCountTenantNodes_FiltersByNodePool(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeCount(t, f.countTenant().FilterBy([]string{"nodePool==cpupool"}), 2)
}

func TestCountTenantNodes_FiltersByNvLinkDomain(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeCount(t, f.countTenant().FilterBy([]string{"nvLinkDomainUid==DOMAIN-X"}), 1)
}

func TestCountTenantNodes_FiltersByGpuType(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeCount(t, f.countTenant().FilterBy([]string{"gpuType==Tesla-V100"}), 1)
}

func TestCountTenantNodes_FiltersByExcludedGpuType(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeCount(t, f.countTenant().FilterBy([]string{"gpuType!=Tesla-V100"}), 2)
}

func TestCountTenantNodes_FiltersByStatusReady(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeCount(t, f.countTenant().FilterBy([]string{"status==Ready"}), 1)
}

func TestCountTenantNodes_FiltersByStatusNotReady(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeCount(t, f.countTenant().FilterBy([]string{"status==NotReady"}), 1)
}

func TestCountTenantNodes_FiltersByCluster(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeCount(t, f.countTenant().FilterBy([]string{"clusterUuid==" + f.cluster0}), 2)
}

func TestCountTenantNodes_FiltersOutCluster(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeCount(t, f.countTenant().FilterBy([]string{"clusterUuid!=" + f.cluster0}), 1)
}

func TestCountTenantNodes_CombinesFilters(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeCount(t, f.countTenant().FilterBy([]string{"nodePool==cpupool", "clusterUuid==" + f.cluster1}), 1)
}

func TestCountTenantNodes_SearchesByNodeName(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeCount(t, f.countTenant().Search("beta"), 1)
}

func TestCountTenantNodes_SearchesByNodePool(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeCount(t, f.countTenant().Search("cpupool"), 2)
}

func TestCountTenantNodes_SearchesByGpuType(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeCount(t, f.countTenant().Search("Tesla-V100"), 1)
}

func TestCountTenantNodes_ReturnsZeroForUnknownTerm(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertTenantNodeCount(t, f.countTenant().Search("nonexistent-search-term"), 0)
}

func TestCountTenantNodes_RejectsInvalidFilter(t *testing.T) {
	t.Parallel()
	assertTenantNodeCountRejectsFilter(t, "invalid-filter")
}

func TestCountTenantNodes_RejectsUnknownFilterField(t *testing.T) {
	t.Parallel()
	assertTenantNodeCountRejectsFilter(t, "nonexistent-field==value")
}

func TestCountClusterNodes_CountsOnlyClusterNodes(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertClusterNodeCount(t, f.countCluster(), 2)
}

func TestCountClusterNodes_FiltersByNodePool(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertClusterNodeCount(t, f.countCluster().FilterBy([]string{"nodePool==gpupool"}), 1)
}

func TestCountClusterNodes_FiltersByNvLinkDomain(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertClusterNodeCount(t, f.countCluster().FilterBy([]string{"nvLinkDomainUid==DOMAIN-X"}), 1)
}

func TestCountClusterNodes_FiltersByExcludedGpuType(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertClusterNodeCount(t, f.countCluster().FilterBy([]string{"gpuType!=Tesla-V100"}), 1)
}

func TestCountClusterNodes_CombinesFilters(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertClusterNodeCount(t, f.countCluster().FilterBy([]string{"gpuType!=Tesla-V100", "status==Ready"}), 0)
}

func TestCountClusterNodes_SearchesByNodeName(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertClusterNodeCount(t, f.countCluster().Search("alpha"), 1)
}

func TestCountClusterNodes_SearchesByNodePool(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertClusterNodeCount(t, f.countCluster().Search("cpupool"), 1)
}

func TestCountClusterNodes_IgnoresMatchesInAnotherCluster(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertClusterNodeCount(t, f.countCluster().Search("Navi"), 0)
}

func TestCountClusterNodes_ReturnsZeroForUnknownTerm(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	assertClusterNodeCount(t, f.countCluster().Search("drgnejth43k543h"), 0)
}

func TestCountClusterNodes_RejectsInvalidFilter(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	_, resp, err := f.countCluster().FilterBy([]string{"wrong-filterrrr"}).Execute()
	require.Equal(t, http.StatusBadRequest, statusOf(t, resp, err))
}

func TestNodesTenantIsolation(t *testing.T) {
	t.Parallel()
	f := nodeSearchSetup(t)
	alphaID := nodeID(t, f.client, f.cluster0, "alpha")
	otherTenant, _ := tenantClient(t)
	ctx := context.Background()

	node, resp, err := f.client.NodesAPI.GetNode(ctx, alphaID).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "alpha", node.Name)

	require.Empty(t, nodeList(t, otherTenant.NodesAPI.GetTenantNodes(ctx).FilterBy([]string{"clusterUuid==" + f.cluster0})))

	counted, _, err := otherTenant.NodesAPI.CountTenantNodes(ctx).FilterBy([]string{"clusterUuid==" + f.cluster0}).Execute()
	require.NoError(t, err)
	require.Zero(t, counted.Count)

	counted, _, err = otherTenant.NodesAPI.CountNodes(ctx, f.cluster0).Execute()
	require.NoError(t, err)
	require.Zero(t, counted.Count)

	_, resp, err = otherTenant.NodesAPI.GetNode(ctx, alphaID).Execute()
	require.Equal(t, http.StatusNotFound, statusOf(t, resp, err))
}

func TestGetNodeInternal_ReturnsTopologyLabelValues(t *testing.T) {
	t.Parallel()
	client, clusterID := getNodeInternalSetup(t)
	node, resp, err := client.NodesAPI.GetNodeInternal(context.Background(), clusterID, "with-topology").Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "with-topology", node.Name)
	require.Equal(t, clusterID, node.ClusterUuid)
	require.Equal(t, []string{"rack-1", "shelf-2"}, node.NetworkTopologyLabelValues)
}

func TestGetNodeInternal_ReturnsNodeWithoutTopologyLabelValues(t *testing.T) {
	t.Parallel()
	client, clusterID := getNodeInternalSetup(t)
	node, resp, err := client.NodesAPI.GetNodeInternal(context.Background(), clusterID, "without-topology").Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "without-topology", node.Name)
	require.Empty(t, node.NetworkTopologyLabelValues)
}

func TestGetNodeInternal_NotFoundForMissingNode(t *testing.T) {
	t.Parallel()
	client, clusterID := getNodeInternalSetup(t)
	assertGetNodeInternalNotFound(t, client, clusterID, "missing-node")
}

func TestGetNodeInternal_NotFoundForMissingCluster(t *testing.T) {
	t.Parallel()
	client, _ := getNodeInternalSetup(t)
	assertGetNodeInternalNotFound(t, client, unknownClusterUUID, "with-topology")
}

func TestGetNodeInternal_NotFoundForNonUUIDCluster(t *testing.T) {
	t.Parallel()
	client, _ := getNodeInternalSetup(t)
	assertGetNodeInternalNotFound(t, client, "non-existent-cluster-uuid", "with-topology")
}

func TestGetNodeInternal_NotFoundForAnotherTenantsNode(t *testing.T) {
	t.Parallel()
	_, clusterID := getNodeInternalSetup(t)
	otherTenant, _ := tenantClient(t)
	assertGetNodeInternalNotFound(t, otherTenant, clusterID, "with-topology")
}

func nodeSearchSetup(t *testing.T) nodeSearchFixture {
	t.Helper()
	client, _ := tenantClient(t)
	fixture := nodeSearchFixture{client: client, cluster0: nodeCluster(t, client), cluster1: nodeCluster(t, client)}

	domain := "DOMAIN-X"
	alpha := nodeWithGpu(nodeInfo("gpupool", "Ready", nil), "Tesla-V100", 2)
	alpha.NvLinkDomainUid = *openapi.NewNullableString(&domain)
	nodeSync(t, client, fixture.cluster0,
		nodeForSync("alpha", alpha),
		nodeForSync("gamma", nodeInfo("cpupool", "Unknown", nil)),
	)
	nodeSync(t, client, fixture.cluster1, nodeForSync("beta", nodeWithGpu(nodeInfo("cpupool", "NotReady", nil), "Navi", 1)))
	return fixture
}

func (f nodeSearchFixture) list() openapi.ApiGetTenantNodesRequest {
	return f.client.NodesAPI.GetTenantNodes(context.Background()).SortBy(openapi.NODEFILTERSORTFIELDS_NAME).SortOrder("asc")
}

func (f nodeSearchFixture) countTenant() openapi.ApiCountTenantNodesRequest {
	return f.client.NodesAPI.CountTenantNodes(context.Background())
}

func (f nodeSearchFixture) countCluster() openapi.ApiCountNodesRequest {
	return f.client.NodesAPI.CountNodes(context.Background(), f.cluster0)
}

func assertTenantNodeNames(t *testing.T, req openapi.ApiGetTenantNodesRequest, want []string) {
	t.Helper()
	require.Equal(t, want, nodeNames(nodeList(t, req)))
}

func assertTenantNodeCount(t *testing.T, req openapi.ApiCountTenantNodesRequest, want int64) {
	t.Helper()
	got, resp, err := req.Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, want, got.Count)
}

func assertTenantNodeCountRejectsFilter(t *testing.T, filter string) {
	t.Helper()
	f := nodeSearchSetup(t)
	_, resp, err := f.countTenant().FilterBy([]string{filter}).Execute()
	require.Equal(t, http.StatusBadRequest, statusOf(t, resp, err))
}

func assertClusterNodeCount(t *testing.T, req openapi.ApiCountNodesRequest, want int64) {
	t.Helper()
	got, resp, err := req.Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, want, got.Count)
}

func getNodeInternalSetup(t *testing.T) (*openapi.APIClient, string) {
	t.Helper()
	client, _ := tenantClient(t)
	clusterID := nodeCluster(t, client)
	withTopology := nodeInfo("default", "Ready", nil)
	withTopology.NetworkTopologyLabels = []openapi.NetworkTopologyLabel{
		{LabelKey: "zone", LabelValue: "rack-1"},
		{LabelKey: "rack", LabelValue: "shelf-2"},
	}
	nodeSync(t, client, clusterID,
		nodeForSync("with-topology", withTopology),
		nodeForSync("without-topology", nodeInfo("default", "Ready", nil)),
	)
	return client, clusterID
}

func assertGetNodeInternalNotFound(t *testing.T, client *openapi.APIClient, clusterID, nodeName string) {
	t.Helper()
	_, resp, err := client.NodesAPI.GetNodeInternal(context.Background(), clusterID, nodeName).Execute()
	require.Equal(t, http.StatusNotFound, statusOf(t, resp, err))
	var apiErr *openapi.GenericOpenAPIError
	require.ErrorAs(t, err, &apiErr)
	require.Contains(t, string(apiErr.Body()), "Failed to get node")
}
