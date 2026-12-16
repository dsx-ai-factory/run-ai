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
	"k8s.io/utils/ptr"
)

type summaryFunc func(context.Context, string) (*api.NodePoolSchedulingSummary, error)

func (f summaryFunc) NodePoolSchedulingSummary(ctx context.Context, id string) (*api.NodePoolSchedulingSummary, error) {
	return f(ctx, id)
}

func emptySummary() *api.NodePoolSchedulingSummary {
	return &api.NodePoolSchedulingSummary{
		HasQuota: ptr.To(false), HasGpuQuota: ptr.To(false),
		HasLimit: ptr.To(false), HasGpuLimit: ptr.To(false), HasNonDefaultRank: ptr.To(false),
	}
}

var _ = Describe("Scheduling flags", func() {
	type scenario struct {
		quota, cpu, weights                                             bool
		hasQuota, hasLimit, hasGpuQuota, hasGpuLimit, hasNonDefaultRank bool
		wantQuota, wantRanks, wantLimits                                bool
	}
	DescribeTable("derives capabilities in one request", func(tc scenario) {
		pool := schedulingPool{AllowQuota: tc.quota, AllowCpuQuota: tc.cpu, AllowAdjustableWeights: tc.weights}
		calls := 0
		client := summaryFunc(func(context.Context, string) (*api.NodePoolSchedulingSummary, error) {
			calls++
			return &api.NodePoolSchedulingSummary{
				HasQuota: &tc.hasQuota, HasLimit: &tc.hasLimit, HasNonDefaultRank: &tc.hasNonDefaultRank,
				HasGpuQuota: &tc.hasGpuQuota, HasGpuLimit: &tc.hasGpuLimit,
			}, nil
		})
		Expect(deriveScheduling(context.Background(), client, &pool)).To(Succeed())
		Expect(calls).To(Equal(1))
		Expect(pool.newQuota).To(Equal(tc.wantQuota))
		Expect(pool.newRanks).To(Equal(tc.wantRanks))
		Expect(pool.newLimits).To(Equal(tc.wantLimits))
		Expect(pool.AllowQuota).To(Equal(tc.quota))
		Expect(pool.AllowCpuQuota).To(Equal(tc.cpu))
		Expect(pool.AllowAdjustableWeights).To(Equal(tc.weights))
	},
		Entry("legacy Custom ignores hidden CPU data", scenario{hasQuota: true, hasLimit: true}),
		Entry("unused quota stays available with automatic weights", scenario{quota: true, wantQuota: true, wantRanks: true}),
		Entry("GPU cap alone keeps unused quota available", scenario{
			quota: true, hasLimit: true, hasGpuLimit: true, wantQuota: true, wantRanks: true, wantLimits: true,
		}),
		Entry("GPU cap alone keeps Custom when quota was disabled", scenario{hasLimit: true, hasGpuLimit: true, wantLimits: true}),
		Entry("adjustable weights take precedence over unused quota", scenario{quota: true, weights: true}),
		Entry("rank takes precedence over unused quota", scenario{quota: true, cpu: true, hasNonDefaultRank: true, wantRanks: true}),
		Entry("active zero CPU entitlement", scenario{cpu: true, hasQuota: true, wantQuota: true, wantRanks: true}),
		Entry("finite CPU cap", scenario{
			cpu: true, weights: true, hasQuota: true, hasLimit: true,
			wantQuota: true, wantRanks: true, wantLimits: true,
		}),
		Entry("unlimited GPU quota", scenario{hasQuota: true, hasGpuQuota: true, wantQuota: true, wantRanks: true}),
	)
})

var _ = Describe("Scheduling migration", func() {
	var db *gorm.DB
	var cutoff time.Time
	var conf *config.ConfigData
	var ctx context.Context
	var client summaryFunc
	expectTenantFailed := func(tenant int32) {
		GinkgoHelper()
		var status models.NodepoolSystemSettingsMigrationControl
		Expect(db.Take(&status, "version = ? AND tenant_id = ?", schedulingVersion, tenant).Error).To(Succeed())
		Expect(status.Status).To(Equal(models.FAILED))
	}

	BeforeEach(func() {
		ctx = context.Background()
		conf = &config.ConfigData{MigrationVersion: "v1", TenantsToMigrate: []string{"1"}, ShouldMarkCompleted: true}
		client = func(context.Context, string) (*api.NodePoolSchedulingSummary, error) { return emptySummary(), nil }
		var err error
		cutoff, err = InitializeSchedulingCutoff(ctx)
		Expect(err).NotTo(HaveOccurred())
		// Isolate fixtures, status changes and failure-injection constraints per spec.
		// The readiness suite drops and recreates columns, invalidating cached SELECT * plans.
		db = runaidb.DB().Actual().Session(&gorm.Session{QueryFields: true}).Begin()
		Expect(db.Error).NotTo(HaveOccurred())
		DeferCleanup(func() { Expect(db.Rollback().Error).To(Succeed()) })
		for tenant := int32(1); tenant <= database.TestTenantsCount; tenant++ {
			Expect(database.SetMigrationStatus(db, conf.MigrationVersion, &tenant, models.COMPLETED)).To(Succeed())
		}
		// Empty summaries convert these pools to Proportional, exercising real flag changes on retry.
		Expect(db.Exec("UPDATE nodepools SET allow_cpu_quota = false, allow_adjustable_weights = true, created_at = ? WHERE tenant_id IN ?",
			cutoff.Add(-time.Minute), []int{1, 2}).Error).To(Succeed())
	})

	It("reports cancellation without changing a completed tenant", func() {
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
		Expect(database.SetMigrationStatus(db, conf.MigrationVersion, nil, models.COMPLETED)).To(Succeed())
		Expect(db.Where("version = ? AND tenant_id = ?", conf.MigrationVersion, tenant).Delete(&models.NodepoolSystemSettingsMigrationControl{}).Error).To(Succeed())
		Expect(migrateScheduling(ctx, db, conf, nil)).To(MatchError(ContainSubstring("settings migration v1 is incomplete")))
		expectTenantFailed(1)
		Expect(db.Exec("UPDATE nodepools SET allow_cpu_quota = ? WHERE tenant_id = ?", true, tenant).Error).To(Succeed())
		Expect(database.SetMigrationStatus(db, conf.MigrationVersion, &tenant, models.COMPLETED)).To(Succeed())
		client = func(_ context.Context, _ string) (*api.NodePoolSchedulingSummary, error) {
			summary := emptySummary()
			*summary.HasQuota = true
			return summary, nil
		}
		Expect(migrateScheduling(ctx, db, conf, client)).To(Succeed())
		var count int64
		Expect(db.Table("nodepools").Where("tenant_id = ? AND allow_cpu_quota AND allow_quota AND allow_ranks", tenant).Count(&count).Error).To(Succeed())
		Expect(count).To(Equal(int64(4)))
	})

	It("allows a fresh tenant with no legacy pools to finish without v1 history", func() {
		Expect(db.Exec("UPDATE nodepools SET created_at = ? WHERE tenant_id = ?", cutoff, 1).Error).To(Succeed())
		Expect(db.Where("version = ? AND tenant_id = ?", conf.MigrationVersion, 1).Delete(&models.NodepoolSystemSettingsMigrationControl{}).Error).To(Succeed())
		Expect(migrateScheduling(ctx, db, conf, nil)).To(Succeed())
	})

	It("accepts legacy null lists in the shared client but requires complete migration signals", func() {
		const legacyNull = `{"orgUnitsNodepoolSummary":null}`
		for _, body := range []string{
			legacyNull,
			`{}`,
			`{"orgUnitsNodepoolSummary":[]}`,
			`{"orgUnitsNodepoolSummary":[],"scheduling":null}`,
			`{"orgUnitsNodepoolSummary":[],"scheduling":{"hasGpuLimit":false}}`,
		} {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if _, err := w.Write([]byte(body)); err != nil {
					GinkgoWriter.Printf("response write failed: %v", err)
				}
			}))
			DeferCleanup(server.Close)
			httpClient := org.NewOrgUnitClient(server.URL)
			if body == legacyNull {
				rows, err := httpClient.NodePoolSummary(ctx, "1", api.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_QUOTA)
				Expect(err).NotTo(HaveOccurred())
				Expect(rows).To(BeNil())
			}
			Expect(migrateScheduling(ctx, db, conf, httpClient)).To(MatchError(ContainSubstring("missing or null")))
		}
		Expect(migrateScheduling(ctx, db, conf, client)).To(Succeed())
	})

	It("disables CPU quota when migrating a pool with no quota", func() {
		Expect(db.Exec("UPDATE nodepools SET allow_cpu_quota = true WHERE id = 1").Error).To(Succeed())
		Expect(migrateScheduling(ctx, db, conf, client)).To(Succeed())
		var pool cluster.Nodepool
		Expect(db.Take(&pool, 1).Error).To(Succeed())
		Expect(pool.AllowQuota).To(BeFalse())
		Expect(pool.AllowCpuQuota).To(BeFalse())
	})

	It("keeps Guaranteed quota with automatic weights and retains the existing CPU setting", func() {
		Expect(db.Exec("UPDATE nodepools SET allow_adjustable_weights = false, allow_cpu_quota = true WHERE id = 1").Error).To(Succeed())
		Expect(migrateScheduling(ctx, db, conf, client)).To(Succeed())
		var pool cluster.Nodepool
		Expect(db.Take(&pool, 1).Error).To(Succeed())
		Expect(pool.AllowQuota).To(BeTrue())
		Expect(pool.AllowRanks).To(BeTrue())
		Expect(pool.AllowAdjustableWeights).To(BeFalse())
		Expect(pool.AllowCpuQuota).To(BeTrue())
		Expect(pool.AllowLimits).To(BeFalse())
	})

	DescribeTable("re-evaluates unused quota on retry", func(edit string, wantWeights bool) {
		Expect(db.Exec("UPDATE nodepools SET allow_adjustable_weights = false WHERE id = 1").Error).To(Succeed())
		editing := summaryFunc(func(_ context.Context, id string) (*api.NodePoolSchedulingSummary, error) {
			if id == "1" {
				Expect(db.Exec(edit).Error).To(Succeed())
			}
			return emptySummary(), nil
		})
		Expect(migrateScheduling(ctx, db, conf, editing)).To(MatchError(ContainSubstring("pool 1")))
		expectTenantFailed(1)
		Expect(migrateScheduling(ctx, db, conf, client)).To(Succeed())
		var pool cluster.Nodepool
		Expect(db.Take(&pool, 1).Error).To(Succeed())
		Expect(pool.AllowQuota).To(BeFalse())
		Expect(pool.AllowRanks).To(BeFalse())
		Expect(pool.AllowAdjustableWeights).To(Equal(wantWeights))
	},
		Entry("when adjustable weights were enabled", "UPDATE nodepools SET allow_adjustable_weights = true WHERE id = 1", true),
		Entry("when quota was disabled", "UPDATE nodepools SET allow_quota = false WHERE id = 1", false),
	)

	It("rolls back stale CPU decisions and uses the new CPU setting on retry", func() {
		client = func(_ context.Context, id string) (*api.NodePoolSchedulingSummary, error) {
			if id == "4" {
				Expect(db.Exec("UPDATE nodepools SET allow_cpu_quota = ? WHERE id = ?", true, 4).Error).To(Succeed())
			}
			summary := emptySummary()
			*summary.HasQuota = true
			return summary, nil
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
		client = func(_ context.Context, id string) (*api.NodePoolSchedulingSummary, error) {
			summary := emptySummary()
			*summary.HasGpuLimit = capAdded
			if id == "1" {
				capAdded = true
			}
			return summary, nil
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
		conf.TenantsToMigrate = []string{"1", "2"}
		conf.TenantsToNotMigrate = []string{"2"}
		for i, offset := range []time.Duration{-time.Microsecond, 0, time.Microsecond, -time.Second} {
			Expect(db.Exec("UPDATE nodepools SET created_at = ? WHERE id = ?", cutoff.Add(offset), i+1).Error).To(Succeed())
		}
		Expect(db.Exec("UPDATE nodepools SET deleted_at = ? WHERE id = ?", cutoff, 4).Error).To(Succeed())
		calls := 0
		client = func(ctx context.Context, id string) (*api.NodePoolSchedulingSummary, error) {
			Expect(id).To(Equal("1"))
			Expect(ctx.Value(runaictx.CfTenantId)).To(Equal("1"))
			calls++
			return emptySummary(), nil
		}
		Expect(migrateScheduling(ctx, db, conf, client)).To(Succeed())
		Expect(calls).To(Equal(1))
		Expect(database.MigrationCompleted(db, schedulingVersion, nil)).To(BeFalse())
	})

	It("commits a successful attempt after an overlapping worker fails with a 503", func() {
		tenant := int32(1)
		unavailable := errors.New("HTTP 503")
		failing := summaryFunc(func(context.Context, string) (*api.NodePoolSchedulingSummary, error) {
			return nil, unavailable
		})
		client = func(_ context.Context, id string) (*api.NodePoolSchedulingSummary, error) {
			// Let another worker record FAILED just before this one starts its transaction.
			if id == "4" {
				Expect(migrateScheduling(ctx, db, conf, failing)).To(MatchError(unavailable))
				expectTenantFailed(1)
			}
			return emptySummary(), nil
		}
		Expect(migrateScheduling(ctx, db, conf, client)).To(Succeed())
		Expect(database.MigrationCompleted(db, schedulingVersion, &tenant)).To(BeTrue())
		var count int64
		Expect(db.Table("nodepools").Where("tenant_id = ? AND NOT allow_quota AND NOT allow_ranks", tenant).Count(&count).Error).To(Succeed())
		Expect(count).To(Equal(int64(database.TestNodepoolsCountPerTenant)))
	})

	It("preserves a competing worker's committed flags when a slower attempt resumes", func() {
		fast := summaryFunc(func(context.Context, string) (*api.NodePoolSchedulingSummary, error) {
			summary := emptySummary()
			*summary.HasGpuLimit = true
			return summary, nil
		})
		// Finish another attempt after the first has read stale limits but before it starts writing.
		client = func(_ context.Context, id string) (*api.NodePoolSchedulingSummary, error) {
			if id == "4" {
				Expect(migrateScheduling(ctx, db, conf, fast)).To(Succeed())
			}
			return emptySummary(), nil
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
		conf.TenantsToMigrate = []string{"1", "2"}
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
		client = func(ctx context.Context, id string) (*api.NodePoolSchedulingSummary, error) {
			if ctx.Value(runaictx.CfTenantId) == "2" {
				calls++
				if calls == 90 {
					return nil, errors.New("summary unavailable")
				}
			}
			return emptySummary(), nil
		}
		Expect(migrateScheduling(ctx, db, conf, client)).To(MatchError(ContainSubstring("tenant 2: pool 1085")))
		var count int64
		Expect(db.Table("nodepools").Where("tenant_id = ? AND allow_quota AND allow_ranks", 2).Count(&count).Error).To(Succeed())
		Expect(count).To(Equal(int64(100)))
		add(1100, cutoff.Add(time.Second))
		calls = 0
		client = func(ctx context.Context, id string) (*api.NodePoolSchedulingSummary, error) {
			Expect(ctx.Value(runaictx.CfTenantId)).To(Equal("2"))
			Expect(id).NotTo(Equal("1100"))
			calls++
			return emptySummary(), nil
		}
		Expect(migrateScheduling(ctx, db, conf, client)).To(Succeed())
		Expect(migrateScheduling(ctx, db, conf, client)).To(Succeed())
		Expect(calls).To(Equal(100))
		Expect(db.Table("nodepools").Where("tenant_id = ? AND NOT allow_quota AND NOT allow_ranks", 2).Count(&count).Error).To(Succeed())
		Expect(count).To(Equal(int64(100)))
	})

	DescribeTable("rolls back the entire tenant", func(table, condition string) {
		Expect(db.Exec("ALTER TABLE " + table + " ADD CONSTRAINT simulate_failure CHECK (" + condition + ")").Error).To(Succeed())
		Expect(migrateScheduling(ctx, db, conf, client)).To(HaveOccurred())
		var count int64
		Expect(db.Table("nodepools").Where("tenant_id = ? AND allow_quota AND allow_ranks", 1).Count(&count).Error).To(Succeed())
		Expect(count).To(Equal(int64(4)))
		expectTenantFailed(1)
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
