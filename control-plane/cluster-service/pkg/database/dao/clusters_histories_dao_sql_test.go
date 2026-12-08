/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"context"
	"fmt"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	cacheTesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2/testing"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	dbtesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/testing"
	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const (
	sqlHistoriesByIds       = `SELECT * FROM cluster_histories WHERE cluster_id::text in (?) AND tenant_id = ? AND cluster_histories.deleted_at IS NULL`
	sqlHistoriesByTwoIds    = `SELECT * FROM cluster_histories WHERE cluster_id::text in (?,?) AND tenant_id = ? AND cluster_histories.deleted_at IS NULL`
	sqlHistoriesByIdsMgmt   = `SELECT * FROM cluster_histories WHERE cluster_id::text in (?) AND cluster_histories.deleted_at IS NULL`
	sqlHistoryInsert        = `INSERT INTO cluster_histories (created_at,updated_at,deleted_at,tenant_id,cluster_id,version,update_timestamp) VALUES (?,?,?,?,?,?,?) RETURNING id`
	historiesTestTenantId   = int32(12345)
	historiesTestOldVersion = "2.11"
	historiesTestNewVersion = "2.12"
)

type historyIdRow struct {
	ID uint
}

func historiesCacheKey(tenantId int32, clusterId string) string {
	return fmt.Sprintf("%d-clusters-histories-%s", tenantId, clusterId)
}

func expectHistoryInsert(mocker dbtesting.Mocker, cluster *models.Cluster) {
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectQuery(sqlHistoryInsert, dbtesting.AnyTime(), dbtesting.AnyTime(), nil, cluster.TenantId, cluster.ID, cluster.Version, dbtesting.AnyTime()).
		Returns([]historyIdRow{{ID: 1}})
	tx.Commit()
}

func newHistory(clusterId uuid.UUID, version string) models.ClusterHistory {
	return models.ClusterHistory{ClusterID: clusterId, TenantId: historiesTestTenantId, Version: version}
}

func historiesMgmtCtx() context.Context {
	return context.WithValue(context.Background(), runaictx.CfIsManagementTenant, "true")
}

func TestClustersHistoriesDaoGetClustersHistoriesByIds_ReadsTenantHistoriesFromDb(t *testing.T) {
	mocker := newSQLMock(t)
	clusterId := uuid.New()
	rows := []models.ClusterHistory{newHistory(clusterId, historiesTestOldVersion), newHistory(clusterId, historiesTestNewVersion)}
	mocker.ExpectQuery(sqlHistoriesByIds, clusterId.String(), historiesTestTenantId).Returns(rows)
	historiesDao := NewClustersHistoriesDao()

	got, err := historiesDao.GetClustersHistoriesByIds(context.Background(), historiesTestTenantId, []string{clusterId.String()})

	require.NoError(t, err)
	require.Len(t, got, 2)
	require.Equal(t, clusterId, got[0].ClusterID)
	require.Equal(t, historiesTestOldVersion, got[0].Version)
	require.Equal(t, historiesTestNewVersion, got[1].Version)
}

func TestClustersHistoriesDaoGetClustersHistoriesByIds_ManagementTenantDropsTenantFilter(t *testing.T) {
	mocker := newSQLMock(t)
	clusterId := uuid.New()
	mocker.ExpectQuery(sqlHistoriesByIdsMgmt, clusterId.String()).Returns([]models.ClusterHistory{newHistory(clusterId, historiesTestOldVersion)})
	historiesDao := NewClustersHistoriesDao()

	got, err := historiesDao.GetClustersHistoriesByIds(historiesMgmtCtx(), historiesTestTenantId, []string{clusterId.String()})

	require.NoError(t, err)
	require.Len(t, got, 1)
}

func TestClustersHistoriesDaoGetClustersHistoriesByIds_ServedFromCacheWhenAllClustersCached(t *testing.T) {
	newSQLMock(t)
	cacheMock := newClustersCacheMock(t)
	clusterId := uuid.New()
	cached := models.ClusterHistories{newHistory(clusterId, historiesTestOldVersion)}
	cacheMock.On("Get", mock.Anything, cacheTesting.KeyFromType[models.ClusterHistories](), historiesCacheKey(historiesTestTenantId, clusterId.String())).Return(&cached, nil).Once()
	historiesDao := NewClustersHistoriesDao()

	got, err := historiesDao.GetClustersHistoriesByIds(context.Background(), historiesTestTenantId, []string{clusterId.String()})

	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, historiesTestOldVersion, got[0].Version)
}

func TestClustersHistoriesDaoGetClustersHistoriesByIds_ReadsDbAndFillsCacheWhenClusterMissing(t *testing.T) {
	mocker := newSQLMock(t)
	cacheMock := newClustersCacheMock(t)
	cachedId, missingId := uuid.New(), uuid.New()
	cached := models.ClusterHistories{newHistory(cachedId, historiesTestOldVersion)}
	historiesType := cacheTesting.KeyFromType[models.ClusterHistories]()
	cacheMock.On("Get", mock.Anything, historiesType, historiesCacheKey(historiesTestTenantId, cachedId.String())).Return(&cached, nil).Once()
	cacheMock.On("Get", mock.Anything, historiesType, historiesCacheKey(historiesTestTenantId, missingId.String())).Return(nil, nil).Once()
	cacheMock.On("Set", mock.Anything, historiesType, historiesCacheKey(historiesTestTenantId, cachedId.String()), mock.Anything).Return(nil).Once()
	cacheMock.On("Set", mock.Anything, historiesType, historiesCacheKey(historiesTestTenantId, missingId.String()), mock.Anything).Return(nil).Once()
	rows := []models.ClusterHistory{newHistory(cachedId, historiesTestOldVersion), newHistory(missingId, historiesTestNewVersion)}
	mocker.ExpectQuery(sqlHistoriesByTwoIds, cachedId.String(), missingId.String(), historiesTestTenantId).Returns(rows)
	historiesDao := NewClustersHistoriesDao()

	got, err := historiesDao.GetClustersHistoriesByIds(context.Background(), historiesTestTenantId, []string{cachedId.String(), missingId.String()})

	require.NoError(t, err)
	require.Len(t, got, 2)
}

func TestClustersHistoriesDaoGetClustersHistoriesByIds_DbFailureIsReturned(t *testing.T) {
	mocker := newSQLMock(t)
	clusterId := uuid.New()
	mocker.ExpectQuery(sqlHistoriesByIds, clusterId.String(), historiesTestTenantId).ReturnsError(errDB)
	historiesDao := NewClustersHistoriesDao()

	_, err := historiesDao.GetClustersHistoriesByIds(context.Background(), historiesTestTenantId, []string{clusterId.String()})

	require.ErrorIs(t, err, errDB)
}

func TestClustersHistoriesDaoInsertClusterHistory_InsertsFirstHistory(t *testing.T) {
	mocker := newSQLMock(t)
	cluster := &models.Cluster{ID: uuid.New(), TenantId: historiesTestTenantId, Version: historiesTestOldVersion}
	mocker.ExpectQuery(sqlHistoriesByIds, cluster.ID.String(), historiesTestTenantId).Returns([]models.ClusterHistory{})
	expectHistoryInsert(mocker, cluster)
	historiesDao := NewClustersHistoriesDao()

	require.NoError(t, historiesDao.InsertClusterHistory(context.Background(), cluster))
}

func TestClustersHistoriesDaoInsertClusterHistory_InsertsNewHistoryWhenVersionChanges(t *testing.T) {
	mocker := newSQLMock(t)
	cluster := &models.Cluster{ID: uuid.New(), TenantId: historiesTestTenantId, Version: historiesTestNewVersion}
	mocker.ExpectQuery(sqlHistoriesByIds, cluster.ID.String(), historiesTestTenantId).Returns([]models.ClusterHistory{newHistory(cluster.ID, historiesTestOldVersion)})
	expectHistoryInsert(mocker, cluster)
	historiesDao := NewClustersHistoriesDao()

	require.NoError(t, historiesDao.InsertClusterHistory(context.Background(), cluster))
}

func TestClustersHistoriesDaoInsertClusterHistory_SkipsInsertWhenVersionAlreadyRecorded(t *testing.T) {
	mocker := newSQLMock(t)
	cluster := &models.Cluster{ID: uuid.New(), TenantId: historiesTestTenantId, Version: historiesTestOldVersion}
	mocker.ExpectQuery(sqlHistoriesByIds, cluster.ID.String(), historiesTestTenantId).Returns([]models.ClusterHistory{newHistory(cluster.ID, historiesTestOldVersion)})
	historiesDao := NewClustersHistoriesDao()

	require.NoError(t, historiesDao.InsertClusterHistory(context.Background(), cluster))
}

func TestClustersHistoriesDaoInsertClusterHistory_RejectsEmptyVersionWithoutQuery(t *testing.T) {
	newSQLMock(t)
	cluster := &models.Cluster{ID: uuid.New(), TenantId: historiesTestTenantId}
	historiesDao := NewClustersHistoriesDao()

	require.EqualError(t, historiesDao.InsertClusterHistory(context.Background(), cluster), "not saved history, empty version")
}

func TestClustersHistoriesDaoInsertClusterHistory_AppendsNewHistoryToCache(t *testing.T) {
	mocker := newSQLMock(t)
	cacheMock := newClustersCacheMock(t)
	cluster := &models.Cluster{ID: uuid.New(), TenantId: historiesTestTenantId, Version: historiesTestNewVersion}
	key := historiesCacheKey(historiesTestTenantId, cluster.ID.String())
	historiesType := cacheTesting.KeyFromType[models.ClusterHistories]()
	cached := models.ClusterHistories{newHistory(cluster.ID, historiesTestOldVersion)}
	cacheMock.On("Get", mock.Anything, historiesType, key).Return(&cached, nil).Twice()
	cacheMock.On("Set", mock.Anything, historiesType, key, mock.MatchedBy(func(h models.ClusterHistories) bool {
		return len(h) == 2 && h[0].Version == historiesTestOldVersion && h[1].Version == historiesTestNewVersion
	})).Return(nil).Once()
	expectHistoryInsert(mocker, cluster)
	historiesDao := NewClustersHistoriesDao()

	require.NoError(t, historiesDao.InsertClusterHistory(context.Background(), cluster))
}

func TestClustersHistoriesDaoInsertClusterHistory_InsertFailureIsReturned(t *testing.T) {
	mocker := newSQLMock(t)
	cluster := &models.Cluster{ID: uuid.New(), TenantId: historiesTestTenantId, Version: historiesTestOldVersion}
	mocker.ExpectQuery(sqlHistoriesByIds, cluster.ID.String(), historiesTestTenantId).Returns([]models.ClusterHistory{})
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectQuery(sqlHistoryInsert, dbtesting.AnyTime(), dbtesting.AnyTime(), nil, cluster.TenantId, cluster.ID, cluster.Version, dbtesting.AnyTime()).ReturnsError(errDB)
	tx.Rollback()
	historiesDao := NewClustersHistoriesDao()

	require.ErrorIs(t, historiesDao.InsertClusterHistory(context.Background(), cluster), errDB)
}

func TestClustersHistoriesDaoInsertClusterHistory_LookupFailureReturnedWithoutInsert(t *testing.T) {
	mocker := newSQLMock(t)
	cluster := &models.Cluster{ID: uuid.New(), TenantId: historiesTestTenantId, Version: historiesTestOldVersion}
	mocker.ExpectQuery(sqlHistoriesByIds, cluster.ID.String(), historiesTestTenantId).ReturnsError(errDB)
	historiesDao := NewClustersHistoriesDao()

	require.ErrorIs(t, historiesDao.InsertClusterHistory(context.Background(), cluster), errDB)
}
