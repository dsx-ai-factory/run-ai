/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_test

import (
	"context"
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	bc_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/mocks/pkg/clients/backend"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services"
	dao_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/mocks"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/google/uuid"
	"github.com/lib/pq"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

var _ = Describe("NodeService GetNodeInternal tests", func() {
	internalSelectFields := []string{"name", "cluster_uuid", "network_topology_label_values"}

	var (
		nodeService           *services.NodeService
		nodeDao               *dao_mocks.NodeDao
		ctxInternal           context.Context
		testInternalClusterId string
	)

	BeforeEach(func() {
		tenantSettingsClient := &bc_mocks.TenantSettingsClient{}
		nodeDao = dao_mocks.NewNodeDao(GinkgoT())
		clusterDao := dao_mocks.NewClusterDao(GinkgoT())
		nodeNumaDao := dao_mocks.NewNodeNumaDao(GinkgoT())
		nodeService = services.NewNodeService(tenantSettingsClient, nil, clusterDao, nodeDao, nodeNumaDao)

		ctxInternal = context.WithValue(context.Background(), runaictx.CfTenantId, "1")
		testInternalClusterId = uuid.NewString()
	})

	expectGetNodeInternal := func(nodeName string, labels *pq.StringArray) {
		node := &models.Node{
			Name:                       nodeName,
			ClusterUuid:                testInternalClusterId,
			TenantId:                   1,
			Status:                     "Ready",
			NodePool:                   "default",
			GpuType:                    "A100",
			GpuCount:                   8,
			NetworkTopologyLabelValues: labels,
		}
		nodeDao.On("GetNodeInternal", mock.Anything, int32(1), testInternalClusterId, nodeName, internalSelectFields).Return(node, nil).Once()
	}

	Context("GetNodeInternal", func() {
		It("should successfully retrieve node with topology labels", func() {
			networkTopologyLabelValues := pq.StringArray{"zone/rack-1", "rack/shelf-2", "shelf/node-3"}
			expectGetNodeInternal("test-node-1", &networkTopologyLabelValues)

			response, err := nodeService.GetNodeInternal(ctxInternal, testInternalClusterId, "test-node-1")

			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			nodeInternal, ok := response.Body.(api.NodeInternal)
			Expect(ok).To(BeTrue(), "Response body should be of type NodeInternal")
			Expect(nodeInternal.Name).To(Equal("test-node-1"))
			Expect(nodeInternal.ClusterUuid).To(Equal(testInternalClusterId))
			Expect(nodeInternal.NetworkTopologyLabelValues).NotTo(BeNil())
			Expect(*nodeInternal.NetworkTopologyLabelValues).To(HaveLen(3))
			Expect(*nodeInternal.NetworkTopologyLabelValues).To(ContainElements("zone/rack-1", "rack/shelf-2", "shelf/node-3"))
		})

		It("should successfully retrieve node without topology labels", func() {
			expectGetNodeInternal("test-node-2", nil)

			response, err := nodeService.GetNodeInternal(ctxInternal, testInternalClusterId, "test-node-2")

			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			nodeInternal, ok := response.Body.(api.NodeInternal)
			Expect(ok).To(BeTrue(), "Response body should be of type NodeInternal")
			Expect(nodeInternal.Name).To(Equal("test-node-2"))
			Expect(nodeInternal.ClusterUuid).To(Equal(testInternalClusterId))
			Expect(nodeInternal.NetworkTopologyLabelValues).To(BeNil())
		})

		It("should return error for non-existent node", func() {
			notFound := api.NewError(http.StatusNotFound, "Failed to get node", nil)
			nodeDao.On("GetNodeInternal", mock.Anything, int32(1), testInternalClusterId, "non-existent-node", internalSelectFields).Return(nil, notFound).Once()

			response, err := nodeService.GetNodeInternal(ctxInternal, testInternalClusterId, "non-existent-node")

			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusNotFound))

			apiError, ok := response.Body.(api.Error)
			Expect(ok).To(BeTrue(), "Response body should be of type Error")
			Expect(apiError.Message).To(ContainSubstring("Failed to get node"))
		})

		It("should retrieve node with empty topology labels array", func() {
			emptyNetworkTopologyLabelValues := pq.StringArray{}
			expectGetNodeInternal("test-node-3", &emptyNetworkTopologyLabelValues)

			response, err := nodeService.GetNodeInternal(ctxInternal, testInternalClusterId, "test-node-3")

			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			nodeInternal, ok := response.Body.(api.NodeInternal)
			Expect(ok).To(BeTrue(), "Response body should be of type NodeInternal")
			Expect(nodeInternal.Name).To(Equal("test-node-3"))
			Expect(nodeInternal.ClusterUuid).To(Equal(testInternalClusterId))
			Expect(nodeInternal.NetworkTopologyLabelValues).NotTo(BeNil())
			Expect(*nodeInternal.NetworkTopologyLabelValues).To(HaveLen(0))
		})

		It("should only return internal fields (name, cluster_uuid, network_topology_label_values)", func() {
			networkTopologyLabelValues := pq.StringArray{"zone/rack-1", "rack/shelf-2", "shelf/node-3"}
			expectGetNodeInternal("test-node-1", &networkTopologyLabelValues)

			response, err := nodeService.GetNodeInternal(ctxInternal, testInternalClusterId, "test-node-1")

			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			nodeInternal, ok := response.Body.(api.NodeInternal)
			Expect(ok).To(BeTrue(), "Response body should be of type NodeInternal")

			Expect(nodeInternal.Name).NotTo(BeEmpty())
			Expect(nodeInternal.ClusterUuid).NotTo(BeEmpty())
			Expect(*nodeInternal.NetworkTopologyLabelValues).To(ContainElements("zone/rack-1", "rack/shelf-2", "shelf/node-3"))
		})
	})
})
