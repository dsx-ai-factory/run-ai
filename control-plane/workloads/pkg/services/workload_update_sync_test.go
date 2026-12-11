/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	workloadsMgr "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/clients/workloads_mgr"
	workloadsTest "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/test"
	manager "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client"
	managerAPI "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/utils/ptr"
)

var _ = Describe("Forwarding workload update results during workload sync", func() {
	type receivedReport struct {
		path, cluster, tenant, subject string
		entries                        []managerAPI.WorkloadUpdateReportEntry
	}

	ctx := workloadsTest.SetContext(workloadsTest.TestTenant, workloadsTest.TestUser, nil)
	svc := NewWorkloadsService()
	var received chan receivedReport
	var responseStatus atomic.Int32
	var workload api.WorkloadSyncFields
	BeforeEach(func() {
		received = make(chan receivedReport, 8)
		responseStatus.Store(http.StatusNoContent)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var reports []managerAPI.WorkloadUpdateReportEntry
			if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&reports) != nil || len(reports) == 0 {
				http.Error(w, "invalid batch", http.StatusBadRequest)
				return
			}
			received <- receivedReport{r.URL.Path, r.URL.Query().Get("clusterId"), r.Header.Get("X-Runai-Tenant-Id"), r.Header.Get("X-Runai-Subject-Id"), reports}
			w.WriteHeader(int(responseStatus.Load()))
		}))
		DeferCleanup(server.Close)
		previous := workloadsMgr.Get()
		workloadsMgr.SetMock(manager.NewWorkloadsManagerClient(server.URL))
		DeferCleanup(workloadsMgr.SetMock, previous)
		// Project and cluster sync delete missing workloads in their scope.
		projectID := strconv.FormatUint(uint64(uuid.New().ID()), 10)
		workload = SetupBaseWorkload(uuid.NewString(), projectID, uuid.NewString())
		workload.ChildrenIds = nil
		DeferCleanup(func() {
			response, err := svc.SyncWorkloads(ctx, nil, api.WorkloadsSyncRequest{ProjectId: projectID, ClusterId: workload.ClusterId})
			Expect(err).NotTo(HaveOccurred())
			Expect(response.Code).To(Equal(http.StatusNoContent))
		})
	})

	It("sends accepted 120 on PUT and failed 130 in the batch, retrying an unsuccessful batch", func() {
		response, err := svc.UpsertWorkload(ctx, workload.Id, workload)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusNoContent))
		Expect(received).To(BeEmpty())

		workload.UpdateResult = &api.WorkloadUpdateReport{RunnerUid: uuid.NewString(), UpdateCount: 120, State: "Accepted", ObservedGeneration: ptr.To(int64(2))}
		response, err = svc.UpsertWorkload(ctx, workload.Id, workload)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusNoContent))
		var first receivedReport
		Expect(received).To(Receive(&first))
		Expect(first.path).To(Equal("/internal/v2/workloads/update-results"))
		Expect(first.entries).To(HaveLen(1))
		Expect(first.entries[0].WorkloadId).To(Equal(workload.Id))
		Expect(first.cluster).To(Equal(workload.ClusterId))
		Expect(first.tenant).To(Equal(workloadsTest.TestTenant))
		Expect(first.subject).To(Equal(workloadsTest.TestUser))
		Expect(first.entries[0].Result.UpdateCount).To(Equal(int64(120)))
		Expect(first.entries[0].Result.RunnerUid).To(Equal(workload.UpdateResult.RunnerUid))
		Expect(first.entries[0].Result.GetObservedGeneration()).To(Equal(int64(2)))
		Expect(string(first.entries[0].Result.State)).To(Equal("Accepted"))

		workload.UpdateResult = &api.WorkloadUpdateReport{RunnerUid: first.entries[0].Result.RunnerUid, UpdateCount: 130, State: "AttemptFailed", ObservedGeneration: ptr.To(int64(3)), Reason: ptr.To("ReconcileFailed"), Message: ptr.To("immutable selector")}
		batch := api.WorkloadsSyncRequest{ProjectId: workload.ProjectId, Workloads: []api.WorkloadSyncFields{workload}}
		responseStatus.Store(http.StatusServiceUnavailable)
		response, err = svc.SyncWorkloads(ctx, nil, batch)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusServiceUnavailable))
		var failed receivedReport
		Expect(received).To(Receive(&failed))
		Expect(failed.entries[0].Result.UpdateCount).To(Equal(int64(130)))
		Expect(failed.cluster).To(Equal(workload.ClusterId))
		Expect(failed.entries[0].Result.GetObservedGeneration()).To(Equal(int64(3)))
		Expect(string(failed.entries[0].Result.State)).To(Equal("AttemptFailed"))
		Expect(failed.entries[0].Result.GetReason()).To(Equal("ReconcileFailed"))
		Expect(failed.entries[0].Result.GetMessage()).To(Equal("immutable selector"))

		responseStatus.Store(http.StatusNoContent)
		response, err = svc.SyncWorkloads(ctx, nil, batch)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusNoContent))
		Expect(received).To(Receive(Equal(failed)))

	})

	It("propagates an authorization rejection and checks workload and cluster identity", func() {
		workload.UpdateResult = &api.WorkloadUpdateReport{RunnerUid: uuid.NewString(), UpdateCount: 140, State: "Delivered"}
		responseStatus.Store(http.StatusForbidden)
		response, err := svc.UpsertWorkload(ctx, workload.Id, workload)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusForbidden))
		var delivered receivedReport
		Expect(received).To(Receive(&delivered))
		Expect(delivered.entries[0].Result.HasObservedGeneration()).To(BeFalse())

		responseStatus.Store(http.StatusServiceUnavailable)
		response, err = svc.UpsertWorkload(ctx, workload.Id, workload)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusServiceUnavailable))
		Expect(received).To(Receive(Equal(delivered)))

		batch := api.WorkloadsSyncRequest{ProjectId: workload.ProjectId, ClusterId: workloadsTest.ClusterUuid2, Workloads: []api.WorkloadSyncFields{workload}}
		response, err = svc.SyncWorkloads(ctx, nil, batch)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusBadRequest))
		response, err = svc.InternalSyncWorkloads(ctx, nil, api.InternalWorkloadsSyncRequest{ClusterId: batch.ClusterId, Workloads: batch.Workloads})
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusBadRequest))
		response, err = svc.UpsertWorkload(ctx, uuid.NewString(), workload)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusBadRequest))
		Expect(received).To(BeEmpty())

	})

	It("forwards both update results when one runtime row in the batch could not be saved", func() {
		// PostgreSQL rejects NUL in text, which exercises the per-workload database failure.
		workload.Name = "invalid\x00name"
		workload.UpdateResult = &api.WorkloadUpdateReport{RunnerUid: uuid.NewString(), UpdateCount: 130, State: "Delivered"}
		savedWorkload := SetupBaseWorkload(uuid.NewString(), workload.ProjectId, workload.ClusterId)
		savedWorkload.ChildrenIds = nil
		savedWorkload.UpdateResult = &api.WorkloadUpdateReport{RunnerUid: uuid.NewString(), UpdateCount: 135, State: "Delivered"}
		response, err := svc.SyncWorkloads(ctx, nil, api.WorkloadsSyncRequest{
			ProjectId: workload.ProjectId, ClusterId: workload.ClusterId,
			Workloads: []api.WorkloadSyncFields{workload, savedWorkload},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusMultiStatus))
		partial := response.Body.(api.InternalSyncWorkloads207Response)
		Expect(partial.FailedWorkloads).To(ConsistOf(workload.Id))
		Expect(partial.SuccessfullySyncedWorkloads).To(ConsistOf(savedWorkload.Id))
		var independent receivedReport
		Expect(received).To(Receive(&independent))
		Expect(independent.entries).To(HaveLen(2))
		Expect(independent.entries[0].WorkloadId).To(Equal(workload.Id))
		Expect(independent.entries[0].Result.UpdateCount).To(Equal(int64(130)))
		Expect(independent.entries[1].WorkloadId).To(Equal(savedWorkload.Id))
		Expect(independent.entries[1].Result.UpdateCount).To(Equal(int64(135)))
		Expect(received).To(BeEmpty())
	})

	DescribeTable("propagates the manager error and forwards the reports on retry", func(internal bool, managerStatus int) {
		second := SetupBaseWorkload(uuid.NewString(), workload.ProjectId, workload.ClusterId)
		second.ChildrenIds = nil
		unreported := SetupBaseWorkload(uuid.NewString(), workload.ProjectId, workload.ClusterId)
		unreported.ChildrenIds = nil
		workload.UpdateResult = &api.WorkloadUpdateReport{RunnerUid: uuid.NewString(), UpdateCount: 130, State: "AttemptFailed"}
		second.UpdateResult = &api.WorkloadUpdateReport{RunnerUid: uuid.NewString(), UpdateCount: 135, State: "Delivered"}
		syncPage := func(page []api.WorkloadSyncFields) (api.ImplResponse, error) {
			if internal {
				return svc.InternalSyncWorkloads(ctx, nil, api.InternalWorkloadsSyncRequest{ClusterId: workload.ClusterId, Workloads: page})
			}
			return svc.SyncWorkloads(ctx, nil, api.WorkloadsSyncRequest{ProjectId: workload.ProjectId, ClusterId: workload.ClusterId, Workloads: page})
		}

		response, err := syncPage([]api.WorkloadSyncFields{unreported})
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusNoContent))
		Expect(received).To(BeEmpty())

		page := []api.WorkloadSyncFields{workload, second, unreported}
		responseStatus.Store(int32(managerStatus))
		response, err = syncPage(page)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(managerStatus))
		var sent receivedReport
		Expect(received).To(Receive(&sent))
		Expect(sent.cluster).To(Equal(workload.ClusterId))
		Expect(sent.entries).To(HaveLen(2))
		Expect(sent.entries[0].WorkloadId).To(Equal(workload.Id))
		Expect(sent.entries[1].WorkloadId).To(Equal(second.Id))
		Expect(received).To(BeEmpty())

		responseStatus.Store(http.StatusNoContent)
		response, err = syncPage(page)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusNoContent))
		Expect(received).To(Receive(Equal(sent)))
		Expect(received).To(BeEmpty())
	},
		Entry("project sync propagates a manager save failure", false, http.StatusServiceUnavailable),
		Entry("cluster sync propagates a manager authorization error", true, http.StatusForbidden),
	)

})
