/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"context"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	cacheTesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2/testing"
	dbtesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/testing"
	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const (
	sqlClusterConfigSelectForShare = `SELECT * FROM cluster_configs WHERE (cluster_configs.cluster_id = ? AND cluster_configs.tenant_id = ?) AND ` +
		`cluster_configs.deleted_at IS NULL AND cluster_configs.id = ? ORDER BY cluster_configs.id LIMIT ? FOR SHARE`
	sqlClusterConfigSelect     = `SELECT * FROM cluster_configs WHERE (cluster_configs.cluster_id = ? AND cluster_configs.tenant_id = ?) AND cluster_configs.deleted_at IS NULL LIMIT ?`
	sqlClusterConfigInsert     = `INSERT INTO cluster_configs (created_at,updated_at,deleted_at,id,cluster_id,tenant_id,config,status) VALUES (?,?,?,?,?,?,?,?)`
	sqlClusterConfigSoftDelete = `UPDATE cluster_configs SET deleted_at=? WHERE (cluster_configs.cluster_id = ? AND cluster_configs.tenant_id = ?) AND cluster_configs.deleted_at IS NULL`
	clusterConfigTestTenantId  = int32(7)
)

func TestClusterConfigDaoSetClusterConfigStatus_LookupFailureRollsBackAndInvalidatesCluster(t *testing.T) {
	mocker := newSQLMock(t)
	cacheMock := newClustersCacheMock(t)
	clusterId := uuid.New()
	expectClusterConfigClusterInvalidated(cacheMock, clusterId)
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectQuery(sqlClusterConfigSelectForShare, clusterId, clusterConfigTestTenantId, clusterId, 1).ReturnsError(errDB)
	tx.Rollback()
	clusterConfigDao := NewClusterConfigDao()

	_, err := clusterConfigDao.SetClusterConfigStatus(context.Background(), clusterConfigTestTenantId, clusterId.String(), &models.ClusterConfigStatus{})

	require.ErrorIs(t, err, errDB)
}

func TestClusterConfigDaoGetClusterConfigByClusterId_ReturnsStoredConfig(t *testing.T) {
	mocker := newSQLMock(t)
	clusterId := uuid.New()
	mocker.ExpectQuery(sqlClusterConfigSelect, clusterId, clusterConfigTestTenantId, 1).Returns([]models.ClusterConfig{newClusterConfigRow(clusterId)})
	clusterConfigDao := NewClusterConfigDao()

	got, err := clusterConfigDao.GetClusterConfigByClusterId(context.Background(), clusterConfigTestTenantId, clusterId.String())

	require.NoError(t, err)
	require.Equal(t, clusterId, got.ClusterID)
}

func TestClusterConfigDaoGetClusterConfigByClusterId_CreatesDefaultConfigWhenNoneExists(t *testing.T) {
	mocker := newSQLMock(t)
	clusterId := uuid.New()
	mocker.ExpectQuery(sqlClusterConfigSelect, clusterId, clusterConfigTestTenantId, 1).Returns([]models.ClusterConfig{})
	expectExecInTx(mocker, 1, sqlClusterConfigInsert, dbtesting.AnyTime(), dbtesting.AnyTime(), nil, clusterId, clusterId, clusterConfigTestTenantId, dbtesting.AnyArg(), dbtesting.AnyArg())
	clusterConfigDao := NewClusterConfigDao()

	got, err := clusterConfigDao.GetClusterConfigByClusterId(context.Background(), clusterConfigTestTenantId, clusterId.String())

	require.NoError(t, err)
	require.Equal(t, clusterId, got.ClusterID)
	require.Equal(t, clusterConfigTestTenantId, got.TenantID)
}

func TestClusterConfigDaoGetClusterConfigByClusterId_RejectsInvalidClusterIdWithoutQuery(t *testing.T) {
	newSQLMock(t)
	clusterConfigDao := NewClusterConfigDao()

	_, err := clusterConfigDao.GetClusterConfigByClusterId(context.Background(), clusterConfigTestTenantId, "not-a-uuid")

	require.Error(t, err)
}

func TestClusterConfigDaoDeleteClusterConfig_SoftDeletesBySettingDeletedAt(t *testing.T) {
	mocker := newSQLMock(t)
	clusterId := uuid.New()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlClusterConfigSoftDelete, dbtesting.AnyTime(), clusterId, clusterConfigTestTenantId).Returns(1)
	tx.Commit()
	clusterConfigDao := NewClusterConfigDao()

	require.NoError(t, clusterConfigDao.DeleteClusterConfig(context.Background(), clusterConfigTestTenantId, clusterId.String()))
}

func TestClusterConfigDaoDeleteClusterConfig_DbFailureRollsBack(t *testing.T) {
	mocker := newSQLMock(t)
	clusterId := uuid.New()
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(sqlClusterConfigSoftDelete, dbtesting.AnyTime(), clusterId, clusterConfigTestTenantId).ReturnsError(errDB)
	tx.Rollback()
	clusterConfigDao := NewClusterConfigDao()

	require.ErrorIs(t, clusterConfigDao.DeleteClusterConfig(context.Background(), clusterConfigTestTenantId, clusterId.String()), errDB)
}

func newClusterConfigRow(clusterId uuid.UUID) models.ClusterConfig {
	return models.ClusterConfig{ID: clusterId, ClusterID: clusterId, TenantID: clusterConfigTestTenantId}
}

func expectClusterConfigClusterInvalidated(cacheMock *cacheTesting.MockCacher, clusterId uuid.UUID) {
	cacheMock.On("Del", mock.Anything, cacheTesting.KeyFromType[models.Cluster](), clusterCacheKey(clusterConfigTestTenantId, clusterId.String())).Return(nil).Once()
}
