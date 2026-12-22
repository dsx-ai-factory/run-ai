/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"context"
	"fmt"
	"strings"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/orm"
)

const (
	updateResourcesQuery = `UPDATE resources SET %s 
                 FROM %s WHERE %s.org_unit_data_id = resources.org_unit_data_id 
                             AND %s AND %s.tenant_id = ? AND %s.cluster_id = ? 
                             AND %s.deleted_at is NULL and resources.deleted_at is NULL;`

	disableCpuQuotaQueryCondition = `(cpu_deserved IS NOT NULL OR cpu_limit IS NOT NULL OR cpu_over_quota_weight IS NOT NULL 
                     OR memory_deserved IS NOT NULL OR memory_limit IS NOT NULL OR memory_over_quota_weight IS NOT NULL)`

	disableCpuQuotaQuerySet = `cpu_deserved = NULL, cpu_limit = NULL, cpu_over_quota_weight = NULL, 
                     memory_deserved = NULL, memory_limit = NULL, memory_over_quota_weight = NULL, updated_at=now()`

	// A GPU limit isn't quota: limits apply in every scheduling mode, so it neither stops quota from turning off nor
	// is cleared by QUOTAS_TO_DEFAULT. LIMITS_TO_DEFAULT clears it.
	hasQuotaQueryCondition = `(gpu_deserved <> 0 OR 
					 cpu_deserved <> -1 OR cpu_limit <> -1 OR 
					 memory_deserved <> -1 OR memory_limit <> -1)`

	hasLimitQueryCondition = `(gpu_limit <> -1 OR cpu_limit <> -1 OR memory_limit <> -1)`
)

var nonDefaultRankQueryCondition = fmt.Sprintf(`(resources.priority <> '%s')`, models.DefaultResourceRank)

type ResetResourcesAction string

const (
	QuotasToDefault   = ResetResourcesAction(api.RESOURCESRESETACTION_QUOTAS_TO_DEFAULT)
	RanksToDefault    = ResetResourcesAction(api.RESOURCESRESETACTION_RANKS_TO_DEFAULT)
	WeightsToDefault  = ResetResourcesAction(api.RESOURCESRESETACTION_WEIGHTS_TO_DEFAULT)
	WeightsToDeserved = ResetResourcesAction(api.RESOURCESRESETACTION_WEIGHTS_TO_DESERVED)
	LimitsToDefault   = ResetResourcesAction(api.RESOURCESRESETACTION_LIMITS_TO_DEFAULT)

	CpuQuotasToDefault       = ResetResourcesAction(api.NODEPOOLRESOURCESRESETACTION_CPU_QUOTAS_TO_DEFAULT)
	NegativeWeightsToDefault = ResetResourcesAction(api.NODEPOOLRESOURCESRESETACTION_NEGATIVE_WEIGHTS_TO_DEFAULT)
	WeightsFromQuota         = ResetResourcesAction(api.NODEPOOLRESOURCESRESETACTION_WEIGHTS_FROM_QUOTA)
)

var memoryDeservedMb = fmt.Sprintf(`(CASE WHEN memory_units = '%s' THEN TRUNC(memory_deserved) * 1000 WHEN memory_units = '%s' THEN memory_deserved ELSE ROUND((memory_deserved * %g)::numeric, 3)::double precision END)`,
	models.GB, models.MB, models.MibToMbMultiplyFactor)

func weightFromQuota(deserved string) string {
	return fmt.Sprintf(`CASE WHEN %[1]s IS NULL THEN NULL WHEN %[1]s < 0 THEN %[2]f WHEN %[1]s = 0 THEN %[3]f ELSE %[1]s END`,
		deserved, models.DefaultOverQuotaWeight, models.MinOverQuotaWeight)
}

func getUpdateResourcesQuery(setQuery, conditionQuery string, projects bool) string {
	table := models.ProjectTable
	if !projects {
		table = models.DepartmentTable
	}

	return fmt.Sprintf(updateResourcesQuery, setQuery, table, table, conditionQuery, table, table, table)
}

func getDisableCpuQuotaResourcesQuery(projects bool) string {
	return getUpdateResourcesQuery(disableCpuQuotaQuerySet, disableCpuQuotaQueryCondition, projects)
}

func DeleteResources(ctx context.Context, resources []models.Resources) error {
	tx := runaidb.DB().WithContext(ctx).Begin()
	committed := false
	defer orm.FinalizeTransaction(tx, &committed)
	if _, err := tx.Delete(resources); err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to delete resources: %v", err)
		return err
	}

	if err := tx.Commit(); err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to create resources: %v", err)
		return err
	}
	committed = true

	return nil
}

func AddResources(ctx context.Context, resources []*models.Resources) error {
	tx := runaidb.DB().WithContext(ctx).Begin()
	committed := false
	defer orm.FinalizeTransaction(tx, &committed)

	if _, err := tx.Create(resources); err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to create resources: %v", err)
		return err
	}

	if err := tx.Commit(); err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to create resources: %v", err)
		return err
	}
	committed = true

	return nil
}

func DisableCpuQuota(ctx context.Context, tenantId string, clusters []openapi.ClustersMinimalData) error {
	tx := runaidb.DB().WithContext(ctx).Begin()
	committed := false
	defer orm.FinalizeTransaction(tx, &committed)

	for _, cluster := range clusters {
		if _, err := tx.Exec(getDisableCpuQuotaResourcesQuery(true), tenantId, cluster.Uuid); err != nil {
			logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to update cpu resources for projects in tenant %s and cluster %s. err: %+v", tenantId, cluster.Uuid, err)
			return err
		}
		if _, err := tx.Exec(getDisableCpuQuotaResourcesQuery(false), tenantId, cluster.Uuid); err != nil {
			logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to update cpu resources for departments in tenant %s and cluster %s. err: %+v", tenantId, cluster.Uuid, err)
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed commit update cpu resources: %v", err)
		return err
	}
	committed = true

	for _, cluster := range clusters {
		InvalidateAllCache(ctx, tenantId, cluster.Uuid)
	}
	return nil
}

// GetNodePoolSchedulingSummary reads both kinds of org unit in one snapshot.
// Unlike the list filters it must include matches beyond the 1000-row limit.
func GetNodePoolSchedulingSummary(ctx context.Context, tenantID, poolID string) (*api.NodePoolSchedulingSummary, error) {
	query := `WITH units AS (
        SELECT org_unit_data_id FROM project WHERE tenant_id = ? AND deleted_at IS NULL
        UNION ALL
        SELECT org_unit_data_id FROM department WHERE tenant_id = ? AND deleted_at IS NULL
    ), pool_resources AS (
        SELECT gpu_deserved, gpu_limit, cpu_deserved, cpu_limit, memory_deserved, memory_limit, priority AS rank
        FROM resources JOIN units USING (org_unit_data_id)
        WHERE resources.node_pool_id = ? AND resources.deleted_at IS NULL
    )
    SELECT COALESCE(BOOL_OR(` + hasQuotaQueryCondition + `), FALSE) AS has_quota,
           COALESCE(BOOL_OR(gpu_deserved <> 0), FALSE) AS has_gpu_quota,
           COALESCE(BOOL_OR(` + hasLimitQueryCondition + `), FALSE) AS has_limit,
           COALESCE(BOOL_OR(gpu_limit <> -1), FALSE) AS has_gpu_limit,
           COALESCE(BOOL_OR((` + models.SchedulerRankColumn + `) <> ?), FALSE) AS has_non_default_rank
    FROM pool_resources`
	var summary api.NodePoolSchedulingSummary
	_, err := runaidb.DB().WithContext(ctx).Raw(query, tenantID, tenantID, poolID, models.DefaultResourceRank).Scan(&summary)
	if err != nil {
		return nil, err
	}
	return &summary, nil
}

func getOrgUnitsNodepoolSummaryInternal(ctx context.Context, tenantId, nodepoolId string, nodepoolSummaryType api.OrgUnitsNodepoolSummaryType, isProject bool) ([]api.OrgUnitsNodepoolSummaryInner, error) {
	var tableName string
	if isProject {
		tableName = models.ProjectTable
	} else {
		tableName = models.DepartmentTable
	}

	query := runaidb.DB().WithContext(ctx).
		Table(fmt.Sprintf("%s AS o", tableName)).
		Joins("JOIN resources on o.org_unit_data_id = resources.org_unit_data_id").
		Select("o.id, o.name").
		Where("o.tenant_id = ?", tenantId).
		Where("o.deleted_at IS NULL").
		Where("resources.deleted_at IS NULL").
		Where("resources.node_pool_id = ?", nodepoolId).
		Order("o.id ASC").
		Limit(1000)

	switch nodepoolSummaryType {
	case api.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_QUOTA:
		query = query.Where(hasQuotaQueryCondition)
	case api.ORGUNITSNODEPOOLSUMMARYTYPE_NON_DEFAULT_RANK:
		query = query.Where(nonDefaultRankQueryCondition)
	case api.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_LIMIT:
		query = query.Where(hasLimitQueryCondition)
	default:
		return nil, fmt.Errorf("invalid nodepool summary type: %s", nodepoolSummaryType)
	}

	var results []api.OrgUnitsNodepoolSummaryInner
	if err := query.Find(&results); err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to get org units nodepool summary for nodepool: %s, nodepoolSummaryType: %s, isProject: %t, error: %v",
			nodepoolId, nodepoolSummaryType, isProject, err)
		return nil, err
	}

	for i := range results {
		results[i].Type = tableName
	}

	return results, nil
}

func getResetResourcesResourcesQuery(projects bool, action ResetResourcesAction, extraConditions ...string) string {
	setQuery := ""
	conditionQuery := ""

	switch action {
	case QuotasToDefault:
		setQuery = `gpu_deserved = 0,
                     cpu_deserved = NULL, cpu_limit = NULL,
                     memory_deserved = NULL, memory_limit = NULL, updated_at=now()`
		conditionQuery = hasQuotaQueryCondition
	case RanksToDefault:
		setQuery = fmt.Sprintf(`priority = '%s', updated_at=now()`, models.DefaultResourceRank)
		conditionQuery = nonDefaultRankQueryCondition
	case LimitsToDefault:
		setQuery = `gpu_limit = NULL, cpu_limit = NULL, memory_limit = NULL, updated_at=now()`
		conditionQuery = hasLimitQueryCondition
	case WeightsToDefault:
		// set gpu_over_quota_weight to default always, set cpu_over_quota_weight and memory_over_quota_weight to default only if not null
		setQuery = fmt.Sprintf(`gpu_over_quota_weight = %f, 
					 cpu_over_quota_weight = CASE WHEN cpu_over_quota_weight IS NOT NULL THEN %f ELSE NULL END, 
					 memory_over_quota_weight = CASE WHEN memory_over_quota_weight IS NOT NULL THEN %f ELSE NULL END, 
					 updated_at=now()`, models.DefaultOverQuotaWeight, models.DefaultOverQuotaWeight, models.DefaultOverQuotaWeight)
		conditionQuery = fmt.Sprintf(`(gpu_over_quota_weight IS DISTINCT FROM %f OR 
					 cpu_over_quota_weight <> %f OR 
					 memory_over_quota_weight <> %f)`,
			models.DefaultOverQuotaWeight, models.DefaultOverQuotaWeight, models.DefaultOverQuotaWeight)
	case WeightsToDeserved:
		// set gpu_over_quota_weight to gpu_deserved always, set cpu_over_quota_weight and memory_over_quota_weight to cpu_deserved/memory_deserved only if not null
		setQuery = `gpu_over_quota_weight = gpu_deserved, 
					 cpu_over_quota_weight = cpu_deserved, 
					 memory_over_quota_weight = memory_deserved, 
					 updated_at=now()`
		conditionQuery = `(gpu_over_quota_weight IS DISTINCT FROM gpu_deserved OR
					 cpu_over_quota_weight IS DISTINCT FROM cpu_deserved OR
					 memory_over_quota_weight IS DISTINCT FROM memory_deserved)`
	case CpuQuotasToDefault:
		setQuery = disableCpuQuotaQuerySet
		conditionQuery = disableCpuQuotaQueryCondition
	case NegativeWeightsToDefault:
		// a department's weight starts as a copy of its quota, so a department that had unlimited quota is left
		// with -1, which isn't a weight. Weight 0 (no quota) is kept: that department gets no share above its
		// quota, as on a node pool with quota and adjustable weights. Projects start at the default weight, so a
		// negative project weight can only be an invalid value set through the API.
		setQuery = fmt.Sprintf(`gpu_over_quota_weight = %f, updated_at=now()`, models.DefaultOverQuotaWeight)
		conditionQuery = `(gpu_over_quota_weight < 0)`
	case WeightsFromQuota:
		setQuery = fmt.Sprintf(`gpu_over_quota_weight = %s, cpu_over_quota_weight = %s, memory_over_quota_weight = %s, updated_at=now()`,
			weightFromQuota("gpu_deserved"), weightFromQuota("cpu_deserved"), weightFromQuota(memoryDeservedMb))
		conditionQuery = fmt.Sprintf(`(gpu_over_quota_weight IS DISTINCT FROM %s OR cpu_over_quota_weight IS DISTINCT FROM %s OR memory_over_quota_weight IS DISTINCT FROM %s)`,
			weightFromQuota("gpu_deserved"), weightFromQuota("cpu_deserved"), weightFromQuota(memoryDeservedMb))
	default:
		return ""
	}

	if len(extraConditions) > 0 {
		conditionQuery = fmt.Sprintf("(%s AND %s)", conditionQuery, strings.Join(extraConditions, " AND "))
	}

	return getUpdateResourcesQuery(setQuery, conditionQuery, projects)
}

func ResetResources(ctx context.Context, tenantId, clusterId, departmentId string, nodepoolIds []string, action api.ResourcesResetAction, projects bool) error {
	tx := runaidb.DB().WithContext(ctx)

	err := resetResourcesInternal(ctx, tx, tenantId, clusterId, departmentId, nodepoolIds, ResetResourcesAction(action), projects)
	if err != nil {
		return err
	}

	InvalidateAllCache(ctx, tenantId, clusterId)
	return nil
}

func resetResourcesInternal(ctx context.Context, tx orm.DB, tenantId, clusterId, departmentId string, nodepoolIds []string, action ResetResourcesAction, projects bool) error {
	// tenant_id and cluster_id are part of the query in the helper func
	// nodepool_id and parent_id - we need to add as extra conditions here

	extraConds := []string{"resources.node_pool_id IN ?"}
	extraArgs := []interface{}{nodepoolIds}

	// departmentId filter is relevant for projects: select only projects with the given parent department
	if projects && departmentId != "" {
		extraConds = append(extraConds, fmt.Sprintf("%s.parent_id = ?", models.ProjectTable))
		extraArgs = append(extraArgs, departmentId)
	}

	// Build final UPDATE ... FROM ... WHERE ... statement using helper funcs
	sql := getResetResourcesResourcesQuery(projects, action, extraConds...)
	if sql == "" {
		return fmt.Errorf("invalid reset resources action: %v", action)
	}

	// Execute with parameters in order: extraArgs (nodepool/department), then tenant and cluster
	rowsAffected, err := tx.Exec(sql, append(extraArgs, tenantId, clusterId)...)
	if err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to reset resources, action <%v>, cluster <%s>, nodepools <%v> (projects=%t, department <%s>): %v",
			action, clusterId, nodepoolIds, projects, departmentId, err)
		return err
	}

	logging.WithCtx(runaictx.LoggerHook(ctx)).Infof("ResetResources number of rows affected: %d, action <%v>, cluster <%s>, nodepools <%v> (projects=%t, department <%s>)",
		rowsAffected, action, clusterId, nodepoolIds, projects, departmentId)

	return nil
}

type QuotaResetConflict struct {
	OrgUnitName  string
	NodePoolName string
	// NonPreemptibleGpu is set for a project: the GPUs its non-preemptible workloads use.
	NonPreemptibleGpu float64
	// Projects is set for a department: its projects that still have GPU quota on the node pool.
	Projects string
}

// Both queries look only at the rows QUOTAS_TO_DEFAULT changes, and among those only at the ones whose GPU quota
// drops: a missing GPU quota is unlimited. Matching the reset keeps a department reset possible right after the
// projects reset.
var (
	quotaResetLowersGpuResources = fmt.Sprintf(`(SELECT * FROM resources WHERE %s AND gpu_deserved IS DISTINCT FROM 0
                 AND deleted_at IS NULL)`, hasQuotaQueryCondition)

	projectsWithNonPreemptibleGpuQuery = `SELECT project.name AS org_unit_name, project_resources.node_pool_name,
                 project_resources.allocated_non_preemptible_gpu AS non_preemptible_gpu
                 FROM project JOIN ` + quotaResetLowersGpuResources + ` project_resources
                      ON project_resources.org_unit_data_id = project.org_unit_data_id
                 WHERE project.tenant_id = ? AND project.cluster_id = ? AND project.deleted_at IS NULL
                 AND project_resources.node_pool_id IN ? AND project_resources.allocated_non_preemptible_gpu > 0 %s
                 ORDER BY project.name, project_resources.node_pool_name`

	departmentsWithProjectGpuQuotaQuery = `SELECT department.name AS org_unit_name, department_resources.node_pool_name,
                 string_agg(project.name, ', ' ORDER BY project.name) AS projects
                 FROM department
                 JOIN ` + quotaResetLowersGpuResources + ` department_resources
                      ON department_resources.org_unit_data_id = department.org_unit_data_id
                 JOIN project ON project.parent_id = department.id AND project.deleted_at IS NULL
                 JOIN ` + quotaResetLowersGpuResources + ` project_resources
                      ON project_resources.org_unit_data_id = project.org_unit_data_id
                      AND project_resources.node_pool_id = department_resources.node_pool_id
                 WHERE department.tenant_id = ? AND department.cluster_id = ? AND department.deleted_at IS NULL
                 AND department_resources.node_pool_id IN ?
                 GROUP BY department.name, department_resources.node_pool_name
                 ORDER BY department.name, department_resources.node_pool_name`
)

// ResetQuotasToDefaultIfAllowed applies QUOTAS_TO_DEFAULT only when no GPU quota it lowers is still needed: by
// non-preemptible workloads of a project, or by the projects of a department. Otherwise it changes nothing and
// returns the conflicts. The check and the reset share a transaction so a refused request leaves every pool as it was.
func ResetQuotasToDefaultIfAllowed(ctx context.Context, tenantId, clusterId, departmentId string, nodepoolIds []string, projects bool) ([]QuotaResetConflict, error) {
	tx := runaidb.DB().WithContext(ctx).Begin()
	committed := false
	defer orm.FinalizeTransaction(tx, &committed)

	conflicts, err := findQuotaResetConflicts(tx, tenantId, clusterId, departmentId, nodepoolIds, projects)
	if err != nil || len(conflicts) > 0 {
		return conflicts, err
	}

	if err = resetResourcesInternal(ctx, tx, tenantId, clusterId, departmentId, nodepoolIds, QuotasToDefault, projects); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to commit quota reset, cluster <%s>, nodepools <%v> (projects=%t, department <%s>): %v",
			clusterId, nodepoolIds, projects, departmentId, err)
		return nil, err
	}
	committed = true

	InvalidateAllCache(ctx, tenantId, clusterId)
	return nil, nil
}

func findQuotaResetConflicts(tx orm.DB, tenantId, clusterId, departmentId string, nodepoolIds []string, projects bool) ([]QuotaResetConflict, error) {
	var conflicts []QuotaResetConflict
	if !projects {
		_, err := tx.Raw(departmentsWithProjectGpuQuotaQuery, tenantId, clusterId, nodepoolIds).Scan(&conflicts)
		return conflicts, err
	}

	departmentCondition := ""
	args := []interface{}{tenantId, clusterId, nodepoolIds}
	if departmentId != "" {
		departmentCondition = "AND project.parent_id = ?"
		args = append(args, departmentId)
	}
	_, err := tx.Raw(fmt.Sprintf(projectsWithNonPreemptibleGpuQuery, departmentCondition), args...).Scan(&conflicts)
	return conflicts, err
}

// NodepoolResetResources - implementation for the internal API call
func NodepoolResetResources(ctx context.Context, tenantId, clusterId, nodepoolId string, action api.NodepoolResourcesResetAction) error {
	tx := runaidb.DB().WithContext(ctx).Begin()
	committed := false
	defer orm.FinalizeTransaction(tx, &committed)

	// preform reset for both projects and departments
	for _, forProjects := range []bool{true, false} {
		err := resetResourcesInternal(ctx, tx, tenantId, clusterId, "", []string{nodepoolId}, ResetResourcesAction(action), forProjects)
		if err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to commit nodepool reset resources, action <%v>, cluster <%s>, nodepool <%s>: %v",
			action, clusterId, nodepoolId, err)
		return err
	}
	committed = true

	InvalidateAllCache(ctx, tenantId, clusterId)
	return nil
}
