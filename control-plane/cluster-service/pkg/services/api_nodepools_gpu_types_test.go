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
	"time"

	authorization_api "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	authorization_utils "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/helpers"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	bc_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/mocks/pkg/clients/backend"
	clusterclient "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client"
	clusterapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services"
	org_unit_service_client_mock "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/mocks"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

var _ = Describe("Nodepool gpu types", Ordered, func() {
	const (
		tenantId    = int32(40873)
		tenantIdStr = "40873"

		v100        = "Tesla-V100"
		h100        = "NVIDIA-H100-80GB-HBM3"
		v100Memory  = int64(34359738368)
		h100Memory  = int64(85899345920)
		halfH100Mem = int64(42949672960)

		homogeneousPool   = "gpu-homogeneous"
		heterogeneousPool = "gpu-heterogeneous"
		mixedMemoryPool   = "gpu-mixed-memory"
		unknownMemoryPool = "gpu-unknown-memory"
		noMemoryPool      = "gpu-no-memory"
		cpuOnlyPool       = "cpu-only"
		sharedNamePool    = "shared-name"
	)

	var (
		testCtx         context.Context
		nodepoolService api.NodePoolsAPIServicer
		nodeService     *services.NodeService
		cluster         *models.Cluster
		otherCluster    *models.Cluster
		createdIds      []string
	)

	createNodepool := func(clusterId, name string) string {
		response, err := nodepoolService.CreateNodepool(testCtx, api.NodepoolCreateFields{
			Name:       name,
			LabelKey:   "pool",
			LabelValue: name,
			ClusterId:  clusterId,
		})
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusCreated), "create nodepool %s failed: %v", name, response.Body)

		id := response.Body.(api.Nodepool).Id
		createdIds = append(createdIds, id)
		return id
	}

	addNode := func(clusterId, nodeName, nodepoolName string, gpuInfo *api.GpuInfo) {
		response, err := nodeService.UpsertNode(testCtx, clusterId, nodeName, api.NodeInfo{
			Status:    "Ready",
			NodePool:  nodepoolName,
			CreatedAt: time.Now(),
			GpuInfo:   gpuInfo,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusNoContent))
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

	listMinimal := func(clusterId string) []api.NodepoolMinimal {
		response, err := nodepoolService.GetNodepoolsMinimal(
			testCtx, []string{fmt.Sprintf("clusterId==%s", clusterId)}, "", "asc", 0, 0)
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusOK))
		return response.Body.(api.GetNodepoolsMinimal200Response).Nodepools
	}

	BeforeAll(func() {
		testCtx = context.WithValue(context.Background(), runaictx.CfTenantId, tenantIdStr)
		testCtx = context.WithValue(testCtx, runaictx.CfSubjectID, "gpu-types-test-user")
		testCtx = context.WithValue(testCtx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{
			Tenants: []string{tenantIdStr},
		})
		testCtx = addAuditToCtx(testCtx)

		tenantSettingsClient := &bc_mocks.TenantSettingsClient{}
		tenantSettingsClient.On("GetOPRSetting", mock.Anything).Return(true, nil)
		orgClient := &org_unit_service_client_mock.IOrgUnitClient{}
		orgClient.On("NodePoolCreated", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
		orgClient.On("NodePoolDeleted", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
		orgClient.On("DefaultNodePoolCreated", mock.Anything, mock.Anything, mock.Anything).Return(nil)

		nodepoolService = services.NewNodePoolsApiService(tenantSettingsClient, orgClient, nil)
		nodeService = services.NewNodeService(tenantSettingsClient, nil)

		var dbErr *api.Error
		cluster, dbErr = dao.CreateCluster(testCtx, &models.Cluster{
			Name:     clusterNameGenerator.Generate("nodepool-gpu-types"),
			TenantId: tenantId,
			Domain:   "gpu-types.test",
			Version:  "3.0.0",
		})
		Expect(dbErr).To(BeNil())

		otherCluster, dbErr = dao.CreateCluster(testCtx, &models.Cluster{
			Name:     clusterNameGenerator.Generate("nodepool-gpu-types"),
			TenantId: tenantId,
			Domain:   "gpu-types.test",
			Version:  "3.0.0",
		})
		Expect(dbErr).To(BeNil())

		clusterId := cluster.ID.String()
		for _, name := range []string{
			homogeneousPool, heterogeneousPool, mixedMemoryPool, unknownMemoryPool, noMemoryPool,
			cpuOnlyPool, sharedNamePool,
		} {
			createNodepool(clusterId, name)
		}
		createNodepool(otherCluster.ID.String(), sharedNamePool)

		addNode(clusterId, "homogeneous-a", homogeneousPool, &api.GpuInfo{GpuType: h100, GpuCount: 8, GpuMemoryBytes: h100Memory})
		addNode(clusterId, "homogeneous-b", homogeneousPool, &api.GpuInfo{GpuType: h100, GpuCount: 4, GpuMemoryBytes: h100Memory})

		addNode(clusterId, "heterogeneous-a", heterogeneousPool, &api.GpuInfo{GpuType: h100, GpuCount: 8, GpuMemoryBytes: h100Memory})
		addNode(clusterId, "heterogeneous-b", heterogeneousPool, &api.GpuInfo{GpuType: v100, GpuCount: 2, GpuMemoryBytes: v100Memory})

		addNode(clusterId, "mixed-memory-a", mixedMemoryPool, &api.GpuInfo{GpuType: h100, GpuCount: 8, GpuMemoryBytes: h100Memory})
		addNode(clusterId, "mixed-memory-b", mixedMemoryPool, &api.GpuInfo{GpuType: h100, GpuCount: 1, GpuMemoryBytes: halfH100Mem})

		addNode(clusterId, "unknown-memory-a", unknownMemoryPool, &api.GpuInfo{GpuType: h100, GpuCount: 8, GpuMemoryBytes: h100Memory})
		addNode(clusterId, "unknown-memory-b", unknownMemoryPool, &api.GpuInfo{GpuType: h100, GpuCount: 4})

		// An old cluster reports its GPU model and count but never per-device memory.
		addNode(clusterId, "no-memory-a", noMemoryPool, &api.GpuInfo{GpuType: v100, GpuCount: 4})
		addNode(clusterId, "no-memory-b", noMemoryPool, &api.GpuInfo{GpuType: v100, GpuCount: 2})

		addNode(clusterId, "cpu-only-a", cpuOnlyPool, nil)

		addNode(otherCluster.ID.String(), "other-cluster-a", sharedNamePool,
			&api.GpuInfo{GpuType: v100, GpuCount: 3, GpuMemoryBytes: v100Memory})
	})

	Context("internal cluster nodes list", func() {
		const key = "vendor.example/model"
		const modelFilter = "labelKey=" + key + "&labelValue=H100"
		var clusterID, poolID, secondID string
		var router http.Handler

		BeforeAll(func() {
			clusterID = cluster.ID.String()
			poolID = createNodepool(clusterID, "placement")
			secondID = createNodepool(clusterID, "second-placement")
			createNodepool(otherCluster.ID.String(), "placement")
			put := func(clusterID, name, pool string, labels map[string]string) {
				GinkgoHelper()
				res, err := nodeService.UpsertNode(testCtx, clusterID, name, api.NodeInfo{
					Status: "Ready", CreatedAt: time.Now(), NodePool: pool, Labels: labels,
				})
				Expect(err).NotTo(HaveOccurred())
				Expect(res.Code).To(Equal(http.StatusNoContent))
			}
			put(clusterID, "worker-07", "placement", map[string]string{key: "H100", "worker": ""})
			put(clusterID, "worker-08", "second-placement", map[string]string{key: "H100"})
			put(clusterID, "worker-09", "placement", map[string]string{key: "h100"})
			put(clusterID, "worker-10", "placement", map[string]string{"another/model": "H100"})
			put(otherCluster.ID.String(), "foreign-worker", "placement", map[string]string{key: "H100"})
			router = api.NewRouter(api.NewNodesAPIController(nodeService))
		})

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
			Expect(list(testCtx, clusterID, modelFilter)).To(Equal([]api.NodeSummary{first, second}))
			Expect(list(testCtx, clusterID, modelFilter+"&nodePoolIds="+secondID)).To(Equal([]api.NodeSummary{second}))
			Expect(list(testCtx, clusterID, "labelKey=worker&labelValue=")).To(Equal([]api.NodeSummary{first}))
			Expect(list(testCtx, clusterID, "nodePoolIds="+secondID)).To(Equal([]api.NodeSummary{second}))
			Expect(list(testCtx, clusterID, modelFilter+"&nodePoolIds=")).To(BeEmpty())
			Expect(list(testCtx, otherCluster.ID.String(), modelFilter+"&nodePoolIds="+poolID)).To(BeEmpty())
			otherTenant := context.WithValue(testCtx, runaictx.CfTenantId, "715")
			Expect(list(otherTenant, clusterID, "")).To(BeEmpty())
		})

		It("pages the matches in node-name order through the cluster client", func() {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				router.ServeHTTP(w, r.WithContext(testCtx))
			}))
			DeferCleanup(server.Close)
			client := clusterclient.NewClusterClient(server.URL)
			pools := []string{secondID, poolID}
			Expect(client.GetNodesInternal(testCtx, clusterID, pools, key, "H100", 0, 1)).
				To(Equal([]clusterapi.NodeSummary{{Name: "worker-07", NodePoolId: poolID}}))
			Expect(client.GetNodesInternal(testCtx, clusterID, pools, key, "H100", 1, 1)).
				To(Equal([]clusterapi.NodeSummary{{Name: "worker-08", NodePoolId: secondID}}))
			Expect(client.GetNodesInternal(testCtx, clusterID, pools, key, "H100", 2, 1)).To(BeEmpty())
			Expect(client.GetNodesInternal(testCtx, clusterID, []string{}, key, "H100", 0, 1)).To(BeEmpty())
		})

		DescribeTable("rejects incomplete label filters and invalid pagination", func(query string) {
			Expect(get(testCtx, clusterID, query).Code).To(Equal(http.StatusBadRequest))
		},
			Entry("key alone", "labelKey=model"),
			Entry("value alone", "labelValue=H100"),
			Entry("empty key", "labelKey=&labelValue=H100"),
			Entry("negative offset", "offset=-1"),
			Entry("zero limit", "limit=0"),
			Entry("limit over 500", "limit=501"),
		)

		It("excludes nodes in deleting pools", func() {
			Expect(dao.SetNodepoolPhase(testCtx, tenantId, "gpu-types-test-user", poolID, api.NODEPOOLPHASE_DELETING)).To(Succeed())
			nodes := list(testCtx, clusterID, modelFilter+"&nodePoolIds="+poolID+","+secondID)
			Expect(nodes).To(Equal([]api.NodeSummary{{Name: "worker-08", NodePoolId: secondID}}))
		})
	})
	AfterAll(func() {
		for _, id := range createdIds {
			Expect(dao.DeleteNodepool(testCtx, tenantId, "", id)).To(BeNil())
		}
		for _, c := range []*models.Cluster{cluster, otherCluster} {
			if c == nil {
				continue
			}
			Expect(dao.DeleteClusterNodes(testCtx, tenantId, c.ID.String())).To(Succeed())
			Expect(dao.DeleteCluster(testCtx, c.ID.String(), tenantId)).To(BeNil())
		}
	})

	Context("metadata (minimal) endpoint", func() {
		It("marks only product labels matching the reported GPU type within the same pool", func() {
			const labelKey = "nvidia.com/gpu.product"
			const poolName = "gpu-label-sources"
			clusterID := cluster.ID.String()
			createNodepool(clusterID, poolName)
			for _, node := range []struct {
				name    string
				gpuType string
				labels  map[string]string
			}{
				{"label-match", h100, map[string]string{labelKey: h100}},
				{"same-model-without-label", h100, nil},
				{"case-mismatch", v100, map[string]string{labelKey: "tesla-v100"}},
				{"another-label-key", "OtherModel", map[string]string{"vendor.example/model": "OtherModel"}},
			} {
				response, err := nodeService.UpsertNode(testCtx, clusterID, node.name, api.NodeInfo{
					Status: "Ready", NodePool: poolName, CreatedAt: time.Now(), Labels: node.labels,
					GpuInfo: &api.GpuInfo{GpuType: node.gpuType, GpuCount: 1},
				})
				Expect(err).NotTo(HaveOccurred())
				Expect(response.Code).To(Equal(http.StatusNoContent))
			}
			pools := listMinimal(clusterID)
			Expect(gpuTypesOf(pools, poolName)).To(ConsistOf(
				api.NodepoolGpuTypeDetails{Type: h100, HasNvidiaProductLabel: true, TotalDevices: 2, MaxDevicesPerNode: 1},
				api.NodepoolGpuTypeDetails{Type: v100, TotalDevices: 1, MaxDevicesPerNode: 1},
				api.NodepoolGpuTypeDetails{Type: "OtherModel", TotalDevices: 1, MaxDevicesPerNode: 1},
			))
			Expect(gpuTypesOf(pools, homogeneousPool)[0].HasNvidiaProductLabel).To(BeFalse())
		})

		It("reports the largest matching GPU count on one node instead of the pool total", func() {
			body, err := json.Marshal(gpuTypesOf(listMinimal(cluster.ID.String()), homogeneousPool))
			Expect(err).NotTo(HaveOccurred())
			Expect(body).To(MatchJSON(`[{"type":"NVIDIA-H100-80GB-HBM3","gpuMemoryBytes":85899345920,"totalDevices":12,"maxDevicesPerNode":8}]`))
		})

		It("sums devices of a single gpu type across the pool's nodes", func() {
			Expect(gpuTypesOf(listMinimal(cluster.ID.String()), homogeneousPool)).To(ConsistOf(
				api.NodepoolGpuTypeDetails{Type: h100, GpuMemoryBytes: h100Memory, TotalDevices: 12, MaxDevicesPerNode: 8},
			))
		})

		It("reports an entry per gpu type in a heterogeneous pool", func() {
			Expect(gpuTypesOf(listMinimal(cluster.ID.String()), heterogeneousPool)).To(ConsistOf(
				api.NodepoolGpuTypeDetails{Type: h100, GpuMemoryBytes: h100Memory, TotalDevices: 8, MaxDevicesPerNode: 8},
				api.NodepoolGpuTypeDetails{Type: v100, GpuMemoryBytes: v100Memory, TotalDevices: 2, MaxDevicesPerNode: 2},
			))
		})

		It("splits one gpu type into an entry per memory size", func() {
			Expect(gpuTypesOf(listMinimal(cluster.ID.String()), mixedMemoryPool)).To(ConsistOf(
				api.NodepoolGpuTypeDetails{Type: h100, GpuMemoryBytes: h100Memory, TotalDevices: 8, MaxDevicesPerNode: 8},
				api.NodepoolGpuTypeDetails{Type: h100, GpuMemoryBytes: halfH100Mem, TotalDevices: 1, MaxDevicesPerNode: 1},
			))
		})

		// Devices whose nodes never reported memory keep their own entry: folding them into the
		// known-memory one would hand the submission form GB figures for devices nobody measured.
		It("keeps devices with unknown memory in a separate entry from the same model", func() {
			Expect(gpuTypesOf(listMinimal(cluster.ID.String()), unknownMemoryPool)).To(ConsistOf(
				api.NodepoolGpuTypeDetails{Type: h100, GpuMemoryBytes: h100Memory, TotalDevices: 8, MaxDevicesPerNode: 8},
				api.NodepoolGpuTypeDetails{Type: h100, TotalDevices: 4, MaxDevicesPerNode: 4},
			))
		})

		// A cluster that predates per-device memory sync reports no memory at all. Its GPU model
		// and device count still have to come through.
		It("reports the model and device count for a cluster that reports no memory", func() {
			Expect(gpuTypesOf(listMinimal(cluster.ID.String()), noMemoryPool)).To(ConsistOf(
				api.NodepoolGpuTypeDetails{Type: v100, TotalDevices: 6, MaxDevicesPerNode: 4},
			))
		})

		It("returns nothing for a pool without gpu nodes", func() {
			Expect(gpuTypesOf(listMinimal(cluster.ID.String()), cpuOnlyPool)).To(BeEmpty())
		})

		It("does not leak gpu types between same-named pools in different clusters", func() {
			Expect(gpuTypesOf(listMinimal(cluster.ID.String()), sharedNamePool)).To(BeEmpty())
			Expect(gpuTypesOf(listMinimal(otherCluster.ID.String()), sharedNamePool)).To(ConsistOf(
				api.NodepoolGpuTypeDetails{Type: v100, GpuMemoryBytes: v100Memory, TotalDevices: 3, MaxDevicesPerNode: 3},
			))
		})

		It("returns gpu types when fetching a single nodepool", func() {
			var nodepoolId string
			for _, nodepool := range listMinimal(cluster.ID.String()) {
				if nodepool.Name == homogeneousPool {
					nodepoolId = nodepool.Id
				}
			}
			Expect(nodepoolId).ToNot(BeEmpty())

			response, err := nodepoolService.GetNodepoolMinimal(testCtx, nodepoolId)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))
			Expect(response.Body.(api.NodepoolMinimal).GpuTypes).To(ConsistOf(
				api.NodepoolGpuTypeDetails{Type: h100, GpuMemoryBytes: h100Memory, TotalDevices: 12, MaxDevicesPerNode: 8},
			))
		})
	})

	Context("full endpoint", func() {
		It("returns the same gpu types as the metadata endpoint", func() {
			response, err := nodepoolService.GetNodepools(
				testCtx, []string{fmt.Sprintf("clusterId==%s", cluster.ID.String())}, "", "asc", 0, 0)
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
			Expect(byName[cpuOnlyPool]).To(BeEmpty())
		})
	})
})
