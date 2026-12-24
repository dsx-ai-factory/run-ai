/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao_crud

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models_crud"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/orm"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/orm/clause"
	"github.com/google/uuid"
	"gorm.io/gorm/logger"
)

func DbGetManifestSnapshot(ctx context.Context, tenantID uint, workloadID uuid.UUID, updateCount int64) (*api.ManifestSnapshotResponse, *api.Error) {
	var snapshot api.ManifestSnapshotResponse
	err := runaidb.DB().WithContext(ctx).Model(&models_crud.ManifestSnapshot{}).
		Select("spec ->> 'raw_manifest' AS raw_manifest, spec ->> 'effective_manifest' AS effective_manifest, spec ->> 'configuration' AS configuration").
		Where("tenant_id = ? AND id = ? AND update_count = ? AND snapshot_kind = ?", tenantID, workloadID, updateCount, models_crud.SnapshotKindManifest).
		Take(&snapshot)
	if errors.Is(err, orm.ErrRecordNotFound) {
		return nil, api.NewError(http.StatusNotFound, "Manifest snapshot not found", nil)
	}
	if err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to read manifest snapshot %s at count %d (database error type %T)", workloadID, updateCount, err)
		return nil, api.NewError(http.StatusServiceUnavailable, "Failed to read the manifest snapshot", nil)
	}
	return &snapshot, nil
}

func DbSaveManifestSnapshot(ctx context.Context, tenantID uint, workloadID uuid.UUID, updateCount int64, request api.ManifestSnapshotRequest) *api.Error {
	row := models_crud.ManifestSnapshot{
		ID:           workloadID,
		UpdateCount:  updateCount,
		SnapshotKind: models_crud.SnapshotKindManifest,
		TenantId:     tenantID,
		WorkloadType: request.WorkloadType,
		ClusterId:    request.ClusterId,
		DepartmentId: request.DepartmentId,
		ProjectId:    request.ProjectId,
		Name:         request.Name,
		CreatedAt:    request.CreatedAt,
		CreatedBy:    request.CreatedBy,
		UpdatedAt:    request.UpdatedAt,
		UpdatedBy:    request.UpdatedBy,
		Spec: models_crud.ManifestSnapshotSpec{
			RawManifest:       json.RawMessage(request.RawManifest),
			EffectiveManifest: json.RawMessage(request.EffectiveManifest),
		},
	}
	if request.Configuration != "" {
		row.Spec.Configuration = json.RawMessage(request.Configuration)
	}
	// The raw manifest and plugin settings may contain sensitive values. Suppress expanded SQL in debug logs.
	db := runaidb.DB().WithContext(ctx).Session(&orm.Session{Logger: logger.Discard})
	rows, err := db.Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: models_crud.WorkloadV2SnapshotsColumnId},
			{Name: models_crud.WorkloadV2SnapshotsColumnUpdateCount},
		},
		DoNothing: true,
	}).Create(&row)
	// A concurrent insert may have committed while this one was waiting. Read it in a fresh
	// statement. Selecting the columns explicitly includes zero-valued metadata in the comparison.
	if err == nil && rows == 0 {
		err = db.Model(&models_crud.ManifestSnapshot{}).Where(&row,
			models_crud.WorkloadV2SnapshotsColumnId, models_crud.WorkloadV2SnapshotsColumnUpdateCount,
			models_crud.WorkloadV2SnapshotsColumnSnapshotKind, models_crud.WorkloadV2SnapshotsColumnTenantId,
			models_crud.WorkloadV2SnapshotsColumnClusterId, models_crud.WorkloadV2SnapshotsColumnDepartmentId,
			models_crud.WorkloadV2SnapshotsColumnProjectId, models_crud.WorkloadV2SnapshotsColumnType,
			models_crud.WorkloadV2SnapshotsColumnName, models_crud.WorkloadV2SnapshotsColumnCreatedAt,
			models_crud.WorkloadV2SnapshotsColumnCreatedBy, models_crud.WorkloadV2SnapshotsColumnUpdatedAt,
			models_crud.WorkloadV2SnapshotsColumnUpdatedBy, models_crud.WorkloadV2SnapshotsColumnSpec,
		).Count(&rows)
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
