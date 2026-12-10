/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package test

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"time"

	authorization_api "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	authorization_utils "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/helpers"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	bc_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/mocks/pkg/clients/backend"
	wc_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/mocks/pkg/clients/workloads"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services"
	dao_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/mocks"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/queryapi"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/google/uuid"
	"github.com/lib/pq"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

var ctx = context.WithValue(setContext(), authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{Clusters: testClusterUuids})

var _ = Describe("Node service tests", func() {
	var clusterDao *dao_mocks.ClusterDao
	var nodeDao *dao_mocks.NodeDao
	var nodeNumaDao *dao_mocks.NodeNumaDao
	var nodeService *services.NodeService

	BeforeEach(func() {
		clusterDao = dao_mocks.NewClusterDao(GinkgoT())
		nodeDao = dao_mocks.NewNodeDao(GinkgoT())
		nodeNumaDao = dao_mocks.NewNodeNumaDao(GinkgoT())
		nodeService = services.NewNodeService(&bc_mocks.TenantSettingsClient{}, nil, clusterDao, nodeDao, nodeNumaDao)

		logging.WithCtx(runaictx.LoggerHook(ctx)).Infof("Starting node service tests")
	})

	Context("test nodes service", func() {
		It("test create/get node/s", func() {
			expectUpsertNode(nodeDao, 0, 0, testNodeInfos[0])
			expectUpsertNode(nodeDao, 0, 1, testNodeInfos[1])
			createNode(nodeService, 0, 0)
			createNode(nodeService, 0, 1)

			storedNodes := []models.Node{storedNode(0, 0, testNodeInfos[0]), storedNode(0, 1, testNodeInfos[1])}
			nodeDao.On("GetNodes", mock.Anything, int32(TestTenantInt), mock.Anything,
				filtersMatch(clusterFilter(testClusterUuids[0])), "", "", int32(0), int32(0), "").
				Return(&storedNodes, nil).Once()

			getAndValidateAllNodesInClusterEqualToOriginal(nodeService, 0, []int{0, 1})
		})

		It("test create/update/delete node", func() {
			updatedNode := *testNodeInfos[0]
			updatedNode.Status = "Ready"
			updatedNode.Conditions = []api.NodeStatusConditionDetails{}
			updatedNode.Taints = (*testNodeInfos[1]).Taints
			updatedNode.NodePool = (*testNodeInfos[0]).NodePool + "-random-suffix"
			updatedNode.GpuInfo = &api.GpuInfo{
				GpuType:        (*testNodeInfos[0]).GpuInfo.GpuType + "-different-type",
				GpuCount:       0,
				GpuMemoryBytes: (*testNodeInfos[0]).GpuInfo.GpuMemoryBytes * 2,
			}
			expectUpsertNode(nodeDao, 0, 0, testNodeInfos[0])
			expectUpsertNode(nodeDao, 0, 0, &updatedNode)
			nodeDao.On("DeleteNode", mock.Anything, int32(TestTenantInt), testClusterUuids[0], testNodeNames[0]).Return(nil).Once()

			createNode(nodeService, 0, 0)
			updateNode(nodeService, 0, 0, &updatedNode)
			deleteNode(nodeService, testClusterUuids[0], testNodeNames[0])
		})

		It("test NetworkTopologyLabelValues stored in DB but not exposed via API", func() {
			nodeDao.On("UpsertNodes", mock.Anything, mock.MatchedBy(func(nodes *[]models.Node) bool {
				expectedLabels := []*[]api.NetworkTopologyLabel{testTopologyLabels0, testTopologyLabels1, testTopologyLabels2}
				if len(*nodes) != len(expectedLabels) {
					return false
				}
				for i, node := range *nodes {
					if !topologyValuesMatch(node.NetworkTopologyLabelValues, expectedLabels[i]) ||
						node.NetworkTopologyLabels == nil || len(*node.NetworkTopologyLabels) != len(*expectedLabels[i]) {
						return false
					}
				}
				return true
			}), testClusterUuids[0]).Return(nil, nil).Once()
			nodeDao.On("DeleteUnreferencedNodes", mock.Anything, mock.Anything, int32(TestTenantInt), testClusterUuids[0], "", "").Return(nil).Once()

			syncNodes(nodeService, "", "", 0, []int{0, 1, 2})
		})

		It("test sync nodes", func() {
			updatedNode2 := *testNodeInfos[2]
			updatedNode2.NodePool = testNodePoolName0
			updatedNode2.GpuInfo = nil
			updatedNode2.Status = "Ready"
			updatedNode2.Taints = TestNodeInfo0.Taints
			updatedNode2.Conditions = TestNodeInfo0.Conditions
			updatedNode1 := *testNodeInfos[1]
			updatedNode1.NodePool = updatedNode1.NodePool + "-random-other-np-suffix"
			firstSyncNodes := syncedNodesMatch(1, []int{1, 2}, []*api.NodeInfo{testNodeInfos[1], testNodeInfos[2]})
			updatedSyncNodes := syncedNodesMatch(1, []int{2, 1}, []*api.NodeInfo{&updatedNode2, &updatedNode1})
			emptySyncNodes := syncedNodesMatch(1, []int{}, []*api.NodeInfo{})

			nodeDao.On("UpsertNodes", mock.Anything, firstSyncNodes, testClusterUuids[1]).Return(nil, nil).Once()
			nodeDao.On("DeleteUnreferencedNodes", mock.Anything, firstSyncNodes, int32(TestTenantInt), testClusterUuids[1], "", testNodeNames[2]).Return(nil).Once()
			nodeDao.On("UpsertNodes", mock.Anything, updatedSyncNodes, testClusterUuids[1]).Return(nil, nil).Once()
			nodeDao.On("DeleteUnreferencedNodes", mock.Anything, updatedSyncNodes, int32(TestTenantInt), testClusterUuids[1], "", "").Return(nil).Once()
			nodeDao.On("UpsertNodes", mock.Anything, emptySyncNodes, testClusterUuids[1]).Return(nil, nil).Once()
			nodeDao.On("DeleteUnreferencedNodes", mock.Anything, emptySyncNodes, int32(TestTenantInt), testClusterUuids[1], testNodeNames[4], "").Return(nil).Once()

			syncNodes(nodeService, "", testNodeNames[2], 1, []int{1, 2})
			syncNodesInner(nodeService, "", "", 1, []int{2, 1}, []*api.NodeInfo{&updatedNode2, &updatedNode1})
			syncNodesInner(nodeService, testNodeNames[4], "", 1, []int{}, []*api.NodeInfo{})
		})
	})

	Context("GetNode", func() {
		It("returns a node by its control-plane ID", func() {
			node := storedNode(0, 0, TestNodeInfo0)
			nodeDao.On("GetNodeById", mock.Anything, int32(TestTenantInt), node.ID.String(),
				authorization_api.PermittedScopes{Clusters: testClusterUuids}).Return(&node, nil).Once()
			nodeNumaDao.On("GetNumaNodes", mock.Anything, int32(TestTenantInt), node.ID).Return([]models.NodeNuma{}, nil).Once()

			result, err := nodeService.GetNode(ctx, node.ID.String())

			Expect(err).To(BeNil())
			Expect(result.Code).To(Equal(http.StatusOK))
			actualNode := httpResponseBodyToNode(result)
			Expect(actualNode.Id).To(Equal(node.ID.String()))
			validateNodesEqual(actualNode, testClusterUuids[0], testNodeNames[0], TestNodeInfo0, 1)
		})

		It("rejects a context without permitted scopes", func() {
			ctxWithoutScopes := context.WithValue(context.Background(), runaictx.CfTenantId, TestTenant)

			result, err := nodeService.GetNode(ctxWithoutScopes, uuid.NewString())

			Expect(err).To(BeNil())
			Expect(result.Code).To(Equal(http.StatusForbidden))
		})

		It("does not return a node outside the permitted cluster scope", func() {
			nodeId := uuid.NewString()
			restrictedScopes := &authorization_api.PermittedScopes{Clusters: []string{testClusterUuids[0]}}
			restrictedCtx := context.WithValue(setContext(), authorization_utils.PermittedScopesKey, restrictedScopes)
			nodeDao.On("GetNodeById", mock.Anything, int32(TestTenantInt), nodeId, *restrictedScopes).
				Return(nil, api.NewError(http.StatusNotFound, "node not found", nil)).Once()

			result, err := nodeService.GetNode(restrictedCtx, nodeId)

			Expect(err).To(BeNil())
			Expect(result.Code).To(Equal(http.StatusNotFound))
		})
	})

	Context("CountNodes per cluster param tests", func() {
		It("Test BadRequests", func() {
			result, _ := nodeService.CountNodes(ctx, testClusterUuids[0], []string{"wrong-filterrrr"}, "")
			Expect(result.Code).To(Equal(http.StatusBadRequest))
		})

		It("Test CountNodes filter", func() {
			nodeDao.On("CountNodesByClusterUuid", mock.Anything, int32(TestTenantInt), testClusterUuids[0], authorization_api.PermittedScopes{Clusters: testClusterUuids},
				filtersMatch(filterMatcher{field: "gpu_type", operator: "is distinct from", value: testGpuType1}, filterMatcher{field: "status", operator: "=", value: "Ready"}),
				testNodePoolName1).Return(int64(1), nil).Once()

			validateCountNodes(ctx, nodeService, testClusterUuids[0], []string{fmt.Sprintf("gpuType!=%s", testGpuType1), "status==Ready"}, testNodePoolName1, 1)
		})
	})

	Context("GetNodes+CountNodes param tests", func() {
		It("Test GetNodes clusters filter", func() {
			storedNodes := []models.Node{storedNode(0, 0, testNodeInfos[0]), storedNode(0, 2, testNodeInfos[2])}
			nodeDao.On("GetNodes", mock.Anything, int32(TestTenantInt), mock.Anything,
				filtersMatch(filterMatcher{field: "cluster_uuid", operator: "is distinct from", value: testClusterUuids[1]}), "name", "", int32(0), int32(0), "").
				Return(&storedNodes, nil).Once()

			result, _ := nodeService.GetTenantNodes(ctx, []string{fmt.Sprintf("clusterUuid!=%s", testClusterUuids[1])}, api.NODEFILTERSORTFIELDS_NAME, "", 0, 0, "")
			nodes := httpResponseBodyToNodes(result)
			Expect(len(*nodes)).To(Equal(2))
			Expect((*nodes)[0].Name).To(Equal(testNodeNames[0]))
			Expect((*nodes)[1].Name).To(Equal(testNodeNames[2]))
		})
	})

	Context("CountTenantNodes tests", func() {
		It("Test CountTenantNodes basic functionality", func() {
			restrictedScopes := &authorization_api.PermittedScopes{Clusters: []string{testClusterUuids[0]}}
			restrictedCtx := context.WithValue(setContext(), authorization_utils.PermittedScopesKey, restrictedScopes)
			nodeDao.On("CountNodes", mock.Anything, int32(TestTenantInt), restrictedScopes,
				filtersMatch(filterMatcher{field: "node_pool", operator: "=", value: testNodePoolName1}), testGpuType2).Return(int64(2), nil).Once()

			validateCountTenantNodes(restrictedCtx, nodeService, []string{fmt.Sprintf("nodePool==%s", testNodePoolName1)}, testGpuType2, 2)
		})

		It("Test CountTenantNodes bad requests", func() {
			result, _ := nodeService.CountTenantNodes(ctx, []string{"invalid-filter"}, "")
			Expect(result.Code).To(Equal(http.StatusBadRequest))

			result, _ = nodeService.CountTenantNodes(ctx, []string{"nonexistent-field==value"}, "")
			Expect(result.Code).To(Equal(http.StatusBadRequest))
		})
	})

	Context("GetNode NUMA details", func() {
		const numaNodeName = "numa-test-node"

		var node models.Node

		BeforeEach(func() {
			node = *dao.NodeInfoToNodeDao(TestTenantInt, testClusterUuid2, numaNodeName, *TestNodeInfo0)
			node.ID = uuid.New()
			nodeDao.On("GetNodeById", mock.Anything, int32(TestTenantInt), node.ID.String(), mock.Anything).Return(&node, nil).Once()
		})

		It("returns the node's synced NUMA nodes alongside its topology manager policy", func() {
			numaNodes := []models.NodeNuma{
				numaNodeModel("node-0", 24.5, 64*1024*1024*1024, 4),
				numaNodeModel("node-1", 24.5, 64*1024*1024*1024, 2),
			}
			nodeNumaDao.On("GetNumaNodes", mock.Anything, int32(TestTenantInt), node.ID).Return(numaNodes, nil).Once()

			result, err := nodeService.GetNode(ctx, node.ID.String())

			Expect(err).To(BeNil())
			Expect(result.Code).To(Equal(http.StatusOK))
			actualNode := httpResponseBodyToNodeExtended(result)
			Expect(actualNode.Numa.TopologyManagerPolicy).To(Equal(TestNodeInfo0.Numa.TopologyManagerPolicy))
			Expect(actualNode.Numa.Nodes).To(HaveLen(2))
			Expect(actualNode.Numa.Nodes[0].Name).To(Equal("node-0"))
			Expect(actualNode.Numa.Nodes[0].TotalCpuCores).To(Equal(24.5))
			Expect(actualNode.Numa.Nodes[0].TotalGpus).To(Equal(int32(4)))
			Expect(actualNode.Numa.Nodes[1].Name).To(Equal("node-1"))
			Expect(actualNode.Numa.Nodes[1].TotalGpus).To(Equal(int32(2)))
		})

		It("returns no NUMA nodes for a node whose NUMA details were never synced", func() {
			nodeNumaDao.On("GetNumaNodes", mock.Anything, int32(TestTenantInt), node.ID).Return([]models.NodeNuma{}, nil).Once()

			result, err := nodeService.GetNode(ctx, node.ID.String())

			Expect(err).To(BeNil())
			Expect(result.Code).To(Equal(http.StatusOK))
			actualNode := httpResponseBodyToNodeExtended(result)
			Expect(actualNode.Numa.TopologyManagerPolicy).To(Equal(TestNodeInfo0.Numa.TopologyManagerPolicy))
			Expect(actualNode.Numa.Nodes).To(BeEmpty())
		})
	})

	Context("networkTopologyLabelValuesChanged triggers workloads client call", func() {
		clusterUuid := testClusterUuid2

		var workloadsMock *wc_mocks.WorkloadsClient
		var nodeServiceWithMock *services.NodeService

		BeforeEach(func() {
			workloadsMock = &wc_mocks.WorkloadsClient{}
			nodeServiceWithMock = services.NewNodeService(&bc_mocks.TenantSettingsClient{}, workloadsMock, clusterDao, nodeDao, nodeNumaDao)
			clusterDao.On("GetClusterVersion", mock.Anything, int32(TestTenantInt), uuid.MustParse(clusterUuid)).Return("2.25", nil).Maybe()
		})

		It("UpsertNode with same topology labels does NOT call workloads client", func() {
			topologyLabels := &[]api.NetworkTopologyLabel{
				{LabelKey: "zone", LabelValue: "zone-a"},
				{LabelKey: "region", LabelValue: "region-1"},
			}
			nodeInfo := api.NodeInfo{
				Status:                "Ready",
				NodePool:              testNodePoolName0,
				NetworkTopologyLabels: topologyLabels,
			}
			nodeDao.On("UpsertNode", mock.Anything, mock.Anything).Return(upsertNodeWithStoredTopology()).Twice()

			workloadsMock.On("InternalUpdateNodePods", ctx, clusterUuid, "test-topology-node", []string{"zone-a", "region-1"}).Return(nil).Once()
			result1, _ := nodeServiceWithMock.UpsertNode(ctx, clusterUuid, "test-topology-node", nodeInfo)
			Expect(result1.Code).To(Equal(http.StatusNoContent), "First UpsertNode should succeed")

			result2, _ := nodeServiceWithMock.UpsertNode(ctx, clusterUuid, "test-topology-node", nodeInfo)
			Expect(result2.Code).To(Equal(http.StatusNoContent), "Second UpsertNode should succeed")

			workloadsMock.AssertExpectations(GinkgoT())
		})

		It("UpsertNode with different topology labels DOES call workloads client", func() {
			initialTopologyLabels := &[]api.NetworkTopologyLabel{
				{LabelKey: "zone", LabelValue: "zone-a"},
				{LabelKey: "region", LabelValue: "region-1"},
			}
			updatedTopologyLabels := &[]api.NetworkTopologyLabel{
				{LabelKey: "zone", LabelValue: "zone-b"},
				{LabelKey: "region", LabelValue: "region-2"},
			}
			nodeInfo := api.NodeInfo{
				Status:                "Ready",
				NodePool:              testNodePoolName0,
				NetworkTopologyLabels: initialTopologyLabels,
			}
			nodeDao.On("UpsertNode", mock.Anything, mock.Anything).Return(upsertNodeWithStoredTopology()).Twice()

			workloadsMock.On("InternalUpdateNodePods", ctx, clusterUuid, "test-topology-node-2", []string{"zone-a", "region-1"}).Return(nil).Once()
			result1, _ := nodeServiceWithMock.UpsertNode(ctx, clusterUuid, "test-topology-node-2", nodeInfo)
			Expect(result1.Code).To(Equal(http.StatusNoContent), "First UpsertNode should succeed")

			nodeInfo.NetworkTopologyLabels = updatedTopologyLabels
			workloadsMock.On("InternalUpdateNodePods", ctx, clusterUuid, "test-topology-node-2", []string{"zone-b", "region-2"}).Return(nil).Once()
			result2, _ := nodeServiceWithMock.UpsertNode(ctx, clusterUuid, "test-topology-node-2", nodeInfo)
			Expect(result2.Code).To(Equal(http.StatusNoContent), "Second UpsertNode should succeed")

			workloadsMock.AssertExpectations(GinkgoT())
		})

		It("SyncNodes with same topology labels does NOT call workloads client", func() {
			topologyLabels := &[]api.NetworkTopologyLabel{
				{LabelKey: "zone", LabelValue: "zone-a"},
				{LabelKey: "region", LabelValue: "region-1"},
			}
			nodeInfo := api.NodeInfo{
				Status:                "Ready",
				NodePool:              testNodePoolName0,
				NetworkTopologyLabels: topologyLabels,
			}
			syncRequest := api.NodesSyncRequest{
				NodesForSync: []api.NodeForSync{
					{Name: "sync-topology-node", NodeInfo: nodeInfo},
				},
			}
			nodeDao.On("UpsertNodes", mock.Anything, mock.Anything, clusterUuid).Return(upsertNodesWithStoredTopology()).Twice()
			nodeDao.On("DeleteUnreferencedNodes", mock.Anything, mock.Anything, int32(TestTenantInt), clusterUuid, "", "").Return(nil).Twice()

			workloadsMock.On("InternalUpdateNodePods", ctx, clusterUuid, "sync-topology-node", []string{"zone-a", "region-1"}).Return(nil).Once()
			result1, _ := nodeServiceWithMock.SyncNodes(ctx, clusterUuid, syncRequest)
			Expect(result1.Code).To(Equal(http.StatusNoContent), "First SyncNodes should succeed")

			result2, _ := nodeServiceWithMock.SyncNodes(ctx, clusterUuid, syncRequest)
			Expect(result2.Code).To(Equal(http.StatusNoContent), "Second SyncNodes should succeed")

			workloadsMock.AssertExpectations(GinkgoT())
		})

		It("SyncNodes with different topology labels DOES call workloads client", func() {
			initialTopologyLabels := &[]api.NetworkTopologyLabel{
				{LabelKey: "zone", LabelValue: "zone-a"},
				{LabelKey: "region", LabelValue: "region-1"},
			}
			updatedTopologyLabels := &[]api.NetworkTopologyLabel{
				{LabelKey: "zone", LabelValue: "zone-b"},
				{LabelKey: "region", LabelValue: "region-2"},
			}
			nodeInfo := api.NodeInfo{
				Status:                "Ready",
				NodePool:              testNodePoolName0,
				NetworkTopologyLabels: initialTopologyLabels,
			}
			syncRequest := api.NodesSyncRequest{
				NodesForSync: []api.NodeForSync{
					{Name: "sync-topology-node-2", NodeInfo: nodeInfo},
				},
			}
			nodeDao.On("UpsertNodes", mock.Anything, mock.Anything, clusterUuid).Return(upsertNodesWithStoredTopology()).Twice()
			nodeDao.On("DeleteUnreferencedNodes", mock.Anything, mock.Anything, int32(TestTenantInt), clusterUuid, "", "").Return(nil).Twice()

			workloadsMock.On("InternalUpdateNodePods", ctx, clusterUuid, "sync-topology-node-2", []string{"zone-a", "region-1"}).Return(nil).Once()
			result1, _ := nodeServiceWithMock.SyncNodes(ctx, clusterUuid, syncRequest)
			Expect(result1.Code).To(Equal(http.StatusNoContent), "First SyncNodes should succeed")

			nodeInfo.NetworkTopologyLabels = updatedTopologyLabels
			syncRequest.NodesForSync[0].NodeInfo = nodeInfo
			workloadsMock.On("InternalUpdateNodePods", ctx, clusterUuid, "sync-topology-node-2", []string{"zone-b", "region-2"}).Return(nil).Once()
			result2, _ := nodeServiceWithMock.SyncNodes(ctx, clusterUuid, syncRequest)
			Expect(result2.Code).To(Equal(http.StatusNoContent), "Second SyncNodes should succeed")

			workloadsMock.AssertExpectations(GinkgoT())
		})
	})
})

type filterMatcher struct {
	field    string
	operator string
	value    string
}

func clusterFilter(clusterUuid string) filterMatcher {
	return filterMatcher{field: "cluster_uuid", operator: "=", value: clusterUuid}
}

func filtersMatch(expected ...filterMatcher) any {
	return mock.MatchedBy(func(filters []queryapi.Filter) bool {
		if len(filters) != len(expected) {
			return false
		}
		for i, filter := range filters {
			if filter.Field != expected[i].field || filter.Operator != expected[i].operator || !slices.Equal(filter.Values, []string{expected[i].value}) {
				return false
			}
		}
		return true
	})
}

func storedNode(clusterUuidIndex, nodeIndex int, nodeInfo *api.NodeInfo) models.Node {
	node := dao.NodeInfoToNodeDao(TestTenantInt, testClusterUuids[clusterUuidIndex], testNodeNames[nodeIndex], *nodeInfo)
	node.ID = uuid.New()
	return *node
}

func nodeMatchesInfo(node models.Node, clusterUuid, nodeName string, nodeInfo *api.NodeInfo) bool {
	expectedGpuInfo := api.GpuInfo{}
	if nodeInfo.GpuInfo != nil {
		expectedGpuInfo = *nodeInfo.GpuInfo
	}
	return node.Name == nodeName &&
		node.ClusterUuid == clusterUuid &&
		node.TenantId == TestTenantInt &&
		node.Status == nodeInfo.Status &&
		node.NodePool == nodeInfo.NodePool &&
		node.GpuType == expectedGpuInfo.GpuType &&
		node.GpuCount == expectedGpuInfo.GpuCount &&
		node.GpuMemoryBytes == expectedGpuInfo.GpuMemoryBytes &&
		reflect.DeepEqual([]api.NodeStatusConditionDetails(node.Conditions), nodeInfo.Conditions) &&
		reflect.DeepEqual([]api.NodeTaint(node.Taints), nodeInfo.Taints) &&
		reflect.DeepEqual(node.NvLinkDomainUid, nodeInfo.NvLinkDomainUid) &&
		reflect.DeepEqual(node.NvLinkCliqueId, nodeInfo.NvLinkCliqueId) &&
		topologyValuesMatch(node.NetworkTopologyLabelValues, nodeInfo.NetworkTopologyLabels)
}

func topologyValuesMatch(values *pq.StringArray, labels *[]api.NetworkTopologyLabel) bool {
	if labels == nil {
		return values == nil
	}
	if values == nil || len(*values) != len(*labels) {
		return false
	}
	for i, label := range *labels {
		if (*values)[i] != label.LabelValue {
			return false
		}
	}
	return true
}

func syncedNodesMatch(clusterUuidIndex int, nodeIndexes []int, nodeInfos []*api.NodeInfo) any {
	return mock.MatchedBy(func(nodes *[]models.Node) bool {
		if len(*nodes) != len(nodeIndexes) {
			return false
		}
		for i, node := range *nodes {
			if !nodeMatchesInfo(node, testClusterUuids[clusterUuidIndex], testNodeNames[nodeIndexes[i]], nodeInfos[i]) {
				return false
			}
		}
		return true
	})
}

func expectUpsertNode(nodeDao *dao_mocks.NodeDao, clusterUuidIndex, nodeIndex int, nodeInfo *api.NodeInfo) {
	nodeName := testNodeNames[nodeIndex]
	result := &dao.UpsertNodeResult{Name: nodeName}
	nodeDao.On("UpsertNode", mock.Anything, mock.MatchedBy(func(node *models.Node) bool {
		return nodeMatchesInfo(*node, testClusterUuids[clusterUuidIndex], nodeName, nodeInfo)
	})).Return(result, nil).Once()
}

func upsertNodeWithStoredTopology() func(context.Context, *models.Node) (*dao.UpsertNodeResult, *api.Error) {
	stored := map[string]*pq.StringArray{}
	return func(_ context.Context, node *models.Node) (*dao.UpsertNodeResult, *api.Error) {
		result := &dao.UpsertNodeResult{
			Name:           node.Name,
			PreviousValues: dao.NodeFieldsSubset{NetworkTopologyLabelValues: stored[node.Name]},
			NewValues:      dao.NodeFieldsSubset{NetworkTopologyLabelValues: node.NetworkTopologyLabelValues},
		}
		stored[node.Name] = node.NetworkTopologyLabelValues
		return result, nil
	}
}

func upsertNodesWithStoredTopology() func(context.Context, *[]models.Node, string) ([]dao.UpsertNodeResult, *api.Error) {
	upsertNode := upsertNodeWithStoredTopology()
	return func(ctx context.Context, nodes *[]models.Node, _ string) ([]dao.UpsertNodeResult, *api.Error) {
		results := []dao.UpsertNodeResult{}
		for i := range *nodes {
			result, _ := upsertNode(ctx, &(*nodes)[i])
			results = append(results, *result)
		}
		return results, nil
	}
}

func createNode(nodeService *services.NodeService, clusterUuidIndex, nodeIndex int) {
	updateNode(nodeService, clusterUuidIndex, nodeIndex, nil)
}

func updateNode(nodeService *services.NodeService, clusterUuidIndex, nodeIndex int, nodeInfo *api.NodeInfo) {
	clusterUuid := testClusterUuids[clusterUuidIndex]
	nodeName := testNodeNames[nodeIndex]
	action := "update"
	if nodeInfo == nil {
		action = "create"
		nodeInfo = testNodeInfos[nodeIndex]
	}

	result, err := nodeService.UpsertNode(ctx, clusterUuid, nodeName, *nodeInfo)
	if err != nil || result.Code >= http.StatusBadRequest {
		Fail(fmt.Sprintf("Failed to %s node <%s> in cluster index <%d>, return code: %d",
			action, nodeName, clusterUuidIndex, result.Code))
	}
}

func syncNodes(nodeService *services.NodeService, from, to string, clusterUuidIndex int, nodeIndexes []int) {
	nodeInfos := []*api.NodeInfo{}
	for _, nodeIndex := range nodeIndexes {
		nodeInfos = append(nodeInfos, testNodeInfos[nodeIndex])
	}
	syncNodesInner(nodeService, from, to, clusterUuidIndex, nodeIndexes, nodeInfos)
}

func syncNodesInner(nodeService *services.NodeService, from, to string, clusterUuidIndex int, nodeIndexes []int, nodeInfos []*api.NodeInfo) {
	clusterUuid := testClusterUuids[clusterUuidIndex]

	nodeNames := []string{}
	nodesSyncRequest := api.NodesSyncRequest{
		NodesForSync: []api.NodeForSync{},
		From:         from,
		To:           to,
	}
	for listIndex, nodeIndex := range nodeIndexes {
		nodesSyncRequest.NodesForSync = append(nodesSyncRequest.NodesForSync, api.NodeForSync{
			Name:     testNodeNames[nodeIndex],
			NodeInfo: *nodeInfos[listIndex],
		})
		nodeNames = append(nodeNames, testNodeNames[nodeIndex])
	}

	result, err := nodeService.SyncNodes(ctx, clusterUuid, nodesSyncRequest)
	if err != nil || result.Code >= http.StatusBadRequest {
		Fail(fmt.Sprintf("Failed to upsert nodes <%v> in cluster index <%d>, return code: %d",
			nodeNames, clusterUuidIndex, result.Code))
	}
}

func deleteNode(nodeService *services.NodeService, clusterUuid, nodeName string) {
	result, err := nodeService.DeleteNode(ctx, clusterUuid, nodeName)
	if err != nil || result.Code >= http.StatusBadRequest {
		Fail(fmt.Sprintf("Failed deleting node <%s> from cluster <%s>, return code: %d",
			nodeName, clusterUuid, result.Code))
	}
}

func getAndValidateAllNodesInClusterEqualToOriginal(nodeService *services.NodeService,
	clusterUuidIndex int, nodeIndexes []int,
) {
	nodes := validateNumOfNodesInCluster(nodeService, clusterUuidIndex, len(nodeIndexes))

	nodesMap := map[string]api.Node{}
	for _, node := range *nodes {
		nodesMap[node.Name] = node
	}

	nodeIdsMap := map[string]bool{}

	expectedClusterUuid := testClusterUuids[clusterUuidIndex]
	for _, nodeIndex := range nodeIndexes {
		expectedNodeInfo := testNodeInfos[nodeIndex]
		nodeName := testNodeNames[nodeIndex]

		apiNode, found := nodesMap[nodeName]
		ExpectWithOffset(1, found).To(BeTrue(),
			fmt.Sprintf("expected to find node <%s> in cluster index <%d>", nodeName, clusterUuidIndex))
		validateNodesEqual(&apiNode, expectedClusterUuid, nodeName, expectedNodeInfo, 2)
		Expect(apiNode.Id).ToNot(BeEmpty(), "node's id")
		Expect(nodeIdsMap[apiNode.Id]).To(BeFalse(), "node's id should be unique")
		nodeIdsMap[apiNode.Id] = true
	}
}

func getNodesInCluster(nodeService *services.NodeService, clusterUuidIndex int) *[]api.Node {
	clusterUuid := testClusterUuids[clusterUuidIndex]
	result, err := nodeService.GetTenantNodes(ctx, []string{fmt.Sprintf("clusterUuid==%s", clusterUuid)}, "", "", 0, 0, "")
	if err != nil || result.Code >= http.StatusBadRequest {
		Fail(fmt.Sprintf("Failed to get nodes from cluster index <%d>, return code: %d",
			clusterUuidIndex, result.Code))
	}

	return httpResponseBodyToNodes(result)
}

func validateNumOfNodesInCluster(nodeService *services.NodeService, clusterUuidIndex int, expectedNumOfNodes int) *[]api.Node {
	nodes := getNodesInCluster(nodeService, clusterUuidIndex)
	ExpectWithOffset(1, nodes).ToNot(BeNil(), "expected get nodes to succeed")
	ExpectWithOffset(1, len(*nodes)).To(Equal(expectedNumOfNodes), "expected num of nodes in cluster")
	return nodes
}

func validateNodesEqual(actual *api.Node,
	expectedClusterUuid, expectedNodeName string, expectedNodeInfo *api.NodeInfo, offset int,
) {
	fillNodeNilValuesIfNeeded(actual)
	fillNilValuesIfNeeded(expectedNodeInfo)

	ExpectWithOffset(offset, actual.Name).To(Equal(expectedNodeName), "node name")
	ExpectWithOffset(offset, actual.ClusterUuid).To(Equal(expectedClusterUuid), "node's cluster uuid")
	ExpectWithOffset(offset, actual.NodePool).To(Equal(expectedNodeInfo.NodePool), "node's node pool")
	if expectedNodeInfo.GpuInfo == nil {
		ExpectWithOffset(offset, actual.GpuInfo).To(BeNil(), "node's gpu type")
	} else {
		ExpectWithOffset(offset, actual.GpuInfo.GpuType).To(Equal(expectedNodeInfo.GpuInfo.GpuType), "node's gpu type")
		ExpectWithOffset(offset, actual.GpuInfo.GpuCount).To(Equal(expectedNodeInfo.GpuInfo.GpuCount), "node's gpu count")
		ExpectWithOffset(offset, actual.GpuInfo.GpuMemoryBytes).To(Equal(expectedNodeInfo.GpuInfo.GpuMemoryBytes), "node's gpu memory")
	}
	ExpectWithOffset(offset, actual.Status).To(Equal(expectedNodeInfo.Status), "node's status")
	ExpectWithOffset(offset, actual.NvLinkDomainUid).To(Equal(expectedNodeInfo.NvLinkDomainUid), "node's NvLinkDomainUid")
	ExpectWithOffset(offset, actual.NvLinkCliqueId).To(Equal(expectedNodeInfo.NvLinkCliqueId), "node's NvLinkCliqueId")
	ExpectWithOffset(offset, actual.Numa).To(Equal(expectedNodeInfo.Numa), "node's NUMA info")
	ExpectWithOffset(offset, actual.Conditions).To(BeEquivalentTo(expectedNodeInfo.Conditions), "node's conditions")
	ExpectWithOffset(offset, actual.Taints).To(BeEquivalentTo(expectedNodeInfo.Taints), "node's taints")
	ExpectWithOffset(offset, roundedTime(actual.CreatedAt).Equal(roundedTime(expectedNodeInfo.CreatedAt))).To(BeTrue(),
		fmt.Sprintf("node's created at; actual: %v, expected: %v", actual.CreatedAt, expectedNodeInfo.CreatedAt))
	ExpectWithOffset(offset, actual.NetworkTopologyLabels).To(BeEquivalentTo(expectedNodeInfo.NetworkTopologyLabels), "node's NetworkTopologyLabels")
}

func roundedTime(t time.Time) time.Time {
	return t.Round(time.Millisecond)
}

func fillNilValuesIfNeeded(node *api.NodeInfo) {
	if node.Conditions == nil {
		node.Conditions = []api.NodeStatusConditionDetails{}
	}
	if node.Taints == nil {
		node.Taints = []api.NodeTaint{}
	}
}

func fillNodeNilValuesIfNeeded(node *api.Node) {
	if node.Conditions == nil {
		node.Conditions = []api.NodeStatusConditionDetails{}
	}
	if node.Taints == nil {
		node.Taints = []api.NodeTaint{}
	}
}

func numaNodeModel(name string, cpuCores float64, cpuMemoryBytes int64, gpus int32) models.NodeNuma {
	return models.NodeNuma{
		Name:                    name,
		TotalCpuCores:           cpuCores,
		AllocatedCpuCores:       1,
		TotalCpuMemoryBytes:     cpuMemoryBytes,
		AllocatedCpuMemoryBytes: 1024,
		TotalGpus:               gpus,
		AllocatedGpus:           0,
	}
}

func validateCountNodes(ctx context.Context, nodeService *services.NodeService, clusterUuid string, filterBy []string, search string,
	expectedCount int64,
) {
	result, _ := nodeService.CountNodes(ctx, clusterUuid, filterBy, search)
	Expect(result.Code).To(Equal(http.StatusOK))
	count := result.Body.(api.CountNodes200Response).Count
	Expect(count).To(Equal(expectedCount))
}

func validateCountTenantNodes(ctx context.Context, nodeService *services.NodeService, filterBy []string, search string,
	expectedCount int64,
) {
	result, _ := nodeService.CountTenantNodes(ctx, filterBy, search)
	Expect(result.Code).To(Equal(http.StatusOK))
	count := result.Body.(api.CountNodes200Response).Count
	Expect(count).To(Equal(expectedCount))
}
