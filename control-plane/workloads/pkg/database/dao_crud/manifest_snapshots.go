/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao_crud

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models_crud"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/dbmodels"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/orm"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/orm/clause"
	"github.com/google/uuid"
	"gorm.io/gorm/logger"
)

func DbSaveManifestSnapshot(ctx context.Context, tenantID uint, workloadID uuid.UUID, updateCount int64, request api.ManifestSnapshotRequest) *api.Error {
	spec := dbmodels.JsonBMap{
		"raw_manifest":       json.RawMessage(request.RawManifest),
		"effective_manifest": json.RawMessage(request.EffectiveManifest),
		"configuration":      nil,
	}
	if request.Configuration != "" {
		spec["configuration"] = json.RawMessage(request.Configuration)
	}
	row := map[string]any{
		models_crud.WorkloadV2SnapshotsColumnId:          workloadID,
		models_crud.WorkloadV2SnapshotsColumnUpdateCount: updateCount,
		models_crud.WorkloadV2SnapshotsColumnTenantId:    tenantID,
		models_crud.WorkloadV2SnapshotsColumnType:        request.WorkloadType,
		"snapshot_kind": "manifest",
		"cluster_id":    request.ClusterId,
		"project_id":    request.ProjectId,
		"department_id": request.DepartmentId,
		"name":          request.Name,
		"created_at":    request.CreatedAt,
		"created_by":    request.CreatedBy,
		"updated_at":    request.UpdatedAt,
		"updated_by":    request.UpdatedBy,
		"spec":          spec,
	}
	// The raw manifest and plugin settings may contain sensitive values. Suppress expanded SQL in debug logs.
	db := runaidb.DB().WithContext(ctx).Session(&orm.Session{Logger: logger.Discard})
	table := models_crud.WorkloadV2SnapshotsTableName
	rows, err := db.Table(table).Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: models_crud.WorkloadV2SnapshotsColumnId},
			{Name: models_crud.WorkloadV2SnapshotsColumnUpdateCount},
		},
		DoNothing: true,
	}).Create(&row)
	// A concurrent insert may have committed while this one was waiting. Read it in a fresh
	// statement and acknowledge a retry only if the stored row matches, including its tenant.
	if err == nil && rows == 0 {
		err = db.Table(table).Where(row).Count(&rows)
	}
	if err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to confirm manifest snapshot %s at count %d (database error type %T)", workloadID, updateCount, err)
		return api.NewError(http.StatusServiceUnavailable, "Failed to confirm the manifest snapshot", nil)
	}
	if rows == 0 {
		return api.NewError(http.StatusConflict, "A different snapshot exists for this workload ID and updateCount", nil)
	}
	return nil
}
