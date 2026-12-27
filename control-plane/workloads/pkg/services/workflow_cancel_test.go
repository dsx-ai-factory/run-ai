/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"strconv"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/dao_crud"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models_crud"
	testingutils "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/test"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
	checkerClusterClient "github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/clients/cluster"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gorm.io/gorm"
)

var _ = Describe("native workflow cancellation capabilities", func() {
	DescribeTable("only adds native provenance to Argo workflow responses", func(group *string, wantField bool) {
		ctx := testingutils.SetContext("456", testingutils.TestUser, nil)
		workload := models.WorkloadView{
			ID: uuid.New(), Type: "Workflow", K8sObjectGroup: group,
			AdditionalFields: models.AdditionalFields{"custom": "retained"},
		}

		response := workloadModelToApi(ctx, workload, &checker.ClusterConfiguration{}, false)

		Expect(response.AdditionalFields).To(HaveKeyWithValue("custom", "retained"))
		if wantField {
			Expect(response.AdditionalFields).To(HaveKeyWithValue("nativeWorkflow", false))
		} else {
			Expect(response.AdditionalFields).NotTo(HaveKey("nativeWorkflow"))
		}
		Expect(workload.AdditionalFields).To(Equal(models.AdditionalFields{"custom": "retained"}))
	},
		Entry("Argo workflow", convutils.Ref("argoproj.io"), true),
		Entry("unrelated API group", convutils.Ref("example.com"), false),
		Entry("empty API group", convutils.Ref(""), false),
		Entry("missing API group", nil, false),
	)

	DescribeTable("uses native submission provenance for cancellation and UI capabilities", func(native bool, version string, supportSuspend, wantCancel bool) {
		clusterID := uuid.New()
		checkerClusterClient.SetMock(checkerClusterClient.NewSimpleMockClient().WithCluster(clusterID.String(), testingutils.BuildDisplayedCluster(clusterID.String(), version, nil)))
		checker.InitClusterCapabilitiesChecker("", testingutils.GetDefaultClustersCacheConfig(), "")
		tenantID := uint(456)
		ctx := testingutils.SetContext(strconv.Itoa(int(tenantID)), testingutils.TestUser, nil)
		w := models.WorkloadView{ID: uuid.New(), TenantID: tenantID, Type: "Workflow", K8sObjectGroup: convutils.Ref("argoproj.io"), ClusterID: clusterID, SourceApi: convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), SupportSuspend: supportSuspend, AdditionalFields: models.AdditionalFields{"nativeWorkflow": true}}
		snapshotKind := models_crud.SnapshotKindManifest
		if native {
			snapshotKind = models_crud.SnapshotKindWorkflowSpec
		}
		_, err := runaidb.DB().Exec(`INSERT INTO workloads_v2_snapshots (id, tenant_id, cluster_id, project_id, workload_type, name, created_at, updated_at, created_by, updated_by, spec, snapshot_kind) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '{}'::jsonb, ?)`, w.ID, tenantID, clusterID, "project", "Workflow", "native-workflow", time.Now(), time.Now(), "user", "user", snapshotKind)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() {
			_, err := runaidb.DB().Exec("DELETE FROM workloads_v2_snapshots WHERE id = ? AND tenant_id = ?", w.ID, tenantID)
			Expect(err).NotTo(HaveOccurred())
		})
		isNative, err := dao_crud.DbIsNativeWorkflow(ctx, &w)
		Expect(err).To(BeNil())
		Expect(isNative).To(Equal(native))
		page := []models.WorkloadView{w}
		for i := 0; i < 99; i++ {
			item := w
			item.ID = uuid.New()
			page = append(page, item)
		}
		queries := 0
		db := runaidb.DB().Actual()
		Expect(db.Callback().Query().Before("gorm:query").Register("native_origin_query_count", func(tx *gorm.DB) {
			if tx.Statement.Table == models_crud.WorkloadV2SnapshotsTableName {
				queries++
			}
		})).To(Succeed())
		DeferCleanup(func() { Expect(db.Callback().Query().Remove("native_origin_query_count")).To(Succeed()) })
		ids, originErr := dao_crud.DbNativeWorkflowIDs(ctx, tenantID, page)
		Expect(originErr).To(BeNil())
		Expect(ids.Has(w.ID)).To(Equal(native))
		for _, item := range page {
			workloadModelToApi(ctx, item, &checker.ClusterConfiguration{}, ids.Has(item.ID))
		}
		Expect(queries).To(Equal(1), "100 workflows should use one provenance query")
		response := WorkloadModelToApi(ctx, w, &checker.ClusterConfiguration{})
		Expect(response.AdditionalFields).To(HaveKeyWithValue("nativeWorkflow", native))
		Expect(w.AdditionalFields).To(HaveKeyWithValue("nativeWorkflow", true))
		Expect(response.ActionsSupport.Suspend).To(Equal(wantCancel))
		otherTenant := w
		otherTenant.TenantID++
		isNative, err = dao_crud.DbIsNativeWorkflow(ctx, &otherTenant)
		Expect(err).To(BeNil())
		Expect(isNative).To(BeFalse())
	},
		Entry("native workflow without a suspend definition", true, "3.0.0", false, true),
		Entry("native cancellation is independent of Karta suspend support", true, "2.25.0", false, true),
		Entry("YAML workflow without a suspend definition", false, "3.0.0", false, false),
		Entry("YAML workflow with Karta suspend/resume", false, "3.0.0", true, true),
	)
})
