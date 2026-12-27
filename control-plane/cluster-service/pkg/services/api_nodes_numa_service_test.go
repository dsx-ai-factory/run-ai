/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_test

import (
	"context"
	"net/http"
	"reflect"

	authorization_api "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	authorization_utils "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/helpers"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	bc_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/mocks/pkg/clients/backend"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services"
	dao_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/mocks"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
	"k8s.io/utils/ptr"
)

var _ = Describe("Node NUMA service", func() {
	const tenantId = int32(40872)

	var (
		testCtx     context.Context
		nodeService *services.NodeService
		nodeDao     *dao_mocks.NodeDao
		nodeNumaDao *dao_mocks.NodeNumaDao
		clusterId   uuid.UUID
	)

	numaDetails := func(name string, cpu float64, memory int64, gpus int32) api.NumaNodeDetails {
		return api.NumaNodeDetails{
			Name:                    name,
			TotalCpuCores:           cpu,
			AllocatedCpuCores:       1,
			TotalCpuMemoryBytes:     memory,
			AllocatedCpuMemoryBytes: 1024,
			TotalGpus:               gpus,
			AllocatedGpus:           0,
		}
	}

	syncNuma := func(request api.NumaNodesSyncRequest) api.ImplResponse {
		response, err := nodeService.SyncNumaNodes(testCtx, clusterId.String(), request)
		Expect(err).NotTo(HaveOccurred())
		return response
	}

	snapshotNames := func(snapshots []dao.NodeNumaSnapshot) map[string][]string {
		names := map[string][]string{}
		for _, snapshot := range snapshots {
			numaNames := []string{}
			for _, numaNode := range snapshot.NumaNodes {
				numaNames = append(numaNames, numaNode.Name)
			}
			names[snapshot.NodeName] = numaNames
		}
		return names
	}

	BeforeEach(func() {
		testCtx = context.WithValue(context.Background(), runaictx.CfTenantId, "40872")
		testCtx = context.WithValue(testCtx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{
			Tenants: []string{"40872"},
		})
		nodeDao = dao_mocks.NewNodeDao(GinkgoT())
		nodeNumaDao = dao_mocks.NewNodeNumaDao(GinkgoT())
		tenantSettingsClient := &bc_mocks.TenantSettingsClient{}
		clusterDao := dao_mocks.NewClusterDao(GinkgoT())
		nodeService = services.NewNodeService(tenantSettingsClient, nil, clusterDao, nodeDao, nodeNumaDao)
		clusterId = uuid.New()
	})

	It("syncs snapshots and returns extended node details", func() {
		var synced []dao.NodeNumaSnapshot
		nodeNumaDao.On("SyncNumaNodes", mock.Anything, mock.Anything, tenantId, clusterId, false, "", "").
			Run(func(args mock.Arguments) {
				synced = args.Get(1).([]dao.NodeNumaSnapshot)
			}).Return([]string{"node-a"}, nil, nil).Once()

		response := syncNuma(api.NumaNodesSyncRequest{
			Nodes: []api.NodeNumaForSync{{
				Name: "node-a",
				NumaNodes: []api.NumaNodeDetails{
					numaDetails("node-0", 24.5, 64*1024*1024*1024, 4),
					numaDetails("node-1", 24.5, 64*1024*1024*1024, 4),
				},
			}},
		})
		Expect(response.Code).To(Equal(http.StatusNoContent))
		Expect(synced).To(HaveLen(1))
		Expect(synced[0].NodeName).To(Equal("node-a"))
		Expect(synced[0].NumaNodes).To(HaveLen(2))

		nodeId := uuid.New()
		node := &models.Node{
			ID:                    nodeId,
			Name:                  "node-a",
			ClusterUuid:           clusterId.String(),
			TenantId:              tenantId,
			Status:                "Ready",
			NodePool:              "default",
			TopologyManagerPolicy: ptr.To(string(api.TOPOLOGYMANAGERPOLICY_RESTRICTED)),
		}
		nodeDao.On("GetNodeById", mock.Anything, tenantId, nodeId.String(), mock.Anything).Return(node, nil).Once()
		nodeNumaDao.On("GetNumaNodes", mock.Anything, tenantId, nodeId).Return(synced[0].NumaNodes, nil).Once()

		getResponse, err := nodeService.GetNode(testCtx, nodeId.String())
		Expect(err).NotTo(HaveOccurred())
		Expect(getResponse.Code).To(Equal(http.StatusOK))
		extended, ok := getResponse.Body.(api.NodeExtended)
		Expect(ok).To(BeTrue())
		Expect(extended.Name).To(Equal("node-a"))
		Expect(extended.Numa.TopologyManagerPolicy).NotTo(BeNil())
		Expect(*extended.Numa.TopologyManagerPolicy).To(Equal(api.TOPOLOGYMANAGERPOLICY_RESTRICTED))
		Expect(extended.Numa.Nodes).To(HaveLen(2))
		Expect(extended.Numa.Nodes[0].Name).To(Equal("node-0"))
		Expect(extended.Numa.Nodes[0].TotalCpuCores).To(Equal(24.5))
		Expect(extended.Numa.Nodes[1].TotalGpus).To(Equal(int32(4)))
	})

	It("preserves successful node snapshots when another node fails", func() {
		bothNodes := mock.MatchedBy(func(snapshots []dao.NodeNumaSnapshot) bool {
			return reflect.DeepEqual(snapshotNames(snapshots), map[string][]string{"node-b": {"node-0"}, "missing-node": {}})
		})
		nodeNumaDao.On("SyncNumaNodes", mock.Anything, bothNodes, tenantId, clusterId, false, "", "").
			Return([]string{"node-b"}, []string{"missing-node"}, nil).Once()

		response := syncNuma(api.NumaNodesSyncRequest{
			Nodes: []api.NodeNumaForSync{
				{
					Name:      "node-b",
					NumaNodes: []api.NumaNodeDetails{numaDetails("node-0", 8, 16*1024*1024*1024, 1)},
				},
				{
					Name:      "missing-node",
					NumaNodes: []api.NumaNodeDetails{},
				},
			},
		})
		Expect(response.Code).To(Equal(http.StatusInternalServerError))
	})

	It("rejects an inverted full-sync range before persisting snapshots", func() {
		response := syncNuma(api.NumaNodesSyncRequest{
			Nodes: []api.NodeNumaForSync{{
				Name:      "node-c",
				NumaNodes: []api.NumaNodeDetails{numaDetails("not-synced", 8, 16*1024*1024*1024, 1)},
			}},
			DeleteMissing: true,
			From:          "node-z",
			To:            "node-a",
		})
		Expect(response.Code).To(Equal(http.StatusBadRequest))
	})

	It("deletes only missing node snapshots inside the requested full-sync range", func() {
		onlyNodeB := mock.MatchedBy(func(snapshots []dao.NodeNumaSnapshot) bool {
			return reflect.DeepEqual(snapshotNames(snapshots), map[string][]string{"node-b": {"new-node-0"}})
		})
		nodeNumaDao.On("SyncNumaNodes", mock.Anything, onlyNodeB, tenantId, clusterId, true, "node-a", "node-b").
			Return([]string{"node-b"}, nil, nil).Once()

		response := syncNuma(api.NumaNodesSyncRequest{
			Nodes: []api.NodeNumaForSync{{
				Name:      "node-b",
				NumaNodes: []api.NumaNodeDetails{numaDetails("new-node-0", 6, 8*1024*1024*1024, 0)},
			}},
			DeleteMissing: true,
			From:          "node-a",
			To:            "node-b",
		})
		Expect(response.Code).To(Equal(http.StatusNoContent))
	})
})
