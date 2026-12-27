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
		status, err := lockSyncStatusForReport(tx, auth.TenantIdOf(ctx), clusterId, workloadId)
		if err != nil || status == nil {
			return err
		}
		return mergeWorkloadUpdateReport(tx, status, report)
	})
	if err != nil {
		return api.NewError(http.StatusServiceUnavailable, "could not save workload update report", nil).WithDetails(err)
	}
	return nil
}

func lockSyncStatusForReport(tx orm.DB, tenantID int32, clusterID, workloadID string) (*models.SyncStatusRecord, error) {
	var status models.SyncStatusRecord
	err := tx.Where("workload_id = ? AND tenant_id = ? AND cluster_id = ?", workloadID, tenantID, clusterID).
		Where("NOT deleting AND latest_requested_update_count > 0").
		Where(`EXISTS (
			SELECT 1 FROM workloads_queue q
			WHERE q.id = sync_status.workload_id
			  AND q.tenant_id = sync_status.tenant_id
			  AND q.cluster_id = sync_status.cluster_id
			  AND q.deleted_at IS NULL
			  AND q.desired_phase <> ?
		)`, api.DESIREDPHASE_DELETED).
		Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).Take(&status)
	if errors.Is(err, orm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &status, nil
}

func mergeWorkloadUpdateReport(tx orm.DB, status *models.SyncStatusRecord, report *api.WorkloadUpdateReport) error {
	count := report.UpdateCount
	if count <= 0 || count > status.LatestRequestedUpdateCount || count > status.SentToAgent {
		return nil
	}

	// A late success can advance the accepted count after a newer request has failed.
	updated := *status
	updateLatestRequestResult(&updated, report)
	advanceAcceptedUpdateCount(&updated, report)
	if reflect.DeepEqual(status, &updated) {
		return nil
	}
	_, err := tx.Model(status).Select("controller_update_count", "controller_update_state", "controller_update_reason",
		"controller_update_message", "controller_observed_generation", "workload_runner_uid",
		"last_accepted_update_count").Updates(&updated)
	return err
}

func updateLatestRequestResult(status *models.SyncStatusRecord, report *api.WorkloadUpdateReport) {
	if report.UpdateCount != status.LatestRequestedUpdateCount {
		return
	}
	observedGeneration := convutils.Deref(report.ObservedGeneration, 0)
	if !mayReplaceControllerResult(status, report, observedGeneration) {
		return
	}
	status.ControllerUpdateCount = report.UpdateCount
	status.ControllerUpdateState = report.State
	status.ControllerUpdateReason = report.Reason
	status.ControllerUpdateMessage = report.Message
	status.ControllerObservedGeneration = observedGeneration
	status.WorkloadRunnerUID = report.RunnerUid
}

func advanceAcceptedUpdateCount(status *models.SyncStatusRecord, report *api.WorkloadUpdateReport) {
	if report.State != api.WORKLOADUPDATEREPORTSTATE_ACCEPTED || report.UpdateCount <= status.LastAcceptedUpdateCount {
		return
	}
	// The latest result can establish a replacement runner's UID. A late
	// acceptance from the previous runner must not advance the accepted count.
	if status.WorkloadRunnerUID != "" && status.WorkloadRunnerUID != report.RunnerUid {
		return
	}
	status.LastAcceptedUpdateCount = report.UpdateCount
	status.WorkloadRunnerUID = report.RunnerUid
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
