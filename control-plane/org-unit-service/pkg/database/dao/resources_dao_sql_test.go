/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"context"
	"errors"
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	clusteropenapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/database/models"
	dbtesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/testing"
)

const (
	sqlInsertResources                    = `INSERT INTO resources (id,created_at,updated_at,deleted_at,created_by,updated_by,deleted_by,node_pool_id,node_pool_name,gpu_deserved,gpu_limit,gpu_over_quota_weight,cpu_deserved,cpu_limit,cpu_over_quota_weight,memory_deserved,memory_limit,memory_over_quota_weight,memory_units,org_unit_data_id,priority,allocated_gpu,allocated_cpu,allocated_memory,allocated_non_preemptible_gpu,allocated_non_preemptible_cpu,allocated_non_preemptible_memory,requested_gpu,requested_cpu,requested_memory) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`
	sqlSoftDeleteResources                = `UPDATE resources SET deleted_at=? WHERE resources.id = ? AND resources.deleted_at IS NULL`
	sqlResetProjectQuotas                 = `UPDATE resources SET gpu_deserved = 0, cpu_deserved = NULL, cpu_limit = NULL, memory_deserved = NULL, memory_limit = NULL, updated_at=now() FROM project WHERE project.org_unit_data_id = resources.org_unit_data_id AND ((gpu_deserved <> 0 OR cpu_deserved <> -1 OR cpu_limit <> -1 OR memory_deserved <> -1 OR memory_limit <> -1) AND resources.node_pool_id IN (?)) AND project.tenant_id = ? AND project.cluster_id = ? AND project.deleted_at is NULL and resources.deleted_at is NULL;`
	sqlOrgUnitsNodepoolSummaryProjects    = `SELECT o.id, o.name FROM project AS o JOIN resources on o.org_unit_data_id = resources.org_unit_data_id WHERE o.tenant_id = ? AND o.deleted_at IS NULL AND resources.deleted_at IS NULL AND resources.node_pool_id = ? AND ((gpu_deserved <> 0 OR cpu_deserved <> -1 OR cpu_limit <> -1 OR memory_deserved <> -1 OR memory_limit <> -1)) ORDER BY o.id ASC LIMIT ?`
	sqlOrgUnitsNodepoolSummaryDepartments = `SELECT o.id, o.name FROM department AS o JOIN resources on o.org_unit_data_id = resources.org_unit_data_id WHERE o.tenant_id = ? AND o.deleted_at IS NULL AND resources.deleted_at IS NULL AND resources.node_pool_id = ? AND ((gpu_deserved <> 0 OR cpu_deserved <> -1 OR cpu_limit <> -1 OR memory_deserved <> -1 OR memory_limit <> -1)) ORDER BY o.id ASC LIMIT ?`
	sqlDisableCPUQuotaProjects            = `UPDATE resources SET cpu_deserved = NULL, cpu_limit = NULL, cpu_over_quota_weight = NULL, memory_deserved = NULL, memory_limit = NULL, memory_over_quota_weight = NULL, updated_at=now() FROM project WHERE project.org_unit_data_id = resources.org_unit_data_id AND (cpu_deserved IS NOT NULL OR cpu_limit IS NOT NULL OR cpu_over_quota_weight IS NOT NULL OR memory_deserved IS NOT NULL OR memory_limit IS NOT NULL OR memory_over_quota_weight IS NOT NULL) AND project.tenant_id = ? AND project.cluster_id = ? AND project.deleted_at is NULL and resources.deleted_at is NULL;`
	sqlDisableCPUQuotaDepartments         = `UPDATE resources SET cpu_deserved = NULL, cpu_limit = NULL, cpu_over_quota_weight = NULL, memory_deserved = NULL, memory_limit = NULL, memory_over_quota_weight = NULL, updated_at=now() FROM department WHERE department.org_unit_data_id = resources.org_unit_data_id AND (cpu_deserved IS NOT NULL OR cpu_limit IS NOT NULL OR cpu_over_quota_weight IS NOT NULL OR memory_deserved IS NOT NULL OR memory_limit IS NOT NULL OR memory_over_quota_weight IS NOT NULL) AND department.tenant_id = ? AND department.cluster_id = ? AND department.deleted_at is NULL and resources.deleted_at is NULL;`
)

var _ = Describe("Resources DAO SQL", func() {
	Describe("AddResources", func() {
		It("succeeds", func() {
			mocker := setupSQLMock()
			resource := testResources()
			mocker.ExpectTransaction().Begin()
			expectQuotaMembershipLocks(mocker)
			mocker.ExpectExec(sqlInsertResources).Returns(1)
			mocker.ExpectTransaction().Commit()

			err := AddResources(context.Background(), []*models.Resources{&resource})
			Expect(err).NotTo(HaveOccurred())
		})
		It("returns error", func() {
			mocker := setupSQLMock()
			resource := testResources()
			mocker.ExpectTransaction().Begin()
			expectQuotaMembershipLocks(mocker)
			mocker.ExpectExec(sqlInsertResources).ReturnsError(errors.New("insert failed"))
			mocker.ExpectTransaction().Rollback()

			err := AddResources(context.Background(), []*models.Resources{&resource})
			Expect(err).To(MatchError("insert failed"))
		})
	})
	Describe("DeleteResources", func() {
		It("succeeds", func() {
			mocker := setupSQLMock()
			resource := testResources()
			mocker.ExpectTransaction().Begin()
			expectQuotaMembershipLocks(mocker)
			mocker.ExpectExec(sqlSoftDeleteResources).Returns(1)
			mocker.ExpectTransaction().Commit()

			err := DeleteResources(context.Background(), []models.Resources{resource})
			Expect(err).NotTo(HaveOccurred())
		})
		It("returns error", func() {
			mocker := setupSQLMock()
			resource := testResources()
			mocker.ExpectTransaction().Begin()
			expectQuotaMembershipLocks(mocker)
			mocker.ExpectExec(sqlSoftDeleteResources).ReturnsError(errors.New("delete failed"))
			mocker.ExpectTransaction().Rollback()

			err := DeleteResources(context.Background(), []models.Resources{resource})
			Expect(err).To(MatchError("delete failed"))
		})
	})
	Describe("DisableCpuQuota", func() {
		It("succeeds", func() {
			mocker := setupSQLMock()
			clusterUUID := testClusterID().String()
			mocker.ExpectTransaction().Begin()
			expectQuotaResetLocks(mocker, "project", false)
			expectQuotaResetLocks(mocker, "department", false)
			mocker.ExpectExec(sqlDisableCPUQuotaProjects, testTenantID, clusterUUID).Returns(1)
			mocker.ExpectExec(sqlDisableCPUQuotaDepartments, testTenantID, clusterUUID).Returns(1)
			mocker.ExpectTransaction().Commit()

			err := DisableCpuQuota(context.Background(), testTenantID, []clusteropenapi.ClustersMinimalData{{Uuid: clusterUUID}})
			Expect(err).NotTo(HaveOccurred())
		})
		It("returns error", func() {
			mocker := setupSQLMock()
			clusterUUID := testClusterID().String()
			mocker.ExpectTransaction().Begin()
			expectQuotaResetLocks(mocker, "project", false)
			expectQuotaResetLocks(mocker, "department", false)
			mocker.ExpectExec(sqlDisableCPUQuotaProjects, testTenantID, clusterUUID).ReturnsError(errors.New("update failed"))
			mocker.ExpectTransaction().Rollback()

			err := DisableCpuQuota(context.Background(), testTenantID, []clusteropenapi.ClustersMinimalData{{Uuid: clusterUUID}})
			Expect(err).To(MatchError("update failed"))
		})
	})
	Describe("ResetResources", func() {
		It("succeeds", func() {
			mocker := setupSQLMock()
			mocker.ExpectTransaction().Begin()
			expectQuotaResetLocks(mocker, "project", false)
			mocker.ExpectExec(sqlResetProjectQuotas).Returns(2)
			mocker.ExpectTransaction().Commit()

			err := ResetResources(context.Background(), testTenantID, testClusterID().String(), "", []string{testNodePoolID}, api.RESOURCESRESETACTION_QUOTAS_TO_DEFAULT, true)
			Expect(err).NotTo(HaveOccurred())
		})
		It("invalid action", func() {
			mocker := setupSQLMock()
			mocker.ExpectTransaction().Begin()
			expectQuotaResetLocks(mocker, "project", false)
			mocker.ExpectTransaction().Rollback()
			err := ResetResources(context.Background(), testTenantID, testClusterID().String(), "", []string{testNodePoolID}, "not-an-action", true)
			Expect(err).To(MatchError("invalid reset resources action: not-an-action"))
		})
		It("departments", func() {
			mocker := setupSQLMock()
			mocker.ExpectTransaction().Begin()
			expectQuotaResetLocks(mocker, "department", false)
			mocker.ExpectExec(`UPDATE resources SET gpu_deserved = 0, cpu_deserved = NULL, cpu_limit = NULL, memory_deserved = NULL, memory_limit = NULL, updated_at=now() FROM department WHERE department.org_unit_data_id = resources.org_unit_data_id AND ((gpu_deserved <> 0 OR cpu_deserved <> -1 OR cpu_limit <> -1 OR memory_deserved <> -1 OR memory_limit <> -1) AND resources.node_pool_id IN (?)) AND department.tenant_id = ? AND department.cluster_id = ? AND department.deleted_at is NULL and resources.deleted_at is NULL;`).Returns(1)

			mocker.ExpectTransaction().Commit()
			err := ResetResources(context.Background(), testTenantID, testClusterID().String(), "", []string{testNodePoolID}, api.RESOURCESRESETACTION_QUOTAS_TO_DEFAULT, false)
			Expect(err).NotTo(HaveOccurred())
		})
		It("with department filter", func() {
			mocker := setupSQLMock()
			mocker.ExpectTransaction().Begin()
			expectQuotaResetLocks(mocker, "project", true)
			mocker.ExpectExec(`UPDATE resources SET gpu_deserved = 0, cpu_deserved = NULL, cpu_limit = NULL, memory_deserved = NULL, memory_limit = NULL, updated_at=now() FROM project WHERE project.org_unit_data_id = resources.org_unit_data_id AND ((gpu_deserved <> 0 OR cpu_deserved <> -1 OR cpu_limit <> -1 OR memory_deserved <> -1 OR memory_limit <> -1) AND resources.node_pool_id IN (?) AND project.parent_id = ?) AND project.tenant_id = ? AND project.cluster_id = ? AND project.deleted_at is NULL and resources.deleted_at is NULL;`).Returns(1)

			mocker.ExpectTransaction().Commit()
			err := ResetResources(context.Background(), testTenantID, testClusterID().String(), "11", []string{testNodePoolID}, api.RESOURCESRESETACTION_QUOTAS_TO_DEFAULT, true)
			Expect(err).NotTo(HaveOccurred())
		})
		It("ranks to default", func() {
			mocker := setupSQLMock()
			mocker.ExpectTransaction().Begin()
			mocker.ExpectExec(`UPDATE resources SET priority = 'MediumLow', updated_at=now() FROM project WHERE project.org_unit_data_id = resources.org_unit_data_id AND ((resources.priority <> 'MediumLow') AND resources.node_pool_id IN (?)) AND project.tenant_id = ? AND project.cluster_id = ? AND project.deleted_at is NULL and resources.deleted_at is NULL;`).Returns(1)

			mocker.ExpectTransaction().Commit()
			err := ResetResources(context.Background(), testTenantID, testClusterID().String(), "", []string{testNodePoolID}, api.RESOURCESRESETACTION_RANKS_TO_DEFAULT, true)
			Expect(err).NotTo(HaveOccurred())
		})
		It("weights to default", func() {
			mocker := setupSQLMock()
			mocker.ExpectTransaction().Begin()
			expectQuotaResetLocks(mocker, "project", false)
			mocker.ExpectExec(`UPDATE resources SET gpu_over_quota_weight = 2.000000, cpu_over_quota_weight = CASE WHEN cpu_over_quota_weight IS NOT NULL THEN 2.000000 ELSE NULL END, memory_over_quota_weight = CASE WHEN memory_over_quota_weight IS NOT NULL THEN 2.000000 ELSE NULL END, updated_at=now() FROM project WHERE project.org_unit_data_id = resources.org_unit_data_id AND ((gpu_over_quota_weight IS DISTINCT FROM 2.000000 OR cpu_over_quota_weight <> 2.000000 OR memory_over_quota_weight <> 2.000000) AND resources.node_pool_id IN (?)) AND project.tenant_id = ? AND project.cluster_id = ? AND project.deleted_at is NULL and resources.deleted_at is NULL;`).Returns(1)

			mocker.ExpectTransaction().Commit()
			err := ResetResources(context.Background(), testTenantID, testClusterID().String(), "", []string{testNodePoolID}, api.RESOURCESRESETACTION_WEIGHTS_TO_DEFAULT, true)
			Expect(err).NotTo(HaveOccurred())
		})
		It("weights to deserved", func() {
			mocker := setupSQLMock()
			mocker.ExpectTransaction().Begin()
			expectQuotaResetLocks(mocker, "project", false)
			mocker.ExpectExec(`UPDATE resources SET gpu_over_quota_weight = gpu_deserved, cpu_over_quota_weight = cpu_deserved, memory_over_quota_weight = memory_deserved, updated_at=now() FROM project WHERE project.org_unit_data_id = resources.org_unit_data_id AND ((gpu_over_quota_weight IS DISTINCT FROM gpu_deserved OR cpu_over_quota_weight IS DISTINCT FROM cpu_deserved OR memory_over_quota_weight IS DISTINCT FROM memory_deserved) AND resources.node_pool_id IN (?)) AND project.tenant_id = ? AND project.cluster_id = ? AND project.deleted_at is NULL and resources.deleted_at is NULL;`).Returns(1)

			mocker.ExpectTransaction().Commit()
			err := ResetResources(context.Background(), testTenantID, testClusterID().String(), "", []string{testNodePoolID}, api.RESOURCESRESETACTION_WEIGHTS_TO_DESERVED, true)
			Expect(err).NotTo(HaveOccurred())
		})
		It("limits to default", func() {
			mocker := setupSQLMock()
			mocker.ExpectTransaction().Begin()
			expectQuotaResetLocks(mocker, "project", false)
			mocker.ExpectExec(`UPDATE resources SET gpu_limit = NULL, cpu_limit = NULL, memory_limit = NULL, updated_at=now() FROM project WHERE project.org_unit_data_id = resources.org_unit_data_id AND ((gpu_limit <> -1 OR cpu_limit <> -1 OR memory_limit <> -1) AND resources.node_pool_id IN (?)) AND project.tenant_id = ? AND project.cluster_id = ? AND project.deleted_at is NULL and resources.deleted_at is NULL;`).Returns(1)

			mocker.ExpectTransaction().Commit()
			err := ResetResources(context.Background(), testTenantID, testClusterID().String(), "", []string{testNodePoolID}, api.RESOURCESRESETACTION_LIMITS_TO_DEFAULT, true)
			Expect(err).NotTo(HaveOccurred())
		})
	})
	Describe("GetOrgUnitsNodepoolSummary", func() {
		It("succeeds", func() {
			mocker := setupSQLMock()
			mocker.ExpectQuery(sqlOrgUnitsNodepoolSummaryProjects, testTenantID, testNodePoolID, 1000).
				Returns([]api.OrgUnitsNodepoolSummaryInner{{Id: "22", Name: "proj-a"}})
			mocker.ExpectQuery(sqlOrgUnitsNodepoolSummaryDepartments, testTenantID, testNodePoolID, 1000).
				Returns([]api.OrgUnitsNodepoolSummaryInner{{Id: "11", Name: "research"}})

			got, err := GetOrgUnitsNodepoolSummary(context.Background(), testTenantID, testNodePoolID, api.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_QUOTA)
			Expect(err).NotTo(HaveOccurred())
			Expect(got).To(HaveLen(2))
			Expect(got[0].Type).To(Equal(models.ProjectTable))
			Expect(got[1].Type).To(Equal(models.DepartmentTable))
		})
		It("has limit", func() {
			mocker := setupSQLMock()
			mocker.ExpectQuery(`SELECT o.id, o.name FROM project AS o JOIN resources on o.org_unit_data_id = resources.org_unit_data_id WHERE o.tenant_id = ? AND o.deleted_at IS NULL AND resources.deleted_at IS NULL AND resources.node_pool_id = ? AND ((gpu_limit <> -1 OR cpu_limit <> -1 OR memory_limit <> -1)) ORDER BY o.id ASC LIMIT ?`, testTenantID, testNodePoolID, 1000).
				Returns([]api.OrgUnitsNodepoolSummaryInner{{Id: "22", Name: "proj-a"}})
			mocker.ExpectQuery(`SELECT o.id, o.name FROM department AS o JOIN resources on o.org_unit_data_id = resources.org_unit_data_id WHERE o.tenant_id = ? AND o.deleted_at IS NULL AND resources.deleted_at IS NULL AND resources.node_pool_id = ? AND ((gpu_limit <> -1 OR cpu_limit <> -1 OR memory_limit <> -1)) ORDER BY o.id ASC LIMIT ?`, testTenantID, testNodePoolID, 1000).
				Returns([]api.OrgUnitsNodepoolSummaryInner{})

			got, err := GetOrgUnitsNodepoolSummary(context.Background(), testTenantID, testNodePoolID, api.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_LIMIT)
			Expect(err).NotTo(HaveOccurred())
			Expect(got).To(HaveLen(1))
			Expect(got[0].Type).To(Equal(models.ProjectTable))
		})
		It("invalid type", func() {
			setupSQLMock()
			got, err := GetOrgUnitsNodepoolSummary(context.Background(), testTenantID, testNodePoolID, "invalid")
			Expect(err.Error()).To(ContainSubstring("invalid nodepool summary type"))
			Expect(got).To(BeNil())
		})
	})
	Describe("NodepoolResetResources", func() {
		expectUnmanagedResetLocks := func(mocker dbtesting.Mocker, kind string) {
			id := testProjectID
			if kind == models.DepartmentTable {
				id = testDepartmentID
			}
			mocker.ExpectExec("LOCK TABLE " + kind + " IN SHARE ROW EXCLUSIVE MODE").Returns(0)
			lockQuery := fmt.Sprintf(`SELECT * FROM %s WHERE tenant_id = ? AND cluster_id = ? AND deleted_at IS NULL ORDER BY id FOR UPDATE`, kind)
			mocker.ExpectQuery(lockQuery, testTenantID, testClusterID().String()).
				Returns([]quotaOrgRow{{ID: id, TenantId: testTenantID, ClusterId: testClusterID().String(), OrgUnitDataID: testOrgUnitDataID()}})
			controlQuery := `SELECT * FROM quota_control WHERE tenant_id = ? AND cluster_id = ? AND kind = ? AND org_unit_id = ?`
			mocker.ExpectQuery(controlQuery, testTenantID, testClusterID().String(), kind, id).Returns([]QuotaControl{})
		}
		It("succeeds", func() {
			mocker := setupSQLMock()
			sqlProjects := `UPDATE resources SET cpu_deserved = NULL, cpu_limit = NULL, cpu_over_quota_weight = NULL, memory_deserved = NULL, memory_limit = NULL, memory_over_quota_weight = NULL, updated_at=now() FROM project WHERE project.org_unit_data_id = resources.org_unit_data_id AND ((cpu_deserved IS NOT NULL OR cpu_limit IS NOT NULL OR cpu_over_quota_weight IS NOT NULL OR memory_deserved IS NOT NULL OR memory_limit IS NOT NULL OR memory_over_quota_weight IS NOT NULL) AND resources.node_pool_id IN (?)) AND project.tenant_id = ? AND project.cluster_id = ? AND project.deleted_at is NULL and resources.deleted_at is NULL;`
			sqlDepartments := `UPDATE resources SET cpu_deserved = NULL, cpu_limit = NULL, cpu_over_quota_weight = NULL, memory_deserved = NULL, memory_limit = NULL, memory_over_quota_weight = NULL, updated_at=now() FROM department WHERE department.org_unit_data_id = resources.org_unit_data_id AND ((cpu_deserved IS NOT NULL OR cpu_limit IS NOT NULL OR cpu_over_quota_weight IS NOT NULL OR memory_deserved IS NOT NULL OR memory_limit IS NOT NULL OR memory_over_quota_weight IS NOT NULL) AND resources.node_pool_id IN (?)) AND department.tenant_id = ? AND department.cluster_id = ? AND department.deleted_at is NULL and resources.deleted_at is NULL;`
			mocker.ExpectTransaction().Begin()
			expectQuotaResetLocks(mocker, "project", false)
			mocker.ExpectExec(sqlProjects).Returns(1)
			expectQuotaResetLocks(mocker, "department", false)
			mocker.ExpectExec(sqlDepartments).Returns(1)
			mocker.ExpectTransaction().Commit()

			err := NodepoolResetResources(context.Background(), testTenantID, testClusterID().String(), testNodePoolID, api.NODEPOOLRESOURCESRESETACTION_CPU_QUOTAS_TO_DEFAULT)
			Expect(err).NotTo(HaveOccurred())
		})
		It("resets the negative weights of projects and departments", func() {
			mocker := setupSQLMock()
			sqlProjects := `UPDATE resources SET gpu_over_quota_weight = 2.000000, updated_at=now() FROM project WHERE project.org_unit_data_id = resources.org_unit_data_id AND ((gpu_over_quota_weight < 0) AND resources.node_pool_id IN (?)) AND project.tenant_id = ? AND project.cluster_id = ? AND project.deleted_at is NULL and resources.deleted_at is NULL;`
			sqlDepartments := `UPDATE resources SET gpu_over_quota_weight = 2.000000, updated_at=now() FROM department WHERE department.org_unit_data_id = resources.org_unit_data_id AND ((gpu_over_quota_weight < 0) AND resources.node_pool_id IN (?)) AND department.tenant_id = ? AND department.cluster_id = ? AND department.deleted_at is NULL and resources.deleted_at is NULL;`
			mocker.ExpectTransaction().Begin()
			expectUnmanagedResetLocks(mocker, models.ProjectTable)
			mocker.ExpectExec(sqlProjects).Returns(1)
			expectUnmanagedResetLocks(mocker, models.DepartmentTable)
			mocker.ExpectExec(sqlDepartments).Returns(1)
			mocker.ExpectTransaction().Commit()

			err := NodepoolResetResources(context.Background(), testTenantID, testClusterID().String(), testNodePoolID, api.NODEPOOLRESOURCESRESETACTION_NEGATIVE_WEIGHTS_TO_DEFAULT)
			Expect(err).NotTo(HaveOccurred())
		})
		It("sets every weight from its quota for projects and departments", func() {
			weight := func(deserved string) string {
				return "CASE WHEN " + deserved + " IS NULL THEN NULL WHEN " + deserved + " < 0 THEN 2.000000 WHEN " +
					deserved + " = 0 THEN 0.010000 ELSE " + deserved + " END"
			}
			memoryMb := "(CASE WHEN memory_units = 'GB' THEN TRUNC(memory_deserved) * 1000 WHEN memory_units = 'MB' THEN memory_deserved " +
				"ELSE ROUND((memory_deserved * 1.048576)::numeric, 3)::double precision END)"
			set := "gpu_over_quota_weight = " + weight("gpu_deserved") + ", cpu_over_quota_weight = " + weight("cpu_deserved") +
				", memory_over_quota_weight = " + weight(memoryMb) + ", updated_at=now()"
			condition := "(gpu_over_quota_weight IS DISTINCT FROM " + weight("gpu_deserved") + " OR cpu_over_quota_weight IS DISTINCT FROM " +
				weight("cpu_deserved") + " OR memory_over_quota_weight IS DISTINCT FROM " + weight(memoryMb) + ")"
			query := func(table string) string {
				return "UPDATE resources SET " + set + " FROM " + table + " WHERE " + table + ".org_unit_data_id = resources.org_unit_data_id AND (" +
					condition + " AND resources.node_pool_id IN (?)) AND " + table + ".tenant_id = ? AND " + table + ".cluster_id = ? AND " +
					table + ".deleted_at is NULL and resources.deleted_at is NULL;"
			}
			mocker := setupSQLMock()
			mocker.ExpectTransaction().Begin()
			expectUnmanagedResetLocks(mocker, models.ProjectTable)
			mocker.ExpectExec(query("project")).Returns(1)
			expectUnmanagedResetLocks(mocker, models.DepartmentTable)
			mocker.ExpectExec(query("department")).Returns(1)
			mocker.ExpectTransaction().Commit()

			err := NodepoolResetResources(context.Background(), testTenantID, testClusterID().String(), testNodePoolID, api.NODEPOOLRESOURCESRESETACTION_WEIGHTS_FROM_QUOTA)
			Expect(err).NotTo(HaveOccurred())
		})
		It("returns error", func() {
			mocker := setupSQLMock()
			sqlProjects := `UPDATE resources SET cpu_deserved = NULL, cpu_limit = NULL, cpu_over_quota_weight = NULL, memory_deserved = NULL, memory_limit = NULL, memory_over_quota_weight = NULL, updated_at=now() FROM project WHERE project.org_unit_data_id = resources.org_unit_data_id AND ((cpu_deserved IS NOT NULL OR cpu_limit IS NOT NULL OR cpu_over_quota_weight IS NOT NULL OR memory_deserved IS NOT NULL OR memory_limit IS NOT NULL OR memory_over_quota_weight IS NOT NULL) AND resources.node_pool_id IN (?)) AND project.tenant_id = ? AND project.cluster_id = ? AND project.deleted_at is NULL and resources.deleted_at is NULL;`
			mocker.ExpectTransaction().Begin()
			expectQuotaResetLocks(mocker, "project", false)
			mocker.ExpectExec(sqlProjects).ReturnsError(errors.New("update failed"))
			mocker.ExpectTransaction().Rollback()

			err := NodepoolResetResources(context.Background(), testTenantID, testClusterID().String(), testNodePoolID, api.NODEPOOLRESOURCESRESETACTION_CPU_QUOTAS_TO_DEFAULT)
			Expect(err).To(MatchError("update failed"))
		})
	})
})
