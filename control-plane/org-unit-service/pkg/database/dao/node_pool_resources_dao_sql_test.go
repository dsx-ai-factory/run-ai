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

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/queryapi"
	dbtesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/testing"
	"k8s.io/utils/ptr"
)

const (
	sqlSelectDeptNodePoolResources            = `SELECT * FROM department_node_pool_resources_view WHERE tenant_id = ? ORDER BY id DESC LIMIT ? OFFSET ?`
	sqlSelectProjNodePoolResources            = `SELECT * FROM project_node_pool_resources_view WHERE tenant_id = ? ORDER BY id DESC LIMIT ? OFFSET ?`
	sqlCountDeptNodePoolResources             = `SELECT count(*) FROM department_node_pool_resources_view WHERE tenant_id = ?`
	sqlCountProjNodePoolResources             = `SELECT count(*) FROM project_node_pool_resources_view WHERE tenant_id = ?`
	sqlCountProjNodePoolResourcesWithGpuLimit = `SELECT count(*) FROM project_node_pool_resources_view WHERE tenant_id = ? AND COALESCE(gpu_limit, -1) is distinct from ?`
	sqlSumProjResourcesAdjustable             = `SELECT CASE WHEN COUNT(CASE WHEN gpu_deserved IS NULL OR gpu_deserved < 0 THEN 1 END) > 0 THEN -1 ELSE COALESCE(SUM(gpu_deserved), 0) END AS deserved_sum, COALESCE(SUM(GREATEST(COALESCE(gpu_over_quota_weight, 1), 0)), 0) AS weights_sum FROM project_node_pool_resources_view WHERE tenant_id = ? AND node_pool_id = ?`
	sqlSumProjResourcesFixed                  = `SELECT CASE WHEN COUNT(CASE WHEN gpu_deserved IS NULL OR gpu_deserved < 0 THEN 1 END) > 0 THEN -1 ELSE COALESCE(SUM(gpu_deserved), 0) END AS deserved_sum, COALESCE(SUM(CASE WHEN gpu_deserved IS NULL THEN 1 WHEN gpu_deserved = 0 THEN 0.01 WHEN gpu_deserved > 0 THEN gpu_deserved ELSE 0 END), 0) AS weights_sum FROM project_node_pool_resources_view WHERE tenant_id = ? AND node_pool_id = ?`
	sqlSumDeptResourcesAdjustable             = `SELECT CASE WHEN COUNT(CASE WHEN gpu_deserved IS NULL OR gpu_deserved < 0 THEN 1 END) > 0 THEN -1 ELSE COALESCE(SUM(gpu_deserved), 0) END AS deserved_sum, COALESCE(SUM(GREATEST(COALESCE(gpu_over_quota_weight, 1), 0)), 0) AS weights_sum FROM department_node_pool_resources_view WHERE tenant_id = ? AND node_pool_id = ?`
	sqlSumDeptResourcesByRank                 = `SELECT CASE WHEN rank IN ('High', 'Highest', 'Low', 'Lowest', 'Medium', 'MediumHigh', 'MediumLow', 'VeryHigh', 'VeryLow') THEN rank ELSE 'MediumLow' END AS rank, COUNT(*) AS count, CASE WHEN COUNT(CASE WHEN gpu_deserved IS NULL OR gpu_deserved < 0 THEN 1 END) > 0 THEN -1 ELSE COALESCE(SUM(gpu_deserved), 0) END AS deserved_sum, COALESCE(SUM(CASE WHEN gpu_deserved IS NULL THEN 1 WHEN gpu_deserved = 0 THEN 0.01 WHEN gpu_deserved > 0 THEN gpu_deserved ELSE 0 END), 0) AS weights_sum FROM department_node_pool_resources_view WHERE tenant_id = ? AND node_pool_id = ? GROUP BY CASE WHEN rank IN ('High', 'Highest', 'Low', 'Lowest', 'Medium', 'MediumHigh', 'MediumLow', 'VeryHigh', 'VeryLow') THEN rank ELSE 'MediumLow' END ORDER BY CASE WHEN rank IN ('High', 'Highest', 'Low', 'Lowest', 'Medium', 'MediumHigh', 'MediumLow', 'VeryHigh', 'VeryLow') THEN rank ELSE 'MediumLow' END`
	sqlSumDeptResourcesFixed                  = `SELECT CASE WHEN COUNT(CASE WHEN gpu_deserved IS NULL OR gpu_deserved < 0 THEN 1 END) > 0 THEN -1 ELSE COALESCE(SUM(gpu_deserved), 0) END AS deserved_sum, COALESCE(SUM(CASE WHEN gpu_deserved IS NULL THEN 1 WHEN gpu_deserved = 0 THEN 0.01 WHEN gpu_deserved > 0 THEN gpu_deserved ELSE 0 END), 0) AS weights_sum FROM department_node_pool_resources_view WHERE tenant_id = ? AND node_pool_id = ?`
	sqlSelectDeptNodePoolPerPair              = `SELECT * FROM department_node_pool_resources_view WHERE tenant_id = ? AND org_unit_id = ? AND node_pool_id = ? ORDER BY department_node_pool_resources_view.id LIMIT ?`
	sqlSelectProjNodePoolPerPair              = `SELECT * FROM project_node_pool_resources_view WHERE tenant_id = ? AND org_unit_id = ? AND node_pool_id = ? ORDER BY project_node_pool_resources_view.id LIMIT ?`
	sqlPatchResources                         = `UPDATE resources SET gpu_deserved=? WHERE id = ? AND node_pool_id = ?`
	sqlSelectDeptSchedulingInputs             = `SELECT org_unit_id, rank, gpu_deserved, gpu_limit, gpu_over_quota_weight, created_at, %s AS visible FROM department_node_pool_resources_view WHERE tenant_id = ? AND node_pool_id = ?`
	sqlSelectProjSchedulingInputs             = `SELECT org_unit_id, rank, gpu_deserved, gpu_limit, gpu_over_quota_weight, created_at, %s AS visible FROM project_node_pool_resources_view WHERE tenant_id = ? AND node_pool_id = ? AND parent_id = ?`
	sqlPatchDepartmentMetadata                = `UPDATE department SET updated_at=?,updated_by=? WHERE tenant_id = ? AND cluster_id = ? AND id = ?`
)

var _ = Describe("Node pool resources DAO SQL", func() {
	Describe("GetDepartmentNodePoolResources", func() {
		It("succeeds", func() {
			mocker := setupSQLMock()
			expected := testDepartmentNodePoolResources()
			mocker.ExpectQuery(sqlSelectDeptNodePoolResources, testTenantID, 10, 5).
				Returns([]models.DepartmentNodePoolResources{expected})

			got, err := GetDepartmentNodePoolResources(context.Background(), testTenantID, nil, "", "", 5, 10, nil, "")
			Expect(err).NotTo(HaveOccurred())
			Expect(*got).To(HaveLen(1))
			Expect((*got)[0].OrgUnitName).To(Equal(expected.OrgUnitName))
		})
		It("returns error", func() {
			mocker := setupSQLMock()
			mocker.ExpectQuery(sqlSelectDeptNodePoolResources, testTenantID, 10, 5).
				ReturnsError(errors.New("db error"))

			got, err := GetDepartmentNodePoolResources(context.Background(), testTenantID, nil, "", "", 5, 10, nil, "")
			Expect(err).To(MatchError("db error"))
			Expect(got).To(BeNil())
		})
	})
	Describe("GetProjectNodePoolResources", func() {
		It("succeeds", func() {
			mocker := setupSQLMock()
			expected := testProjectNodePoolResources()
			mocker.ExpectQuery(sqlSelectProjNodePoolResources, testTenantID, 10, 5).
				Returns([]models.ProjectNodePoolResources{expected})

			got, err := GetProjectNodePoolResources(context.Background(), testTenantID, nil, "", "", 5, 10, nil, "")
			Expect(err).NotTo(HaveOccurred())
			Expect(*got).To(HaveLen(1))
			Expect((*got)[0].OrgUnitName).To(Equal(expected.OrgUnitName))
		})
	})
	Describe("CountDepartmentNodePoolResources", func() {
		It("succeeds", func() {
			mocker := setupSQLMock()
			mocker.ExpectQuery(sqlCountDeptNodePoolResources, testTenantID).Returns([]countResult{{Count: 2}})

			got, err := CountDepartmentNodePoolResources(context.Background(), testTenantID, nil, "", nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(*got).To(Equal(int64(2)))
		})
	})
	Describe("CountProjectNodePoolResources", func() {
		It("succeeds", func() {
			mocker := setupSQLMock()
			mocker.ExpectQuery(sqlCountProjNodePoolResources, testTenantID).Returns([]countResult{{Count: 5}})

			got, err := CountProjectNodePoolResources(context.Background(), testTenantID, nil, "", nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(*got).To(Equal(int64(5)))
		})
		It("treats a NULL gpu limit as unlimited when filtering by gpuLimit", func() {
			mocker := setupSQLMock()
			filters, err := queryapi.NewParser(models.ProjectNodePoolResources{}.FilterByFieldsToColumn()).Filters([]string{"gpuLimit!=-1"})
			Expect(err).NotTo(HaveOccurred())
			mocker.ExpectQuery(sqlCountProjNodePoolResourcesWithGpuLimit, testTenantID, "-1").Returns([]countResult{{Count: 1}})

			got, err := CountProjectNodePoolResources(context.Background(), testTenantID, filters, "", nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(*got).To(Equal(int64(1)))
		})
	})
	Describe("SumProjectNodePoolResources", func() {
		It("adjustable", func() {
			mocker := setupSQLMock()
			mocker.ExpectQuery(sqlSumProjResourcesAdjustable, testTenantID, testNodePoolID).
				Returns([]NodePoolResourcesSums{{DeservedSum: 5, WeightsSum: 8}})

			got, err := SumProjectNodePoolResources(context.Background(), testTenantID, testNodePoolID, nil, true, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.DeservedSum).To(Equal(float64(5)))
			Expect(got.WeightsSum).To(Equal(float64(8)))
		})
		It("fixed weights", func() {
			mocker := setupSQLMock()
			mocker.ExpectQuery(sqlSumProjResourcesFixed, testTenantID, testNodePoolID).
				Returns([]NodePoolResourcesSums{{DeservedSum: 3, WeightsSum: 3.01}})

			got, err := SumProjectNodePoolResources(context.Background(), testTenantID, testNodePoolID, nil, false, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.DeservedSum).To(Equal(float64(3)))
			Expect(got.WeightsSum).To(Equal(3.01))
		})
	})
	Describe("SumDepartmentNodePoolResourcesByRank", func() {
		It("groups the sums by rank", func() {
			mocker := setupSQLMock()
			want := []NodePoolResourcesRankSums{
				{Rank: "High", Count: 1, NodePoolResourcesSums: NodePoolResourcesSums{DeservedSum: 3, WeightsSum: 3}},
				{Rank: "Low", Count: 2, NodePoolResourcesSums: NodePoolResourcesSums{DeservedSum: -1, WeightsSum: 1.01}},
			}
			mocker.ExpectQuery(sqlSumDeptResourcesByRank, testTenantID, testNodePoolID).Returns(want)

			got, err := SumDepartmentNodePoolResourcesByRank(context.Background(), testTenantID, testNodePoolID, nil, false, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(got).To(Equal(want))
		})
	})
	Describe("SumDepartmentNodePoolResources", func() {
		It("succeeds", func() {
			mocker := setupSQLMock()
			mocker.ExpectQuery(sqlSumDeptResourcesAdjustable, testTenantID, testNodePoolID).
				Returns([]NodePoolResourcesSums{{DeservedSum: 10, WeightsSum: 4}})

			got, err := SumDepartmentNodePoolResources(context.Background(), testTenantID, testNodePoolID, nil, true, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.DeservedSum).To(Equal(float64(10)))
			Expect(got.WeightsSum).To(Equal(float64(4)))
		})
		It("fixed weights", func() {
			mocker := setupSQLMock()
			mocker.ExpectQuery(sqlSumDeptResourcesFixed, testTenantID, testNodePoolID).
				Returns([]NodePoolResourcesSums{{DeservedSum: 6, WeightsSum: 6}})

			got, err := SumDepartmentNodePoolResources(context.Background(), testTenantID, testNodePoolID, nil, false, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.WeightsSum).To(Equal(float64(6)))
		})
	})
	Describe("GetDepartmentNodePoolResourcesPerDepartmentNodePool", func() {
		It("succeeds", func() {
			mocker := setupSQLMock()
			expected := testDepartmentNodePoolResources()
			mocker.ExpectQuery(sqlSelectDeptNodePoolPerPair, testTenantID, "11", testNodePoolID, 1).
				Returns([]models.DepartmentNodePoolResources{expected})

			got, err := GetDepartmentNodePoolResourcesPerDepartmentNodePool(context.Background(), testTenantID, "11", testNodePoolID, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.OrgUnitName).To(Equal(expected.OrgUnitName))
		})
	})
	Describe("GetProjectNodePoolResourcesPerDepartmentNodePool", func() {
		It("succeeds", func() {
			mocker := setupSQLMock()
			expected := testProjectNodePoolResources()
			mocker.ExpectQuery(sqlSelectProjNodePoolPerPair, testTenantID, "22", testNodePoolID, 1).
				Returns([]models.ProjectNodePoolResources{expected})

			got, err := GetProjectNodePoolResourcesPerDepartmentNodePool(context.Background(), testTenantID, "22", testNodePoolID)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.OrgUnitName).To(Equal(expected.OrgUnitName))
		})
	})
	Describe("PatchDepartmentNodePoolResources", func() {
		It("succeeds", func() {
			mocker := setupSQLMock()
			subject := "user@run.ai"
			mocker.ExpectTransaction().Begin()
			expectUnmanagedQuotaUpdate(mocker, "department", false)
			mocker.ExpectExec(sqlPatchResources, float64(2), testResourcesID().String(), testNodePoolID).Returns(1)
			mocker.ExpectExec(sqlPatchDepartmentMetadata, dbtesting.AnyTime(), subject, testTenantID, testClusterID().String(), "11").Returns(1)
			mocker.ExpectTransaction().Commit()

			err := PatchDepartmentNodePoolResources(
				context.Background(),
				testTenantID,
				testClusterID().String(),
				"11",
				testNodePoolID,
				testResourcesID().String(),
				ptr.To(subject),
				map[string]interface{}{"gpu_deserved": float64(2)},
			)
			Expect(err).NotTo(HaveOccurred())
		})
		It("returns error", func() {
			mocker := setupSQLMock()
			mocker.ExpectTransaction().Begin()
			expectUnmanagedQuotaUpdate(mocker, "department", false)
			mocker.ExpectExec(sqlPatchResources).ReturnsError(errors.New("update failed"))
			mocker.ExpectTransaction().Rollback()

			err := PatchDepartmentNodePoolResources(
				context.Background(),
				testTenantID,
				testClusterID().String(),
				"11",
				testNodePoolID,
				testResourcesID().String(),
				nil,
				map[string]interface{}{"gpu_deserved": float64(2)},
			)
			Expect(err).To(MatchError("update failed"))
		})
	})
	Describe("Get*SchedulingInputs", func() {
		It("marks every department visible when the scopes cover the tenant", func() {
			mocker := setupSQLMock()
			mocker.ExpectQuery(fmt.Sprintf(sqlSelectDeptSchedulingInputs, "true"),
				testTenantID, testNodePoolID).
				Returns([]NodePoolSchedulingInputs{{OrgUnitId: "11", Visible: true}})

			got, err := GetDepartmentSchedulingInputs(context.Background(), testTenantID, testNodePoolID,
				&openapi.PermittedScopes{Tenants: []string{testTenantID}})
			Expect(err).NotTo(HaveOccurred())
			Expect(got).To(HaveLen(1))
		})
		It("marks every department visible for system scopes and when no scopes are given", func() {
			for _, scopes := range []*openapi.PermittedScopes{{System: ptr.To(true)}, nil} {
				mocker := setupSQLMock()
				mocker.ExpectQuery(fmt.Sprintf(sqlSelectDeptSchedulingInputs, "true"),
					testTenantID, testNodePoolID).
					Returns([]NodePoolSchedulingInputs{{OrgUnitId: "11", Visible: true}})

				_, err := GetDepartmentSchedulingInputs(context.Background(), testTenantID, testNodePoolID, scopes)
				Expect(err).NotTo(HaveOccurred())
			}
		})
		It("computes department visibility from cluster and department scopes", func() {
			mocker := setupSQLMock()
			mocker.ExpectQuery(fmt.Sprintf(sqlSelectDeptSchedulingInputs, "(false OR cluster_id IN ( 'c1') OR org_unit_id IN ( '11'))"),
				testTenantID, testNodePoolID).
				Returns([]NodePoolSchedulingInputs{{OrgUnitId: "11", Visible: true}})

			_, err := GetDepartmentSchedulingInputs(context.Background(), testTenantID, testNodePoolID,
				&openapi.PermittedScopes{Clusters: []string{"c1"}, Departments: []string{"11"}})
			Expect(err).NotTo(HaveOccurred())
		})
		It("computes project visibility from the scopes in the same query", func() {
			mocker := setupSQLMock()
			mocker.ExpectQuery(fmt.Sprintf(sqlSelectProjSchedulingInputs, "(false OR org_unit_id IN ( '21'))"),
				testTenantID, testNodePoolID, int64(11)).
				Returns([]NodePoolSchedulingInputs{{OrgUnitId: "21", Visible: true}})

			got, err := GetProjectSchedulingInputs(context.Background(), testTenantID, testNodePoolID, 11,
				&openapi.PermittedScopes{Projects: []string{"21"}})
			Expect(err).NotTo(HaveOccurred())
			Expect(got).To(HaveLen(1))
		})
	})
})
