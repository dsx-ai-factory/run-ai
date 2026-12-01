/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/common"
	testing "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/test"
	events "github.com/dsx-ai-factory/run-ai/runai-application-packages/async-events"
	checkerClusterClient "github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/clients/cluster"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("workloads - event tests", func() {
	ctx := testing.SetContext(testing.TestTenant, testing.TestUser, []string{})
	workloadsService := NewWorkloadsService()

	checkerClusterClient.SetMock(checkerClusterClient.NewSimpleMockClient().
		WithCluster(testing.ClusterUuid1, testing.BuildDisplayedCluster(testing.ClusterUuid1, testing.TestDefaultClusterVersion, nil)).
		WithCluster(testing.ClusterUuid2, testing.BuildDisplayedCluster(testing.ClusterUuid2, testing.TestDefaultClusterVersion, nil)))

	Context("basic flow", func() {
		It("deletes only the removed submissions' manifest snapshots for the event tenant", func() {
			db := runaidb.DB()
			clusterId := uuid.NewString()
			insertSnapshot := func(tenantId, id, kind string, count int) {
				GinkgoHelper()
				_, err := db.Exec(`INSERT INTO workloads_v2_snapshots
					(tenant_id, id, snapshot_kind, update_count, cluster_id, project_id, workload_type, name,
					 created_by, created_at, updated_by, updated_at, spec)
					VALUES (?, ?, ?, ?, ?, 'p1', 'Job', 'training', 'creator', now(), 'creator', now(), '{}')`,
					tenantId, id, kind, count, clusterId)
				Expect(err).NotTo(HaveOccurred())
			}
			DeferCleanup(func() {
				_, err := db.Exec("DELETE FROM workloads_v2_snapshots WHERE cluster_id = ?", clusterId)
				Expect(err).NotTo(HaveOccurred())
			})

			var deletedIds []string
			for _, counts := range []int{3, 3, 2, 2, 2, 2} {
				id := uuid.NewString()
				deletedIds = append(deletedIds, id)
				for count := 1; count <= counts; count++ {
					insertSnapshot(testing.TestTenant, id, "manifest", count)
				}
			}
			insertSnapshot(testing.TestTenant, deletedIds[0], "superset_spec", 100)
			insertSnapshot(testing.TestTenant, deletedIds[1], "workflow_spec", 101)
			insertSnapshot(testing.TestTenant2, deletedIds[0], "manifest", 102)
			insertSnapshot(testing.TestTenant, uuid.NewString(), "manifest", 103)

			event := events.NewWorkloadSubmissionsDeleted(testing.TestTenant, deletedIds)
			otherTenant := testing.SetContext(testing.TestTenant2, testing.TestUser, nil)
			Expect(common.HandleWorkloadSubmissionsDeleted(otherTenant, event)).To(HaveOccurred())
			var rows int
			Expect(db.Raw("SELECT count(*) FROM workloads_v2_snapshots WHERE cluster_id = ?", clusterId).Row().Scan(&rows)).To(Succeed())
			Expect(rows).To(Equal(18))

			eventCtx := testing.SetContext(testing.TestTenant, testing.TestUser, nil)
			for range 2 {
				Expect(common.HandleWorkloadSubmissionsDeleted(eventCtx, event)).To(Succeed())
				var remaining []int
				_, err := db.Raw("SELECT update_count FROM workloads_v2_snapshots WHERE cluster_id = ? ORDER BY update_count", clusterId).Scan(&remaining)
				Expect(err).NotTo(HaveOccurred())
				Expect(remaining).To(Equal([]int{100, 101, 102, 103}))
			}
		})

		It("cluster deletion event", func() {
			By("Create workload1 in one cluster")
			workload1 := SetupBaseWorkload(testing.TestUuid1, DefaultProjectId, testing.ClusterUuid1)
			apiResponse, _ := workloadsService.SyncWorkloads(ctx, []string{}, api.WorkloadsSyncRequest{
				ProjectId: DefaultProjectId, Workloads: []api.WorkloadSyncFields{workload1}})
			Expect(apiResponse.Code).To(Equal(http.StatusNoContent))

			By("Validate that workload1 created")
			apiResponse, _ = workloadsService.GetWorkload(ctx, workload1.Id)
			Expect(apiResponse.Code).To(Equal(http.StatusOK))

			By("Create workload2 in another cluster")
			workload2 := SetupBaseWorkload(testing.TestUuid2, AnotherProjectId, testing.ClusterUuid2)
			apiResponse, _ = workloadsService.SyncWorkloads(ctx, []string{}, api.WorkloadsSyncRequest{
				ProjectId: AnotherProjectId, Workloads: []api.WorkloadSyncFields{workload2}})
			Expect(apiResponse.Code).To(Equal(http.StatusNoContent))

			By("Validate that workload2 created")
			apiResponse, _ = workloadsService.GetWorkload(ctx, workload2.Id)
			Expect(apiResponse.Code).To(Equal(http.StatusOK))

			By("triggering cluster deletion event for cluster1")
			delErr := common.HandleClusterDeleteRequest(ctx, &events.ClusterDelete{
				ClusterId: testing.ClusterUuid1,
			})
			Expect(delErr).To(BeNil())

			By("verifying workload1 from project 1 that's in cluster 1 was deleted")
			apiResponse, _ = workloadsService.GetWorkload(ctx, workload1.Id)
			Expect(apiResponse.Code).To(Equal(http.StatusNotFound))

			By("verifying workload2 from project 2 that's in cluster 2 still exist")
			apiResponse, _ = workloadsService.GetWorkload(ctx, workload2.Id)
			Expect(apiResponse.Code).To(Equal(http.StatusOK))
			Expect(apiResponse.Body.(api.WorkloadDetailed).DeletedAt).To(BeNil())

			By("cleanup")
			workloadsService.DeleteWorkload(ctx, workload2.Id)
		})

		It("tenant deletion event", func() {
			By("Create workload1 in cluster1 & tenant1")
			workload1 := SetupBaseWorkload(testing.TestUuid1, DefaultProjectId, testing.ClusterUuid1)
			apiResponse, _ := workloadsService.SyncWorkloads(ctx, []string{}, api.WorkloadsSyncRequest{
				ProjectId: DefaultProjectId, Workloads: []api.WorkloadSyncFields{workload1}})
			Expect(apiResponse.Code).To(Equal(http.StatusNoContent))

			By("Validate that workload1 created")
			apiResponse, _ = workloadsService.GetWorkload(ctx, workload1.Id)
			Expect(apiResponse.Code).To(Equal(http.StatusOK))

			By("Create workload2 in another tenant")
			ctx = testing.SetContext(testing.TestTenant2, testing.TestUser, []string{})
			workload2 := SetupBaseWorkload(testing.TestUuid2, AnotherProjectId, testing.ClusterUuid2)
			apiResponse, _ = workloadsService.SyncWorkloads(ctx, []string{}, api.WorkloadsSyncRequest{
				ProjectId: AnotherProjectId, Workloads: []api.WorkloadSyncFields{workload2}})
			Expect(apiResponse.Code).To(Equal(http.StatusNoContent))

			By("Validate that workload2 created")
			apiResponse, _ = workloadsService.GetWorkload(ctx, workload2.Id)
			Expect(apiResponse.Code).To(Equal(http.StatusOK))

			By("triggering tenant deletion event for tenant1")
			ctx = testing.SetContext(testing.TestTenant, testing.TestUser, []string{})
			delErr := common.HandleTenantDeleteRequest(ctx, &events.TenantDelete{
				TenantId: testing.TestTenant,
			})
			Expect(delErr).To(BeNil())

			By("verifying workload1 from project 1 that's in tenant 1 was deleted")
			apiResponse, _ = workloadsService.GetWorkload(ctx, workload1.Id)
			Expect(apiResponse.Code).To(Equal(http.StatusNotFound))

			By("verifying workload2 from project 2 that's in tenant 2 still exist")
			ctx = testing.SetContext(testing.TestTenant2, testing.TestUser, []string{})
			apiResponse, _ = workloadsService.GetWorkload(ctx, workload2.Id)
			Expect(apiResponse.Code).To(Equal(http.StatusOK))
			Expect(apiResponse.Body.(api.WorkloadDetailed).DeletedAt).To(BeNil())

			By("cleanup")
			workloadsService.DeleteWorkload(ctx, workload2.Id)
		})
	})
})
