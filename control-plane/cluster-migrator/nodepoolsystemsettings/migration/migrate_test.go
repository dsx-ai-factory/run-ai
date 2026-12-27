/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package migration

import (
	"context"

	migrator_config "github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/database"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/database/models"
	clusterServiceModels "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gorm.io/gorm"
)

var _ = Describe("Migration tests", Ordered, func() {
	BeforeEach(func() {
		Expect(deleteNPSystemSettingsCompleted()).To(BeNil())
	})

	It("Migrate tenants", func() {
		tenants := database.GetTenantsToMigrate([]string{"1", "2", "3"}, []string{})

		// validate before the migration - just to make sure it's not a redundant test
		for _, tenant := range tenants {
			validateBeforeNodepoolSystemSettingsMigration(tenant)
			Expect(database.IsNodepoolSystemSettingsMigrationCompletedForTenant(tenant.Id)).To(BeFalse())
		}
		Expect(database.IsNodepoolSystemSettingsMigrationCompleted()).To(BeFalse())

		hadError := migrateTenants(config.Get[*migrator_config.ConfigData](), tenants)
		Expect(hadError).To(BeFalse())

		for _, tenant := range tenants {
			validateNodepoolSystemSettingsMigration(tenant)
			Expect(database.IsNodepoolSystemSettingsMigrationCompletedForTenant(tenant.Id)).To(BeTrue())
		}
		Expect(database.IsNodepoolSystemSettingsMigrationCompleted()).To(BeTrue())

		// A retry must preserve edits made after the tenant completed its settings copy.
		db := runaidb.DB().Actual()
		Expect(db.Exec("UPDATE nodepools SET allow_cpu_quota=false WHERE tenant_id=1").Error).To(Succeed())
		Expect(migrateTenant(models.Tenant{Id: 1})).To(Succeed())
		var count int64
		Expect(db.Table("nodepools").Where("tenant_id=1 AND allow_cpu_quota").Count(&count).Error).To(Succeed())
		Expect(count).To(BeZero())

		// now try to run migration again for another tenant -
		// should be no-op, because the whole migration is already marked as completed
		tenants = database.GetTenantsToMigrate([]string{"4"}, []string{})
		hadError = migrateTenants(config.Get[*migrator_config.ConfigData](), tenants)
		Expect(hadError).To(BeFalse())
		Expect(database.IsNodepoolSystemSettingsMigrationCompletedForTenant(4)).To(BeFalse())
	})
})

func validateBeforeNodepoolSystemSettingsMigration(tenant models.Tenant) {
	nodepools, err := database.GetTargetTenantNodepools(tenant.Id)
	Expect(err).To(BeNil())
	Expect(len(nodepools)).To(Equal(database.TestNodepoolsCountPerTenant))

	for _, nodepool := range nodepools {
		Expect(nodepool.AllowAdjustableWeights).To(Equal(clusterServiceModels.DefaultAllowAdjustableWeights))
		Expect(nodepool.AllowCpuQuota).To(Equal(clusterServiceModels.DefaultAllowCpuQuota))
	}

	// just make sure that at least one of those is changed - Default value different from value coming from settings
	Expect(clusterServiceModels.DefaultAllowCpuQuota != database.TestCpuQuotaSetting || clusterServiceModels.DefaultAllowAdjustableWeights != database.TestWeightsSetting).To(BeTrue())
}

func validateNodepoolSystemSettingsMigration(tenant models.Tenant) {
	nodepools, err := database.GetTargetTenantNodepools(tenant.Id)
	Expect(err).To(BeNil())
	Expect(len(nodepools)).To(Equal(database.TestNodepoolsCountPerTenant))

	for _, nodepool := range nodepools {
		Expect(nodepool.AllowAdjustableWeights).To(Equal(database.TestWeightsSetting))
		Expect(nodepool.AllowCpuQuota).To(Equal(database.TestCpuQuotaSetting))
	}
}

var _ = Describe("Legacy node pool settings", func() {
	var db *gorm.DB

	BeforeEach(func() {
		db = runaidb.DB().Actual().Begin()
		Expect(db.Error).NotTo(HaveOccurred())
		DeferCleanup(func() { Expect(db.Rollback().Error).To(Succeed()) })
		Expect(db.Exec("UPDATE nodepools SET allow_cpu_quota = false, allow_adjustable_weights = true WHERE tenant_id = 1").Error).To(Succeed())
	})

	It("leaves flags unchanged if no legacy setting exists", func() {
		values, err := database.GetTenantSettingsMap(9999)
		Expect(err).NotTo(HaveOccurred())
		Expect(values).To(BeEmpty())
		Expect(database.ApplySettings(db, 1, values)).To(Succeed())
		var count int64
		Expect(db.Table("nodepools").Where("tenant_id=1 AND allow_adjustable_weights").Count(&count).Error).To(Succeed())
		Expect(count).To(Equal(int64(database.TestNodepoolsCountPerTenant)))
	})

	It("preserves current per-pool settings when only the old backend has stale keys", func() {
		tenant := int32(1)
		Expect(db.Exec(`INSERT INTO settings(id, tenant_id, key, updated_by_customer) VALUES
            (gen_random_uuid(), '1', 'projectManualOverQuota', true),
            (gen_random_uuid(), '1', 'cpuResourcesQuota', true)`).Error).To(Succeed())
		Expect(migrateSystemSettingsNodepools(db, tenant)).To(Succeed())
		var count int64
		Expect(db.Table("nodepools").Where("tenant_id = 1 AND NOT allow_cpu_quota AND allow_adjustable_weights").Count(&count).Error).To(Succeed())
		Expect(count).To(Equal(int64(database.TestNodepoolsCountPerTenant)))
	})

	It("preserves the current CPU flag and applies explicit false for the remaining legacy key", func() {
		Expect(db.Exec(`INSERT INTO settings(id, tenant_id, key, updated_by_customer)
			VALUES (gen_random_uuid(), '1', 'cpuResourcesQuota', true)`).Error).To(Succeed())
		Expect(migrateSystemSettingsNodepools(db, 1)).To(Succeed())
		var count int64
		Expect(db.Table("nodepools").Where("tenant_id = 1 AND NOT allow_cpu_quota AND NOT allow_adjustable_weights").Count(&count).Error).To(Succeed())
		Expect(count).To(Equal(int64(database.TestNodepoolsCountPerTenant)))
	})

	It("distinguishes missing completion markers from database errors", func() {
		tenant := int32(1)
		for _, scope := range []*int32{nil, &tenant} {
			done, err := database.MigrationCompleted(db, "unrecorded", scope)
			Expect(err).NotTo(HaveOccurred())
			Expect(done).To(BeFalse())
			cancelled, cancel := context.WithCancel(context.Background())
			cancel()
			_, err = database.MigrationCompleted(db.WithContext(cancelled), "unrecorded", scope)
			Expect(err).To(MatchError(context.Canceled))
		}
	})
})
