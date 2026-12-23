/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package database

import (
	"errors"
	"fmt"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/database/models"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// A nil tenant identifies the global marker for a version.
func MigrationCompleted(db *gorm.DB, version string, tenant *int32) (bool, error) {
	var status models.NodepoolSystemSettingsMigrationControl
	err := db.Where("version = ? AND status = ?", version, models.COMPLETED).
		Where(map[string]any{"tenant_id": tenant}).
		First(&status).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read migration %s status: %w", version, err)
	}
	return true, nil
}

func SetMigrationStatus(db *gorm.DB, version string, tenant *int32, status models.MigrationStatus) error {
	mc := models.NodepoolSystemSettingsMigrationControl{Version: version, TenantId: tenant, Status: status}
	err := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "version"}, {Name: "tenant_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"status"}),
	}).Create(&mc).Error
	if err != nil {
		return fmt.Errorf("set migration %s status to %s: %w", version, status, err)
	}
	return nil
}

func settingsCompleted(tenant *int32) bool {
	done, err := MigrationCompleted(targetClient.Actual(), conf.MigrationVersion, tenant)
	if err != nil {
		logging.Errorf("Failed to check nodepool-system-settings: %v", err)
	}
	return done
}

func IsNodepoolSystemSettingsMigrationCompletedForTenant(tenantId int32) bool {
	return settingsCompleted(&tenantId)
}

func IsNodepoolSystemSettingsMigrationCompleted() bool {
	return settingsCompleted(nil)
}

func SetNodepoolSystemSettingsMigrationStatusForTenant(tenantId int32, status models.MigrationStatus) error {
	err := SetMigrationStatus(targetClient.Actual(), conf.MigrationVersion, &tenantId, status)
	if err != nil {
		logging.Errorf("Failed to record nodepool settings migration status for tenant %d: %v", tenantId, err)
	}
	return err
}

func SetNodepoolSystemSettingsMigrationFinished(hadFailure bool) error {
	if !conf.ShouldMarkCompleted {
		return nil
	}
	status := models.COMPLETED
	if hadFailure {
		status = models.FAILED
	}
	return SetMigrationStatus(targetClient.Actual(), conf.MigrationVersion, nil, status)
}
