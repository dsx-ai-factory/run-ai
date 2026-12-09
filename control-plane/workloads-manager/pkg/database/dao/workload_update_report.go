/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"context"
	"errors"
	"net/http"
	"reflect"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/auth"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/orm"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/orm/clause"
)

func DbApplyWorkloadUpdateReport(ctx context.Context, clusterId, workloadId string, report *api.WorkloadUpdateReport) *api.Error {
	err := runaidb.DB().WithContext(ctx).Transaction(func(tx orm.DB) error {
		var status models.SyncStatusRecord
		err := tx.Where("workload_id = ? AND tenant_id = ? AND cluster_id = ? AND NOT deleting AND desired_update_count > 0",
			workloadId, auth.TenantIdOf(ctx), clusterId).
			Where(`EXISTS (SELECT 1 FROM workloads_queue q WHERE q.id = sync_status.workload_id
				AND q.tenant_id = sync_status.tenant_id AND q.cluster_id = sync_status.cluster_id
				AND q.deleted_at IS NULL AND q.desired_phase <> ?)`, api.DESIREDPHASE_DELETED).
			Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).Take(&status)
		if errors.Is(err, orm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		return mergeWorkloadUpdateReport(tx, &status, report)
	})
	if err != nil {
		return api.NewError(http.StatusServiceUnavailable, "could not save workload update report", nil).WithDetails(err)
	}
	return nil
}

func mergeWorkloadUpdateReport(tx orm.DB, status *models.SyncStatusRecord, report *api.WorkloadUpdateReport) error {
	count := report.UpdateCount
	if count <= 0 || count > status.DesiredUpdateCount || count > status.SentToAgent {
		return nil
	}
	candidate := *status
	// A runner can report an older accepted write alongside a newer failed or pending attempt.
	accepted := convutils.Deref(report.LastAcceptedUpdateCount, 0)
	if accepted >= count {
		accepted = 0
	}
	if report.State == api.WORKLOADUPDATEREPORTSTATE_ACCEPTED {
		accepted = count
	}
	observedGeneration := convutils.Deref(report.ObservedGeneration, 0)
	replaceCurrent := count == status.DesiredUpdateCount && mayReplaceControllerResult(status, report, observedGeneration)
	if accepted > candidate.LastAcceptedUpdateCount && (status.WorkloadRunnerUID == "" || status.WorkloadRunnerUID == report.RunnerUid || replaceCurrent) {
		candidate.LastAcceptedUpdateCount = accepted
		candidate.WorkloadRunnerUID = report.RunnerUid
	}
	if replaceCurrent {
		candidate.ControllerUpdateCount = count
		candidate.ControllerUpdateState = report.State
		candidate.ControllerUpdateReason = report.Reason
		candidate.ControllerUpdateMessage = report.Message
		candidate.ControllerObservedGeneration = observedGeneration
		candidate.WorkloadRunnerUID = report.RunnerUid
	}
	if reflect.DeepEqual(status, &candidate) {
		return nil
	}
	_, err := tx.Model(status).Select("controller_update_count", "controller_update_state", "controller_update_reason",
		"controller_update_message", "controller_observed_generation", "workload_runner_uid",
		"last_accepted_update_count").Updates(&candidate)
	return err
}

func mayReplaceControllerResult(status *models.SyncStatusRecord, report *api.WorkloadUpdateReport, observedGeneration int64) bool {
	if status.ControllerUpdateCount != report.UpdateCount {
		return true
	}
	if status.ControllerUpdateState == api.WORKLOADUPDATEREPORTSTATE_ACCEPTED {
		return false
	}
	if report.State == api.WORKLOADUPDATEREPORTSTATE_ACCEPTED {
		return true
	}
	if report.RunnerUid == status.WorkloadRunnerUID && observedGeneration < status.ControllerObservedGeneration {
		return false
	}
	// An observation without a new reconcile must not reopen a finished request.
	switch report.State {
	case api.WORKLOADUPDATEREPORTSTATE_PENDING:
		return status.ControllerUpdateState == api.WORKLOADUPDATEREPORTSTATE_PENDING
	case api.WORKLOADUPDATEREPORTSTATE_DELIVERED:
		return status.ControllerUpdateState != api.WORKLOADUPDATEREPORTSTATE_ATTEMPT_FAILED
	default:
		return true
	}
}
