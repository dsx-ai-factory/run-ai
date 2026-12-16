/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package migration

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/database"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/database/models"
	cluster "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	org "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client"
	api "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gorm.io/gorm"
)

type summaryFunc func(context.Context, string, api.OrgUnitsNodepoolSummaryType) (bool, error)

func (f summaryFunc) NodePoolSummary(ctx context.Context, id string, filter api.OrgUnitsNodepoolSummaryType) ([]api.OrgUnitsNodepoolSummaryInner, error) {
	match, err := f(ctx, id, filter)
	if match {
		return []api.OrgUnitsNodepoolSummaryInner{{}}, err
	}
	return []api.OrgUnitsNodepoolSummaryInner{}, err
}

var _ = Describe("Scheduling flags", func() {
	DescribeTable("derives capabilities", func(cpu, weights bool, matches []string, quota, ranks, limits bool) {
		pool := cluster.Nodepool{AllowCpuQuota: cpu, AllowAdjustableWeights: weights}
		var calls []string
		client := summaryFunc(func(_ context.Context, _ string, filter api.OrgUnitsNodepoolSummaryType) (bool, error) {
			calls = append(calls, string(filter))
			for _, match := range matches {
				if string(filter) == match {
					return true, nil
				}
			}
			return false, nil
		})
		Expect(deriveScheduling(context.Background(), client, &pool)).To(Succeed())
		expected := []string{"HAS_GPU_QUOTA", "HAS_GPU_LIMIT"}
		if cpu {
			expected = []string{"HAS_QUOTA", "HAS_LIMIT"}
		}
		if !quota {
			expected = append(expected, "NON_DEFAULT_RANK")
		}
		Expect(calls).To(Equal(expected))
		Expect(pool.AllowQuota).To(Equal(quota))
		Expect(pool.AllowRanks).To(Equal(ranks))
		Expect(pool.AllowLimits).To(Equal(limits))
		Expect(pool.AllowCpuQuota).To(Equal(cpu))
		Expect(pool.AllowAdjustableWeights).To(Equal(weights))
	},
		Entry("legacy Custom with inactive CPU data", false, false, []string{"HAS_QUOTA", "HAS_LIMIT"}, false, false, false),
		Entry("independent GPU cap", false, true, []string{"HAS_GPU_LIMIT"}, false, false, true),
		Entry("rank only", true, false, []string{"NON_DEFAULT_RANK"}, false, true, false),
		Entry("active zero CPU entitlement", true, false, []string{"HAS_QUOTA"}, true, true, false),
		Entry("finite CPU cap", true, true, []string{"HAS_QUOTA", "HAS_LIMIT"}, true, true, true),
		Entry("unlimited GPU quota", false, false, []string{"HAS_GPU_QUOTA"}, true, true, false),
	)
})

var _ = Describe("Scheduling migration", func() {
	var db *gorm.DB
	var cutoff time.Time
	var conf *config.ConfigData
	var ctx context.Context
	var client summaryFunc
	BeforeEach(func() {
		ctx = context.Background()
		conf = &config.ConfigData{MigrationVersion: "v1", TenantsToMigrate: []string{"1", "2"}, ShouldMarkCompleted: true}
		client = func(context.Context, string, api.OrgUnitsNodepoolSummaryType) (bool, error) { return false, nil }
		var err error
		cutoff, err = InitializeSchedulingCutoff(ctx)
		Expect(err).NotTo(HaveOccurred())
		// Isolate fixtures, status changes and failure-injection constraints per spec.
		db = runaidb.DB().Actual().Begin()
		Expect(db.Error).NotTo(HaveOccurred())
		DeferCleanup(func() { Expect(db.Rollback().Error).To(Succeed()) })
		for tenant := int32(1); tenant <= database.TestTenantsCount; tenant++ {
			Expect(database.SetMigrationStatus(db, conf.MigrationVersion, &tenant, models.COMPLETED)).To(Succeed())
		}
		Expect(db.Exec("UPDATE nodepools SET allow_cpu_quota = ?, created_at = ? WHERE tenant_id IN ?", false, cutoff.Add(-time.Minute), []int{1, 2}).Error).To(Succeed())
	})
	It("propagates an unavailable status instead of retrying or writing failure", func() {
		tenant := int32(1)
		Expect(database.SetMigrationStatus(db, schedulingVersion, &tenant, models.COMPLETED)).To(Succeed())
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		Expect(reconcileFailure(db.WithContext(canceled), tenant, errors.New("commit response lost"))).To(MatchError(context.Canceled))
		Expect(database.MigrationCompleted(db, schedulingVersion, &tenant)).To(BeTrue())
	})
	It("does not invent a new cutoff when the activation record is missing", func() {
		Expect(db.Where("version = ?", schedulingVersion).Delete(&schedulingCutoff{}).Error).To(Succeed())
		Expect(migrateScheduling(ctx, db, conf, client)).To(MatchError(ContainSubstring("read scheduling cutoff")))
	})
	It("keeps completed work after an uncertain commit and isolates v1 markers", func() {
		tenant := int32(1)
		conf.TenantsToMigrate = nil
		Expect(migrateScheduling(ctx, db, conf, client)).To(Succeed())
		Expect(database.MigrationCompleted(db, schedulingVersion, nil)).To(BeTrue())
		Expect(database.MigrationCompleted(db, schedulingVersion, &tenant)).To(BeTrue())
		Expect(reconcileFailure(db, tenant, errors.New("lost commit response"))).To(Succeed())
		Expect(database.MigrationCompleted(db, schedulingVersion, &tenant)).To(BeTrue())
		Expect(database.MigrationCompleted(db, "v1", &tenant)).To(BeTrue())
		Expect(migrateScheduling(ctx, db, conf, nil)).To(Succeed())
	})
	It("requires tenant settings completion before deriving flags, even with a global marker", func() {
		tenant := int32(1)
		conf.TenantsToMigrate = []string{"1"}
		Expect(database.SetMigrationStatus(db, conf.MigrationVersion, nil, models.COMPLETED)).To(Succeed())
		Expect(db.Where("version = ? AND tenant_id = ?", conf.MigrationVersion, tenant).Delete(&models.NodepoolSystemSettingsMigrationControl{}).Error).To(Succeed())
		Expect(migrateScheduling(ctx, db, conf, nil)).To(MatchError(ContainSubstring("settings migration v1 is incomplete")))
		var status models.NodepoolSystemSettingsMigrationControl
		Expect(db.Take(&status, "version = ? AND tenant_id = ?", schedulingVersion, tenant).Error).To(Succeed())
		Expect(status.Status).To(Equal(models.FAILED))
		Expect(db.Exec("UPDATE nodepools SET allow_cpu_quota = ? WHERE tenant_id = ?", true, tenant).Error).To(Succeed())
		Expect(database.SetMigrationStatus(db, conf.MigrationVersion, &tenant, models.COMPLETED)).To(Succeed())
		client = func(_ context.Context, _ string, filter api.OrgUnitsNodepoolSummaryType) (bool, error) {
			return filter == api.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_QUOTA, nil
		}
		Expect(migrateScheduling(ctx, db, conf, client)).To(Succeed())
		var count int64
		Expect(db.Table("nodepools").Where("tenant_id = ? AND allow_cpu_quota AND allow_quota AND allow_ranks", tenant).Count(&count).Error).To(Succeed())
		Expect(count).To(Equal(int64(4)))
	})
	It("allows a fresh tenant with no legacy pools to finish without v1 history", func() {
		conf.TenantsToMigrate = []string{"1"}
		Expect(db.Exec("UPDATE nodepools SET created_at = ? WHERE tenant_id = ?", cutoff, 1).Error).To(Succeed())
		Expect(db.Where("version = ? AND tenant_id = ?", conf.MigrationVersion, 1).Delete(&models.NodepoolSystemSettingsMigrationControl{}).Error).To(Succeed())
		Expect(migrateScheduling(ctx, db, conf, nil)).To(Succeed())
	})
	It("rejects missing and null summaries but accepts explicit empty arrays", func() {
		conf.TenantsToMigrate = []string{"1"}
		for _, body := range []string{`{}`, `{"orgUnitsNodepoolSummary":null}`, `{"orgUnitsNodepoolSummary":[]}`} {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if _, err := w.Write([]byte(body)); err != nil {
					GinkgoWriter.Printf("response write failed: %v", err)
				}
			}))
			err := migrateScheduling(ctx, db, conf, org.NewOrgUnitClient(server.URL))
			server.Close()
			if body == `{"orgUnitsNodepoolSummary":[]}` {
				Expect(err).NotTo(HaveOccurred())
			} else {
				Expect(err).To(MatchError(ContainSubstring("missing or null")))
			}
		}
	})
	It("keeps a concurrent weight edit without restarting the tenant", func() {
		conf.TenantsToMigrate = []string{"1"}
		client = func(_ context.Context, id string, filter api.OrgUnitsNodepoolSummaryType) (bool, error) {
			if id == "1" && filter == api.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_GPU_QUOTA {
				Expect(db.Exec("UPDATE nodepools SET allow_adjustable_weights = NOT allow_adjustable_weights WHERE id = ?", 1).Error).To(Succeed())
			}
			return false, nil
		}
		var before, after bool
		read := func(target *bool) {
			Expect(db.Raw("SELECT allow_adjustable_weights FROM nodepools WHERE id = ?", 1).Scan(target).Error).To(Succeed())
		}
		read(&before)
		Expect(migrateScheduling(ctx, db, conf, client)).To(Succeed())
		read(&after)
		Expect(after).To(Equal(!before))
	})
	It("rolls back stale CPU decisions and uses the new filters on retry", func() {
		conf.TenantsToMigrate = []string{"1"}
		client = func(_ context.Context, id string, filter api.OrgUnitsNodepoolSummaryType) (bool, error) {
			if id == "4" && filter == api.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_GPU_QUOTA {
				Expect(db.Exec("UPDATE nodepools SET allow_cpu_quota = ? WHERE id = ?", true, 4).Error).To(Succeed())
			}
			return filter == api.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_QUOTA, nil
		}
		Expect(migrateScheduling(ctx, db, conf, client)).To(MatchError(ContainSubstring("pool 4")))
		var pools []cluster.Nodepool
		Expect(db.Where("tenant_id = ?", 1).Order("id").Find(&pools).Error).To(Succeed())
		Expect(pools).To(HaveLen(4))
		Expect(pools[0].AllowQuota).To(BeTrue())
		Expect(pools[3].AllowCpuQuota).To(BeTrue())
		Expect(migrateScheduling(ctx, db, conf, client)).To(Succeed())
		Expect(db.Where("tenant_id = ?", 1).Order("id").Find(&pools).Error).To(Succeed())
		Expect(pools[0].AllowQuota).To(BeFalse())
		Expect(pools[3].AllowCpuQuota).To(BeTrue())
		Expect(pools[3].AllowQuota).To(BeTrue())
	})
	It("uses the summary snapshot if a GPU cap changes before persistence", func() {
		// Activation must coordinate org-unit edits. A target transaction cannot lock remote rows.
		capAdded := false
		client = func(_ context.Context, id string, filter api.OrgUnitsNodepoolSummaryType) (bool, error) {
			if id == "1" && filter == api.ORGUNITSNODEPOOLSUMMARYTYPE_NON_DEFAULT_RANK {
				capAdded = true
			}
			return capAdded && filter == api.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_GPU_LIMIT, nil
		}
		Expect(migrateScheduling(ctx, db, conf, client)).To(Succeed())
		Expect(capAdded).To(BeTrue())
		var pools []cluster.Nodepool
		Expect(db.Where("id IN ?", []int{1, 2}).Order("id").Find(&pools).Error).To(Succeed())
		Expect(pools[0].AllowLimits).To(BeFalse())
		Expect(pools[1].AllowLimits).To(BeTrue())
	})
	It("keeps the original boundary across retries and excludes deleted and filtered pools", func() {
		again, err := InitializeSchedulingCutoff(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(again).To(Equal(cutoff))
		conf.TenantsToNotMigrate = []string{"2"}
		for i, offset := range []time.Duration{-time.Microsecond, 0, time.Microsecond, -time.Second} {
			Expect(db.Exec("UPDATE nodepools SET created_at = ? WHERE id = ?", cutoff.Add(offset), i+1).Error).To(Succeed())
		}
		Expect(db.Exec("UPDATE nodepools SET deleted_at = ? WHERE id = ?", cutoff, 4).Error).To(Succeed())
		calls := 0
		client = func(ctx context.Context, id string, _ api.OrgUnitsNodepoolSummaryType) (bool, error) {
			Expect(id).To(Equal("1"))
			Expect(ctx.Value(runaictx.CfTenantId)).To(Equal("1"))
			calls++
			return false, nil
		}
		Expect(migrateScheduling(ctx, db, conf, client)).To(Succeed())
		Expect(calls).To(Equal(3))
		Expect(database.MigrationCompleted(db, schedulingVersion, nil)).To(BeFalse())
	})
	It("preserves a competing worker's committed flags when a slower attempt resumes", func() {
		conf.TenantsToMigrate = []string{"1"}
		fast := summaryFunc(func(context.Context, string, api.OrgUnitsNodepoolSummaryType) (bool, error) {
			return true, nil
		})
		// Finish another attempt after the first has read stale limits but before it starts writing.
		client = func(_ context.Context, id string, filter api.OrgUnitsNodepoolSummaryType) (bool, error) {
			if id == "4" && filter == api.ORGUNITSNODEPOOLSUMMARYTYPE_NON_DEFAULT_RANK {
				Expect(migrateScheduling(ctx, db, conf, fast)).To(Succeed())
			}
			return false, nil
		}
		Expect(migrateScheduling(ctx, db, conf, client)).To(Succeed())
		tenant := int32(1)
		Expect(database.MigrationCompleted(db, schedulingVersion, &tenant)).To(BeTrue())
		Expect(migrateScheduling(ctx, db, conf, nil)).To(Succeed())
		var pools []cluster.Nodepool
		Expect(db.Where("tenant_id = ?", tenant).Find(&pools).Error).To(Succeed())
		Expect(pools).To(HaveLen(4))
		for _, pool := range pools {
			Expect(pool.AllowLimits).To(BeTrue())
			Expect(pool.UpdatedAt.Before(cutoff)).To(BeFalse())
		}
	})
	It("retries all 100 original pools after pool 90 fails and skips the completed tenant", func() {
		var pools []cluster.Nodepool
		Expect(db.Where("tenant_id = ?", 2).Find(&pools).Error).To(Succeed())
		add := func(id int, created time.Time) {
			pool := pools[0]
			pool.ID = int32(id)
			pool.IsDefault = false
			pool.Name = fmt.Sprint("extra-", id)
			pool.LabelKey = &pool.Name
			pool.CreatedAt = created
			Expect(db.Create(&pool).Error).To(Succeed())
		}
		for i := 0; i < 96; i++ {
			add(1000+i, cutoff.Add(-time.Second))
		}
		calls := 0
		client = func(ctx context.Context, id string, filter api.OrgUnitsNodepoolSummaryType) (bool, error) {
			if ctx.Value(runaictx.CfTenantId) == "2" && filter == api.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_GPU_QUOTA {
				calls++
				if calls == 90 {
					return false, errors.New("summary unavailable")
				}
			}
			return false, nil
		}
		Expect(migrateScheduling(ctx, db, conf, client)).To(MatchError(ContainSubstring("tenant 2: pool 1085")))
		var count int64
		Expect(db.Table("nodepools").Where("tenant_id = ? AND allow_quota AND allow_ranks", 2).Count(&count).Error).To(Succeed())
		Expect(count).To(Equal(int64(100)))
		add(1100, cutoff.Add(time.Second))
		calls = 0
		client = func(ctx context.Context, id string, _ api.OrgUnitsNodepoolSummaryType) (bool, error) {
			Expect(ctx.Value(runaictx.CfTenantId)).To(Equal("2"))
			Expect(id).NotTo(Equal("1100"))
			calls++
			return false, nil
		}
		Expect(migrateScheduling(ctx, db, conf, client)).To(Succeed())
		Expect(migrateScheduling(ctx, db, conf, client)).To(Succeed())
		Expect(calls).To(Equal(300))
		Expect(db.Table("nodepools").Where("tenant_id = ? AND NOT allow_quota AND NOT allow_ranks", 2).Count(&count).Error).To(Succeed())
		Expect(count).To(Equal(int64(100)))
	})
	DescribeTable("rolls back the entire tenant", func(table, condition string) {
		conf.TenantsToMigrate = []string{"1"}
		Expect(db.Exec("ALTER TABLE " + table + " ADD CONSTRAINT simulate_failure CHECK (" + condition + ")").Error).To(Succeed())
		Expect(migrateScheduling(ctx, db, conf, client)).To(HaveOccurred())
		var count int64
		Expect(db.Table("nodepools").Where("tenant_id = ? AND allow_quota AND allow_ranks", 1).Count(&count).Error).To(Succeed())
		Expect(count).To(Equal(int64(4)))
		var status models.NodepoolSystemSettingsMigrationControl
		Expect(db.Take(&status, "version = ? AND tenant_id = ?", schedulingVersion, 1).Error).To(Succeed())
		Expect(status.Status).To(Equal(models.FAILED))
	},
		Entry("on a late pool write error", "nodepools", "id <> 4 OR allow_quota"),
		Entry("on completion error", "nodepool_system_settings_migration_control", "version <> 'nodepool-scheduling-v2' OR status <> 'Completed'"),
	)
})

var _ = It("gives concurrent initializers the same cutoff", func() {
	ctx := context.Background()
	_, err := InitializeSchedulingCutoff(ctx)
	Expect(err).NotTo(HaveOccurred())
	db := runaidb.DB().Actual()
	Expect(db.Where("version = ?", schedulingVersion).Delete(&schedulingCutoff{}).Error).To(Succeed())
	type result struct {
		at  time.Time
		err error
	}
	results := make(chan result, 2)
	for range 2 {
		go func() {
			at, err := InitializeSchedulingCutoff(ctx)
			results <- result{at, err}
		}()
	}
	a, b := <-results, <-results
	Expect(a.err).NotTo(HaveOccurred())
	Expect(b.err).NotTo(HaveOccurred())
	Expect(a.at).To(Equal(b.at))
})
