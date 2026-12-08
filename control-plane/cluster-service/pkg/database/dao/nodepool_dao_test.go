/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	dbtesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/testing"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"k8s.io/utils/ptr"
)

const (
	npTenantId    = int32(1001)
	npClusterId   = "6f3a4b2c-1d2e-4f5a-8b9c-0d1e2f3a4b5c"
	npOtherClstId = "7a4b5c3d-2e3f-4a6b-9c0d-1e2f3a4b5c6d"

	sqlSavepoint         = "SAVEPOINT sp"
	sqlRollbackSavepoint = "ROLLBACK TO SAVEPOINT sp"
	sqlSyncNodepool      = "UPDATE nodepools SET deleted_at=?,phase=?,phase_message=?,status_conditions=?,status_cpu_placement_strategy=?," +
		"status_gpu_device_placement_strategy=?,status_gpu_network_acceleration_detected=?,status_gpu_placement_strategy=?,status_label_key=?," +
		"status_label_value=?,status_min_guaranteed_runtime=?,status_nodes=? WHERE (tenant_id = ? AND cluster_id = ? AND name = ? AND deleted_at IS NULL) " +
		"AND (((? AND phase <> ?) OR (? AND phase = ?)) AND (? OR phase = ?))"
	sqlSyncDeleteMissing1        = "UPDATE nodepools SET deleted_at=?,phase=?,phase_message=? WHERE (tenant_id = ? AND cluster_id = ?) AND is_default = false AND phase = ? AND NOT name IN (?)"
	sqlSelectNodepoolsByTopology = "SELECT * FROM nodepools WHERE tenant_id = ? AND phase <> ? AND true AND network_topology_name = ? AND nodepools.deleted_at IS NULL ORDER BY network_topology_name "
	sqlSelectNodepools           = "SELECT * FROM nodepools WHERE tenant_id = ? AND phase <> ? AND true AND nodepools.deleted_at IS NULL ORDER BY id DESC"
	sqlNodepoolMinimalColumns    = "SELECT id,name,cluster_id,phase,status_gpu_network_acceleration_detected,allow_adjustable_weights,allow_ranks,allow_quota,allow_cpu_quota,allow_limits FROM nodepools "
	sqlSelectNodepoolsMinimal    = sqlNodepoolMinimalColumns + "WHERE tenant_id = ? AND phase <> ? AND true AND nodepools.deleted_at IS NULL ORDER BY id DESC"
	sqlSelectNodepoolMinimalById = sqlNodepoolMinimalColumns + "WHERE tenant_id = ? AND id = ? AND phase <> ? AND true AND nodepools.deleted_at IS NULL ORDER BY nodepools.id LIMIT ?"
	sqlUpdateCpuQuotaEnabled     = "UPDATE nodepools SET allow_cpu_quota=CASE WHEN allow_quota = true THEN true ELSE false END,updated_at=? WHERE tenant_id = ? AND deleted_at IS NULL"
	sqlUpdateWeightsAndCpuQuota  = "UPDATE nodepools SET allow_adjustable_weights=?,allow_cpu_quota=?,updated_at=? WHERE tenant_id = ? AND deleted_at IS NULL"
	sqlUpdateWeights             = "UPDATE nodepools SET allow_adjustable_weights=?,updated_at=? WHERE tenant_id = ? AND deleted_at IS NULL"
	sqlGpuTypesPrefix            = "SELECT cluster_uuid, node_pool, gpu_type, gpu_memory_bytes, COALESCE(SUM(gpu_count), 0) as total_devices, " +
		"COALESCE(MAX(gpu_count), 0) as max_devices_per_node FROM node WHERE tenant_id = ? AND gpu_type <> '' AND "
	sqlGpuTypesSuffix    = " AND true GROUP BY cluster_uuid,node_pool,gpu_type,gpu_memory_bytes ORDER BY gpu_type, gpu_memory_bytes"
	sqlSyncDeleteMissing = "UPDATE nodepools SET deleted_at=?,phase=?,phase_message=? WHERE (tenant_id = ? AND cluster_id = ?) AND is_default = false AND phase = ? AND NOT name IN (?,?)"
)

var nodepoolInsertColumns = []string{
	"created_at", "updated_at", "name", "tenant_id", "label_key", "label_value", "description", "phase", "phase_message", "cluster_id", "cluster_name",
	"deleted_at", "created_by", "updated_by", "deleted_by", "is_default", "status_label_key", "status_label_value", "status_gpu_placement_strategy",
	"status_gpu_device_placement_strategy", "status_cpu_placement_strategy", "status_nodes", "status_gpu_network_acceleration_detected",
	"status_min_guaranteed_runtime", "status_conditions", "gpu_network_acceleration_detection", "gpu_network_acceleration_label_key",
	"time_based_fair_share", "gpu_placement_strategy", "gpu_device_placement_strategy", "cpu_placement_strategy", "min_guaranteed_runtime",
	"network_topology_id", "network_topology_name", "allow_adjustable_weights", "allow_ranks", "allow_quota", "allow_cpu_quota", "allow_limits",
	"numa_aware_scheduling", "id",
}

type idRowNp struct {
	ID int32
}

type nodepoolRow struct {
	ID    int32
	Name  string
	Phase string
}

func TestNodepoolDaoSyncNodepools_UpdatesReadyNodepoolNotInDeleting(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodepoolDao := NewNodepoolDao()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlSavepoint).Returns(0)
	expectSyncNodepool(mocker, "pool-a", api.NODEPOOLPHASE_READY, nil, 1)
	mocker.ExpectExec(sqlSavepoint).Returns(0)
	tx.Commit()

	synced, failed, err := nodepoolDao.SyncNodepools(ctx, []models.Nodepool{{Name: "pool-a", Phase: api.NODEPOOLPHASE_READY}}, npTenantId, npClusterId, false)

	require.NoError(t, err)
	require.Equal(t, []string{"pool-a"}, synced)
	require.Empty(t, failed)
}

func TestNodepoolDaoSyncNodepools_DoesNotMoveNodepoolToDeleting(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodepoolDao := NewNodepoolDao()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlSavepoint).Returns(0)
	expectSyncNodepool(mocker, "pool-a", api.NODEPOOLPHASE_DELETING, nil, 0)
	mocker.ExpectExec(sqlSavepoint).Returns(0)
	tx.Commit()

	synced, failed, err := nodepoolDao.SyncNodepools(ctx, []models.Nodepool{{Name: "pool-a", Phase: api.NODEPOOLPHASE_DELETING}}, npTenantId, npClusterId, false)

	require.NoError(t, err)
	require.Equal(t, []string{"pool-a"}, synced)
	require.Empty(t, failed)
}

func TestNodepoolDaoSyncNodepools_MovesToDeletedOnlyFromDeleting(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodepoolDao := NewNodepoolDao()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlSavepoint).Returns(0)
	expectSyncNodepool(mocker, "default", api.NODEPOOLPHASE_DELETED, dbtesting.AnyTime(), 0)
	mocker.ExpectExec(sqlSavepoint).Returns(0)
	tx.Commit()

	synced, _, err := nodepoolDao.SyncNodepools(ctx, []models.Nodepool{{Name: "default", Phase: api.NODEPOOLPHASE_DELETED}}, npTenantId, npClusterId, false)

	require.NoError(t, err)
	require.Equal(t, []string{"default"}, synced)
}

func TestNodepoolDaoSyncNodepools_SyncsInNameOrderWithSavepoints(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodepoolDao := NewNodepoolDao()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlSavepoint).Returns(0)
	expectSyncNodepool(mocker, "pool-a", api.NODEPOOLPHASE_READY, nil, 1)
	mocker.ExpectExec(sqlSavepoint).Returns(0)
	expectSyncNodepool(mocker, "pool-b", api.NODEPOOLPHASE_READY, nil, 1)
	mocker.ExpectExec(sqlSavepoint).Returns(0)
	tx.Commit()

	pools := []models.Nodepool{{Name: "pool-b", Phase: api.NODEPOOLPHASE_READY}, {Name: "pool-a", Phase: api.NODEPOOLPHASE_READY}}
	synced, failed, err := nodepoolDao.SyncNodepools(ctx, pools, npTenantId, npClusterId, false)

	require.NoError(t, err)
	require.Equal(t, []string{"pool-a", "pool-b"}, synced)
	require.Empty(t, failed)
}

func TestNodepoolDaoSyncNodepools_RollsBackToSavepointOnFailureAndContinues(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodepoolDao := NewNodepoolDao()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlSavepoint).Returns(0)
	mocker.ExpectExec(sqlSyncNodepool, syncNodepoolArgs("pool-a", api.NODEPOOLPHASE_READY, nil)...).ReturnsError(errDB)
	mocker.ExpectExec(sqlRollbackSavepoint).Returns(0)
	expectSyncNodepool(mocker, "pool-b", api.NODEPOOLPHASE_READY, nil, 1)
	mocker.ExpectExec(sqlSavepoint).Returns(0)
	tx.Commit()

	pools := []models.Nodepool{{Name: "pool-a", Phase: api.NODEPOOLPHASE_READY}, {Name: "pool-b", Phase: api.NODEPOOLPHASE_READY}}
	synced, failed, err := nodepoolDao.SyncNodepools(ctx, pools, npTenantId, npClusterId, false)

	require.NoError(t, err)
	require.Equal(t, []string{"pool-b"}, synced)
	require.Equal(t, []string{"pool-a"}, failed)
}

func TestNodepoolDaoSyncNodepools_DeletesMissingDeletingNonDefaultNodepools(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodepoolDao := NewNodepoolDao()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlSavepoint).Returns(0)
	mocker.ExpectExec(sqlSyncNodepool, syncNodepoolArgs("pool-a", api.NODEPOOLPHASE_READY, nil)...).ReturnsError(errDB)
	mocker.ExpectExec(sqlRollbackSavepoint).Returns(0)
	expectSyncNodepool(mocker, "pool-b", api.NODEPOOLPHASE_READY, nil, 1)
	mocker.ExpectExec(sqlSavepoint).Returns(0)
	mocker.ExpectExec(sqlSyncDeleteMissing,
		dbtesting.AnyTime(), string(api.NODEPOOLPHASE_DELETED), "", npTenantId, npClusterId, string(api.NODEPOOLPHASE_DELETING), "pool-b", "pool-a").Returns(2)
	tx.Commit()

	pools := []models.Nodepool{{Name: "pool-a", Phase: api.NODEPOOLPHASE_READY}, {Name: "pool-b", Phase: api.NODEPOOLPHASE_READY}}
	synced, failed, err := nodepoolDao.SyncNodepools(ctx, pools, npTenantId, npClusterId, true)

	require.NoError(t, err)
	require.Equal(t, []string{"pool-b"}, synced)
	require.Equal(t, []string{"pool-a"}, failed)
}

func TestNodepoolDaoSyncNodepools_SkipsDeleteMissingForEmptyRequest(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodepoolDao := NewNodepoolDao()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlSavepoint).Returns(0)
	tx.Commit()

	synced, failed, err := nodepoolDao.SyncNodepools(ctx, []models.Nodepool{}, npTenantId, npClusterId, true)

	require.NoError(t, err)
	require.Empty(t, synced)
	require.Empty(t, failed)
}

func TestNodepoolDaoSyncNodepools_RollsBackWhenDeleteMissingFails(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodepoolDao := NewNodepoolDao()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlSavepoint).Returns(0)
	expectSyncNodepool(mocker, "pool-a", api.NODEPOOLPHASE_READY, nil, 1)
	mocker.ExpectExec(sqlSavepoint).Returns(0)
	mocker.ExpectExec(sqlSyncDeleteMissing1).ReturnsError(errDB)
	tx.Rollback()

	synced, failed, err := nodepoolDao.SyncNodepools(ctx, []models.Nodepool{{Name: "pool-a", Phase: api.NODEPOOLPHASE_READY}}, npTenantId, npClusterId, true)

	require.ErrorIs(t, err, errDB)
	require.Nil(t, synced)
	require.Nil(t, failed)
}

func TestNodepoolDaoGetNodepools_SortsByNetworkTopologyNameAscending(t *testing.T) {
	assertGetNodepoolsSortedByNetworkTopologyName(t, "asc", sqlSelectNodepoolsByTopology+"ASC NULLS FIRST,id DESC")
}

func TestNodepoolDaoGetNodepools_SortsByNetworkTopologyNameDescending(t *testing.T) {
	assertGetNodepoolsSortedByNetworkTopologyName(t, "desc", sqlSelectNodepoolsByTopology+"DESC NULLS LAST,id DESC")
}

func TestNodepoolDaoGetNodepools_ReturnsEmptyListAndErrorOnDbFailure(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	allScopes := openapi.PermittedScopes{System: ptr.To(true)}
	nodepoolDao := NewNodepoolDao()
	mocker.ExpectQuery(sqlSelectNodepools).ReturnsError(errDB)

	nodepools, err := nodepoolDao.GetNodepools(ctx, npTenantId, allScopes, 0, 0, "", "", nil)

	require.ErrorIs(t, err, errDB)
	require.Empty(t, nodepools)
}

func TestNodepoolDaoGetNodepoolsWithFields_SelectsMinimalFieldsAndExcludesDeleted(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	allScopes := openapi.PermittedScopes{System: ptr.To(true)}
	nodepoolDao := NewNodepoolDao()
	mocker.ExpectQuery(sqlSelectNodepoolsMinimal, npTenantId, string(api.NODEPOOLPHASE_DELETED)).
		Returns([]nodepoolRow{{ID: 1, Name: "pool-a", Phase: string(api.NODEPOOLPHASE_READY)}})

	nodepools, err := nodepoolDao.GetNodepoolsWithFields(ctx, npTenantId, GetNodepoolMinimalFields(), 0, 0, "", "", nil, allScopes)

	require.NoError(t, err)
	require.Len(t, nodepools, 1)
}

func TestNodepoolDaoGetNodepoolsWithFields_ReturnsErrorOnDbFailure(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	allScopes := openapi.PermittedScopes{System: ptr.To(true)}
	nodepoolDao := NewNodepoolDao()
	mocker.ExpectQuery(sqlSelectNodepoolsMinimal).ReturnsError(errDB)

	nodepools, err := nodepoolDao.GetNodepoolsWithFields(ctx, npTenantId, GetNodepoolMinimalFields(), 0, 0, "", "", nil, allScopes)

	require.ErrorIs(t, err, errDB)
	require.Empty(t, nodepools)
}

func TestNodepoolDaoGetNodepoolMinimalById_ReturnsNodepoolWhenNotDeleted(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	allScopes := openapi.PermittedScopes{System: ptr.To(true)}
	nodepoolDao := NewNodepoolDao()
	mocker.ExpectQuery(sqlSelectNodepoolMinimalById, npTenantId, "7", string(api.NODEPOOLPHASE_DELETED), 1).
		Returns([]nodepoolRow{{ID: 7, Name: "pool-a", Phase: string(api.NODEPOOLPHASE_READY)}})

	nodepool, err := nodepoolDao.GetNodepoolMinimalById(ctx, npTenantId, GetNodepoolMinimalFields(), "7", allScopes)

	require.NoError(t, err)
	require.Equal(t, int32(7), nodepool.ID)
}

func TestNodepoolDaoGetNodepoolMinimalById_ReturnsRecordNotFoundForDeletedNodepool(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	allScopes := openapi.PermittedScopes{System: ptr.To(true)}
	nodepoolDao := NewNodepoolDao()
	mocker.ExpectQuery(sqlSelectNodepoolMinimalById, npTenantId, "7", string(api.NODEPOOLPHASE_DELETED), 1).Returns([]nodepoolRow{})

	_, err := nodepoolDao.GetNodepoolMinimalById(ctx, npTenantId, GetNodepoolMinimalFields(), "7", allScopes)

	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestNodepoolDaoGetNodepoolMinimalById_ReturnsErrorOnDbFailure(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	allScopes := openapi.PermittedScopes{System: ptr.To(true)}
	nodepoolDao := NewNodepoolDao()
	mocker.ExpectQuery(sqlSelectNodepoolMinimalById).ReturnsError(errDB)

	_, err := nodepoolDao.GetNodepoolMinimalById(ctx, npTenantId, GetNodepoolMinimalFields(), "7", allScopes)

	require.ErrorIs(t, err, errDB)
}

func TestNodepoolDaoCreateNodepools_DoesNothingForEmptyList(t *testing.T) {
	ctx := context.Background()
	newSQLMock(t)
	nodepoolDao := NewNodepoolDao()

	require.NoError(t, nodepoolDao.CreateNodepools(ctx, nil))
}

func TestNodepoolDaoCreateNodepools_UpsertsSingleBatchInOneTransaction(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodepoolDao := NewNodepoolDao()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectQuery(upsertNodepoolsSQL(2)).Returns([]idRowNp{{ID: 1}, {ID: 2}})
	tx.Commit()

	require.NoError(t, nodepoolDao.CreateNodepools(ctx, newTestNodepools(2)))
}

func TestNodepoolDaoCreateNodepools_RollsBackWhenBatchFails(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodepoolDao := NewNodepoolDao()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectQuery(upsertNodepoolsSQL(2)).ReturnsError(errDB)
	tx.Rollback()

	require.ErrorIs(t, nodepoolDao.CreateNodepools(ctx, newTestNodepools(2)), errDB)
}

func TestNodepoolDaoUpdateSystemSettingsOnTenantNodepools_AllowsCpuQuotaOnlyWhereQuotaAllowed(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodepoolDao := NewNodepoolDao()
	expectExecInTx(mocker, 3, sqlUpdateCpuQuotaEnabled, dbtesting.AnyTime(), npTenantId)

	require.NoError(t, nodepoolDao.UpdateSystemSettingsOnTenantNodepools(ctx, npTenantId, map[string]bool{CpuQuotaSystemSettingFlag: true}))
}

func TestNodepoolDaoUpdateSystemSettingsOnTenantNodepools_DisablesCpuQuotaAndSetsAdjustableWeights(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodepoolDao := NewNodepoolDao()
	expectExecInTx(mocker, 3, sqlUpdateWeightsAndCpuQuota, true, false, dbtesting.AnyTime(), npTenantId)

	settings := map[string]bool{CpuQuotaSystemSettingFlag: false, WeightsSystemSettingFlag: true}
	require.NoError(t, nodepoolDao.UpdateSystemSettingsOnTenantNodepools(ctx, npTenantId, settings))
}

func TestNodepoolDaoUpdateSystemSettingsOnTenantNodepools_IgnoresUnknownSetting(t *testing.T) {
	ctx := context.Background()
	newSQLMock(t)
	nodepoolDao := NewNodepoolDao()

	require.NoError(t, nodepoolDao.UpdateSystemSettingsOnTenantNodepools(ctx, npTenantId, map[string]bool{"unknown": true}))
}

func TestNodepoolDaoUpdateSystemSettingsOnTenantNodepools_ReturnsErrorOnDbFailure(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodepoolDao := NewNodepoolDao()
	expectExecErrorInTx(mocker, sqlUpdateWeights)

	require.ErrorIs(t, nodepoolDao.UpdateSystemSettingsOnTenantNodepools(ctx, npTenantId, map[string]bool{WeightsSystemSettingFlag: true}), errDB)
}

func TestNodeDaoGetNodepoolsGpuTypes_ReturnsEmptyMapWhenNoKeys(t *testing.T) {
	ctx := context.Background()
	newSQLMock(t)
	allScopes := openapi.PermittedScopes{System: ptr.To(true)}
	nodeDao := NewNodeDao()

	result, apiErr := nodeDao.GetNodepoolsGpuTypes(ctx, npTenantId, allScopes, nil)

	require.Nil(t, apiErr)
	require.Empty(t, result)
}

func TestNodeDaoGetNodepoolsGpuTypes_GroupsPerClusterPoolTypeAndMemoryAndDropsUnrequestedPairs(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	allScopes := openapi.PermittedScopes{System: ptr.To(true)}
	nodeDao := NewNodeDao()
	mocker.ExpectQuery(sqlGpuTypesPrefix+"cluster_uuid IN (?,?) AND node_pool IN (?,?)"+sqlGpuTypesSuffix, npTenantId, npClusterId, npOtherClstId, "pool-a", "pool-b").Returns([]nodepoolGpuTypeRow{
		{ClusterUuid: npClusterId, NodePool: "pool-a", GpuType: "H100", GpuMemoryBytes: 80, TotalDevices: 12, MaxDevicesPerNode: 8},
		{ClusterUuid: npClusterId, NodePool: "pool-a", GpuType: "H100", GpuMemoryBytes: 0, TotalDevices: 4, MaxDevicesPerNode: 4},
		{ClusterUuid: npClusterId, NodePool: "pool-b", GpuType: "V100", GpuMemoryBytes: 16, TotalDevices: 2, MaxDevicesPerNode: 2},
		{ClusterUuid: npOtherClstId, NodePool: "pool-b", GpuType: "V100", GpuMemoryBytes: 16, TotalDevices: 3, MaxDevicesPerNode: 3},
	})

	keys := []NodepoolKey{
		NewNodepoolKey(npClusterId, "pool-a"),
		NewNodepoolKey(npClusterId, "pool-a"),
		NewNodepoolKey(npOtherClstId, "pool-b"),
	}
	result, apiErr := nodeDao.GetNodepoolsGpuTypes(ctx, npTenantId, allScopes, keys)

	require.Nil(t, apiErr)
	require.Len(t, result, 2)
	require.Equal(t, []api.NodepoolGpuTypeDetails{
		{Type: "H100", GpuMemoryBytes: 80, TotalDevices: 12, MaxDevicesPerNode: 8},
		{Type: "H100", GpuMemoryBytes: 0, TotalDevices: 4, MaxDevicesPerNode: 4},
	}, result[NewNodepoolKey(npClusterId, "pool-a")])
	require.Equal(t, []api.NodepoolGpuTypeDetails{
		{Type: "V100", GpuMemoryBytes: 16, TotalDevices: 3, MaxDevicesPerNode: 3},
	}, result[NewNodepoolKey(npOtherClstId, "pool-b")])
}

func TestNodeDaoGetNodepoolsGpuTypes_Returns500OnDbFailure(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	allScopes := openapi.PermittedScopes{System: ptr.To(true)}
	nodeDao := NewNodeDao()
	mocker.ExpectQuery(sqlGpuTypesPrefix + "cluster_uuid IN (?) AND node_pool IN (?)" + sqlGpuTypesSuffix).ReturnsError(errDB)

	_, apiErr := nodeDao.GetNodepoolsGpuTypes(ctx, npTenantId, allScopes, []NodepoolKey{NewNodepoolKey(npClusterId, "pool-a")})

	require.NotNil(t, apiErr)
	require.Equal(t, int32(http.StatusInternalServerError), apiErr.Code)
}

func upsertNodepoolsSQL(rows int) string {
	placeholders := "(" + strings.TrimSuffix(strings.Repeat("?,", len(nodepoolInsertColumns)), ",") + ")"
	values := strings.TrimSuffix(strings.Repeat(placeholders+",", rows), ",")
	updates := []string{"updated_at=?"}
	for _, column := range nodepoolInsertColumns {
		if column != "created_at" && column != "updated_at" && column != "id" {
			updates = append(updates, column+"=excluded."+column)
		}
	}
	return "INSERT INTO nodepools (" + strings.Join(nodepoolInsertColumns, ",") + ") VALUES " + values +
		" ON CONFLICT (id) DO UPDATE SET " + strings.Join(updates, ",") + " RETURNING id"
}

func syncNodepoolArgs(name string, phase api.NodepoolPhase, deletedAt any) []any {
	deleting := string(api.NODEPOOLPHASE_DELETING)
	args := []any{deletedAt, string(phase)}
	for range 10 {
		args = append(args, dbtesting.AnyArg())
	}
	return append(args, npTenantId, npClusterId, name,
		phase != api.NODEPOOLPHASE_DELETED, deleting,
		phase == api.NODEPOOLPHASE_DELETED, deleting,
		phase != api.NODEPOOLPHASE_DELETING, deleting)
}

func expectSyncNodepool(mocker dbtesting.Mocker, name string, phase api.NodepoolPhase, deletedAt any, rowsAffected int64) {
	mocker.ExpectExec(sqlSyncNodepool, syncNodepoolArgs(name, phase, deletedAt)...).Returns(rowsAffected)
}

func assertGetNodepoolsSortedByNetworkTopologyName(t *testing.T, sortOrder string, expectedSQL string) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	allScopes := openapi.PermittedScopes{System: ptr.To(true)}
	nodepoolDao := NewNodepoolDao()
	filters, err := models.NodepoolQueryParser.Filters([]string{"networkTopologyName==topo-a"})
	require.NoError(t, err)
	sortColumn, err := models.NodepoolQueryParser.GetMapping("networkTopologyName")
	require.NoError(t, err)
	mocker.ExpectQuery(expectedSQL, npTenantId, string(api.NODEPOOLPHASE_DELETED), "topo-a").
		Returns([]nodepoolRow{{ID: 1, Name: "pool-a", Phase: string(api.NODEPOOLPHASE_READY)}})

	nodepools, err := nodepoolDao.GetNodepools(ctx, npTenantId, allScopes, 0, 0, sortOrder, sortColumn, filters)

	require.NoError(t, err)
	require.Len(t, nodepools, 1)
	require.Equal(t, "pool-a", nodepools[0].Name)
}

func newTestNodepools(count int) []models.Nodepool {
	pools := make([]models.Nodepool, 0, count)
	for i := range count {
		pools = append(pools, models.Nodepool{ID: int32(i + 1), Name: fmt.Sprintf("pool-%d", i), TenantId: npTenantId})
	}
	return pools
}
