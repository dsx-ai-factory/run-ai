/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package migration

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/database"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/scheduling"
	cluster "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	api "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"gorm.io/gorm"
)

const schedulingVersion = scheduling.Version

type summaryClient interface {
	NodePoolSchedulingSummary(context.Context, string) (*api.NodePoolSchedulingSummary, error)
}

// MigrateScheduling runs on control-plane upgrades. The schema upgrade enrolls only tenants with existing pools.
func MigrateScheduling(ctx context.Context, conf *config.ConfigData, client summaryClient) error {
	if err := waitForClusterServiceMigrations(ctx, serviceMigrationsTimeout, serviceMigrationsPollRate, conf.OrgUnitSchema); err != nil {
		return err
	}
	db := runaidb.DB().Actual().WithContext(ctx)
	return migrateSchedulingTenants(db, conf, func(tenant int32) error {
		// Pin the lock and writes to one session per tenant. If the connection
		// dies, the next tenant can still acquire a fresh session.
		return db.Connection(func(conn *gorm.DB) error {
			return migrateSchedulingTenant(ctx, conn.Session(&gorm.Session{}), client, tenant, conf.MigrationVersion)
		})
	})
}

func migrateSchedulingTenants(db *gorm.DB, conf *config.ConfigData, run func(int32) error) error {
	done, err := database.MigrationCompleted(db, schedulingVersion, nil)
	if err != nil || done {
		return err
	}
	tenants, err := database.ListTenants(conf.TenantsToMigrate, conf.TenantsToNotMigrate)
	if err != nil {
		return fmt.Errorf("list tenants: %w", err)
	}
	var failures error
	for _, tenant := range tenants {
		if err := run(tenant.Id); err != nil {
			failures = errors.Join(failures, fmt.Errorf("tenant %d: %w", tenant.Id, err))
		}
	}
	if failures == nil && conf.ShouldMarkCompleted && len(conf.TenantsToMigrate) == 0 && len(conf.TenantsToNotMigrate) == 0 {
		return database.SetMigrationStatus(db, schedulingVersion, nil, models.COMPLETED)
	}
	return failures
}

func eligiblePools(db *gorm.DB, tenant int32) *gorm.DB {
	return db.Table(cluster.NodepoolTable).Where("tenant_id = ? AND deleted_at IS NULL", tenant)
}

// Keep the original inputs for the conditional update after the Summary call.
type schedulingPool struct {
	ID                     int32
	AllowQuota             bool
	AllowCpuQuota          bool
	AllowAdjustableWeights bool

	newQuota, newRanks, newLimits bool
}

func migrateSchedulingTenant(ctx context.Context, db *gorm.DB, client summaryClient, tenant int32, settingsVersion string) (err error) {
	// STARTED must be visible while Summary is read, so a transaction-scoped
	// lock cannot cover the entire attempt. A crash releases the session lock.
	var acquired bool
	err = db.Raw("SELECT pg_try_advisory_lock(hashtext(?), hashtext(?))", schedulingVersion, fmt.Sprint(tenant)).Scan(&acquired).Error
	if err != nil {
		discardSession(db)
		return fmt.Errorf("lock scheduling migration: %w", err)
	}
	if !acquired {
		return errors.New("scheduling migration already running")
	}
	defer func() { err = errors.Join(err, unlockSchedulingSession(ctx, db, schedulingVersion, tenant)) }()

	var marker models.NodepoolSystemSettingsMigrationControl
	err = db.Take(&marker, "version = ? AND tenant_id = ?", schedulingVersion, tenant).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || marker.Status == models.COMPLETED {
		return nil
	}
	if err != nil {
		return err
	}
	if err = database.SetMigrationStatus(db, schedulingVersion, &tenant, models.STARTED); err != nil {
		return fmt.Errorf("start scheduling migration: %w", err)
	}
	defer func() {
		if err != nil {
			err = reconcileFailure(db, tenant, err)
		}
	}()

	// The services have independent schema permissions. Wait for in-flight
	// pool and org-unit transactions on a second key, leaving the worker lock
	// non-blocking and Summary reads available throughout.
	waitCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	lockErr := db.WithContext(waitCtx).Exec("SELECT pg_advisory_lock(hashtext(?), hashtext(?))", scheduling.WriteLock, fmt.Sprint(tenant)).Error
	cancel()
	if lockErr != nil {
		discardSession(db)
		return fmt.Errorf("drain scheduling writes: %w", lockErr)
	}
	defer func() { err = errors.Join(err, unlockSchedulingSession(ctx, db, scheduling.WriteLock, tenant)) }()

	// Resolve v1 only for pending tenants, after draining writes. Never
	// replay a legacy settings copy against a newly configured pool.
	if err = ensureSettings(ctx, db, settingsVersion, tenant); err != nil {
		return fmt.Errorf("nodepool settings migration %s: %w", settingsVersion, err)
	}
	var pools []schedulingPool
	if err = eligiblePools(db, tenant).
		Select("id", cluster.QuotaColumn, cluster.CpuQuotaColumn, cluster.AdjustableWeightsColumn).
		Order("id").Find(&pools).Error; err != nil {
		return fmt.Errorf("list pools: %w", err)
	}
	ctx = context.WithValue(ctx, runaictx.CfTenantId, fmt.Sprint(tenant))
	for i := range pools {
		if err = deriveScheduling(ctx, client, &pools[i]); err != nil {
			return fmt.Errorf("pool %d: %w", pools[i].ID, err)
		}
	}
	return commitScheduling(db, tenant, pools)
}

func unlockSchedulingSession(ctx context.Context, db *gorm.DB, key string, tenant int32) error {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	var released bool
	err := db.WithContext(cleanup).Raw("SELECT pg_advisory_unlock(hashtext(?), hashtext(?))", key, fmt.Sprint(tenant)).Scan(&released).Error
	if err == nil && !released {
		err = errors.New("session no longer owns the lock")
	}
	if err != nil {
		discardSession(db)
		return fmt.Errorf("unlock %s: %w", key, err)
	}
	return nil
}

// Never return a session that might still own a lock to the connection pool.
func discardSession(db *gorm.DB) {
	if conn, ok := db.Statement.ConnPool.(*sql.Conn); ok {
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
	}
}

func commitScheduling(db *gorm.DB, tenant int32, pools []schedulingPool) error {
	return db.Transaction(func(tx *gorm.DB) error {
		transition := tx.Model(&models.NodepoolSystemSettingsMigrationControl{}).
			Where("version = ? AND tenant_id = ? AND status = ?", schedulingVersion, tenant, models.STARTED).
			UpdateColumn("status", models.COMPLETED)
		if transition.Error != nil {
			return fmt.Errorf("complete scheduling migration: %w", transition.Error)
		}
		if transition.RowsAffected != 1 {
			return errors.New("scheduling migration status changed before completion")
		}
		updatedAt := time.Now()
		for _, pool := range pools {
			result := eligiblePools(tx, tenant).
				Where("id = ? AND allow_cpu_quota = ?", pool.ID, pool.AllowCpuQuota).
				Where("allow_quota = ? AND allow_adjustable_weights = ?", pool.AllowQuota, pool.AllowAdjustableWeights).
				UpdateColumns(map[string]any{
					cluster.UpdatedAtColumn: updatedAt,
					cluster.QuotaColumn:     pool.newQuota,
					cluster.RanksColumn:     pool.newRanks,
					cluster.LimitsColumn:    pool.newLimits,
					// Only pools converted to quota mode inherit CPU quota. A later
					// PATCH must explicitly enable it if quota is turned back on.
					cluster.CpuQuotaColumn: pool.AllowCpuQuota && pool.newQuota,
				})
			if result.Error != nil {
				return fmt.Errorf("update pool %d: %w", pool.ID, result.Error)
			}
			if result.RowsAffected != 1 {
				return fmt.Errorf("pool %d is no longer eligible or its scheduling settings changed", pool.ID)
			}
		}
		return nil
	})
}

func reconcileFailure(db *gorm.DB, tenant int32, cause error) error {
	result := db.Model(&models.NodepoolSystemSettingsMigrationControl{}).
		Where("version = ? AND tenant_id = ? AND status = ?", schedulingVersion, tenant, models.STARTED).
		UpdateColumn("status", models.FAILED)
	if result.Error != nil {
		return errors.Join(cause, fmt.Errorf("mark scheduling migration failed: %w", result.Error))
	}
	if result.RowsAffected != 0 {
		return cause
	}
	// The commit may have succeeded even if its acknowledgement was lost.
	completed, err := database.MigrationCompleted(db, schedulingVersion, &tenant)
	if completed {
		return nil
	}
	return errors.Join(cause, err)
}

func deriveScheduling(ctx context.Context, client summaryClient, pool *schedulingPool) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	summary, err := client.NodePoolSchedulingSummary(ctx, fmt.Sprint(pool.ID))
	if err != nil {
		return fmt.Errorf("scheduling summary: %w", err)
	}
	// Missing signals must never silently disable a capability.
	if summary == nil || summary.HasQuota == nil || summary.HasLimit == nil ||
		summary.HasGpuQuota == nil || summary.HasGpuLimit == nil || summary.HasNonDefaultRank == nil {
		return errors.New("missing or null scheduling summary or flag")
	}
	pool.newQuota, pool.newLimits = *summary.HasGpuQuota, *summary.HasGpuLimit
	if pool.AllowCpuQuota {
		pool.newQuota, pool.newLimits = *summary.HasQuota, *summary.HasLimit
	}
	// Preserve the ability to assign a first quota when neither Ranked nor
	// Proportional applies. A GPU limit remains independent of this choice.
	if !*summary.HasNonDefaultRank && !pool.AllowAdjustableWeights && pool.AllowQuota {
		pool.newQuota = true
	}
	pool.newRanks = pool.newQuota || *summary.HasNonDefaultRank
	return nil
}
