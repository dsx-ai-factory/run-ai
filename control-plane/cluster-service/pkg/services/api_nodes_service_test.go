/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_test

import (
	"context"
	"net/http"
	"slices"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"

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
)

var _ = Describe("NodeService excluded-node filtering", func() {
	const tenantId = int32(1)

	var (
		nodeService *services.NodeService
		nodeDao     *dao_mocks.NodeDao
		ctx         context.Context
		clusterId   string
	)

	nodeForSync := func(name, nodePool string) api.NodeForSync {
		return api.NodeForSync{
			Name: name,
			NodeInfo: api.NodeInfo{
				Status:   "Ready",
				NodePool: nodePool,
			},
		}
	}

	nodeNames := func(nodes *[]models.Node) []string {
		names := make([]string, 0, len(*nodes))
		for _, node := range *nodes {
			names = append(names, node.Name)
		}
		return names
	}

	BeforeEach(func() {
		tenantSettingsClient := &bc_mocks.TenantSettingsClient{}
		nodeDao = dao_mocks.NewNodeDao(GinkgoT())
		clusterDao := dao_mocks.NewClusterDao(GinkgoT())
		nodeNumaDao := dao_mocks.NewNodeNumaDao(GinkgoT())
		nodeService = services.NewNodeService(tenantSettingsClient, nil, clusterDao, nodeDao, nodeNumaDao)

		ctx = context.WithValue(context.Background(), runaictx.CfTenantId, "1")
		ctx = context.WithValue(ctx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{
			Tenants: []string{"1"},
		})
		clusterId = uuid.NewString()
	})

	Context("SyncNodes", func() {
		It("persists managed nodes and skips excluded ones", func() {
			req := api.NodesSyncRequest{
				NodesForSync: []api.NodeForSync{
					nodeForSync("managed-a", "default"),
					nodeForSync("excluded-x", services.ExcludedNodepoolName),
					nodeForSync("managed-b", "gpu-pool"),
				},
			}
			managedOnly := mock.MatchedBy(func(nodes *[]models.Node) bool {
				return slices.Equal(nodeNames(nodes), []string{"managed-a", "managed-b"})
			})
			nodeDao.On("UpsertNodes", mock.Anything, managedOnly, clusterId).Return(nil, nil).Once()
			nodeDao.On("DeleteUnreferencedNodes", mock.Anything, managedOnly, tenantId, clusterId, "", "").Return(nil).Once()

			response, err := nodeService.SyncNodes(ctx, clusterId, req)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusNoContent))
		})

		It("cleans up a stale excluded node already in the DB (self-heal)", func() {
			req := api.NodesSyncRequest{
				NodesForSync: []api.NodeForSync{
					nodeForSync("managed-a", "default"),
				},
			}
			managedOnly := mock.MatchedBy(func(nodes *[]models.Node) bool {
				return slices.Equal(nodeNames(nodes), []string{"managed-a"})
			})
			nodeDao.On("UpsertNodes", mock.Anything, managedOnly, clusterId).Return(nil, nil).Once()
			nodeDao.On("DeleteUnreferencedNodes", mock.Anything, managedOnly, tenantId, clusterId, "", "").Return(nil).Once()

			response, err := nodeService.SyncNodes(ctx, clusterId, req)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusNoContent))
		})
	})

	Context("UpsertNode", func() {
		It("persists a managed node", func() {
			nodeDao.On("UpsertNode", mock.Anything, mock.MatchedBy(func(node *models.Node) bool {
				return node.Name == "managed-single" && node.ClusterUuid == clusterId && node.TenantId == tenantId && node.NodePool == "default"
			})).Return(&dao.UpsertNodeResult{Name: "managed-single"}, nil).Once()

			response, err := nodeService.UpsertNode(ctx, clusterId, "managed-single",
				api.NodeInfo{Status: "Ready", NodePool: "default"})
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusNoContent))
		})
	})
})
