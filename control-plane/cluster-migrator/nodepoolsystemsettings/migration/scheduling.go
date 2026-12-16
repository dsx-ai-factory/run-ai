/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package migration

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/database"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/database/models"
	cluster "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	api "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"k8s.io/utils/ptr"
)

const schedulingVersion = "nodepool-scheduling-v2"

type schedulingCutoff struct {
	Version  string    `gorm:"primaryKey"`
	CutoffAt time.Time `gorm:"not null;default:CURRENT_TIMESTAMP"`
}

// InitializeSchedulingCutoff must run after draining legacy writers and before
// allowing creation under new defaults. A retry must never advance the cutoff.
func InitializeSchedulingCutoff(ctx context.Context) (time.Time, error) {
	var cutoff schedulingCutoff
	err := runaidb.DB().Actual().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize first-time table creation as well as insertion across job replicas.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", schedulingVersion).Error; err != nil {
			return err
		}
		if err := tx.AutoMigrate(&schedulingCutoff{}); err != nil {
			return err
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&schedulingCutoff{Version: schedulingVersion}).Error; err != nil {
			return err
		}
		return tx.Take(&cutoff, "version = ?", schedulingVersion).Error
	})
	if err != nil {
		return time.Time{}, fmt.Errorf("initialize scheduling cutoff: %w", err)
	}
	return cutoff.CutoffAt, nil
}

type summaryClient interface {
	NodePoolSummary(context.Context, string, api.OrgUnitsNodepoolSummaryType) ([]api.OrgUnitsNodepoolSummaryInner, error)
}

// MigrateScheduling is deliberately separate from the v1 settings copy.
func MigrateScheduling(ctx context.Context, conf *config.ConfigData, client summaryClient) error {
	db := runaidb.DB().Actual().WithContext(ctx)
	done, err := database.MigrationCompleted(db, schedulingVersion, nil)
	if err != nil || done {
		return err
	}
	var cutoff schedulingCutoff
	if err := db.Take(&cutoff, "version = ?", schedulingVersion).Error; err != nil {
		return fmt.Errorf("read scheduling cutoff: %w", err)
	}
	tenants, err := database.ListTenants(conf.TenantsToMigrate, conf.TenantsToNotMigrate)
	if err != nil {
		return fmt.Errorf("list tenants: %w", err)
	}
	var failures error
	for _, tenant := range tenants {
		if err := migrateSchedulingTenant(ctx, db, client, tenant.Id, cutoff.CutoffAt); err != nil {
			failures = errors.Join(failures, fmt.Errorf("tenant %d: %w", tenant.Id, err))
		}
	}
	if failures == nil && conf.ShouldMarkCompleted && len(conf.TenantsToMigrate) == 0 && len(conf.TenantsToNotMigrate) == 0 {
		return database.SetMigrationStatus(db, schedulingVersion, nil, models.COMPLETED)
	}
	return failures
}

func eligiblePools(db *gorm.DB, tenant int32, cutoff time.Time) *gorm.DB {
	return db.Table(cluster.NodepoolTable).Where("tenant_id = ? AND deleted_at IS NULL AND created_at < ?", tenant, cutoff)
}

func migrateSchedulingTenant(ctx context.Context, db *gorm.DB, client summaryClient, tenant int32, cutoff time.Time) (err error) {
	// Retries can resume STARTED or FAILED, but must never reopen COMPLETED.
	start := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "version"}, {Name: "tenant_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"status"}),
		Where: clause.Where{Exprs: []clause.Expression{
			clause.Neq{Column: clause.Column{Table: clause.CurrentTable, Name: "status"}, Value: models.COMPLETED},
		}},
	}).Create(&models.NodepoolSystemSettingsMigrationControl{Version: schedulingVersion, TenantId: &tenant, Status: models.STARTED})
	if start.Error != nil {
		return fmt.Errorf("start scheduling migration: %w", start.Error)
	}
	if start.RowsAffected == 0 {
		return nil
	}
	defer func() {
		if err != nil {
			err = reconcileFailure(db, tenant, err)
		}
	}()
	pools, err := legacyPools(db, tenant, cutoff)
	if err != nil {
		return err
	}
	ctx = context.WithValue(ctx, runaictx.CfTenantId, fmt.Sprint(tenant))
	for i := range pools {
		if err = deriveScheduling(ctx, client, &pools[i]); err != nil {
			return fmt.Errorf("pool %d: %w", pools[i].ID, err)
		}
	}
	return db.Transaction(func(tx *gorm.DB) error {
		// A competing worker may have completed during the HTTP calls.
		// Claim the status row before writing pools. Both changes commit or roll back together.
		transition := tx.Model(&models.NodepoolSystemSettingsMigrationControl{}).
			Where("version = ? AND tenant_id = ? AND status = ?", schedulingVersion, tenant, models.STARTED).
			UpdateColumn("status", models.COMPLETED)
		if transition.Error != nil {
			return fmt.Errorf("complete scheduling migration: %w", transition.Error)
		}
		if transition.RowsAffected != 1 {
			return errors.New("scheduling migration is no longer in STARTED state")
		}
		for _, pool := range pools {
			result := eligiblePools(tx, tenant, cutoff).Where("id = ?", pool.ID).UpdateColumns(map[string]any{
				cluster.QuotaColumn:             pool.AllowQuota,
				cluster.RanksColumn:             pool.AllowRanks,
				cluster.LimitsColumn:            pool.AllowLimits,
				cluster.CpuQuotaColumn:          pool.AllowCpuQuota,
				cluster.AdjustableWeightsColumn: pool.AllowAdjustableWeights,
			})
			if result.Error != nil {
				return fmt.Errorf("update pool %d: %w", pool.ID, result.Error)
			}
			if result.RowsAffected != 1 {
				return fmt.Errorf("pool %d no longer eligible", pool.ID)
			}
		}
		return nil
	})
}

// A lost commit acknowledgement may mean the flags and COMPLETED are already durable.
func reconcileFailure(db *gorm.DB, tenant int32, cause error) error {
	completed, err := database.MigrationCompleted(db, schedulingVersion, &tenant)
	if err != nil {
		return errors.Join(cause, err)
	}
	if completed {
		return nil
	}
	// A commit still in flight can finish between the read and this write.
	err = db.Model(&models.NodepoolSystemSettingsMigrationControl{}).
		Where("version = ? AND tenant_id = ? AND status = ?", schedulingVersion, tenant, models.STARTED).
		UpdateColumn("status", models.FAILED).Error
	if err != nil {
		return errors.Join(cause, fmt.Errorf("mark scheduling migration failed: %w", err))
	}
	return cause
}

func legacyPools(db *gorm.DB, tenant int32, cutoff time.Time) ([]cluster.Nodepool, error) {
	// A false flag is authoritative, even without a v1 completion record.
	// Only genuinely unset legacy values may inherit tenant settings.
	var rows []struct {
		ID                     int32
		AllowCpuQuota          *bool
		AllowAdjustableWeights *bool
	}
	if err := eligiblePools(db, tenant, cutoff).Select("id", cluster.CpuQuotaColumn, cluster.AdjustableWeightsColumn).Order("id").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("list pools: %w", err)
	}
	pools := make([]cluster.Nodepool, len(rows))
	var settings map[string]bool
	for i, row := range rows {
		if settings == nil && (row.AllowCpuQuota == nil || row.AllowAdjustableWeights == nil) {
			var err error
			settings, err = database.GetTenantSettingsMap(tenant)
			if err != nil {
				return nil, fmt.Errorf("pool %d tenant settings: %w", row.ID, err)
			}
		}
		pools[i].ID = row.ID
		pools[i].AllowCpuQuota = ptr.Deref(row.AllowCpuQuota, settings[database.CpuQuotaSystemSettingFlag])
		pools[i].AllowAdjustableWeights = ptr.Deref(row.AllowAdjustableWeights, settings[database.WeightsSystemSettingFlag])
	}
	return pools, nil
}

func deriveScheduling(ctx context.Context, client summaryClient, pool *cluster.Nodepool) error {
	has := func(filter api.OrgUnitsNodepoolSummaryType) (bool, error) {
		rows, err := client.NodePoolSummary(ctx, fmt.Sprint(pool.ID), filter)
		if err != nil {
			return false, fmt.Errorf("summary %s: %w", filter, err)
		}
		return len(rows) > 0, nil
	}
	quota, limit := api.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_GPU_QUOTA, api.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_GPU_LIMIT
	if pool.AllowCpuQuota {
		quota, limit = api.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_QUOTA, api.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_LIMIT
	}
	var err error
	if pool.AllowQuota, err = has(quota); err != nil {
		return err
	}
	if pool.AllowLimits, err = has(limit); err != nil {
		return err
	}
	pool.AllowCpuQuota = pool.AllowCpuQuota && pool.AllowQuota
	pool.AllowRanks = pool.AllowQuota
	if !pool.AllowQuota {
		pool.AllowRanks, err = has(api.ORGUNITSNODEPOOLSUMMARYTYPE_NON_DEFAULT_RANK)
	}
	return err
}
