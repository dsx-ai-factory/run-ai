/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/orm"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/orm/clause"
)

type ManifestSnapshotContent struct {
	RawManifest       string
	EffectiveManifest string
	Configuration     *string
}

func workloadAtUpdateCount(db orm.DB, record *models.WorkloadsQueueRecord, expectedCount int64) orm.DB {
	return db.Model(record).
		Where("tenant_id = ? AND id = ? AND update_count = ? AND desired_phase <> ?",
			record.TenantId, record.ID, expectedCount, string(api.DESIREDPHASE_DELETED))
}

func workloadReplacementConflict() *api.Error {
	return api.NewError(http.StatusConflict, "workload was modified or deleted before the update could be saved", nil)
}

func DbGetManifestSnapshotContent(ctx context.Context, record *models.WorkloadsQueueRecord) (*ManifestSnapshotContent, *api.Error) {
	// Keep the exact JSON objects, including numbers and plugin fields this
	// version of workloads-manager may not understand.
	var content ManifestSnapshotContent
	err := workloadAtUpdateCount(runaidb.DB().WithContext(ctx), record, record.UpdateCount).
		Select("raw_manifest::text, effective_manifest::text, NULLIF(configuration, 'null'::jsonb)::text").
		Row().Scan(&content.RawManifest, &content.EffectiveManifest, &content.Configuration)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, workloadReplacementConflict()
	}
	if err != nil {
		return nil, api.NewError(http.StatusServiceUnavailable, "could not read the outgoing workload configuration", nil)
	}
	return &content, nil
}

func DbCheckPendingWorkloadUpdate(ctx context.Context, workloadID string) *api.Error {
	return checkPendingWorkloadUpdate(ctx, runaidb.DB().WithContext(ctx), workloadID)
}

func checkPendingWorkloadUpdate(ctx context.Context, db orm.DB, workloadID string) *api.Error {
	status, err := getSyncStatus(ctx, db, workloadID)
	if err != nil {
		if err.Code == http.StatusNotFound {
			return nil
		}
		return err
	}
	if status.LatestRequestedUpdateCount > 0 && status.ToUpdateStatus().State == api.WORKLOADUPDATESTATE_PENDING {
		return api.NewError(http.StatusConflict, fmt.Sprintf("workload update %d is still pending", status.LatestRequestedUpdateCount), nil)
	}
	return nil
}

func DbUpdateWorkloadQueueRecord(ctx context.Context, record *models.WorkloadsQueueRecord, expectedCount int64, blockIfUpdatePending bool) *api.Error {
	return writeWorkloadQueueRecord(ctx, record, func(tx orm.DB) *api.Error {
		if err := updateQueueRecordAtCount(tx, record, expectedCount); err != nil {
			return err
		}
		if !blockIfUpdatePending {
			return nil
		}

		// Feedback may have changed during archiving. Hold the status row through commit.
		forUpdate := tx.Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate})
		return checkPendingWorkloadUpdate(ctx, forUpdate, record.ID)
	})
}

func updateQueueRecordAtCount(tx orm.DB, record *models.WorkloadsQueueRecord, expectedCount int64) *api.Error {
	// Select includes values explicitly cleared by the caller.
	rowsAffected, err := workloadAtUpdateCount(tx, record, expectedCount).
		Select("updated_at", "updated_by", "category", "priority_class", "preemptibility", "configuration",
			"resource_group", "resource_version", "resource_kind", "raw_manifest", "effective_manifest", "input_request_body").
		Clauses(clause.Returning{Columns: []clause.Column{{Name: models.WorkloadsQueueColumnUpdateCount}}}).
		Updates(record)
	if err != nil {
		return api.NewError(http.StatusServiceUnavailable, "could not save the replacement workload configuration", nil)
	}
	if rowsAffected == 0 {
		return workloadReplacementConflict()
	}
	return nil
}
