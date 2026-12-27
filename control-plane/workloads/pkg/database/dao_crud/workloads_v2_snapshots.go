/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao_crud

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/gpucompat"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/datastructs"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	"github.com/google/uuid"

	authorization "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models_crud"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/orm/clause"
	"gorm.io/gorm"
)

// PostgreSQL uses this predicate to select the unique native snapshot index during upsert.
const nativeSnapshotPredicate = models_crud.WorkloadV2SnapshotsColumnSnapshotKind + " <> '" + models_crud.SnapshotKindManifest + "'"

func nativeSnapshotOnConflict(additionalColumns ...string) clause.OnConflict {
	columns := []string{
		models_crud.WorkloadV2SnapshotsColumnCreatedAt, models_crud.WorkloadV2SnapshotsColumnCreatedBy,
		models_crud.WorkloadV2SnapshotsColumnUpdatedAt, models_crud.WorkloadV2SnapshotsColumnUpdatedBy,
		models_crud.WorkloadV2SnapshotsColumnTenantId, models_crud.WorkloadV2SnapshotsColumnClusterId,
		models_crud.WorkloadV2SnapshotsColumnDepartmentId, models_crud.WorkloadV2SnapshotsColumnProjectId,
		models_crud.WorkloadV2SnapshotsColumnType, models_crud.WorkloadV2SnapshotsColumnRequestedName,
		models_crud.WorkloadV2SnapshotsColumnName, models_crud.WorkloadV2SnapshotsColumnNamespace,
		models_crud.WorkloadV2SnapshotsColumnSpec, models_crud.WorkloadV2SnapshotsColumnAssetsMapping,
		models_crud.WorkloadV2SnapshotsColumnUpdateCount,
	}
	return clause.OnConflict{
		Columns:     []clause.Column{{Name: models_crud.WorkloadV2SnapshotsColumnId}},
		TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: nativeSnapshotPredicate}}},
		DoUpdates:   clause.AssignmentColumns(append(columns, additionalColumns...)),
		// Older manager responses have no count. Counted responses can only advance the snapshot.
		Where: clause.Where{Exprs: []clause.Expression{clause.Expr{
			SQL: "excluded.snapshot_kind = workloads_v2_snapshots.snapshot_kind " +
				"AND (excluded.update_count = 0 OR excluded.update_count > workloads_v2_snapshots.update_count)",
		}}},
	}
}

func DbUpsertWorkloadV2Snapshot(ctx context.Context, snapshot *models_crud.WorkloadV2Snapshot) *api.Error {
	dbErr := api.NewError(http.StatusServiceUnavailable, fmt.Sprintf("Failed to upsert V2 workload snapshot %s", snapshot.ID), nil)

	stored := *snapshot
	stored.Spec = gpucompat.LegacyWorkloadSpec(snapshot.Spec)
	stored.MasterSpec = gpucompat.LegacyMasterSpec(snapshot.MasterSpec)

	_, err := runaidb.DB().WithContext(ctx).Table(models_crud.WorkloadV2SnapshotsTableName).
		Clauses(nativeSnapshotOnConflict(models_crud.WorkloadV2SnapshotsColumnMasterSpec, models_crud.WorkloadV2SnapshotsColumnMasterSameAsWorker)).Create(&stored)
	if err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to upsert V2 workload snapshot %s, err %v", snapshot.ID, err)
		return dbErr.WithDetails(err)
	}

	stored.Spec, stored.MasterSpec = snapshot.Spec, snapshot.MasterSpec
	*snapshot = stored

	return nil
}

func DbUpsertWorkflowSnapshot(ctx context.Context, snapshot *models_crud.WorkflowSnapshot) *api.Error {
	_, err := runaidb.DB().WithContext(ctx).Model(snapshot).Clauses(nativeSnapshotOnConflict()).Create(snapshot)
	if err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to upsert workflow snapshot %s, err %v", snapshot.ID, err)
		return api.NewError(http.StatusServiceUnavailable, fmt.Sprintf("Failed to upsert workflow snapshot %s", snapshot.ID), nil).WithDetails(err)
	}

	return nil
}

func DbGetWorkloadV2Snapshot(ctx context.Context, tenantId uint, workloadType string, workloadId string,
	permittedScopes *authorization.PermittedScopes,
) (*models_crud.WorkloadV2Snapshot, *api.Error) {
	return dbGetSnapshot[models_crud.WorkloadV2Snapshot](ctx, models_crud.SnapshotKindSupersetSpec, tenantId, workloadType, workloadId,
		permittedScopes)
}

// DbGetWorkflowSnapshot doesn't filter by workload type, because only workflows have workflow spec snapshots.
func DbGetWorkflowSnapshot(ctx context.Context, tenantId uint, workloadId string, permittedScopes *authorization.PermittedScopes,
) (*models_crud.WorkflowSnapshot, *api.Error) {
	return dbGetSnapshot[models_crud.WorkflowSnapshot](ctx, models_crud.SnapshotKindWorkflowSpec, tenantId, "", workloadId,
		permittedScopes)
}

// dbGetSnapshot filters by the workload type only when one is given.
func dbGetSnapshot[T models_crud.WorkloadV2Snapshot | models_crud.WorkflowSnapshot](ctx context.Context, snapshotKind string,
	tenantId uint, workloadType string, workloadId string, permittedScopes *authorization.PermittedScopes,
) (*T, *api.Error) {
	description := workloadId
	if workloadType != "" {
		description = workloadType + " " + workloadId
	}
	dbErr := api.NewError(http.StatusServiceUnavailable, fmt.Sprintf("Failed to get V2 workload snapshot %s", description), nil)
	notFoundErr := api.NewError(http.StatusNotFound, fmt.Sprintf("V2 workload snapshot %s not found", description), nil)

	var snapshot T

	result := runaidb.DB().WithContext(ctx).
		Model(snapshot).
		Where(models_crud.WorkloadV2SnapshotsColumnSnapshotKind+" = ?", snapshotKind).
		Where(fmt.Sprintf("%s = ?", models_crud.WorkloadV2SnapshotsColumnTenantId), tenantId).
		Where(fmt.Sprintf("%s = ?", models_crud.WorkloadV2SnapshotsColumnId), workloadId)
	if workloadType != "" {
		result.Where(fmt.Sprintf("%s = ?", models_crud.WorkloadV2SnapshotsColumnType), workloadType)
	}

	addPermittedScopesQueries(result, tenantId, permittedScopes)

	err := result.First(&snapshot)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, notFoundErr.WithDetails(err)
		}
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to get V2 workload snapshot %s, err: %v", description, err)
		return nil, dbErr.WithDetails(err)
	}

	return &snapshot, nil
}

func DbDeleteWorkloadV2Snapshot(ctx context.Context, tenantId uint, workloadId string, permittedScopes *authorization.PermittedScopes) *api.Error {
	dbErr := api.NewError(http.StatusServiceUnavailable, fmt.Sprintf("Failed to delete V2 workload snapshot %s", workloadId), nil)

	result := runaidb.DB().WithContext(ctx).
		Table(models_crud.WorkloadV2SnapshotsTableName).
		Where(nativeSnapshotPredicate).
		Where(fmt.Sprintf("%s = ?", models_crud.WorkloadV2SnapshotsColumnTenantId), tenantId).
		Where(fmt.Sprintf("%s = ?", models_crud.WorkloadV2SnapshotsColumnId), workloadId)

	addPermittedScopesQueries(result, tenantId, permittedScopes)

	_, err := result.Delete(&models_crud.WorkloadV2Snapshot{})
	if err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to delete V2 workload snapshot %s, err %v", workloadId, err)
		return dbErr.WithDetails(err)
	}

	return nil
}

func DbDeleteWorkloadV2Snapshots(ctx context.Context, tenantId uint, workloadIds []string, permittedScopes *authorization.PermittedScopes) *api.Error {
	dbErr := api.NewError(http.StatusServiceUnavailable, "Failed to delete V2 workload snapshots", nil)

	if len(workloadIds) == 0 {
		return nil
	}

	result := runaidb.DB().WithContext(ctx).
		Table(models_crud.WorkloadV2SnapshotsTableName).
		Where(nativeSnapshotPredicate).
		Where(fmt.Sprintf("%s = ?", models_crud.WorkloadV2SnapshotsColumnTenantId), tenantId).
		Where(fmt.Sprintf("%s IN ?", models_crud.WorkloadV2SnapshotsColumnId), workloadIds)

	addPermittedScopesQueries(result, tenantId, permittedScopes)

	_, err := result.Delete(&models_crud.WorkloadV2Snapshot{})
	if err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to delete V2 workload snapshots, err %v", err)
		return dbErr.WithDetails(err)
	}

	return nil
}

func DeleteWorkloadV2SnapshotsOfTenantId(ctx context.Context, tenantId string) error {
	query := runaidb.DB().WithContext(ctx).
		Table(models_crud.WorkloadV2SnapshotsTableName).
		Where(fmt.Sprintf("%s = ?", models_crud.WorkloadV2SnapshotsColumnTenantId), tenantId)

	if _, err := query.Delete(&models_crud.WorkloadV2Snapshot{}); err != nil {
		return fmt.Errorf("failed to delete V2 workload snapshots in tenant %s: %w", tenantId, err)
	}
	return nil
}

// DbIsNativeWorkflow distinguishes dedicated API submissions from YAML and manifest snapshots.
func DbIsNativeWorkflow(ctx context.Context, workload *models.WorkloadView) (bool, *api.Error) {
	ids, err := DbNativeWorkflowIDs(ctx, workload.TenantID, []models.WorkloadView{*workload})
	return ids.Has(workload.ID), err
}

// DbNativeWorkflowIDs resolves native provenance for a workload page in one tenant-scoped query.
func DbNativeWorkflowIDs(ctx context.Context, tenantID uint, workloads []models.WorkloadView) (datastructs.Set[uuid.UUID], *api.Error) {
	result := datastructs.NewSet[uuid.UUID]()
	var candidates []uuid.UUID
	for _, workload := range workloads {
		if workload.TenantID == tenantID && workload.SourceApi != nil && *workload.SourceApi == api.SOURCEAPI_WORKLOADS_V2 &&
			workload.Type == commonconstants.ArgoWorkflowKind && workload.K8sObjectGroup != nil && *workload.K8sObjectGroup == commonconstants.ArgoWorkflowGroup {
			candidates = append(candidates, workload.ID)
		}
	}
	if len(candidates) == 0 {
		return result, nil
	}
	var ids []uuid.UUID
	err := runaidb.DB().WithContext(ctx).Table(models_crud.WorkloadV2SnapshotsTableName).
		Where(fmt.Sprintf("%s = ? AND %s IN ? AND %s = ?",
			models_crud.WorkloadV2SnapshotsColumnTenantId, models_crud.WorkloadV2SnapshotsColumnId, models_crud.WorkloadV2SnapshotsColumnSnapshotKind),
			tenantID, candidates, models_crud.SnapshotKindWorkflowSpec).
		Pluck(models_crud.WorkloadV2SnapshotsColumnId, &ids)
	if err != nil {
		return nil, api.NewError(http.StatusServiceUnavailable, "failed to determine workflow submission origin", err)
	}
	result.Add(ids...)
	return result, nil
}
