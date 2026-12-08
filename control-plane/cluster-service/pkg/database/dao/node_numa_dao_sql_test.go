/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	dbtesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/testing"
)

var numaTestClusterID = uuid.MustParse("6ba7b810-9dad-11d1-80b4-00c04fd430c8")

const (
	numaTestTenantID = int32(7)

	sqlSelectNumaNodes       = "SELECT * FROM node_numa WHERE tenant_id = ? AND node_id = ? ORDER BY name ASC"
	sqlSelectNodesForNuma    = "SELECT id,name FROM node WHERE tenant_id = ? AND cluster_uuid = ? AND name IN "
	sqlNumaSavepoint         = "SAVEPOINT numa_nodes_sync"
	sqlNumaRollbackTo        = "ROLLBACK TO SAVEPOINT numa_nodes_sync"
	sqlUpsertNumaNodesInsert = "INSERT INTO node_numa (created_at,updated_at,id,tenant_id,cluster_id,node_id,name,total_cpu_cores,allocated_cpu_cores," +
		"total_cpu_memory_bytes,allocated_cpu_memory_bytes,total_gpus,allocated_gpus) VALUES "
	sqlUpsertNumaNodesConflict = " ON CONFLICT (node_id,name) DO UPDATE SET total_cpu_cores=excluded.total_cpu_cores,allocated_cpu_cores=excluded.allocated_cpu_cores," +
		"total_cpu_memory_bytes=excluded.total_cpu_memory_bytes,allocated_cpu_memory_bytes=excluded.allocated_cpu_memory_bytes," +
		"total_gpus=excluded.total_gpus,allocated_gpus=excluded.allocated_gpus,updated_at=excluded.updated_at"
	sqlNumaRowPlaceholders = "(?,?,?,?,?,?,?,?,?,?,?,?,?)"
	sqlDeleteAllNodeNuma   = "DELETE FROM node_numa WHERE tenant_id = ? AND cluster_id = ? AND node_id = ?"
	sqlDeleteStaleNuma     = sqlDeleteAllNodeNuma + " AND name NOT IN (?,?)"
	sqlDeleteMissingNuma   = "DELETE FROM node_numa WHERE tenant_id = ? AND cluster_id = ? AND node_id IN (SELECT id FROM node WHERE tenant_id = ? AND cluster_uuid = ?"
)

type numaNodeRow struct {
	ID   uuid.UUID
	Name string
}

func numaTestNode(name string) models.NodeNuma {
	return models.NodeNuma{Name: name, TotalCpuCores: 8, TotalCpuMemoryBytes: 1024, TotalGpus: 2}
}

func numaUpsertArgs(nodeID uuid.UUID, names ...string) []any {
	args := []any{}
	for _, name := range names {
		args = append(args, dbtesting.AnyTime(), dbtesting.AnyTime(), dbtesting.AnyArg(), numaTestTenantID, numaTestClusterID, nodeID, name, 8.0, 0.0, 1024, 0, 2, 0)
	}
	return args
}

func TestNodeNumaDaoGetNumaNodes_ReturnsNumaNodesOrderedByName(t *testing.T) {
	ctx := context.Background()
	nodeID := uuid.New()
	mocker := newSQLMock(t)
	numaDao := NewNodeNumaDao()
	mocker.ExpectQuery(sqlSelectNumaNodes, numaTestTenantID, nodeID).Returns([]numaNodeRow{{ID: uuid.New(), Name: "numa-0"}, {ID: uuid.New(), Name: "numa-1"}})

	numaNodes, err := numaDao.GetNumaNodes(ctx, numaTestTenantID, nodeID)

	require.Nil(t, err)
	require.Len(t, numaNodes, 2)
	require.Equal(t, "numa-0", numaNodes[0].Name)
}

func TestNodeNumaDaoGetNumaNodes_Returns500OnDBError(t *testing.T) {
	ctx := context.Background()
	nodeID := uuid.New()
	mocker := newSQLMock(t)
	numaDao := NewNodeNumaDao()
	mocker.ExpectQuery(sqlSelectNumaNodes, numaTestTenantID, nodeID).ReturnsError(errDB)

	numaNodes, err := numaDao.GetNumaNodes(ctx, numaTestTenantID, nodeID)

	require.Nil(t, numaNodes)
	require.Equal(t, http.StatusInternalServerError, int(err.Code))
}

func TestNodeNumaDaoSyncNumaNodes_UpsertsKeepingRowIDAndDeletesStale(t *testing.T) {
	ctx := context.Background()
	nodeID := uuid.New()
	mocker := newSQLMock(t)
	numaDao := NewNodeNumaDao()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectQuery(sqlSelectNodesForNuma+"(?)", numaTestTenantID, numaTestClusterID.String(), "node-1").Returns([]numaNodeRow{{ID: nodeID, Name: "node-1"}})
	mocker.ExpectExec(sqlNumaSavepoint).Returns(0)
	mocker.ExpectExec(sqlUpsertNumaNodesInsert+sqlNumaRowPlaceholders+","+sqlNumaRowPlaceholders+sqlUpsertNumaNodesConflict, numaUpsertArgs(nodeID, "numa-0", "numa-1")...).Returns(2)
	mocker.ExpectExec(sqlDeleteStaleNuma, numaTestTenantID, numaTestClusterID, nodeID, "numa-0", "numa-1").Returns(1)
	mocker.ExpectExec(sqlNumaSavepoint).Returns(0)
	tx.Commit()

	snapshots := []NodeNumaSnapshot{{NodeName: "node-1", NumaNodes: []models.NodeNuma{numaTestNode("numa-0"), numaTestNode("numa-1")}}}
	synced, failed, err := numaDao.SyncNumaNodes(ctx, snapshots, numaTestTenantID, numaTestClusterID, false, "", "")

	require.Nil(t, err)
	require.Equal(t, []string{"node-1"}, synced)
	require.Empty(t, failed)
}

func TestNodeNumaDaoSyncNumaNodes_ClearsNumaNodesOfEmptySnapshot(t *testing.T) {
	ctx := context.Background()
	nodeID := uuid.New()
	mocker := newSQLMock(t)
	numaDao := NewNodeNumaDao()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectQuery(sqlSelectNodesForNuma+"(?)", numaTestTenantID, numaTestClusterID.String(), "node-1").Returns([]numaNodeRow{{ID: nodeID, Name: "node-1"}})
	mocker.ExpectExec(sqlNumaSavepoint).Returns(0)
	mocker.ExpectExec(sqlDeleteAllNodeNuma, numaTestTenantID, numaTestClusterID, nodeID).Returns(2)
	mocker.ExpectExec(sqlNumaSavepoint).Returns(0)
	tx.Commit()

	snapshots := []NodeNumaSnapshot{{NodeName: "node-1"}}
	synced, failed, err := numaDao.SyncNumaNodes(ctx, snapshots, numaTestTenantID, numaTestClusterID, false, "", "")

	require.Nil(t, err)
	require.Equal(t, []string{"node-1"}, synced)
	require.Empty(t, failed)
}

func TestNodeNumaDaoSyncNumaNodes_ReportsUnknownNodeAsFailedAndSyncsOthers(t *testing.T) {
	ctx := context.Background()
	nodeID := uuid.New()
	mocker := newSQLMock(t)
	numaDao := NewNodeNumaDao()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectQuery(sqlSelectNodesForNuma+"(?,?)", numaTestTenantID, numaTestClusterID.String(), "missing", "node-1").
		Returns([]numaNodeRow{{ID: nodeID, Name: "node-1"}})
	mocker.ExpectExec(sqlNumaSavepoint).Returns(0)
	mocker.ExpectExec(sqlDeleteAllNodeNuma, numaTestTenantID, numaTestClusterID, nodeID).Returns(0)
	mocker.ExpectExec(sqlNumaSavepoint).Returns(0)
	tx.Commit()

	snapshots := []NodeNumaSnapshot{{NodeName: "missing"}, {NodeName: "node-1"}}
	synced, failed, err := numaDao.SyncNumaNodes(ctx, snapshots, numaTestTenantID, numaTestClusterID, false, "", "")

	require.Nil(t, err)
	require.Equal(t, []string{"node-1"}, synced)
	require.Equal(t, []string{"missing"}, failed)
}

func TestNodeNumaDaoSyncNumaNodes_RollsBackFailedNodeAndKeepsOtherSnapshot(t *testing.T) {
	ctx := context.Background()
	nodeID := uuid.New()
	mocker := newSQLMock(t)
	numaDao := NewNodeNumaDao()
	otherNodeID := uuid.New()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectQuery(sqlSelectNodesForNuma+"(?,?)", numaTestTenantID, numaTestClusterID.String(), "node-1", "node-2").
		Returns([]numaNodeRow{{ID: nodeID, Name: "node-1"}, {ID: otherNodeID, Name: "node-2"}})
	mocker.ExpectExec(sqlNumaSavepoint).Returns(0)
	mocker.ExpectExec(sqlUpsertNumaNodesInsert+sqlNumaRowPlaceholders+sqlUpsertNumaNodesConflict, numaUpsertArgs(nodeID, "numa-0")...).ReturnsError(errDB)
	mocker.ExpectExec(sqlNumaRollbackTo).Returns(0)
	mocker.ExpectExec(sqlDeleteAllNodeNuma, numaTestTenantID, numaTestClusterID, otherNodeID).Returns(0)
	mocker.ExpectExec(sqlNumaSavepoint).Returns(0)
	tx.Commit()

	snapshots := []NodeNumaSnapshot{{NodeName: "node-1", NumaNodes: []models.NodeNuma{numaTestNode("numa-0")}}, {NodeName: "node-2"}}
	synced, failed, err := numaDao.SyncNumaNodes(ctx, snapshots, numaTestTenantID, numaTestClusterID, false, "", "")

	require.Nil(t, err)
	require.Equal(t, []string{"node-2"}, synced)
	require.Equal(t, []string{"node-1"}, failed)
}

func assertNumaFullSyncDeletesMissing(t *testing.T, snapshots []NodeNumaSnapshot, from, to, query string, args ...any) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	numaDao := NewNodeNumaDao()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	if len(snapshots) > 0 {
		mocker.ExpectQuery(sqlSelectNodesForNuma+"(?)", numaTestTenantID, numaTestClusterID.String(), "node-1").Returns([]numaNodeRow{})
	}
	mocker.ExpectExec(sqlNumaSavepoint).Returns(0)
	mocker.ExpectExec(query, args...).Returns(3)
	tx.Commit()

	_, _, err := numaDao.SyncNumaNodes(ctx, snapshots, numaTestTenantID, numaTestClusterID, true, from, to)

	require.Nil(t, err)
}

func TestNodeNumaDaoSyncNumaNodes_FullSyncDeletesMissingWithNoSnapshotsAndNoRange(t *testing.T) {
	assertNumaFullSyncDeletesMissing(t, []NodeNumaSnapshot{}, "", "", sqlDeleteMissingNuma+")",
		numaTestTenantID, numaTestClusterID, numaTestTenantID, numaTestClusterID.String())
}

func TestNodeNumaDaoSyncNumaNodes_FullSyncDeletesMissingWithSnapshotsInRange(t *testing.T) {
	assertNumaFullSyncDeletesMissing(t, []NodeNumaSnapshot{{NodeName: "node-1"}}, "a", "z", sqlDeleteMissingNuma+" AND name >= ? AND name <= ? AND name NOT IN (?))",
		numaTestTenantID, numaTestClusterID, numaTestTenantID, numaTestClusterID.String(), "a", "z", "node-1")
}

func TestNodeNumaDaoSyncNumaNodes_Returns500AndRollsBackWhenNodeLookupFails(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	numaDao := NewNodeNumaDao()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectQuery(sqlSelectNodesForNuma+"(?)", numaTestTenantID, numaTestClusterID.String(), "node-1").ReturnsError(errDB)
	tx.Rollback()

	_, _, err := numaDao.SyncNumaNodes(ctx, []NodeNumaSnapshot{{NodeName: "node-1"}}, numaTestTenantID, numaTestClusterID, false, "", "")

	require.Equal(t, http.StatusInternalServerError, int(err.Code))
}

func TestNodeNumaDaoSyncNumaNodes_Returns500AndRollsBackWhenDeletingMissingFails(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	numaDao := NewNodeNumaDao()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlNumaSavepoint).Returns(0)
	mocker.ExpectExec(sqlDeleteMissingNuma + ")").ReturnsError(errDB)
	tx.Rollback()

	_, _, err := numaDao.SyncNumaNodes(ctx, []NodeNumaSnapshot{}, numaTestTenantID, numaTestClusterID, true, "", "")

	require.Equal(t, http.StatusInternalServerError, int(err.Code))
}
