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
	"strconv"
	"strings"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/auth"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/database/models"

	authorization "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/orm"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/orm/clause"
	"golang.org/x/exp/slices"
)

const deleteAll = "1=1"

// DbUpdateWorkloadOptimistic updates a workloads_queue record with optimistic concurrency control.
// Returns 409 if no row is affected (concurrent modification). Uses Updates() so GORM never INSERTs.
func DbUpdateWorkloadOptimistic(ctx context.Context, record *models.WorkloadsQueueRecord, expectedUpdateCount int64) *api.Error {
	updates := map[string]interface{}{
		models.WorkloadsQueueColumnRawManifest:       record.RawManifest,
		models.WorkloadsQueueColumnEffectiveManifest: record.EffectiveManifest,
		models.WorkloadsQueueColumnDesiredPhase:      record.DesiredPhase,
		models.WorkloadsQueueColumnUpdatedAt:         record.UpdatedAt,
		models.WorkloadsQueueColumnUpdatedBy:         record.UpdatedBy,
	}

	return writeWorkloadQueueRecord(ctx, record, func(tx orm.DB) *api.Error {
		// A matching configuration count must not allow a transition out of deletion.
		write := tx.Table(models.WorkloadsQueueTableName).
			Where(fmt.Sprintf("%s = ? AND %s = ? AND %s = ?",
				models.WorkloadsQueueColumnId,
				models.WorkloadsQueueColumnUpdateCount,
				models.WorkloadsQueueColumnTenantId),
				record.ID, expectedUpdateCount, record.TenantId)
		if record.TranslatedFromV1 && record.ResourceGroup == commonconstants.ArgoWorkflowGroup && record.ResourceKind == commonconstants.ArgoWorkflowKind {
			write = write.Where(fmt.Sprintf("%s <> ? AND %s IS NULL",
				models.WorkloadsQueueColumnDesiredPhase, models.WorkloadsQueueColumnDeletedAt), string(api.DESIREDPHASE_DELETED))
		}
		if record.IsPublicYAMLSubmission() {
			write = write.Model(record).Clauses(clause.Returning{Columns: []clause.Column{{Name: models.WorkloadsQueueColumnUpdateCount}}})
		}
		rowsAffected, err := write.Updates(updates)

		if err != nil {
			dbErr := api.NewError(http.StatusServiceUnavailable,
				fmt.Sprintf("Failed to update %s", record.DebugInfo()), nil)
			logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("%s: %v", dbErr.Message, err)
			return dbErr.WithDetails(err)
		}

		if rowsAffected == 0 {
			return api.NewError(http.StatusConflict,
				"workload was modified by a concurrent request; retry", nil)
		}

		return nil
	})
}

func DbUpsertWorkload(ctx context.Context, qRecord *models.WorkloadsQueueRecord) *api.Error {
	return writeWorkloadQueueRecord(ctx, qRecord, func(tx orm.DB) *api.Error {
		dbErr := api.NewError(http.StatusServiceUnavailable, fmt.Sprintf("Failed to upsert %s", qRecord.DebugInfo()), nil)

		// The trigger assigns the count. Reading it from this write keeps it paired
		// with this configuration even if another request updates the same row.
		_, err := tx.Table(models.WorkloadsQueueTableName).
			Clauses(clause.Returning{Columns: []clause.Column{{Name: models.WorkloadsQueueColumnUpdateCount}}}).
			Save(qRecord)
		if err != nil {
			logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("%s: %v", dbErr.Message, err)
			return dbErr.WithDetails(err)
		}

		return nil
	})
}

// Capture the trigger-assigned count before another write can change it. Deletion
// has its own queue writer and deliberately leaves the configuration count alone.
func writeWorkloadQueueRecord(ctx context.Context, workload *models.WorkloadsQueueRecord, write func(orm.DB) *api.Error) *api.Error {
	db := runaidb.DB().WithContext(ctx)
	if !workload.IsPublicYAMLSubmission() {
		return write(db)
	}
	err := db.Transaction(func(tx orm.DB) error {
		if writeErr := write(tx); writeErr != nil {
			return writeErr
		}
		_, err := tx.Exec(`INSERT INTO sync_status
			(workload_id, tenant_id, cluster_id, department_id, project_id, deleting, sent_to_agent, processed_by_agent, latest_requested_update_count)
			VALUES (?, ?, ?, ?, ?, false, 0, 0, ?)
			ON CONFLICT (workload_id) DO UPDATE SET latest_requested_update_count = EXCLUDED.latest_requested_update_count`,
			workload.ID, workload.TenantId, workload.ClusterId, workload.DepartmentId, workload.ProjectId, workload.UpdateCount)
		return err
	})
	if err != nil {
		var writeErr *api.Error
		if errors.As(err, &writeErr) {
			return writeErr
		}
		return api.NewError(http.StatusServiceUnavailable, "could not save workload configuration and update count", nil).WithDetails(err)
	}
	return nil
}

func DbMarkWorkloadDeleted(ctx context.Context, record *models.WorkloadsQueueRecord) *api.Error {
	// A PUT can finish after deletion read the row. Save only the deletion fields
	// so the previously read configuration cannot overwrite the replacement.
	n, err := runaidb.DB().WithContext(ctx).Unscoped().Model(record).
		Where("id = ? AND tenant_id = ?", record.ID, record.TenantId).
		Select("desired_phase", "updated_at", "updated_by").
		Clauses(clause.Returning{}).Updates(record)
	if err != nil {
		dbErr := api.NewError(http.StatusServiceUnavailable, "could not mark workload for deletion", err)
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Could not mark workload %s for deletion (HTTP %d)", record.ID, dbErr.Code)
		return dbErr
	}
	if n == 0 {
		return api.NewError(http.StatusNotFound, "workload no longer exists", nil)
	}
	return nil
}

func DbGetWorkload(ctx context.Context, workloadId string, permittedScopes *authorization.PermittedScopes) (*models.WorkloadsQueueRecord, *api.Error) {
	return getWorkload(ctx, runaidb.DB().WithContext(ctx), workloadId, permittedScopes)
}

// Read the manifest and result from the same database snapshot. A concurrent PUT
// can otherwise pair the old manifest with the latest requested count.
func DbGetWorkloadWithSyncStatus(ctx context.Context, workloadID string, scopes *authorization.PermittedScopes) (*models.WorkloadsQueueRecord, *models.SyncStatusRecord, *api.Error) {
	var workload *models.WorkloadsQueueRecord
	var status *models.SyncStatusRecord
	err := runaidb.DB().WithContext(ctx).Transaction(func(tx orm.DB) error {
		var readErr *api.Error
		workload, readErr = getWorkload(ctx, tx, workloadID, scopes)
		if readErr != nil {
			return readErr
		}
		status, readErr = getSyncStatus(ctx, tx, workloadID)
		if readErr != nil && readErr.Code != http.StatusNotFound {
			return readErr
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		var readErr *api.Error
		if errors.As(err, &readErr) {
			return nil, nil, readErr
		}
		return nil, nil, api.NewError(http.StatusServiceUnavailable, "could not read workload and sync status", err)
	}
	return workload, status, nil
}

func getWorkload(ctx context.Context, db orm.DB, workloadId string, permittedScopes *authorization.PermittedScopes) (*models.WorkloadsQueueRecord, *api.Error) {
	dbErr := api.NewError(http.StatusServiceUnavailable, fmt.Sprintf("Failed to get by id: %s", workloadId), nil)

	var record models.WorkloadsQueueRecord

	filters := models.WorkloadsQueueRecord{
		ID: workloadId,
	}

	tx := db.Model(record).Unscoped().Where(&filters)
	tx = addPermittedScopesQueries(tx, ctx, permittedScopes)

	if err := tx.First(&record); err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("%s: %v", dbErr.Message, err)
		return nil, dbErr.WithDetails(err)
	}

	return &record, nil
}

func DbListByIdsToMap(ctx context.Context, ids []string, permittedScopes *authorization.PermittedScopes) (map[string]*models.WorkloadsQueueRecord, *api.Error) {
	dbErr := api.NewError(http.StatusServiceUnavailable, "Failed to get by ids", nil)

	var records []models.WorkloadsQueueRecord

	tx := runaidb.DB().WithContext(ctx).Model(&models.WorkloadsQueueRecord{}).
		Where(fmt.Sprintf("%s in ?", models.WorkloadsQueueColumnId), ids)
	tx = addPermittedScopesQueries(tx, ctx, permittedScopes)

	if _, err := tx.Scan(&records); err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("%s: %v", dbErr.Message, err)
		return nil, dbErr.WithDetails(err)
	}

	asMap := make(map[string]*models.WorkloadsQueueRecord)

	for idx, record := range records {
		asMap[record.ID] = &records[idx]
	}

	return asMap, nil
}

func DbListUpdates(ctx context.Context, clusterId string, afterUpdate int64, bulkSize int,
	syncFailedWorkloads bool, lastReportedUpdate int64,
) ([]models.WorkloadsQueueRecord, *api.Error) {
	dbErr := api.NewError(http.StatusServiceUnavailable, fmt.Sprintf("Failed to list updates for cluster %s", clusterId), nil)

	var records []models.WorkloadsQueueRecord

	filters := models.WorkloadsQueueRecord{
		TenantId:  auth.TenantIdOf(ctx),
		ClusterId: clusterId,
	}

	query := runaidb.DB().WithContext(ctx).
		Model(models.WorkloadsQueueRecord{}).
		Where(&filters)
	if syncFailedWorkloads && lastReportedUpdate < afterUpdate {
		// A retry can fail again. Advance past the previous batch even if its
		// failures still match, without skipping newer updates or rewriting their counts.
		query = query.
			Where("update_count > ?", lastReportedUpdate).
			Where(`(update_count > ? OR EXISTS (
				SELECT 1 FROM sync_status s
				WHERE s.workload_id = workloads_queue.id
				  AND s.tenant_id = workloads_queue.tenant_id
				  AND s.cluster_id = workloads_queue.cluster_id
				  AND s.sent_to_agent = workloads_queue.update_count
				  AND s.processed_by_agent = s.sent_to_agent
				  AND s.sync_message <> ''
				  AND NOT s.deleting
			))`, afterUpdate)
	} else {
		query = query.Where(fmt.Sprintf("%s > ?", models.WorkloadsQueueColumnUpdateCount), afterUpdate)
	}

	_, err := query.
		Limit(bulkSize).
		Order(models.WorkloadsQueueColumnUpdateCount).
		Scan(&records)

	if err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("%s: %v", dbErr.Message, err)
		return nil, dbErr.WithDetails(err)
	}

	return records, nil
}

func addPermittedScopesQueries(tx orm.DB, ctx context.Context, permittedScopes *authorization.PermittedScopes) orm.DB {
	tenantId := auth.TenantIdOf(ctx)

	// no matter which permissions the tenant has, we always limit the search by tenant
	tx = tx.Where("tenant_id = ?", tenantId)

	if permittedScopes == nil {
		return tx
	}

	if convutils.BoolIsTrue(permittedScopes.System) {
		return tx // allowed to see entire system
	}

	tenantIdStr := strconv.Itoa(int(tenantId))

	if slices.Contains(permittedScopes.Tenants, tenantIdStr) {
		return tx // allowed to see entire tenant
	}

	orExpression := "(false"

	if len(permittedScopes.Clusters) > 0 {
		orExpression += fmt.Sprintf(" or %s IN "+listItemsForQuery(permittedScopes.Clusters), models.WorkloadsQueueColumnClusterId)
	}

	if len(permittedScopes.Departments) > 0 {
		orExpression += fmt.Sprintf(" or %s IN "+listItemsForQuery(permittedScopes.Departments), models.WorkloadsQueueColumnDepartmentId)
	}

	if len(permittedScopes.Projects) > 0 {
		orExpression += fmt.Sprintf(" or %s IN "+listItemsForQuery(permittedScopes.Projects), models.WorkloadsQueueColumnProjectId)
	}

	orExpression += ")"

	return tx.Where(orExpression)
}

func listItemsForQuery(ids []string) string {
	base := "("
	for _, id := range ids {
		base += fmt.Sprintf(" '%s',", id)
	}
	return strings.TrimSuffix(base, ",") + ")"
}

// CleanWorkloadsOfScope is triggered by the cleanup pubsub notifications.
func CleanWorkloadsOfScope(ctx context.Context, tenantId int32, clusterId *string, departmentId *string, projectId *string) *api.Error {
	dbErr := api.NewError(http.StatusServiceUnavailable, fmt.Sprintf("Failed to cleanup records for tenant %d", tenantId), nil)

	tx := runaidb.DB().WithContext(ctx).
		Table(models.WorkloadsQueueTableName).
		Where(fmt.Sprintf("%s = ?", models.WorkloadsQueueColumnTenantId), tenantId)

	if clusterId != nil {
		tx = tx.Where(fmt.Sprintf("%s = ?", models.WorkloadsQueueColumnClusterId), clusterId)
	}

	if departmentId != nil {
		tx = tx.Where(fmt.Sprintf("%s = ?", models.WorkloadsQueueColumnDepartmentId), departmentId)
	}

	if projectId != nil {
		tx = tx.Where(fmt.Sprintf("%s = ?", models.WorkloadsQueueColumnProjectId), projectId)
	}

	if _, err := tx.Unscoped().Delete(deleteAll); err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("%s: %v", dbErr.Message, err)
		return dbErr.WithDetails(err)
	}

	return nil
}
