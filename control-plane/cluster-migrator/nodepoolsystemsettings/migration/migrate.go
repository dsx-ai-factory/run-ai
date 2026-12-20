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

	migrator_config "github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/database"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/database/models"
	clusterServiceModels "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"gorm.io/gorm"
)

const (
	serviceMigrationsTimeout  = 10 * time.Minute
	serviceMigrationsPollRate = time.Second
)

func Migrate(conf *migrator_config.ConfigData) bool {
	if err := waitForClusterServiceMigrations(context.Background(), serviceMigrationsTimeout, serviceMigrationsPollRate, ""); err != nil {
		logging.Errorf("Cluster-service migrations are not ready: %v", err)
		return true
	}

	tenants := database.GetTenantsToMigrate(conf.TenantsToMigrate, conf.TenantsToNotMigrate)

	return migrateTenants(conf, tenants)
}

func migrateTenants(conf *migrator_config.ConfigData, tenants []models.Tenant) bool {
	if database.IsNodepoolSystemSettingsMigrationCompleted() {
		logging.Infof("Nodepool-system-settings migration version %s has already been completed for all tenants",
			conf.MigrationVersion)
		return false
	}

	logging.Infof("Running nodepool-system-settings migration %s on tenants %+v", conf.MigrationVersion, tenants)
	hadFailure := false

	for _, tenant := range tenants {
		err := migrateTenant(tenant)

		hadFailure = hadFailure || err != nil
	}

	err := database.SetNodepoolSystemSettingsMigrationFinished(hadFailure)
	if err != nil {
		logging.Errorf("Failed to set nodepool-system-settings migration finished. err: %v", err)
		hadFailure = true
	}

	return hadFailure
}

func migrateTenant(tenant models.Tenant) (err error) {
	defer func() {
		if err != nil {
			logging.Errorf("Had an error migrating nodepool-system-settings for tenant %s. error: %v", tenant.Name, err)
			_ = database.SetNodepoolSystemSettingsMigrationStatusForTenant(tenant.Id, models.FAILED)
		} else {
			_ = database.SetNodepoolSystemSettingsMigrationStatusForTenant(tenant.Id, models.COMPLETED)
		}
	}()

	if database.IsNodepoolSystemSettingsMigrationCompletedForTenant(tenant.Id) {
		logging.Infof("Tenant %s has already been migrated for nodepool-system-settings", tenant.Name)
		return
	}

	startTime := time.Now()
	logging.Infof("Starting tenant %s nodepool-system-settings migration", tenant.Name)

	err = database.SetNodepoolSystemSettingsMigrationStatusForTenant(tenant.Id, models.STARTED)
	if err != nil {
		return
	}

	err = migrateSystemSettingsNodepools(runaidb.DB().Actual(), tenant.Id)
	if err != nil {
		return
	}

	logging.Infof("Tenant %s nodepools migration has been completed in %d milli seconds", tenant.Name, time.Now().UnixMilli()-startTime.UnixMilli())
	return
}

func migrateSystemSettingsNodepools(db *gorm.DB, tenant int32) error {
	values, err := database.GetTenantSettingsMap(tenant)
	if err != nil {
		return err
	}
	// Newer installations already maintain the effective per-pool values.
	// Missing or superseded backend keys must never reset them on upgrade.
	var keys []string
	if err = db.Table("settings").Where("tenant_id = ?", fmt.Sprint(tenant)).Pluck("key", &keys).Error; err != nil {
		return err
	}
	for _, key := range keys {
		switch key {
		case "cpuResourcesQuota":
			delete(values, database.CpuQuotaSystemSettingFlag)
		case "projectManualOverQuota":
			delete(values, database.WeightsSystemSettingFlag)
		}
	}
	return database.ApplySettings(db, tenant, values)
}

// Wait for the settings table and the schema upgrade that enrolls legacy tenants.
func waitForClusterServiceMigrations(ctx context.Context, timeout time.Duration, pollInterval time.Duration, orgSchema string) error {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	timeoutTimer := time.NewTimer(timeout)
	defer timeoutTimer.Stop()

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("context canceled while waiting for cluster-service schema: %w", ctx.Err())
		case <-timeoutTimer.C:
			return fmt.Errorf("timeout waiting for cluster-service schema, settings table and scheduling enrollment (org-unit schema %q)", orgSchema)
		case <-ticker.C:
			db := runaidb.DB().WithContext(ctx).Actual()
			var enrolled bool
			if err := db.Raw("SELECT version >= 3020001 AND NOT dirty FROM schema_migrations").Scan(&enrolled).Error; err != nil || !enrolled {
				continue
			}
			// A ready endpoint can still be served by a previous replica. Wait
			// for the triggers that protect writes from both service versions.
			if orgSchema != "" {
				var ready bool
				err := db.Raw(`SELECT count(*) = 3 FROM pg_catalog.pg_trigger t
					JOIN pg_catalog.pg_class c ON c.oid = t.tgrelid
					JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
					WHERE n.nspname = ? AND t.tgname = 'scheduling_write'
					AND t.tgenabled IN ('O','A') AND c.relname IN ('project','department','resources')`, orgSchema).Scan(&ready).Error
				if err != nil || !ready {
					continue
				}
			}
			hasAdjustable := db.Migrator().HasColumn(&clusterServiceModels.Nodepool{}, clusterServiceModels.AdjustableWeightsColumn)
			hasCpuQuota := db.Migrator().HasColumn(&clusterServiceModels.Nodepool{}, clusterServiceModels.CpuQuotaColumn)
			hasQuota := db.Migrator().HasColumn(&clusterServiceModels.Nodepool{}, clusterServiceModels.QuotaColumn)
			hasLimits := db.Migrator().HasColumn(&clusterServiceModels.Nodepool{}, clusterServiceModels.LimitsColumn)
			if hasAdjustable && hasCpuQuota && hasQuota && hasLimits && db.Migrator().HasTable("settings") {
				return nil
			}
		}
	}
}

// A global v1 completion covers tenants created later without an individual
// marker. An explicit unfinished tenant still needs its own settings copy.
func ensureSettings(ctx context.Context, db *gorm.DB, version string, tenant int32) error {
	var previous models.NodepoolSystemSettingsMigrationControl
	err := db.Take(&previous, "version = ? AND tenant_id = ?", version, tenant).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		done, readErr := database.MigrationCompleted(db, version, nil)
		if readErr != nil || done {
			return readErr
		}
	case err != nil:
		return err
	case previous.Status == models.COMPLETED:
		return nil
	}

	var count int64
	if err = eligiblePools(db, tenant).Count(&count).Error; err != nil || count == 0 {
		return err
	}
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := migrateSystemSettingsNodepools(tx, tenant); err != nil {
			return err
		}
		return database.SetMigrationStatus(tx, version, &tenant, models.COMPLETED)
	})
}
