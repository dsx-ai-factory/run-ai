/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"

	authorization_api "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	authorization_utils "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/helpers"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	bc_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/mocks/pkg/clients/backend"
	clusterclient "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client"
	clusterapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services"
	dao_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/mocks"
	org_unit_service_client_mock "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/mocks"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
	"k8s.io/utils/ptr"
)

var _ = Describe("Nodepool gpu types", func() {
	const (
		tenantId    = int32(40873)
		tenantIdStr = "40873"

		v100       = "Tesla-V100"
		h100       = "NVIDIA-H100-80GB-HBM3"
		v100Memory = int64(34359738368)
		h100Memory = int64(85899345920)

		homogeneousPool   = "gpu-homogeneous"
		heterogeneousPool = "gpu-heterogeneous"
		cpuOnlyPool       = "cpu-only"
		sharedNamePool    = "shared-name"
	)

	var (
		testCtx         context.Context
		nodepoolService api.NodePoolsAPIServicer
		nodeService     *services.NodeService
		nodepoolDao     *dao_mocks.NodepoolDao
		nodeDao         *dao_mocks.NodeDao
		clusterId       string
		otherClusterId  string
	)

	BeforeEach(func() {
		testCtx = context.WithValue(context.Background(), runaictx.CfTenantId, tenantIdStr)
		testCtx = context.WithValue(testCtx, runaictx.CfSubjectID, "gpu-types-test-user")
		testCtx = context.WithValue(testCtx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{
			Tenants: []string{tenantIdStr},
		})
		testCtx = addAuditToCtx(testCtx)

		clusterDao := dao_mocks.NewClusterDao(GinkgoT())
		clusterDao.On("GetClusterVersion", mock.Anything, mock.Anything, mock.Anything).Return("3.0.0", nil).Maybe()
		nodepoolDao = dao_mocks.NewNodepoolDao(GinkgoT())
		nodeDao = dao_mocks.NewNodeDao(GinkgoT())
		tenantSettingsClient := &bc_mocks.TenantSettingsClient{}
		orgClient := org_unit_service_client_mock.NewIOrgUnitClient(GinkgoT())

		networkTopologyDao := dao_mocks.NewNetworkTopologyDao(GinkgoT())
		nodeNumaDao := dao_mocks.NewNodeNumaDao(GinkgoT())

		nodepoolService = services.NewNodePoolsApiService(tenantSettingsClient, orgClient, nil, clusterDao, nodepoolDao, nodeDao, networkTopologyDao)
		nodeService = services.NewNodeService(tenantSettingsClient, nil, clusterDao, nodeDao, nodeNumaDao)

		clusterId = uuid.NewString()
		otherClusterId = uuid.NewString()
	})

	Context("internal cluster nodes list", func() {
		const key = "vendor.example/model"
		const modelFilter = "labelKey=" + key + "&labelValue=H100"
		const poolID, secondID = "21", "22"
		var router http.Handler

		BeforeEach(func() {
			router = api.NewRouter(api.NewNodesAPIController(nodeService))
		})

		expectListClusterNodes := func(tenant int32, cluster string, poolIDs []string, labelKey, labelValue *string, offset, limit int32, result []api.NodeSummary) {
			nodeDao.On("ListClusterNodes", mock.Anything, tenant, cluster, poolIDs, labelKey, labelValue, offset, limit).Return(result, nil).Once()
		}
		get := func(ctx context.Context, clusterID, query string) *httptest.ResponseRecorder {
			req := httptest.NewRequest(http.MethodGet, "/internal/clusters/"+clusterID+"/nodes?"+query, nil).WithContext(ctx)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			return response
		}
		list := func(ctx context.Context, clusterID, query string) []api.NodeSummary {
			GinkgoHelper()
			response := get(ctx, clusterID, query)
			Expect(response.Code).To(Equal(http.StatusOK), response.Body.String())
			var page api.GetNodesInternal200Response
			Expect(json.Unmarshal(response.Body.Bytes(), &page)).To(Succeed())
			Expect(page.Nodes).NotTo(BeNil())
			return page.Nodes
		}

		It("returns the exact label matches in the current tenant, cluster and pools", func() {
			first := api.NodeSummary{Name: "worker-07", NodePoolId: poolID}
			second := api.NodeSummary{Name: "worker-08", NodePoolId: secondID}
			none := []api.NodeSummary{}
			expectListClusterNodes(tenantId, clusterId, nil, ptr.To(key), ptr.To("H100"), 0, 50, []api.NodeSummary{first, second})
			expectListClusterNodes(tenantId, clusterId, []string{secondID}, ptr.To(key), ptr.To("H100"), 0, 50, []api.NodeSummary{second})
			expectListClusterNodes(tenantId, clusterId, nil, ptr.To("worker"), ptr.To(""), 0, 50, []api.NodeSummary{first})
			expectListClusterNodes(tenantId, clusterId, []string{secondID}, nil, nil, 0, 50, []api.NodeSummary{second})
			expectListClusterNodes(tenantId, clusterId, []string{}, ptr.To(key), ptr.To("H100"), 0, 50, none)
			expectListClusterNodes(tenantId, otherClusterId, []string{poolID}, ptr.To(key), ptr.To("H100"), 0, 50, none)
			expectListClusterNodes(715, clusterId, nil, nil, nil, 0, 50, none)

			Expect(list(testCtx, clusterId, modelFilter)).To(Equal([]api.NodeSummary{first, second}))
			Expect(list(testCtx, clusterId, modelFilter+"&nodePoolIds="+secondID)).To(Equal([]api.NodeSummary{second}))
			Expect(list(testCtx, clusterId, "labelKey=worker&labelValue=")).To(Equal([]api.NodeSummary{first}))
			Expect(list(testCtx, clusterId, "nodePoolIds="+secondID)).To(Equal([]api.NodeSummary{second}))
			Expect(list(testCtx, clusterId, modelFilter+"&nodePoolIds=")).To(BeEmpty())
			Expect(list(testCtx, otherClusterId, modelFilter+"&nodePoolIds="+poolID)).To(BeEmpty())
			otherTenant := context.WithValue(testCtx, runaictx.CfTenantId, "715")
			Expect(list(otherTenant, clusterId, "")).To(BeEmpty())
		})

		It("pages the matches in node-name order through the cluster client", func() {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				router.ServeHTTP(w, r.WithContext(testCtx))
			}))
			DeferCleanup(server.Close)
			client := clusterclient.NewClusterClient(server.URL)
			pools := []string{secondID, poolID}
			expectListClusterNodes(tenantId, clusterId, pools, ptr.To(key), ptr.To("H100"), 0, 1, []api.NodeSummary{{Name: "worker-07", NodePoolId: poolID}})
			expectListClusterNodes(tenantId, clusterId, pools, ptr.To(key), ptr.To("H100"), 1, 1, []api.NodeSummary{{Name: "worker-08", NodePoolId: secondID}})
			expectListClusterNodes(tenantId, clusterId, pools, ptr.To(key), ptr.To("H100"), 2, 1, []api.NodeSummary{})

			Expect(client.GetNodesInternal(testCtx, clusterId, pools, key, "H100", 0, 1)).
				To(Equal([]clusterapi.NodeSummary{{Name: "worker-07", NodePoolId: poolID}}))
			Expect(client.GetNodesInternal(testCtx, clusterId, pools, key, "H100", 1, 1)).
				To(Equal([]clusterapi.NodeSummary{{Name: "worker-08", NodePoolId: secondID}}))
			Expect(client.GetNodesInternal(testCtx, clusterId, pools, key, "H100", 2, 1)).To(BeEmpty())
			Expect(client.GetNodesInternal(testCtx, clusterId, []string{}, key, "H100", 0, 1)).To(BeEmpty())
		})

		DescribeTable("rejects incomplete label filters and invalid pagination", func(query string) {
			Expect(get(testCtx, clusterId, query).Code).To(Equal(http.StatusBadRequest))
		},
			Entry("key alone", "labelKey=model"),
			Entry("value alone", "labelValue=H100"),
			Entry("empty key", "labelKey=&labelValue=H100"),
			Entry("negative offset", "offset=-1"),
			Entry("zero limit", "limit=0"),
			Entry("limit over 500", "limit=501"),
		)
	})

	Context("gpu types per nodepool", func() {
		var nodepoolsByCluster map[string][]models.Nodepool
		var gpuTypes map[dao.NodepoolKey][]api.NodepoolGpuTypeDetails

		BeforeEach(func() {
			nodepoolsByCluster = map[string][]models.Nodepool{
				clusterId: {
					{ID: 1, Name: homogeneousPool, TenantId: tenantId, ClusterId: uuid.MustParse(clusterId)},
					{ID: 2, Name: heterogeneousPool, TenantId: tenantId, ClusterId: uuid.MustParse(clusterId)},
					{ID: 3, Name: cpuOnlyPool, TenantId: tenantId, ClusterId: uuid.MustParse(clusterId)},
					{ID: 4, Name: sharedNamePool, TenantId: tenantId, ClusterId: uuid.MustParse(clusterId)},
				},
				otherClusterId: {
					{ID: 5, Name: sharedNamePool, TenantId: tenantId, ClusterId: uuid.MustParse(otherClusterId)},
				},
			}
			gpuTypes = map[dao.NodepoolKey][]api.NodepoolGpuTypeDetails{
				dao.NewNodepoolKey(clusterId, homogeneousPool): {
					{Type: h100, GpuMemoryBytes: h100Memory, TotalDevices: 12, MaxDevicesPerNode: 8},
				},
				dao.NewNodepoolKey(clusterId, heterogeneousPool): {
					{Type: h100, GpuMemoryBytes: h100Memory, TotalDevices: 8, MaxDevicesPerNode: 8},
					{Type: v100, GpuMemoryBytes: v100Memory, TotalDevices: 2, MaxDevicesPerNode: 2},
				},
				dao.NewNodepoolKey(otherClusterId, sharedNamePool): {
					{Type: v100, GpuMemoryBytes: v100Memory, TotalDevices: 3, MaxDevicesPerNode: 3},
				},
			}
		})

		keysOf := func(nodepools []models.Nodepool) []dao.NodepoolKey {
			keys := make([]dao.NodepoolKey, len(nodepools))
			for i, nodepool := range nodepools {
				keys[i] = dao.NewNodepoolKey(nodepool.ClusterId.String(), nodepool.Name)
			}
			return keys
		}
		expectGpuTypes := func(nodepools []models.Nodepool) {
			nodeDao.On("GetNodepoolsGpuTypes", mock.Anything, tenantId, mock.Anything, keysOf(nodepools)).Return(gpuTypes, nil).Once()
		}
		gpuTypesOf := func(nodepools []api.NodepoolMinimal, name string) []api.NodepoolGpuTypeDetails {
			for _, nodepool := range nodepools {
				if nodepool.Name == name {
					return nodepool.GpuTypes
				}
			}
			Fail(fmt.Sprintf("nodepool %s missing from response", name))
			return nil
		}
		listMinimal := func(clusterID string) []api.NodepoolMinimal {
			nodepools := nodepoolsByCluster[clusterID]
			nodepoolDao.On("GetNodepoolsWithFields", mock.Anything, tenantId, dao.GetNodepoolMinimalFields(), int32(0), int32(0), "asc", mock.Anything, mock.Anything, mock.Anything).
				Return(nodepools, nil).Once()
			expectGpuTypes(nodepools)

			response, err := nodepoolService.GetNodepoolsMinimal(
				testCtx, []string{fmt.Sprintf("clusterId==%s", clusterID)}, "", "asc", 0, 0)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))
			return response.Body.(api.GetNodepoolsMinimal200Response).Nodepools
		}

		Context("metadata (minimal) endpoint", func() {
			It("returns nothing for a pool without gpu nodes", func() {
				Expect(gpuTypesOf(listMinimal(clusterId), cpuOnlyPool)).To(BeEmpty())
			})

			It("does not leak gpu types between same-named pools in different clusters", func() {
				Expect(gpuTypesOf(listMinimal(clusterId), sharedNamePool)).To(BeEmpty())
				Expect(gpuTypesOf(listMinimal(otherClusterId), sharedNamePool)).To(ConsistOf(
					api.NodepoolGpuTypeDetails{Type: v100, GpuMemoryBytes: v100Memory, TotalDevices: 3, MaxDevicesPerNode: 3},
				))
			})

			It("returns gpu types when fetching a single nodepool", func() {
				homogeneous := nodepoolsByCluster[clusterId][0]
				nodepoolDao.On("GetNodepoolMinimalById", mock.Anything, tenantId, dao.GetNodepoolMinimalFields(), "1", mock.Anything).Return(homogeneous, nil).Once()
				expectGpuTypes([]models.Nodepool{homogeneous})

				response, err := nodepoolService.GetNodepoolMinimal(testCtx, "1")
				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusOK))
				Expect(response.Body.(api.NodepoolMinimal).GpuTypes).To(ConsistOf(
					api.NodepoolGpuTypeDetails{Type: h100, GpuMemoryBytes: h100Memory, TotalDevices: 12, MaxDevicesPerNode: 8},
				))
			})
		})

		Context("full endpoint", func() {
			It("returns the same gpu types as the metadata endpoint", func() {
				nodepools := nodepoolsByCluster[clusterId]
				nodepoolDao.On("GetNodepools", mock.Anything, tenantId, mock.Anything, int32(0), int32(0), "asc", mock.Anything, mock.Anything).Return(nodepools, nil).Once()
				expectGpuTypes(nodepools)

				response, err := nodepoolService.GetNodepools(
					testCtx, []string{fmt.Sprintf("clusterId==%s", clusterId)}, "", "asc", 0, 0)
				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusOK))

				byName := map[string][]api.NodepoolGpuTypeDetails{}
				for _, nodepool := range response.Body.(api.GetNodepools200Response).Nodepools {
					byName[nodepool.Name] = nodepool.GpuTypes
				}

				Expect(byName[homogeneousPool]).To(ConsistOf(
					api.NodepoolGpuTypeDetails{Type: h100, GpuMemoryBytes: h100Memory, TotalDevices: 12, MaxDevicesPerNode: 8},
				))
				Expect(byName[heterogeneousPool]).To(ConsistOf(
					api.NodepoolGpuTypeDetails{Type: h100, GpuMemoryBytes: h100Memory, TotalDevices: 8, MaxDevicesPerNode: 8},
					api.NodepoolGpuTypeDetails{Type: v100, GpuMemoryBytes: v100Memory, TotalDevices: 2, MaxDevicesPerNode: 2},
				))
				Expect(byName).To(HaveKeyWithValue(cpuOnlyPool, BeEmpty()))
			})
		})
	})
})
