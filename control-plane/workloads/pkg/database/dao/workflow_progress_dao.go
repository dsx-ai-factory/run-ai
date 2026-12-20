/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"context"
	"fmt"
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/orm"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/orm/clause"
	"github.com/google/uuid"
)

// DbGetWorkflowProgressEntries returns the stored progress entries of a workflow.
func DbGetWorkflowProgressEntries(ctx context.Context, tenantID uint, workloadID uuid.UUID) ([]models.WorkflowProgressEntry, *api.Error) {
	var entries []models.WorkflowProgressEntry
	err := runaidb.DB().WithContext(ctx).
		Table(models.WorkflowProgressEntriesTableName).
		Where("tenant_id = ?", tenantID).
		Where("workload_id = ?", workloadID).
		Find(&entries)
	if err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to get the progress of workflow %s: %v", workloadID, err)
		dbErr := api.NewError(http.StatusInternalServerError, fmt.Sprintf("Failed to get the progress of workflow %s", workloadID), nil)
		return nil, dbErr.WithDetails(err)
	}
	return entries, nil
}

// DbUpsertWorkflowProgressEntries adds or updates the given entries of a workflow by their IDs, and keeps its other
// entries.
func DbUpsertWorkflowProgressEntries(ctx context.Context, tenantID uint, workloadID uuid.UUID, entries []models.WorkflowProgressEntry) *api.Error {
	return dbUpsertWorkflowProgressEntries(ctx, runaidb.DB().WithContext(ctx), tenantID, workloadID, entries)
}

// DbSyncWorkflowsProgress replaces the progress of each given workflow in a single transaction, and returns the
// workflows whose progress failed to sync. A failed workflow is rolled back without failing the others, so a workflow
// that isn't in the control plane yet doesn't block the progress of the others.
func DbSyncWorkflowsProgress(ctx context.Context, tenantID uint, entriesByWorkload map[uuid.UUID][]models.WorkflowProgressEntry) ([]uuid.UUID, *api.Error) {
	// the savepoint moves past each workflow that synced, so rolling back to it discards only the workflow that failed
	const lastSyncedWorkflow = "last_synced_workflow"

	tx := runaidb.DB().WithContext(ctx).Begin()
	committed := false
	defer orm.FinalizeTransaction(tx, &committed)
	tx.SavePoint(lastSyncedWorkflow)

	var failedWorkloads []uuid.UUID
	for workloadID, entries := range entriesByWorkload {
		if dbErr := dbSyncWorkflowProgress(ctx, tx, tenantID, workloadID, entries); dbErr != nil {
			logging.WithCtx(runaictx.LoggerHook(ctx)).Warnf("Failed to sync the progress of workflow <%s>, error: %s",
				workloadID, dbErr.Message)
			tx.RollbackTo(lastSyncedWorkflow)
			failedWorkloads = append(failedWorkloads, workloadID)
		} else {
			tx.SavePoint(lastSyncedWorkflow)
		}
	}

	if err := tx.Commit(); err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to commit the progress of workflows: %v", err)
		dbErr := api.NewError(http.StatusInternalServerError, "Failed to commit the progress of workflows", nil)
		return nil, dbErr.WithDetails(err)
	}
	committed = true
	return failedWorkloads, nil
}

func dbSyncWorkflowProgress(ctx context.Context, tx orm.DB, tenantID uint, workloadID uuid.UUID, entries []models.WorkflowProgressEntry) *api.Error {
	if dbErr := dbUpsertWorkflowProgressEntries(ctx, tx, tenantID, workloadID, entries); dbErr != nil {
		return dbErr
	}

	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		paths = append(paths, entry.Path)
	}
	deleteQuery := tx.Table(models.WorkflowProgressEntriesTableName).
		Where("tenant_id = ?", tenantID).
		Where("workload_id = ?", workloadID)
	if len(paths) > 0 {
		deleteQuery = deleteQuery.Where("path NOT IN ?", paths)
	}
	if _, err := deleteQuery.Delete(&models.WorkflowProgressEntry{}); err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to delete the removed progress entries of workflow %s: %v", workloadID, err)
		dbErr := api.NewError(http.StatusInternalServerError, fmt.Sprintf("Failed to delete the removed progress entries of workflow %s", workloadID), nil)
		return dbErr.WithDetails(err)
	}
	return nil
}

func dbUpsertWorkflowProgressEntries(ctx context.Context, db orm.DB, tenantID uint, workloadID uuid.UUID, entries []models.WorkflowProgressEntry) *api.Error {
	if len(entries) == 0 {
		return nil
	}

	// The foreign key accepts a workload of any tenant, and the upsert would then overwrite that tenant's entries.
	var count int64
	if err := db.Table(WorkloadsTableName).
		Where("tenant_id = ?", tenantID).
		Where("id = ?", workloadID).
		Count(&count); err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to find workload %s: %v", workloadID, err)
		dbErr := api.NewError(http.StatusInternalServerError, fmt.Sprintf("Failed to find workload %s", workloadID), nil)
		return dbErr.WithDetails(err)
	}
	if count == 0 {
		return api.NewError(http.StatusPreconditionFailed, fmt.Sprintf("Workload %s doesn't exist", workloadID), nil)
	}

	// An entry is always sent whole, so its stored fields are all replaced, including the ones that were cleared.
	_, err := db.Table(models.WorkflowProgressEntriesTableName).
		Clauses(clause.OnConflict{UpdateAll: true}).
		Create(&entries)
	if err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to upsert the progress entries of workflow %s: %v", workloadID, err)
		dbErr := api.NewError(http.StatusInternalServerError, fmt.Sprintf("Failed to upsert the progress entries of workflow %s", workloadID), nil)
		return dbErr.WithDetails(err)
	}
	return nil
}
