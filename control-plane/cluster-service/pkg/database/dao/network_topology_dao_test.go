/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	dbtesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/testing"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

const (
	sqlNTSavepoint         = `SAVEPOINT sp`
	sqlNTRollbackSavepoint = `ROLLBACK TO SAVEPOINT sp`
	sqlNTSoftDeleteById    = `UPDATE network_topologies SET deleted_at=?,phase=? WHERE tenant_id = ? AND cluster_id = ? AND id = ? AND network_topologies.deleted_at IS NULL`
	sqlNTSoftDeleteByName  = `UPDATE network_topologies SET deleted_at=?,phase=? WHERE tenant_id = ? AND cluster_id = ? AND name = ? AND network_topologies.deleted_at IS NULL`
	sqlNTBulkSoftDelete2   = `UPDATE network_topologies SET deleted_at=?,phase=? WHERE tenant_id = ? AND cluster_id = ? AND id IN (?,?) AND network_topologies.deleted_at IS NULL`
	sqlNTClearNodepoolById = `UPDATE nodepools SET network_topology_id=?,network_topology_name=? WHERE tenant_id = ? AND cluster_id = ? AND deleted_at IS NULL AND network_topology_id = ? AND nodepools.deleted_at IS NULL`
	sqlNTClearNodepoolName = `UPDATE nodepools SET network_topology_id=?,network_topology_name=? WHERE tenant_id = ? AND cluster_id = ? AND deleted_at IS NULL AND network_topology_name = ? AND nodepools.deleted_at IS NULL`
	sqlNTUpdateGrove       = `UPDATE network_topologies SET grove_name=?,grove_domains=?,grove_conditions=? ` +
		`WHERE tenant_id = ? AND cluster_id = ? AND name = ? AND source = ? AND deleted_at IS NULL AND network_topologies.deleted_at IS NULL`
	sqlNTInsert           = `INSERT INTO network_topologies (created_at,id,name,levels,source,cluster_id,tenant_id,created_by,phase,grove_name,grove_domains,grove_conditions,deleted_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`
	sqlNTRunAiReady1      = `UPDATE network_topologies SET phase=? WHERE tenant_id = ? AND cluster_id = ? AND source = ? AND name IN (?) AND deleted_at IS NULL AND network_topologies.deleted_at IS NULL`
	sqlNTFindToDeleteNone = `SELECT * FROM network_topologies WHERE tenant_id = ? AND cluster_id = ? AND source = ? AND deleted_at IS NULL AND network_topologies.deleted_at IS NULL`
	sqlNTFindToDelete1    = `SELECT * FROM network_topologies WHERE tenant_id = ? AND cluster_id = ? AND source = ? AND deleted_at IS NULL AND name NOT IN (?) AND network_topologies.deleted_at IS NULL`

	ntTestTenantId  = int32(12345)
	ntTestSubjectId = "subject-1"
)

type ntRow struct {
	ID   uuid.UUID
	Name string
}

func TestDeleteNetworkTopology_SoftDeletesAndClearsNodepoolReferences(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	networkTopologyDao := NewNetworkTopologyDao()
	topologyId := uuid.NewString()
	expectExecInTx(mocker, 1, sqlNTSoftDeleteById, dbtesting.AnyTime(), models.NetworkTopologyPhaseDeleted, ntTestTenantId, clusterId, topologyId)
	expectExecInTx(mocker, 2, sqlNTClearNodepoolById, nil, nil, ntTestTenantId, clusterId, topologyId)

	err := networkTopologyDao.DeleteNetworkTopology(ctx, ntTestTenantId, clusterUuid, topologyId)

	require.Nil(t, err)
}

func TestDeleteNetworkTopology_ToleratesMissingTopologyAndSkipsNodepoolCleanup(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	networkTopologyDao := NewNetworkTopologyDao()
	topologyId := uuid.NewString()
	expectExecInTx(mocker, 0, sqlNTSoftDeleteById, dbtesting.AnyTime(), models.NetworkTopologyPhaseDeleted, ntTestTenantId, clusterId, topologyId)

	err := networkTopologyDao.DeleteNetworkTopology(ctx, ntTestTenantId, clusterUuid, topologyId)

	require.Nil(t, err)
}

func TestDeleteNetworkTopology_Returns500WhenSoftDeleteFails(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	networkTopologyDao := NewNetworkTopologyDao()
	topologyId := uuid.NewString()
	expectExecErrorInTx(mocker, sqlNTSoftDeleteById, dbtesting.AnyTime(), models.NetworkTopologyPhaseDeleted, ntTestTenantId, clusterId, topologyId)

	err := networkTopologyDao.DeleteNetworkTopology(ctx, ntTestTenantId, clusterUuid, topologyId)

	require.NotNil(t, err)
	require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	require.Equal(t, "Failed to delete network topology", err.Message)
}

func TestDeleteNetworkTopology_Returns500WhenClearingNodepoolReferencesFails(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	networkTopologyDao := NewNetworkTopologyDao()
	topologyId := uuid.NewString()
	expectExecInTx(mocker, 1, sqlNTSoftDeleteById, dbtesting.AnyTime(), models.NetworkTopologyPhaseDeleted, ntTestTenantId, clusterId, topologyId)
	expectExecErrorInTx(mocker, sqlNTClearNodepoolById, nil, nil, ntTestTenantId, clusterId, topologyId)

	err := networkTopologyDao.DeleteNetworkTopology(ctx, ntTestTenantId, clusterUuid, topologyId)

	require.NotNil(t, err)
	require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	require.Equal(t, "Failed to clear network topology from nodepools", err.Message)
}

func TestDeleteNetworkTopologyInTx_Returns400WhenNameAndIdAreNil(t *testing.T) {
	ctx := context.Background()
	newSQLMock(t)
	clusterUuid := uuid.New()
	err := deleteNetworkTopology(ctx, nil, ntTestTenantId, clusterUuid, nil, nil)

	require.NotNil(t, err)
	require.Equal(t, int32(http.StatusBadRequest), err.Code)
	require.Contains(t, err.Message, "Failed to delete network topology for clusterId")
	require.Contains(t, err.Details, "either name or networkTopologyId must be specified")
}

func TestDeleteNetworkTopologyInTx_SoftDeletesByNameAndClearsNodepoolReferences(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	name := "topology-a"
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlNTSoftDeleteByName, dbtesting.AnyTime(), models.NetworkTopologyPhaseDeleted, ntTestTenantId, clusterId, name).Returns(1)
	mocker.ExpectExec(sqlNTClearNodepoolName, nil, nil, ntTestTenantId, clusterId, name).Returns(2)
	tx.Commit()

	db := runaidb.DB().WithContext(ctx).Begin()
	err := deleteNetworkTopology(ctx, db, ntTestTenantId, clusterUuid, nil, &name)
	require.Nil(t, err)
	require.NoError(t, db.Commit())
}

func TestBulkDeleteNetworkTopologies_RunsNoQueryForEmptyIdList(t *testing.T) {
	ctx := context.Background()
	newSQLMock(t)
	clusterUuid := uuid.New()
	err := bulkDeleteNetworkTopologies(ctx, runaidb.DB().WithContext(ctx), ntTestTenantId, clusterUuid, nil)

	require.Nil(t, err)
}

func TestBulkDeleteNetworkTopologies_SoftDeletesAllIdsAndClearsNodepoolReferences(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	ids := []uuid.UUID{uuid.New(), uuid.New()}
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlNTBulkSoftDelete2, dbtesting.AnyTime(), models.NetworkTopologyPhaseDeleted, ntTestTenantId, clusterId, ids[0], ids[1]).Returns(2)
	mocker.ExpectExec(sqlNTClearNodepoolById, nil, nil, ntTestTenantId, clusterId, ids[0].String()).Returns(1)
	mocker.ExpectExec(sqlNTClearNodepoolById, nil, nil, ntTestTenantId, clusterId, ids[1].String()).Returns(0)
	tx.Commit()

	db := runaidb.DB().WithContext(ctx).Begin()
	err := bulkDeleteNetworkTopologies(ctx, db, ntTestTenantId, clusterUuid, ids)
	require.Nil(t, err)
	require.NoError(t, db.Commit())
}

func TestBulkDeleteNetworkTopologies_Returns500WhenBulkSoftDeleteFails(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	ids := []uuid.UUID{uuid.New(), uuid.New()}
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlNTBulkSoftDelete2, dbtesting.AnyTime(), models.NetworkTopologyPhaseDeleted, ntTestTenantId, clusterId, ids[0], ids[1]).ReturnsError(errDB)
	tx.Rollback()

	db := runaidb.DB().WithContext(ctx).Begin()
	err := bulkDeleteNetworkTopologies(ctx, db, ntTestTenantId, clusterUuid, ids)
	require.NotNil(t, err)
	require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	require.NoError(t, db.Rollback())
}

func TestUpdateClusterNetworkTopology_Returns400WhenNameIsEmpty(t *testing.T) {
	ctx := context.Background()
	newSQLMock(t)
	clusterUuid := uuid.New()
	err := updateClusterNetworkTopology(ctx, nil, ntTestTenantId, clusterUuid, api.NetworkTopologySyncFields{})

	require.NotNil(t, err)
	require.Equal(t, int32(http.StatusBadRequest), err.Code)
}

func TestUpdateClusterNetworkTopology_ReplacesOnlyGroveColumnsOfClusterSourceRow(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	fields := api.NetworkTopologySyncFields{
		Name:   "topology-a",
		Source: NetworkTopologiesClusterSource,
		Levels: []string{"ignored-level"},
		Grove: &api.NetworkTopologySyncGrove{
			Name:    "updated-grove",
			Domains: []string{"updated-d1", "updated-d2"},
			Conditions: []api.NetworkTopologySyncGroveCondition{
				{Type: "Ready", Status: "True", Reason: "Reconciled", Message: "ok", ObservedGeneration: 7},
			},
		},
	}
	conditions := `[{"type":"Ready","status":"True","reason":"Reconciled","message":"ok","observedGeneration":7}]`
	expectExecInTx(mocker, 1, sqlNTUpdateGrove, "updated-grove", pq.StringArray{"updated-d1", "updated-d2"}, conditions,
		ntTestTenantId, clusterId, "topology-a", NetworkTopologiesClusterSource)

	err := updateClusterNetworkTopology(ctx, runaidb.DB(), ntTestTenantId, clusterUuid, fields)

	require.Nil(t, err)
}

func TestUpdateClusterNetworkTopology_ClearsGroveColumnsWhenGroveIsNil(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	fields := api.NetworkTopologySyncFields{Name: "topology-a", Source: NetworkTopologiesClusterSource}
	expectExecInTx(mocker, 1, sqlNTUpdateGrove, "", nil, nil, ntTestTenantId, clusterId, "topology-a", NetworkTopologiesClusterSource)

	err := updateClusterNetworkTopology(ctx, runaidb.DB(), ntTestTenantId, clusterUuid, fields)

	require.Nil(t, err)
}

func TestUpdateClusterNetworkTopology_OnlyTargetsClusterSourceRows(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	fields := api.NetworkTopologySyncFields{
		Name:   "runai-topology",
		Source: NetworkTopologiesRunAiSource,
		Grove:  &api.NetworkTopologySyncGrove{Name: "should-not-stick"},
	}
	expectExecInTx(mocker, 0, sqlNTUpdateGrove, "should-not-stick", dbtesting.AnyArg(), dbtesting.AnyArg(),
		ntTestTenantId, clusterId, "runai-topology", NetworkTopologiesClusterSource)

	err := updateClusterNetworkTopology(ctx, runaidb.DB(), ntTestTenantId, clusterUuid, fields)

	require.Nil(t, err)
}

func TestUpdateClusterNetworkTopology_Returns500WhenUpdateFails(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	fields := api.NetworkTopologySyncFields{Name: "topology-a"}
	expectExecErrorInTx(mocker, sqlNTUpdateGrove, dbtesting.AnyArg(), dbtesting.AnyArg(), dbtesting.AnyArg(),
		ntTestTenantId, clusterId, "topology-a", NetworkTopologiesClusterSource)

	err := updateClusterNetworkTopology(ctx, runaidb.DB(), ntTestTenantId, clusterUuid, fields)

	require.NotNil(t, err)
	require.Equal(t, int32(http.StatusInternalServerError), err.Code)
}

func TestSyncNetworkTopologiesWithoutFullSync_RunsNoQueryForEmptyRequest(t *testing.T) {
	ctx := context.Background()
	newSQLMock(t)
	clusterUuid := uuid.New()
	networkTopologyDao := NewNetworkTopologyDao()

	err := networkTopologyDao.SyncNetworkTopologies(ctx, ntTestTenantId, ntTestSubjectId, clusterUuid, api.NetworkTopologySyncRequest{})

	require.Nil(t, err)
}

func TestSyncNetworkTopologiesWithoutFullSync_CreatesClusterSourceTopologyWhenSourceIsEmpty(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	networkTopologyDao := NewNetworkTopologyDao()
	request := api.NetworkTopologySyncRequest{NetworkTopologies: []api.NetworkTopologySyncFields{
		{Name: "default-source", Levels: []string{"l1"}, Action: api.NETWORKTOPOLOGYSYNCACTION_ADD},
	}}
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectExec(sqlNTInsert, ntInsertArgs("default-source", NetworkTopologiesClusterSource)...).Returns(1)
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	tx.Commit()

	err := networkTopologyDao.SyncNetworkTopologies(ctx, ntTestTenantId, ntTestSubjectId, clusterUuid, request)

	require.Nil(t, err)
}

func TestSyncNetworkTopologiesWithoutFullSync_CreatesClusterTopologiesAndMarksRunAiTopologiesReady(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	networkTopologyDao := NewNetworkTopologyDao()
	request := api.NetworkTopologySyncRequest{NetworkTopologies: []api.NetworkTopologySyncFields{
		{Name: "runai-topology", Levels: []string{"l1"}, Source: NetworkTopologiesRunAiSource, Action: api.NETWORKTOPOLOGYSYNCACTION_ADD},
		{Name: "cluster-topology", Levels: []string{"l2"}, Source: NetworkTopologiesClusterSource, Action: api.NETWORKTOPOLOGYSYNCACTION_ADD},
		{Name: "invalid-topology", Levels: []string{"l3"}, Source: "InvalidSource", Action: api.NETWORKTOPOLOGYSYNCACTION_ADD},
	}}
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectExec(sqlNTInsert, ntInsertArgs("cluster-topology", NetworkTopologiesClusterSource)...).Returns(1)
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectExec(sqlNTRunAiReady1, models.NetworkTopologyPhaseReady, ntTestTenantId, clusterId, NetworkTopologiesRunAiSource, "runai-topology").Returns(1)
	mocker.ExpectExec(sqlNTUpdateGrove, "", nil, nil, ntTestTenantId, clusterId, "runai-topology", NetworkTopologiesRunAiSource).Returns(1)
	tx.Commit()

	err := networkTopologyDao.SyncNetworkTopologies(ctx, ntTestTenantId, ntTestSubjectId, clusterUuid, request)

	require.Nil(t, err)
}

func TestSyncNetworkTopologiesWithoutFullSync_RollsBackToSavepointWhenCreateFails(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	networkTopologyDao := NewNetworkTopologyDao()
	request := api.NetworkTopologySyncRequest{NetworkTopologies: []api.NetworkTopologySyncFields{
		{Name: "duplicate", Levels: []string{"l1"}, Action: api.NETWORKTOPOLOGYSYNCACTION_ADD},
	}}
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectExec(sqlNTInsert, ntInsertArgs("duplicate", NetworkTopologiesClusterSource)...).ReturnsError(errDB)
	mocker.ExpectExec(sqlNTRollbackSavepoint).Returns(0)
	tx.Commit()

	err := networkTopologyDao.SyncNetworkTopologies(ctx, ntTestTenantId, ntTestSubjectId, clusterUuid, request)

	require.Nil(t, err)
}

func TestSyncNetworkTopologiesWithoutFullSync_DeleteActionDeletesOnlyClusterSourceTopologies(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	networkTopologyDao := NewNetworkTopologyDao()
	request := api.NetworkTopologySyncRequest{NetworkTopologies: []api.NetworkTopologySyncFields{
		{Name: "cluster-topology", Source: NetworkTopologiesClusterSource, Action: api.NETWORKTOPOLOGYSYNCACTION_DELETE},
		{Name: "runai-topology", Source: NetworkTopologiesRunAiSource, Action: api.NETWORKTOPOLOGYSYNCACTION_DELETE},
	}}
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectExec(sqlNTSoftDeleteByName, dbtesting.AnyTime(), models.NetworkTopologyPhaseDeleted, ntTestTenantId, clusterId, "cluster-topology").Returns(1)
	mocker.ExpectExec(sqlNTClearNodepoolName, nil, nil, ntTestTenantId, clusterId, "cluster-topology").Returns(1)
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectExec(sqlNTRunAiReady1, models.NetworkTopologyPhaseReady, ntTestTenantId, clusterId, NetworkTopologiesRunAiSource, "runai-topology").Returns(0)
	tx.Commit()

	err := networkTopologyDao.SyncNetworkTopologies(ctx, ntTestTenantId, ntTestSubjectId, clusterUuid, request)

	require.Nil(t, err)
}

func TestSyncNetworkTopologiesWithoutFullSync_ToleratesDeleteOfMissingTopology(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	networkTopologyDao := NewNetworkTopologyDao()
	request := api.NetworkTopologySyncRequest{NetworkTopologies: []api.NetworkTopologySyncFields{
		{Name: "missing", Source: NetworkTopologiesClusterSource, Action: api.NETWORKTOPOLOGYSYNCACTION_DELETE},
	}}
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectExec(sqlNTSoftDeleteByName, dbtesting.AnyTime(), models.NetworkTopologyPhaseDeleted, ntTestTenantId, clusterId, "missing").Returns(0)
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	tx.Commit()

	err := networkTopologyDao.SyncNetworkTopologies(ctx, ntTestTenantId, ntTestSubjectId, clusterUuid, request)

	require.Nil(t, err)
}

func TestSyncNetworkTopologiesWithoutFullSync_UpdatesGroveFieldsOnUpdateAction(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	networkTopologyDao := NewNetworkTopologyDao()
	request := api.NetworkTopologySyncRequest{NetworkTopologies: []api.NetworkTopologySyncFields{
		{Name: "cluster-topology", Action: api.NETWORKTOPOLOGYSYNCACTION_UPDATE, Grove: &api.NetworkTopologySyncGrove{Name: "grove"}},
	}}
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectExec(sqlNTUpdateGrove, "grove", dbtesting.AnyArg(), dbtesting.AnyArg(),
		ntTestTenantId, clusterId, "cluster-topology", NetworkTopologiesClusterSource).Returns(1)
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	tx.Commit()

	err := networkTopologyDao.SyncNetworkTopologies(ctx, ntTestTenantId, ntTestSubjectId, clusterUuid, request)

	require.Nil(t, err)
}

func TestSyncRunAiNetworkTopologyGrove(t *testing.T) {
	binding := &api.NetworkTopologySyncGrove{
		Name: "binding", Domains: []string{"rack", "host"},
		Conditions: []api.NetworkTopologySyncGroveCondition{
			{Type: "SchedulerTopologyDrift", Status: "False", Reason: "InSync", Message: "ok", ObservedGeneration: 1},
		},
	}
	for _, tt := range []struct {
		name   string
		full   bool
		action api.NetworkTopologySyncAction
		grove  *api.NetworkTopologySyncGrove
	}{
		{"add", false, api.NETWORKTOPOLOGYSYNCACTION_ADD, binding},
		{"update", false, api.NETWORKTOPOLOGYSYNCACTION_UPDATE, binding},
		{"binding removed", false, api.NETWORKTOPOLOGYSYNCACTION_UPDATE, nil},
		{"delete skips binding update", false, api.NETWORKTOPOLOGYSYNCACTION_DELETE, nil},
		{"full sync", true, "", binding},
		{"full sync after removal", true, "", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			mocker := newSQLMock(t)
			clusterUuid := uuid.New()
			clusterId := clusterUuid.String()
			request := api.NetworkTopologySyncRequest{FullSync: tt.full, NetworkTopologies: []api.NetworkTopologySyncFields{{
				Name: "api-topology", Source: NetworkTopologiesRunAiSource, Action: tt.action, Grove: tt.grove,
				Levels: []string{"do-not-overwrite"},
			}}}
			tx := mocker.ExpectTransaction()
			tx.Begin()
			mocker.ExpectExec(sqlNTSavepoint).Returns(0)
			if tt.full {
				mocker.ExpectQuery(sqlNTFindToDeleteNone, ntTestTenantId, clusterId, NetworkTopologiesClusterSource).Returns([]ntRow{})
				mocker.ExpectExec(sqlNTSavepoint).Returns(0)
			}
			mocker.ExpectExec(sqlNTRunAiReady1, models.NetworkTopologyPhaseReady, ntTestTenantId, clusterId, NetworkTopologiesRunAiSource, "api-topology").Returns(1)
			if tt.grove != nil {
				conditions := `[{"type":"SchedulerTopologyDrift","status":"False","reason":"InSync","message":"ok","observedGeneration":1}]`
				mocker.ExpectExec(sqlNTUpdateGrove, "binding", pq.StringArray{"rack", "host"}, conditions, ntTestTenantId, clusterId, "api-topology", NetworkTopologiesRunAiSource).Returns(1)
			} else if tt.action != api.NETWORKTOPOLOGYSYNCACTION_DELETE {
				mocker.ExpectExec(sqlNTUpdateGrove, "", nil, nil, ntTestTenantId, clusterId, "api-topology", NetworkTopologiesRunAiSource).Returns(1)
			}
			if tt.full {
				mocker.ExpectExec(sqlNTSavepoint).Returns(0)
			}
			tx.Commit()
			err := NewNetworkTopologyDao().SyncNetworkTopologies(context.Background(), ntTestTenantId, ntTestSubjectId, clusterUuid, request)
			require.Nil(t, err)
		})
	}
}

func TestSyncNetworkTopologiesWithoutFullSync_Returns500WhenMarkingRunAiTopologiesReadyFails(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	networkTopologyDao := NewNetworkTopologyDao()
	request := api.NetworkTopologySyncRequest{NetworkTopologies: []api.NetworkTopologySyncFields{
		{Name: "runai-topology", Source: NetworkTopologiesRunAiSource, Action: api.NETWORKTOPOLOGYSYNCACTION_ADD},
	}}
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectExec(sqlNTRunAiReady1, models.NetworkTopologyPhaseReady, ntTestTenantId, clusterId, NetworkTopologiesRunAiSource, "runai-topology").ReturnsError(errDB)
	tx.Rollback()

	err := networkTopologyDao.SyncNetworkTopologies(ctx, ntTestTenantId, ntTestSubjectId, clusterUuid, request)

	require.NotNil(t, err)
	require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	require.Equal(t, "Failed to update runAi topologies phase", err.Message)
}

func TestSyncNetworkTopologiesWithFullSync_DeletesMissingClusterTopologiesAndCreatesRequested(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	networkTopologyDao := NewNetworkTopologyDao()
	staleA, staleB := uuid.New(), uuid.New()
	request := api.NetworkTopologySyncRequest{FullSync: true, NetworkTopologies: []api.NetworkTopologySyncFields{
		{Name: "keep", Levels: []string{"l1"}, Source: NetworkTopologiesClusterSource},
	}}
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectQuery(sqlNTFindToDelete1, ntTestTenantId, clusterId, NetworkTopologiesClusterSource, "keep").
		Returns([]ntRow{{ID: staleA, Name: "stale-a"}, {ID: staleB, Name: "stale-b"}})
	mocker.ExpectExec(sqlNTBulkSoftDelete2, dbtesting.AnyTime(), models.NetworkTopologyPhaseDeleted, ntTestTenantId, clusterId, staleA, staleB).Returns(2)
	mocker.ExpectExec(sqlNTClearNodepoolById, nil, nil, ntTestTenantId, clusterId, staleA.String()).Returns(0)
	mocker.ExpectExec(sqlNTClearNodepoolById, nil, nil, ntTestTenantId, clusterId, staleB.String()).Returns(0)
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectExec(sqlNTInsert, ntInsertArgs("keep", NetworkTopologiesClusterSource)...).Returns(1)
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	tx.Commit()

	err := networkTopologyDao.SyncNetworkTopologies(ctx, ntTestTenantId, ntTestSubjectId, clusterUuid, request)

	require.Nil(t, err)
}

func TestSyncNetworkTopologiesWithFullSync_DeletesAllClusterTopologiesForEmptyRequest(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	networkTopologyDao := NewNetworkTopologyDao()
	stale := uuid.New()
	request := api.NetworkTopologySyncRequest{FullSync: true}
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectQuery(sqlNTFindToDeleteNone, ntTestTenantId, clusterId, NetworkTopologiesClusterSource).Returns([]ntRow{{ID: stale, Name: "stale"}})
	mocker.ExpectExec(`UPDATE network_topologies SET deleted_at=?,phase=? WHERE tenant_id = ? AND cluster_id = ? AND id IN (?) AND network_topologies.deleted_at IS NULL`,
		dbtesting.AnyTime(), models.NetworkTopologyPhaseDeleted, ntTestTenantId, clusterId, stale).Returns(1)
	mocker.ExpectExec(sqlNTClearNodepoolById, nil, nil, ntTestTenantId, clusterId, stale.String()).Returns(0)
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	tx.Commit()

	err := networkTopologyDao.SyncNetworkTopologies(ctx, ntTestTenantId, ntTestSubjectId, clusterUuid, request)

	require.Nil(t, err)
}

func TestSyncNetworkTopologiesWithFullSync_KeepsRunAiTopologiesAndMarksRequestedReady(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	networkTopologyDao := NewNetworkTopologyDao()
	request := api.NetworkTopologySyncRequest{FullSync: true, NetworkTopologies: []api.NetworkTopologySyncFields{
		{Name: "runai-topology", Source: NetworkTopologiesRunAiSource},
	}}
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectQuery(sqlNTFindToDeleteNone, ntTestTenantId, clusterId, NetworkTopologiesClusterSource).Returns([]ntRow{})
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectExec(sqlNTRunAiReady1, models.NetworkTopologyPhaseReady, ntTestTenantId, clusterId, NetworkTopologiesRunAiSource, "runai-topology").Returns(1)
	mocker.ExpectExec(sqlNTUpdateGrove, "", nil, nil, ntTestTenantId, clusterId, "runai-topology", NetworkTopologiesRunAiSource).Returns(1)
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	tx.Commit()

	err := networkTopologyDao.SyncNetworkTopologies(ctx, ntTestTenantId, ntTestSubjectId, clusterUuid, request)

	require.Nil(t, err)
}

func TestSyncNetworkTopologiesWithFullSync_CreatesManyTopologiesOneInsertEach(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	networkTopologyDao := NewNetworkTopologyDao()
	const count = 50
	fields := make([]api.NetworkTopologySyncFields, 0, count)
	placeholders := ""
	findArgs := []any{ntTestTenantId, clusterId, NetworkTopologiesClusterSource}
	for i := range count {
		fields = append(fields, api.NetworkTopologySyncFields{Name: fmt.Sprintf("topology-%d", i), Levels: []string{"l1"}})
		if i > 0 {
			placeholders += ","
		}
		placeholders += "?"
		findArgs = append(findArgs, dbtesting.AnyArg())
	}
	request := api.NetworkTopologySyncRequest{FullSync: true, NetworkTopologies: fields}
	findQuery := `SELECT * FROM network_topologies WHERE tenant_id = ? AND cluster_id = ? AND source = ? AND deleted_at IS NULL AND name NOT IN (` +
		placeholders + `) AND network_topologies.deleted_at IS NULL`
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectQuery(findQuery, findArgs...).Returns([]ntRow{})
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	for i := range count {
		mocker.ExpectExec(sqlNTInsert, ntInsertArgs(fmt.Sprintf("topology-%d", i), NetworkTopologiesClusterSource)...).Returns(1)
		mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	}
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	tx.Commit()

	err := networkTopologyDao.SyncNetworkTopologies(ctx, ntTestTenantId, ntTestSubjectId, clusterUuid, request)

	require.Nil(t, err)
}

func TestSyncNetworkTopologiesWithFullSync_RollsBackToSavepointWhenBulkDeleteFails(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	networkTopologyDao := NewNetworkTopologyDao()
	stale := uuid.New()
	request := api.NetworkTopologySyncRequest{FullSync: true}
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectQuery(sqlNTFindToDeleteNone, ntTestTenantId, clusterId, NetworkTopologiesClusterSource).Returns([]ntRow{{ID: stale, Name: "stale"}})
	mocker.ExpectExec(`UPDATE network_topologies SET deleted_at=?,phase=? WHERE tenant_id = ? AND cluster_id = ? AND id IN (?) AND network_topologies.deleted_at IS NULL`,
		dbtesting.AnyTime(), models.NetworkTopologyPhaseDeleted, ntTestTenantId, clusterId, stale).ReturnsError(errDB)
	mocker.ExpectExec(sqlNTRollbackSavepoint).Returns(0)
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	tx.Commit()

	err := networkTopologyDao.SyncNetworkTopologies(ctx, ntTestTenantId, ntTestSubjectId, clusterUuid, request)

	require.Nil(t, err)
}

func TestSyncNetworkTopologiesWithFullSync_Returns500WhenFindingTopologiesToDeleteFails(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	clusterId := clusterUuid.String()
	networkTopologyDao := NewNetworkTopologyDao()
	request := api.NetworkTopologySyncRequest{FullSync: true}
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlNTSavepoint).Returns(0)
	mocker.ExpectQuery(sqlNTFindToDeleteNone, ntTestTenantId, clusterId, NetworkTopologiesClusterSource).ReturnsError(errDB)
	tx.Rollback()

	err := networkTopologyDao.SyncNetworkTopologies(ctx, ntTestTenantId, ntTestSubjectId, clusterUuid, request)

	require.NotNil(t, err)
	require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	require.Equal(t, "Failed to query Cluster topologies not in provided names", err.Message)
}

func TestCreateNetworkTopology_InsertsAndReturnsTopologyWithGeneratedId(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	networkTopologyDao := NewNetworkTopologyDao()
	topology := models.NetworkTopology{
		Name: "topology-a", Levels: pq.StringArray{"l1"}, Source: NetworkTopologiesRunAiSource,
		ClusterID: clusterUuid, TenantID: ntTestTenantId, Phase: models.NetworkTopologyPhaseReady,
	}
	expectExecInTx(mocker, 1, sqlNTInsert, dbtesting.AnyTime(), dbtesting.AnyArg(), "topology-a", dbtesting.AnyArg(), NetworkTopologiesRunAiSource,
		dbtesting.AnyArg(), ntTestTenantId, nil, models.NetworkTopologyPhaseReady, dbtesting.AnyArg(), dbtesting.AnyArg(), dbtesting.AnyArg(), dbtesting.AnyArg())

	created, err := networkTopologyDao.CreateNetworkTopology(ctx, topology)

	require.Nil(t, err)
	require.NotEqual(t, uuid.Nil, created.ID)
	require.Equal(t, "topology-a", created.Name)
}

func TestCreateNetworkTopology_Returns500WhenInsertFails(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	clusterUuid := uuid.New()
	networkTopologyDao := NewNetworkTopologyDao()
	topology := models.NetworkTopology{Name: "topology-a", ClusterID: clusterUuid, TenantID: ntTestTenantId}
	expectExecErrorInTx(mocker, sqlNTInsert)

	created, err := networkTopologyDao.CreateNetworkTopology(ctx, topology)

	require.Nil(t, created)
	require.NotNil(t, err)
	require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	require.Contains(t, err.Message, "Failed to create network topology <topology-a>")
}

func ntInsertArgs(name, source string) []any {
	return []any{dbtesting.AnyTime(), dbtesting.AnyArg(), name, dbtesting.AnyArg(), source, dbtesting.AnyArg(), ntTestTenantId,
		ntTestSubjectId, models.NetworkTopologyPhaseReady, dbtesting.AnyArg(), dbtesting.AnyArg(), dbtesting.AnyArg(), dbtesting.AnyArg()}
}
