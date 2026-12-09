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
			var batch managerAPI.WorkloadUpdateReportBatch
			if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&batch) != nil || len(batch.Reports) == 0 {
				http.Error(w, "invalid batch", http.StatusBadRequest)
				return
			}
			received <- receivedReport{r.URL.Path, r.URL.Query().Get("clusterId"), r.Header.Get("X-Runai-Tenant-Id"), r.Header.Get("X-Runai-Subject-Id"), batch.Reports}
			status := int(responseStatus.Load())
			w.WriteHeader(status)
			if status == http.StatusMultiStatus {
				_ = json.NewEncoder(w).Encode(managerAPI.WorkloadUpdateReportBatchResponse{FailedWorkloads: []string{batch.Reports[len(batch.Reports)-1].WorkloadId}})
			}
		}))
		DeferCleanup(server.Close)
		previous := workloadsMgr.Get()
		workloadsMgr.SetMock(manager.NewWorkloadsManagerClient(server.URL))
		DeferCleanup(workloadsMgr.SetMock, previous)
		// Full sync deletes missing workloads in the project. Give each test its own project.
		projectID := strconv.FormatUint(uint64(uuid.New().ID()), 10)
		workload = SetupBaseWorkload(uuid.NewString(), projectID, workloadsTest.ClusterUuid1)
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

		workload.UpdateResult = &api.WorkloadUpdateReport{RunnerUid: first.entries[0].Result.RunnerUid, UpdateCount: 130, LastAcceptedUpdateCount: ptr.To(int64(120)), State: "AttemptFailed", ObservedGeneration: ptr.To(int64(3)), Reason: ptr.To("ReconcileFailed"), Message: ptr.To("immutable selector")}
		batch := api.WorkloadsSyncRequest{ProjectId: workload.ProjectId, ClusterId: workload.ClusterId, Workloads: []api.WorkloadSyncFields{workload}}
		responseStatus.Store(http.StatusServiceUnavailable)
		response, err = svc.SyncWorkloads(ctx, nil, batch)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusServiceUnavailable))
		var failed receivedReport
		Expect(received).To(Receive(&failed))
		Expect(failed.entries[0].Result.UpdateCount).To(Equal(int64(130)))
		Expect(failed.entries[0].Result.GetLastAcceptedUpdateCount()).To(Equal(int64(120)))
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

		batch := api.WorkloadsSyncRequest{ProjectId: workload.ProjectId, ClusterId: workloadsTest.ClusterUuid2, Workloads: []api.WorkloadSyncFields{workload}}
		response, err = svc.SyncWorkloads(ctx, nil, batch)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusBadRequest))
		response, err = svc.UpsertWorkload(ctx, uuid.NewString(), workload)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusBadRequest))
		Expect(received).To(BeEmpty())

	})

	It("forwards a saved workload when another workload in the same batch could not be saved", func() {
		workload.UpdateResult = &api.WorkloadUpdateReport{RunnerUid: uuid.NewString(), UpdateCount: 130, State: "Delivered"}
		savedWorkload := SetupBaseWorkload(uuid.NewString(), workload.ProjectId, workload.ClusterId)
		savedWorkload.UpdateResult = &api.WorkloadUpdateReport{RunnerUid: uuid.NewString(), UpdateCount: 135, State: "Delivered"}
		response := workloadSyncResponse(ctx, workload.ClusterId, []api.WorkloadSyncFields{workload, savedWorkload}, []string{savedWorkload.Id}, []string{workload.Id})
		Expect(response.Code).To(Equal(http.StatusMultiStatus))
		partial := response.Body.(api.InternalSyncWorkloads207Response)
		Expect(partial.FailedWorkloads).To(ConsistOf(workload.Id))
		Expect(partial.SuccessfullySyncedWorkloads).To(ConsistOf(savedWorkload.Id))
		var independent receivedReport
		Expect(received).To(Receive(&independent))
		Expect(independent.entries).To(HaveLen(1))
		Expect(independent.entries[0].WorkloadId).To(Equal(savedWorkload.Id))
		Expect(independent.entries[0].Result.UpdateCount).To(Equal(int64(135)))
		Expect(received).To(BeEmpty())
	})
	It("acknowledges saved rows without an update result when forwarding the reports fails", func() {
		unreported := SetupBaseWorkload(uuid.NewString(), workload.ProjectId, workload.ClusterId)
		failedRuntime := SetupBaseWorkload(uuid.NewString(), workload.ProjectId, workload.ClusterId)
		workload.UpdateResult = &api.WorkloadUpdateReport{RunnerUid: uuid.NewString(), UpdateCount: 130, State: "AttemptFailed"}
		failedRuntime.UpdateResult = workload.UpdateResult
		responseStatus.Store(http.StatusServiceUnavailable)

		response := workloadSyncResponse(ctx, workload.ClusterId,
			[]api.WorkloadSyncFields{workload, unreported, failedRuntime},
			[]string{workload.Id, unreported.Id}, []string{failedRuntime.Id})

		Expect(response.Code).To(Equal(http.StatusMultiStatus))
		partial := response.Body.(api.InternalSyncWorkloads207Response)
		Expect(partial.SuccessfullySyncedWorkloads).To(ConsistOf(unreported.Id))
		Expect(partial.FailedWorkloads).To(ConsistOf(failedRuntime.Id, workload.Id))
		var sent receivedReport
		Expect(received).To(Receive(&sent))
		Expect(sent.entries).To(HaveLen(1))
		Expect(sent.entries[0].WorkloadId).To(Equal(workload.Id))
	})

	It("uses one manager call per page and acknowledges only the workloads whose reports were saved", func() {
		first := workload
		second := SetupBaseWorkload(uuid.NewString(), workload.ProjectId, workload.ClusterId)
		second.ChildrenIds = nil
		first.UpdateResult = &api.WorkloadUpdateReport{RunnerUid: uuid.NewString(), UpdateCount: 130, State: "AttemptFailed", LastAcceptedUpdateCount: ptr.To(int64(120))}
		second.UpdateResult = &api.WorkloadUpdateReport{RunnerUid: uuid.NewString(), UpdateCount: 135, State: "Delivered"}
		responseStatus.Store(http.StatusMultiStatus)
		response, err := svc.SyncWorkloads(ctx, nil, api.WorkloadsSyncRequest{ProjectId: workload.ProjectId, ClusterId: workload.ClusterId, Workloads: []api.WorkloadSyncFields{first, second}})
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusMultiStatus))
		partial := response.Body.(api.InternalSyncWorkloads207Response)
		Expect(partial.SuccessfullySyncedWorkloads).To(ConsistOf(first.Id))
		Expect(partial.FailedWorkloads).To(ConsistOf(second.Id))
		var sent receivedReport
		Expect(received).To(Receive(&sent))
		Expect(sent.entries).To(HaveLen(2))
		Expect(sent.entries[0].WorkloadId).To(Equal(first.Id))
		Expect(sent.entries[1].WorkloadId).To(Equal(second.Id))
		Expect(received).To(BeEmpty())
		// The single-workload PUT has no per-item response.
		response, err = svc.UpsertWorkload(ctx, second.Id, second)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusServiceUnavailable))
	})

})
