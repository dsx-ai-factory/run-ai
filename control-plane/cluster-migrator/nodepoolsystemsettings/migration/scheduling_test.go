/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package migration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/database"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/scheduling"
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

func summaryHTTPClient(body []byte) org.IOrgUnitClient {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write(body); err != nil {
			GinkgoWriter.Printf("response write failed: %v", err)
		}
	}))
	DeferCleanup(server.Close)
	return org.NewOrgUnitClient(server.URL)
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
		Entry("a previously quota-disabled pool ignores hidden CPU data", scenario{hasQuota: true, hasLimit: true}),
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

var _ = Describe("Legacy scheduling compatibility", func() {
	It("maps every quota-enabled input to a supported mode", func() {
		// The two pool settings and five Summary signals are independent inputs.
		for mask := range 1 << 7 {
			pool := schedulingPool{AllowQuota: true, AllowCpuQuota: mask&1 != 0, AllowAdjustableWeights: mask&2 != 0}
			client := summaryFunc(func(context.Context, string) (*api.NodePoolSchedulingSummary, error) {
				return &api.NodePoolSchedulingSummary{
					HasQuota: ptr.To(mask&4 != 0), HasGpuQuota: ptr.To(mask&8 != 0),
					HasLimit: ptr.To(mask&16 != 0), HasGpuLimit: ptr.To(mask&32 != 0),
					HasNonDefaultRank: ptr.To(mask&64 != 0),
				}, nil
			})
			Expect(deriveScheduling(context.Background(), client, &pool)).To(Succeed())
			Expect(pool.newQuota || pool.newRanks || pool.AllowAdjustableWeights).To(BeTrue(), "input %07b", mask)
		}
	})

	It("preserves explicit booleans over HTTP and rejects each missing or null signal", func() {
		fields := []string{"hasQuota", "hasGpuQuota", "hasLimit", "hasGpuLimit", "hasNonDefaultRank"}
		ctx := context.Background()
		client := func(signals map[string]any) org.IOrgUnitClient {
			GinkgoHelper()
			body, err := json.Marshal(map[string]any{"orgUnitsNodepoolSummary": []any{}, "scheduling": signals})
			Expect(err).NotTo(HaveOccurred())
			return summaryHTTPClient(body)
		}
		signals := map[string]any{}
		for _, value := range []bool{false, true} {
			for _, field := range fields {
				signals[field] = value
			}
			summary, err := client(signals).NodePoolSchedulingSummary(ctx, "1")
			Expect(err).NotTo(HaveOccurred())
			Expect(summary).To(Equal(&api.NodePoolSchedulingSummary{
				HasQuota: &value, HasGpuQuota: &value, HasLimit: &value, HasGpuLimit: &value, HasNonDefaultRank: &value,
			}))
		}
		for _, field := range fields {
			delete(signals, field)
			Expect(deriveScheduling(ctx, client(signals), &schedulingPool{ID: 1})).To(MatchError(ContainSubstring("missing or null")), field)
			signals[field] = nil
			Expect(deriveScheduling(ctx, client(signals), &schedulingPool{ID: 1})).To(MatchError(ContainSubstring("missing or null")), field)
			signals[field] = true
		}
	})
})

var _ = Describe("Scheduling migration", func() {
	var db *gorm.DB
	var conf *config.ConfigData
	var ctx context.Context
	var client summaryFunc
	// The fixture transaction already pins a single connection.
	run := func(summary summaryClient) error {
		return migrateSchedulingTenants(db, conf, func(tenant int32) error {
			return migrateSchedulingTenant(ctx, db, summary, tenant, conf.MigrationVersion)
		})
	}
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
		// Isolate fixtures, status changes and failure-injection constraints per spec.
		// The readiness suite drops and recreates columns, invalidating cached SELECT * plans.
		db = runaidb.DB().Actual().Session(&gorm.Session{QueryFields: true}).Begin()
		Expect(db.Error).NotTo(HaveOccurred())
		DeferCleanup(func() { Expect(db.Rollback().Error).To(Succeed()) })
		for tenant := int32(1); tenant <= database.TestTenantsCount; tenant++ {
			Expect(database.SetMigrationStatus(db, schedulingVersion, &tenant, models.BEFORE)).To(Succeed())
			Expect(database.SetMigrationStatus(db, conf.MigrationVersion, &tenant, models.COMPLETED)).To(Succeed())
		}
		// Empty summaries convert these pools to Proportional, exercising real flag changes on retry.
		Expect(db.Exec("UPDATE nodepools SET allow_cpu_quota = false, allow_adjustable_weights = true WHERE tenant_id IN (1, 2)").Error).To(Succeed())
	})

	It("does not migrate pools created after a fresh install or for a new tenant", func() {
		Expect(db.Where("version = ?", schedulingVersion).Delete(&models.NodepoolSystemSettingsMigrationControl{}).Error).To(Succeed())
		Expect(run(nil)).To(Succeed())
		tenant := int32(1)
		Expect(database.MigrationCompleted(db, schedulingVersion, &tenant)).To(BeFalse())
	})

	It("limits the duration of Summary requests", func() {
		Expect(run(summaryFunc(func(c context.Context, id string) (*api.NodePoolSchedulingSummary, error) {
			deadline, ok := c.Deadline()
			Expect(ok).To(BeTrue())
			Expect(time.Until(deadline)).To(BeNumerically("<=", 30*time.Second))
			return emptySummary(), nil
		}))).To(Succeed())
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
		Expect(ensureSettings(ctx, db, "v1-no-history", tenant)).To(Succeed())
		Expect(database.MigrationCompleted(db, "v1-no-history", &tenant)).To(BeTrue())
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

	It("copies real legacy settings once when there is no v1 history", func() {
		tenant := int32(1)
		Expect(ensureSettings(ctx, db, "v1-first-copy", tenant)).To(Succeed())
		var count int64
		Expect(db.Table("nodepools").Where("tenant_id = 1 AND allow_cpu_quota AND NOT allow_adjustable_weights").Count(&count).Error).To(Succeed())
		Expect(count).To(Equal(int64(database.TestNodepoolsCountPerTenant)))
		Expect(db.Exec("UPDATE nodepools SET allow_cpu_quota=false WHERE tenant_id=1").Error).To(Succeed())
		Expect(ensureSettings(ctx, db, "v1-first-copy", tenant)).To(Succeed())
		Expect(db.Table("nodepools").Where("tenant_id=1 AND allow_cpu_quota").Count(&count).Error).To(Succeed())
		Expect(count).To(BeZero())
	})

	It("reports cancellation without changing a completed tenant", func() {
		tenant := int32(1)
		Expect(database.SetMigrationStatus(db, schedulingVersion, &tenant, models.COMPLETED)).To(Succeed())
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		Expect(reconcileFailure(db.WithContext(canceled), tenant, errors.New("commit response lost"))).To(MatchError(context.Canceled))
		Expect(database.MigrationCompleted(db, schedulingVersion, &tenant)).To(BeTrue())
	})

	It("distinguishes missing completion markers from database errors", func() {
		tenant := int32(1)
		for _, scope := range []*int32{nil, &tenant} {
			done, err := database.MigrationCompleted(db, schedulingVersion, scope)
			Expect(err).NotTo(HaveOccurred())
			Expect(done).To(BeFalse())
			cancelled, cancel := context.WithCancel(ctx)
			cancel()
			_, err = database.MigrationCompleted(db.WithContext(cancelled), schedulingVersion, scope)
			Expect(err).To(MatchError(context.Canceled))
		}
	})

	It("keeps completed work after an uncertain commit and isolates v1 markers", func() {
		tenant := int32(1)
		conf.TenantsToMigrate = nil
		Expect(run(client)).To(Succeed())
		Expect(database.MigrationCompleted(db, schedulingVersion, nil)).To(BeTrue())
		Expect(database.MigrationCompleted(db, schedulingVersion, &tenant)).To(BeTrue())
		Expect(reconcileFailure(db, tenant, errors.New("lost commit response"))).To(Succeed())
		Expect(database.MigrationCompleted(db, schedulingVersion, &tenant)).To(BeTrue())
		Expect(database.MigrationCompleted(db, "v1", &tenant)).To(BeTrue())
		Expect(run(nil)).To(Succeed())
	})

	It("accepts global v1 completion for tenants without individual history", func() {
		tenant := int32(1)
		Expect(database.SetMigrationStatus(db, conf.MigrationVersion, nil, models.COMPLETED)).To(Succeed())
		Expect(db.Where("version = ? AND tenant_id = ?", conf.MigrationVersion, tenant).Delete(&models.NodepoolSystemSettingsMigrationControl{}).Error).To(Succeed())
		Expect(db.Exec("UPDATE nodepools SET allow_cpu_quota = ? WHERE tenant_id = ?", true, tenant).Error).To(Succeed())
		client = func(_ context.Context, _ string) (*api.NodePoolSchedulingSummary, error) {
			summary := emptySummary()
			*summary.HasQuota = true
			return summary, nil
		}
		Expect(run(client)).To(Succeed())
		var count int64
		Expect(db.Table("nodepools").Where("tenant_id = ? AND allow_cpu_quota AND allow_quota AND allow_ranks", tenant).Count(&count).Error).To(Succeed())
		Expect(count).To(Equal(int64(4)))
	})

	It("allows a fresh tenant with no legacy pools to finish without v1 history", func() {
		Expect(db.Exec("UPDATE nodepools SET deleted_at = now() WHERE tenant_id = 1").Error).To(Succeed())
		Expect(db.Where("version = ? AND tenant_id = ?", conf.MigrationVersion, 1).Delete(&models.NodepoolSystemSettingsMigrationControl{}).Error).To(Succeed())
		Expect(run(nil)).To(Succeed())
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
			httpClient := summaryHTTPClient([]byte(body))
			if body == legacyNull {
				rows, err := httpClient.NodePoolSummary(ctx, "1", api.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_QUOTA)
				Expect(err).NotTo(HaveOccurred())
				Expect(rows).To(BeNil())
			}
			Expect(run(httpClient)).To(MatchError(ContainSubstring("missing or null")))
		}
		Expect(run(client)).To(Succeed())
	})

	It("disables CPU quota when migrating a pool with no quota", func() {
		Expect(db.Exec("UPDATE nodepools SET allow_cpu_quota = true WHERE id = 1").Error).To(Succeed())
		Expect(run(client)).To(Succeed())
		var pool cluster.Nodepool
		Expect(db.Take(&pool, 1).Error).To(Succeed())
		Expect(pool.AllowQuota).To(BeFalse())
		Expect(pool.AllowCpuQuota).To(BeFalse())
	})

	It("keeps Guaranteed quota with automatic weights and retains the existing CPU setting", func() {
		Expect(db.Exec("UPDATE nodepools SET allow_adjustable_weights = false, allow_cpu_quota = true WHERE id = 1").Error).To(Succeed())
		Expect(run(client)).To(Succeed())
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
		Expect(run(editing)).To(MatchError(ContainSubstring("pool 1")))
		expectTenantFailed(1)
		Expect(run(client)).To(Succeed())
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
		Expect(run(client)).To(MatchError(ContainSubstring("pool 4")))
		var pools []cluster.Nodepool
		Expect(db.Where("tenant_id = ?", 1).Order("id").Find(&pools).Error).To(Succeed())
		Expect(pools).To(HaveLen(4))
		Expect(pools[0].AllowQuota).To(BeTrue())
		Expect(pools[3].AllowCpuQuota).To(BeTrue())
		Expect(run(client)).To(Succeed())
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
		Expect(run(client)).To(Succeed())
		Expect(capAdded).To(BeTrue())
		var pools []cluster.Nodepool
		Expect(db.Where("id IN ?", []int{1, 2}).Order("id").Find(&pools).Error).To(Succeed())
		Expect(pools[0].AllowLimits).To(BeFalse())
		Expect(pools[1].AllowLimits).To(BeTrue())
	})

	It("includes all active pools and skips deleted pools and excluded tenants", func() {
		conf.TenantsToMigrate = []string{"1", "2"}
		conf.TenantsToNotMigrate = []string{"2"}
		Expect(db.Exec("UPDATE nodepools SET deleted_at = now() WHERE id = 4").Error).To(Succeed())
		var ids []string
		client = func(ctx context.Context, id string) (*api.NodePoolSchedulingSummary, error) {
			Expect(ctx.Value(runaictx.CfTenantId)).To(Equal("1"))
			ids = append(ids, id)
			return emptySummary(), nil
		}
		Expect(run(client)).To(Succeed())
		Expect(ids).To(Equal([]string{"1", "2", "3"}))
		Expect(database.MigrationCompleted(db, schedulingVersion, nil)).To(BeFalse())
	})

	It("excludes writes from the org unit service while Summary is read and releases the lock on failure", func() {
		tryWrite := func(tenant string) bool {
			var acquired bool
			Expect(runaidb.DB().Actual().Raw("SELECT pg_try_advisory_xact_lock_shared(hashtext(?), hashtext(?))", scheduling.WriteLock, tenant).Scan(&acquired).Error).To(Succeed())
			return acquired
		}
		client = func(context.Context, string) (*api.NodePoolSchedulingSummary, error) {
			Expect(tryWrite("1")).To(BeFalse())
			Expect(tryWrite("2")).To(BeTrue())
			return nil, errors.New("summary unavailable")
		}
		Expect(run(client)).To(MatchError(ContainSubstring("summary unavailable")))
		Expect(tryWrite("1")).To(BeTrue())
	})

	It("rejects another session for the same tenant until the owner finishes", func() {
		client = func(_ context.Context, id string) (*api.NodePoolSchedulingSummary, error) {
			if id == "4" {
				Expect(MigrateScheduling(ctx, conf, nil)).To(MatchError(ContainSubstring("already running")))
			}
			return emptySummary(), nil
		}
		Expect(run(client)).To(Succeed())
		tenant := int32(1)
		Expect(database.MigrationCompleted(db, schedulingVersion, &tenant)).To(BeTrue())
	})

	It("rejects stale results after failure and reads fresh summaries on retry", func() {
		tenant := int32(1)
		client = func(_ context.Context, id string) (*api.NodePoolSchedulingSummary, error) {
			if id == "4" {
				Expect(database.SetMigrationStatus(db, schedulingVersion, &tenant, models.FAILED)).To(Succeed())
			}
			return emptySummary(), nil
		}
		Expect(run(client)).To(MatchError(ContainSubstring("status changed")))
		expectTenantFailed(tenant)
		client = func(context.Context, string) (*api.NodePoolSchedulingSummary, error) {
			summary := emptySummary()
			*summary.HasGpuLimit = true
			return summary, nil
		}
		Expect(run(client)).To(Succeed())
		var pool cluster.Nodepool
		Expect(db.Take(&pool, 1).Error).To(Succeed())
		Expect(pool.AllowLimits).To(BeTrue())
	})

	It("retries all 100 pools plus a new legacy pool after pool 90 fails and skips completed tenants", func() {
		conf.TenantsToMigrate = []string{"1", "2"}
		var pools []cluster.Nodepool
		Expect(db.Where("tenant_id = ?", 2).Find(&pools).Error).To(Succeed())
		add := func(id int) {
			pool := pools[0]
			pool.ID = int32(id)
			pool.IsDefault = false
			pool.Name = fmt.Sprint("extra-", id)
			pool.LabelKey = &pool.Name
			pool.CreatedAt = time.Now()
			Expect(db.Create(&pool).Error).To(Succeed())
		}
		for i := 0; i < 96; i++ {
			add(1000 + i)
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
		Expect(run(client)).To(MatchError(ContainSubstring("tenant 2: pool 1085")))
		var count int64
		Expect(db.Table("nodepools").Where("tenant_id = ? AND allow_quota AND allow_ranks", 2).Count(&count).Error).To(Succeed())
		Expect(count).To(Equal(int64(100)))
		add(1100)
		calls = 0
		client = func(ctx context.Context, _ string) (*api.NodePoolSchedulingSummary, error) {
			Expect(ctx.Value(runaictx.CfTenantId)).To(Equal("2"))
			calls++
			return emptySummary(), nil
		}
		Expect(run(client)).To(Succeed())
		Expect(run(client)).To(Succeed())
		Expect(calls).To(Equal(101))
		Expect(db.Table("nodepools").Where("tenant_id = ? AND NOT allow_quota AND NOT allow_ranks", 2).Count(&count).Error).To(Succeed())
		Expect(count).To(Equal(int64(101)))
		add(1101)
		Expect(run(nil)).To(Succeed())
		var latest cluster.Nodepool
		Expect(db.Take(&latest, 1101).Error).To(Succeed())
		Expect(latest.AllowQuota).To(BeTrue())
		Expect(latest.AllowRanks).To(BeTrue())
	})

	DescribeTable("rolls back the entire tenant", func(table, condition string) {
		Expect(db.Exec("ALTER TABLE " + table + " ADD CONSTRAINT simulate_failure CHECK (" + condition + ")").Error).To(Succeed())
		Expect(run(client)).To(HaveOccurred())
		var count int64
		Expect(db.Table("nodepools").Where("tenant_id = ? AND allow_quota AND allow_ranks", 1).Count(&count).Error).To(Succeed())
		Expect(count).To(Equal(int64(4)))
		expectTenantFailed(1)
	},
		Entry("on a late pool write error", "nodepools", "id <> 4 OR allow_quota"),
		Entry("on completion error", "nodepool_system_settings_migration_control", "version <> 'nodepool-scheduling-v2' OR status <> 'Completed'"),
	)
})

var _ = It("drains pending writes and rejects a legacy edit saved after completion", func() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	db := runaidb.DB().Actual().WithContext(ctx)
	sqlDB, err := db.DB()
	Expect(err).NotTo(HaveOccurred())
	tenant := int32(91)
	DeferCleanup(func() {
		Expect(runaidb.DB().Actual().Where("version = ? AND tenant_id = ?", schedulingVersion, tenant).Delete(&models.NodepoolSystemSettingsMigrationControl{}).Error).To(Succeed())
	})
	Expect(database.SetMigrationStatus(db, schedulingVersion, &tenant, models.BEFORE)).To(Succeed())
	legacy, err := scheduling.CheckWrite(ctx, sqlDB, "91")
	Expect(err).NotTo(HaveOccurred())
	writer, err := sqlDB.BeginTx(ctx, nil)
	Expect(err).NotTo(HaveOccurred())
	defer writer.Rollback()
	Expect(scheduling.LockLegacyWrite(legacy, writer, tenant)).To(Succeed())
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SET LOCAL lock_timeout='100ms'").Error; err != nil {
			return err
		}
		return database.SetMigrationStatus(tx, schedulingVersion, &tenant, models.STARTED)
	})
	Expect(err).To(MatchError(ContainSubstring("lock timeout")))
	Expect(writer.Commit()).To(Succeed())
	for _, status := range []models.MigrationStatus{models.STARTED, models.COMPLETED} {
		Expect(database.SetMigrationStatus(db, schedulingVersion, &tenant, status)).To(Succeed())
		late, err := sqlDB.BeginTx(ctx, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(scheduling.LockLegacyWrite(legacy, late, tenant)).To(MatchError(scheduling.ErrMigrating))
		Expect(late.Rollback()).To(Succeed())
	}
})

var _ = It("recovers a visible STARTED marker after the owning database session dies", func() {
	ctx := context.Background()
	db := runaidb.DB().Actual()
	tenant := int32(1)
	const settingsVersion = "session-test-v1"
	DeferCleanup(func() {
		Expect(db.Where("version IN ? AND tenant_id = ?", []string{settingsVersion, schedulingVersion}, tenant).
			Delete(&models.NodepoolSystemSettingsMigrationControl{}).Error).To(Succeed())
	})
	Expect(database.SetMigrationStatus(db, schedulingVersion, &tenant, models.BEFORE)).To(Succeed())
	Expect(database.SetMigrationStatus(db, settingsVersion, &tenant, models.COMPLETED)).To(Succeed())
	lost := errors.New("worker disconnected")
	err := db.Connection(func(conn *gorm.DB) error {
		crash := summaryFunc(func(context.Context, string) (*api.NodePoolSchedulingSummary, error) {
			discardSession(conn)
			return nil, lost
		})
		return migrateSchedulingTenant(ctx, conn.Session(&gorm.Session{}), crash, tenant, settingsVersion)
	})
	Expect(err).To(MatchError(lost))
	var marker models.NodepoolSystemSettingsMigrationControl
	Expect(db.Take(&marker, "version = ? AND tenant_id = ?", schedulingVersion, tenant).Error).To(Succeed())
	Expect(marker.Status).To(Equal(models.STARTED))

	retry := db.Begin()
	defer func() { Expect(retry.Rollback().Error).To(Succeed()) }()
	calls := 0
	client := summaryFunc(func(context.Context, string) (*api.NodePoolSchedulingSummary, error) {
		calls++
		return emptySummary(), nil
	})
	Expect(migrateSchedulingTenant(ctx, retry, client, tenant, settingsVersion)).To(Succeed())
	Expect(calls).To(Equal(database.TestNodepoolsCountPerTenant))
	Expect(database.MigrationCompleted(retry, schedulingVersion, &tenant)).To(BeTrue())
})

var _ = It("uses legacy defaults until activation and rejects writes only for the migrating tenant", func() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db := runaidb.DB().Actual().WithContext(ctx)
	sqlDB, err := db.DB()
	Expect(err).NotTo(HaveOccurred())
	tenant := int32(91)
	DeferCleanup(func() {
		Expect(runaidb.DB().Actual().Where("version = ? AND tenant_id = ?", schedulingVersion, tenant).Delete(&models.NodepoolSystemSettingsMigrationControl{}).Error).To(Succeed())
	})
	set := func(status models.MigrationStatus) {
		Expect(database.SetMigrationStatus(db, schedulingVersion, &tenant, status)).To(Succeed())
	}
	for _, state := range []models.MigrationStatus{models.BEFORE, models.FAILED} {
		set(state)
		legacy, err := scheduling.CheckWrite(ctx, sqlDB, "91")
		Expect(err).NotTo(HaveOccurred())
		Expect(scheduling.Legacy(legacy)).To(BeTrue())
		set(models.STARTED)
		_, err = scheduling.CheckWrite(ctx, sqlDB, "91")
		Expect(err).To(MatchError(scheduling.ErrMigrating))
		other, err := scheduling.CheckWrite(ctx, sqlDB, "92")
		Expect(err).NotTo(HaveOccurred())
		Expect(scheduling.Legacy(other)).To(BeFalse())
	}
	set(models.COMPLETED)
	active, err := scheduling.CheckWrite(ctx, sqlDB, "91")
	Expect(err).NotTo(HaveOccurred())
	Expect(scheduling.Legacy(active)).To(BeFalse())
})
