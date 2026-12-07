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
	if count < status.DesiredUpdateCount {
		if report.State != api.WORKLOADUPDATEREPORTSTATE_ACCEPTED || count <= status.LastAcceptedUpdateCount ||
			(status.WorkloadRunnerUID != "" && status.WorkloadRunnerUID != report.RunnerUid) {
			return nil
		}
		_, err := tx.Model(status).UpdateColumns(map[string]any{"last_accepted_update_count": count, "workload_runner_uid": report.RunnerUid})
		return err
	}

	observedGeneration := observedUpdateGeneration(report)
	if !mayReplaceControllerResult(status, report, observedGeneration) {
		return nil
	}
	candidate := *status
	if report.State == api.WORKLOADUPDATEREPORTSTATE_ACCEPTED {
		candidate.LastAcceptedUpdateCount = count
	}
	candidate.ControllerUpdateCount = count
	candidate.ControllerUpdateState = report.State
	candidate.ControllerUpdateReason = report.Reason
	candidate.ControllerUpdateMessage = report.Message
	candidate.ControllerUpdateIssues = report.Issues
	candidate.ControllerObservedGeneration = observedGeneration
	candidate.WorkloadRunnerUID = report.RunnerUid
	if reflect.DeepEqual(status, &candidate) {
		return nil
	}
	_, err := tx.Model(status).Select("controller_update_count", "controller_update_state", "controller_update_reason",
		"controller_update_message", "controller_update_issues", "controller_observed_generation", "workload_runner_uid",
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

// A restart can increase the runner generation without changing the condition
// that established the result; order those results by the condition itself.
func observedUpdateGeneration(report *api.WorkloadUpdateReport) int64 {
	switch report.State {
	case api.WORKLOADUPDATEREPORTSTATE_ACCEPTED:
		if report.LastReconcile != nil {
			return report.LastReconcile.ObservedGeneration
		}
	case api.WORKLOADUPDATEREPORTSTATE_ATTEMPT_FAILED:
		if report.Prerequisites != nil && report.Prerequisites.Status == "False" && report.BaseGeneration != nil &&
			report.Prerequisites.ObservedGeneration > *report.BaseGeneration && report.Prerequisites.ObservedGeneration <= report.Generation {
			return report.Prerequisites.ObservedGeneration
		}
		if report.LastReconcile != nil {
			return report.LastReconcile.ObservedGeneration
		}
	}
	return 0
}
