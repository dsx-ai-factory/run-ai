/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/dbmodels"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Workload update reports", func() {
	var (
		ctx       context.Context
		workload  *models.WorkloadsQueueRecord
		runnerUID string
	)

	getStatus := func() *models.SyncStatusRecord {
		record, err := dao.DbGetSyncStatus(ctx, workload.ID)
		Expect(err).To(BeNil())
		return record
	}
	deliver := func() {
		err := dao.DbUpdateSentToAgent(ctx, workload.ClusterId, api.WorkloadsV2Updates{
			Workloads: []api.WorkloadV2Update{{Id: workload.ID, UpdateCount: workload.UpdateCount, DesiredPhase: api.DESIREDPHASE_RUNNING}},
		}, map[string]models.WorkloadsQueueRecord{workload.ID: *workload})
		Expect(err).To(BeNil())
	}
	report := func(count int64, state api.WorkloadUpdateReportState, observedGeneration int64) api.WorkloadUpdateReport {
		result := api.WorkloadUpdateReport{UpdateCount: count, State: state, RunnerUid: runnerUID}
		if observedGeneration > 0 {
			result.ObservedGeneration = &observedGeneration
		}
		return result
	}
	save := func(result api.WorkloadUpdateReport) {
		Expect(dao.DbApplyWorkloadUpdateReport(ctx, workload.ClusterId, workload.ID, &result)).To(BeNil())
	}
	BeforeEach(func() {
		ctx = setContext("42", adminUser, nil)
		runnerUID = uuid.NewString()
		workload = &models.WorkloadsQueueRecord{
			ID: uuid.NewString(), Name: uuid.NewString(), ClusterId: uuid.NewString(), TenantId: 42,
			DesiredPhase: string(api.DESIREDPHASE_RUNNING), InputRequestPath: "/api/v2/workloads",
			ResourceKind: "Deployment", RawManifest: dbmodels.JsonBMap{}, EffectiveManifest: dbmodels.JsonBMap{},
		}
		Expect(dao.DbUpsertWorkload(ctx, workload)).To(BeNil())
		DeferCleanup(func() {
			Expect(dao.CleanSyncStatusOfScope(ctx, workload.TenantId, &workload.ClusterId, nil, nil)).To(BeNil())
			Expect(dao.CleanWorkloadsOfScope(ctx, workload.TenantId, &workload.ClusterId, nil, nil)).To(BeNil())
		})
	})

	It("captures the count assigned to create, replacement and suspend without recording an agent delivery", func() {
		first := workload.UpdateCount
		Expect(first).To(BeNumerically(">", 0))
		status := getStatus()
		Expect(status.DesiredUpdateCount).To(Equal(first))
		Expect(status.ToSyncInfo(first).Status).To(Equal(api.WORKLOADV2SYNCSTATUS_QUEUED))
		Expect(dao.DbReplaceWorkloadConfiguration(ctx, workload, first, false)).To(BeNil())
		second := workload.UpdateCount
		Expect(second).To(BeNumerically(">", first))
		Expect(getStatus().DesiredUpdateCount).To(Equal(second))
		workload.DesiredPhase = string(api.DESIREDPHASE_STOPPED)
		Expect(dao.DbUpdateWorkloadOptimistic(ctx, workload, second)).To(BeNil())
		Expect(workload.UpdateCount).To(BeNumerically(">", second))
		Expect(getStatus().DesiredUpdateCount).To(Equal(workload.UpdateCount))
		Expect(getStatus().SentToAgent).To(BeZero())
		Expect(dao.DbReplaceWorkloadConfiguration(ctx, workload, first, false)).To(HaveField("Code", int32(409)))
		Expect(getStatus().DesiredUpdateCount).To(Equal(workload.UpdateCount))
	})

	It("keeps the last accepted configuration when the next update fails", func() {
		service := NewWorkloadsV2Service()
		reportThroughAPI := func(result api.WorkloadUpdateReport) {
			response, err := service.ReportWorkloadV2UpdateResults(ctx, workload.ClusterId, api.WorkloadUpdateReportBatch{Reports: []api.WorkloadUpdateReportEntry{{WorkloadId: workload.ID, Result: result}}})
			Expect(err).NotTo(HaveOccurred())
			Expect(response.Code).To(Equal(http.StatusNoContent))
		}
		accepted := workload.UpdateCount
		deliver()
		reportThroughAPI(report(accepted, api.WORKLOADUPDATEREPORTSTATE_ACCEPTED, 12))
		Expect(dao.DbReplaceWorkloadConfiguration(ctx, workload, accepted, true)).To(BeNil())
		deliver()
		failure := report(workload.UpdateCount, api.WORKLOADUPDATEREPORTSTATE_ATTEMPT_FAILED, 13)
		failure.Message = convutils.Ref("spec.selector is immutable")
		reportThroughAPI(failure)
		status := getStatus()
		Expect(status.ControllerUpdateCount).To(Equal(workload.UpdateCount))
		Expect(status.ControllerUpdateState).To(Equal(failure.State))
		Expect(status.ControllerUpdateMessage).To(Equal(failure.Message))
		Expect(status.ControllerObservedGeneration).To(Equal(int64(13)))
		Expect(status.LastAcceptedUpdateCount).To(Equal(accepted))
		requested, err := dao.DbGetWorkload(ctx, workload.ID, nil)
		Expect(err).To(BeNil())
		Expect(requested.UpdateCount).To(Equal(workload.UpdateCount))
	})

	It("preserves a late acceptance separately from the current failure and ignores stale observations", func() {
		older := workload.UpdateCount
		deliver()
		Expect(dao.DbReplaceWorkloadConfiguration(ctx, workload, older, false)).To(BeNil())
		deliver()
		latest := workload.UpdateCount
		failure := report(latest, api.WORKLOADUPDATEREPORTSTATE_ATTEMPT_FAILED, 14)
		failure.Reason = convutils.Ref("ReconcileFailed")
		failure.Message = convutils.Ref("spec.selector is immutable")
		save(failure)
		staleFailure := report(latest, api.WORKLOADUPDATEREPORTSTATE_ATTEMPT_FAILED, 13)
		staleFailure.Message = convutils.Ref("an earlier attempt failed")
		save(staleFailure)
		foreign := report(older, api.WORKLOADUPDATEREPORTSTATE_ACCEPTED, 12)
		foreign.RunnerUid = uuid.NewString()
		save(foreign)
		Expect(getStatus().LastAcceptedUpdateCount).To(BeZero())
		save(report(older, api.WORKLOADUPDATEREPORTSTATE_ACCEPTED, 12))
		save(report(latest, api.WORKLOADUPDATEREPORTSTATE_PENDING, 0))
		status := getStatus()
		Expect(status.LastAcceptedUpdateCount).To(Equal(older))
		Expect(status.ControllerUpdateCount).To(Equal(latest))
		Expect(status.ControllerUpdateState).To(Equal(failure.State))
		Expect(status.ControllerUpdateMessage).To(Equal(failure.Message))
		Expect(status.ControllerUpdateReason).To(Equal(failure.Reason))
		Expect(status.ControllerObservedGeneration).To(Equal(int64(14)))
		save(report(latest, api.WORKLOADUPDATEREPORTSTATE_ACCEPTED, 14))
		save(failure)
		save(report(older, api.WORKLOADUPDATEREPORTSTATE_ACCEPTED, 12))
		Expect(getStatus().LastAcceptedUpdateCount).To(Equal(latest))
		Expect(getStatus().ControllerUpdateState).To(Equal(api.WORKLOADUPDATEREPORTSTATE_ACCEPTED))
	})

	It("records a retained acceptance from the same runner even if the latest observation is stale", func() {
		older := workload.UpdateCount
		deliver()
		Expect(dao.DbReplaceWorkloadConfiguration(ctx, workload, older, false)).To(BeNil())
		deliver()
		current := workload.UpdateCount
		failure := report(current, api.WORKLOADUPDATEREPORTSTATE_ATTEMPT_FAILED, 14)
		failure.Message = convutils.Ref("newer rejection")
		save(failure)
		stale := report(current, api.WORKLOADUPDATEREPORTSTATE_PENDING, 0)
		stale.LastAcceptedUpdateCount = convutils.Ref(older)
		foreign := stale
		foreign.RunnerUid = uuid.NewString()
		save(foreign)
		Expect(getStatus().LastAcceptedUpdateCount).To(BeZero())
		future := stale
		future.LastAcceptedUpdateCount = convutils.Ref(current + 1)
		save(future)
		Expect(getStatus().LastAcceptedUpdateCount).To(BeZero())
		save(stale)
		save(stale)
		status := getStatus()
		Expect(status.LastAcceptedUpdateCount).To(Equal(older))
		Expect(status.ControllerUpdateCount).To(Equal(current))
		Expect(status.ControllerUpdateState).To(Equal(failure.State))
		Expect(status.ControllerUpdateMessage).To(Equal(failure.Message))
		Expect(status.ControllerObservedGeneration).To(Equal(int64(14)))
	})

	It("commits an independent workload when saving another report fails", func() {
		deliver()
		other := *workload
		other.ID, other.Name = uuid.NewString(), uuid.NewString()
		Expect(dao.DbUpsertWorkload(ctx, &other)).To(BeNil())
		Expect(dao.DbUpdateSentToAgent(ctx, other.ClusterId, api.WorkloadsV2Updates{
			Workloads: []api.WorkloadV2Update{{Id: other.ID, UpdateCount: other.UpdateCount, DesiredPhase: api.DESIREDPHASE_RUNNING}},
		}, map[string]models.WorkloadsQueueRecord{other.ID: other})).To(BeNil())
		bad := report(workload.UpdateCount, api.WORKLOADUPDATEREPORTSTATE_ATTEMPT_FAILED, 13)
		// PostgreSQL text rejects NUL characters, so only this row's transaction fails.
		bad.Message = convutils.Ref("invalid\x00diagnostic")
		batch := api.WorkloadUpdateReportBatch{Reports: []api.WorkloadUpdateReportEntry{
			{WorkloadId: workload.ID, Result: bad},
			{WorkloadId: other.ID, Result: report(other.UpdateCount, api.WORKLOADUPDATEREPORTSTATE_ACCEPTED, 14)},
		}}
		service := NewWorkloadsV2Service()
		response, err := service.ReportWorkloadV2UpdateResults(ctx, workload.ClusterId, batch)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusMultiStatus))
		Expect(response.Body).To(Equal(api.WorkloadUpdateReportBatchResponse{FailedWorkloads: []string{workload.ID}}))
		Expect(getStatus().ControllerUpdateCount).To(BeZero())
		persisted, dbErr := dao.DbGetSyncStatus(ctx, other.ID)
		Expect(dbErr).To(BeNil())
		Expect(persisted.LastAcceptedUpdateCount).To(Equal(other.UpdateCount))
		batch.Reports = batch.Reports[:1]
		response, err = service.ReportWorkloadV2UpdateResults(ctx, workload.ClusterId, batch)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusMultiStatus))
		Expect(response.Body).To(Equal(api.WorkloadUpdateReportBatchResponse{FailedWorkloads: []string{workload.ID}}))
		batch.Reports[0].Result.Message = convutils.Ref("selector is immutable")
		response, err = service.ReportWorkloadV2UpdateResults(ctx, workload.ClusterId, batch)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusNoContent))
		Expect(getStatus().ControllerUpdateMessage).To(Equal(batch.Reports[0].Result.Message))
	})

	It("can receive the older acceptance first after a newer count has already been delivered", func() {
		older := workload.UpdateCount
		deliver()
		Expect(dao.DbReplaceWorkloadConfiguration(ctx, workload, older, false)).To(BeNil())
		deliver()
		save(report(older, api.WORKLOADUPDATEREPORTSTATE_ACCEPTED, 12))
		status := getStatus()
		Expect(status.WorkloadRunnerUID).To(Equal(runnerUID))
		Expect(status.LastAcceptedUpdateCount).To(Equal(older))
		Expect(status.ControllerUpdateCount).To(BeZero())
	})

	It("ignores reports for another tenant, cluster, unsent count or deleted workload", func() {
		result := report(workload.UpdateCount, api.WORKLOADUPDATEREPORTSTATE_ACCEPTED, 12)
		save(result)
		deliver()
		Expect(dao.DbApplyWorkloadUpdateReport(setContext("43", adminUser, nil), workload.ClusterId, workload.ID, &result)).To(BeNil())
		Expect(dao.DbApplyWorkloadUpdateReport(ctx, uuid.NewString(), workload.ID, &result)).To(BeNil())
		save(report(workload.UpdateCount+1, api.WORKLOADUPDATEREPORTSTATE_ACCEPTED, 13))
		Expect(getStatus().LastAcceptedUpdateCount).To(BeZero())
		workload.DesiredPhase = string(api.DESIREDPHASE_DELETED)
		Expect(dao.DbMarkWorkloadDeleted(ctx, workload)).To(BeNil())
		save(result)
		Expect(getStatus().DesiredUpdateCount).To(Equal(result.UpdateCount))
		Expect(getStatus().LastAcceptedUpdateCount).To(BeZero())
	})
})
