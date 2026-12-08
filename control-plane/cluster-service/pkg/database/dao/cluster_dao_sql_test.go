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
	"time"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	ext_api "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	cacheTesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2/testing"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	dbtesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/testing"
	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const (
	sqlClusterByIdFull         = `SELECT * FROM clusters WHERE id = ? AND tenant_id = ? AND clusters.deleted_at IS NULL ORDER BY clusters.id LIMIT ?`
	sqlClusterByIdFullMgmt     = `SELECT * FROM clusters WHERE id = ? AND clusters.deleted_at IS NULL ORDER BY clusters.id LIMIT ?`
	sqlClusterByIdMetadata     = `SELECT id,name,tenant_id,created_at,version,delete_requested_at FROM clusters WHERE id = ? AND tenant_id = ? AND clusters.deleted_at IS NULL ORDER BY clusters.id LIMIT ?`
	sqlClustersFull            = `SELECT * FROM clusters WHERE tenant_id = ? AND ((false OR tenant_id IN ( '7'))) AND delete_requested_at IS NULL AND clusters.deleted_at IS NULL`
	sqlClustersFullMgmt        = `SELECT * FROM clusters WHERE ((false OR tenant_id IN ( '7'))) AND delete_requested_at IS NULL AND clusters.deleted_at IS NULL`
	sqlClustersFullDeleted     = `SELECT * FROM clusters WHERE tenant_id = ? AND ((false OR tenant_id IN ( '7'))) AND delete_requested_at IS NULL`
	sqlClustersFullTenantsIn   = `SELECT * FROM clusters WHERE tenant_id = ? AND ((false OR tenant_id IN ( '7'))) AND tenant_id IN (?,?) AND clusters.deleted_at IS NULL`
	sqlClustersFullNameFilter  = `SELECT * FROM clusters WHERE tenant_id = ? AND ((false OR tenant_id IN ( '7'))) AND delete_requested_at IS NULL AND name = ? AND clusters.deleted_at IS NULL`
	sqlClustersFullPaged       = `SELECT * FROM clusters WHERE tenant_id = ? AND ((false OR tenant_id IN ( '7'))) AND delete_requested_at IS NULL AND clusters.deleted_at IS NULL ORDER BY id DESC LIMIT ? OFFSET ?`
	sqlClustersMetadataAll     = `SELECT id,name,tenant_id,created_at,version,delete_requested_at FROM clusters WHERE tenant_id = ? AND ((false OR tenant_id IN ( '7'))) AND clusters.deleted_at IS NULL`
	sqlClusterSoftDelete       = `UPDATE clusters SET deleted_at=? WHERE id = ? AND tenant_id = ? AND clusters.deleted_at IS NULL`
	sqlClusterHardDeleteTenant = `DELETE FROM clusters WHERE tenant_id = ?`
	sqlClusterUpdateLiveness   = `UPDATE clusters SET last_liveness=? WHERE tenant_id = ? AND id = ?`
	sqlClustersNoDefaultNp     = `SELECT clusters.created_at,clusters.updated_at,clusters.id,clusters.name,clusters.tenant_id,clusters.domain,clusters.deleted_at,` +
		`clusters.last_liveness,clusters.status,clusters.version,clusters.delete_requested_at FROM clusters ` +
		`left join nodepools ON clusters.id = nodepools.cluster_id AND nodepools.is_default AND nodepools.deleted_at IS NULL ` +
		`WHERE clusters.tenant_id IN (?,?) AND clusters.deleted_at IS NULL AND nodepools.id IS NULL AND clusters.deleted_at IS NULL`
	sqlTenantsWithClusters = `SELECT DISTINCT tenant_id FROM clusters WHERE deleted_at IS NULL`
	clusterTestTenantId    = int32(7)
)

type clusterTenantIdRow struct {
	TenantId string
}

func newClusterRow(tenantId int32, version string) models.Cluster {
	return models.Cluster{
		ID:       uuid.New(),
		Name:     "cluster-" + version,
		TenantId: tenantId,
		Domain:   "https://cluster.example.com",
		Version:  version,
	}
}

func clusterCacheKey(tenantId int32, clusterId string) string {
	return fmt.Sprintf("%d-clusters-%s", tenantId, clusterId)
}

func clusterTestScopes() openapi.PermittedScopes {
	return openapi.PermittedScopes{Tenants: []string{"7"}}
}

func clusterTestMgmtCtx() context.Context {
	return context.WithValue(context.Background(), runaictx.CfIsManagementTenant, "true")
}

func TestClusterDaoGetClusterByIdAndTenantId_FullVerbosityReadsTenantCluster(t *testing.T) {
	mocker := newSQLMock(t)
	row := newClusterRow(clusterTestTenantId, "2.20")
	mocker.ExpectQuery(sqlClusterByIdFull, row.ID.String(), clusterTestTenantId, 1).Returns([]models.Cluster{row})
	clusterDao := NewClusterDao()

	got, err := clusterDao.GetClusterByIdAndTenantId(context.Background(), row.ID.String(), clusterTestTenantId, ext_api.VerbosityFull)

	require.Nil(t, err)
	require.Equal(t, row.ID, got.ID)
	require.Equal(t, "2.20", got.Version)
}

func TestClusterDaoGetClusterByIdAndTenantId_ManagementTenantDropsTenantFilter(t *testing.T) {
	mocker := newSQLMock(t)
	row := newClusterRow(clusterTestTenantId, "2.20")
	mocker.ExpectQuery(sqlClusterByIdFullMgmt, row.ID.String(), 1).Returns([]models.Cluster{row})
	clusterDao := NewClusterDao()

	got, err := clusterDao.GetClusterByIdAndTenantId(clusterTestMgmtCtx(), row.ID.String(), clusterTestTenantId, ext_api.VerbosityFull)

	require.Nil(t, err)
	require.Equal(t, row.ID, got.ID)
}

func TestClusterDaoGetClusterByIdAndTenantId_MetadataVerbositySelectsBasicFieldsWithoutCache(t *testing.T) {
	mocker := newSQLMock(t)
	row := newClusterRow(clusterTestTenantId, "2.20")
	mocker.ExpectQuery(sqlClusterByIdMetadata, row.ID.String(), clusterTestTenantId, 1).Returns([]models.Cluster{row})
	clusterDao := NewClusterDao()

	got, err := clusterDao.GetClusterByIdAndTenantId(context.Background(), row.ID.String(), clusterTestTenantId, ext_api.VerbosityMetadata)

	require.Nil(t, err)
	require.Equal(t, row.ID, got.ID)
}

func TestClusterDaoGetClusterByIdAndTenantId_MetadataVerbosityServedFromCache(t *testing.T) {
	newSQLMock(t)
	cacheMock := newClustersCacheMock(t)
	row := newClusterRow(clusterTestTenantId, "2.20")
	cacheMock.On("Get", mock.Anything, cacheTesting.KeyFromType[models.Cluster](), clusterCacheKey(clusterTestTenantId, row.ID.String())).Return(&row, nil).Once()
	clusterDao := NewClusterDao()

	got, err := clusterDao.GetClusterByIdAndTenantId(context.Background(), row.ID.String(), clusterTestTenantId, ext_api.VerbosityMetadata)

	require.Nil(t, err)
	require.Equal(t, row.ID, got.ID)
}

func TestClusterDaoGetClusterByIdAndTenantId_MetadataVerbosityFillsCacheOnMiss(t *testing.T) {
	mocker := newSQLMock(t)
	cacheMock := newClustersCacheMock(t)
	row := newClusterRow(clusterTestTenantId, "2.20")
	key := clusterCacheKey(clusterTestTenantId, row.ID.String())
	cacheMock.On("Get", mock.Anything, cacheTesting.KeyFromType[models.Cluster](), key).Return(nil, nil).Once()
	cacheMock.On("Set", mock.Anything, cacheTesting.KeyFromType[models.Cluster](), key, mock.Anything).Return(nil).Once()
	mocker.ExpectQuery(sqlClusterByIdMetadata, row.ID.String(), clusterTestTenantId, 1).Returns([]models.Cluster{row})
	clusterDao := NewClusterDao()

	got, err := clusterDao.GetClusterByIdAndTenantId(context.Background(), row.ID.String(), clusterTestTenantId, ext_api.VerbosityMetadata)

	require.Nil(t, err)
	require.Equal(t, row.ID, got.ID)
}

func TestClusterDaoGetClusterByIdAndTenantId_DbFailureIs500(t *testing.T) {
	mocker := newSQLMock(t)
	clusterId := uuid.NewString()
	mocker.ExpectQuery(sqlClusterByIdFull, clusterId, clusterTestTenantId, 1).ReturnsError(errDB)
	clusterDao := NewClusterDao()

	_, err := clusterDao.GetClusterByIdAndTenantId(context.Background(), clusterId, clusterTestTenantId, ext_api.VerbosityFull)

	require.NotNil(t, err)
	require.Equal(t, http.StatusInternalServerError, int(err.Code))
}

func TestClusterDaoGetClusters_FullVerbosityFiltersByTenantScopesAndDeleteRequest(t *testing.T) {
	mocker := newSQLMock(t)
	rows := []models.Cluster{newClusterRow(clusterTestTenantId, "2.20"), newClusterRow(clusterTestTenantId, "2.21")}
	mocker.ExpectQuery(sqlClustersFull, clusterTestTenantId).Returns(rows)
	clusterDao := NewClusterDao()

	got, err := clusterDao.GetClusters(context.Background(), clusterTestTenantId, ext_api.VerbosityFull, clusterTestScopes(), nil, false, false, 0, 0, nil)

	require.Nil(t, err)
	require.Len(t, *got, 2)
}

func TestClusterDaoGetClusters_ManagementTenantDropsTenantFilter(t *testing.T) {
	mocker := newSQLMock(t)
	mocker.ExpectQuery(sqlClustersFullMgmt).Returns([]models.Cluster{newClusterRow(8, "2.20")})
	clusterDao := NewClusterDao()

	got, err := clusterDao.GetClusters(clusterTestMgmtCtx(), clusterTestTenantId, ext_api.VerbosityFull, clusterTestScopes(), nil, false, false, 0, 0, nil)

	require.Nil(t, err)
	require.Len(t, *got, 1)
}

func TestClusterDaoGetClusters_IncludeDeletedReadsSoftDeletedRows(t *testing.T) {
	mocker := newSQLMock(t)
	mocker.ExpectQuery(sqlClustersFullDeleted, clusterTestTenantId).Returns([]models.Cluster{})
	clusterDao := NewClusterDao()

	_, err := clusterDao.GetClusters(context.Background(), clusterTestTenantId, ext_api.VerbosityFull, clusterTestScopes(), nil, false, true, 0, 0, nil)

	require.Nil(t, err)
}

func TestClusterDaoGetClusters_IncludeRequestedForDeleteAndTenantIdsFilter(t *testing.T) {
	mocker := newSQLMock(t)
	mocker.ExpectQuery(sqlClustersFullTenantsIn, clusterTestTenantId, "7", "8").Returns([]models.Cluster{})
	clusterDao := NewClusterDao()

	_, err := clusterDao.GetClusters(context.Background(), clusterTestTenantId, ext_api.VerbosityFull, clusterTestScopes(), []string{"7", "8"}, true, false, 0, 0, nil)

	require.Nil(t, err)
}

func TestClusterDaoGetClusters_FiltersByName(t *testing.T) {
	mocker := newSQLMock(t)
	row := newClusterRow(clusterTestTenantId, "2.20")
	mocker.ExpectQuery(sqlClustersFullNameFilter, clusterTestTenantId, row.Name).Returns([]models.Cluster{row})
	clusterDao := NewClusterDao()
	filters, parseErr := models.ClusterMinimalQueryParser.Filters([]string{"name==" + row.Name})
	require.NoError(t, parseErr)

	got, err := clusterDao.GetClusters(context.Background(), clusterTestTenantId, ext_api.VerbosityFull, clusterTestScopes(), nil, false, false, 0, 0, filters)

	require.Nil(t, err)
	require.Len(t, *got, 1)
	require.Equal(t, row.Name, (*got)[0].Name)
}

func TestClusterDaoGetClusters_PagesWithLimitAndOffsetOrderedById(t *testing.T) {
	mocker := newSQLMock(t)
	mocker.ExpectQuery(sqlClustersFullPaged, clusterTestTenantId, 10, 20).Returns([]models.Cluster{})
	clusterDao := NewClusterDao()

	_, err := clusterDao.GetClusters(context.Background(), clusterTestTenantId, ext_api.VerbosityFull, clusterTestScopes(), nil, false, false, 20, 10, nil)

	require.Nil(t, err)
}

func TestClusterDaoGetClusters_MetadataVerbosityWithIncludeDeletedRejected(t *testing.T) {
	newSQLMock(t)
	clusterDao := NewClusterDao()

	_, err := clusterDao.GetClusters(context.Background(), clusterTestTenantId, ext_api.VerbosityMetadata, clusterTestScopes(), nil, true, true, 0, 0, nil)

	require.NotNil(t, err)
	require.Equal(t, http.StatusInternalServerError, int(err.Code))
}

func TestClusterDaoGetClusters_DbFailureIs500(t *testing.T) {
	mocker := newSQLMock(t)
	mocker.ExpectQuery(sqlClustersFull, clusterTestTenantId).ReturnsError(errDB)
	clusterDao := NewClusterDao()

	_, err := clusterDao.GetClusters(context.Background(), clusterTestTenantId, ext_api.VerbosityFull, clusterTestScopes(), nil, false, false, 0, 0, nil)

	require.NotNil(t, err)
	require.Equal(t, http.StatusInternalServerError, int(err.Code))
}

func TestClusterDaoDeleteCluster_SoftDeletesBySettingDeletedAt(t *testing.T) {
	mocker := newSQLMock(t)
	clusterId := uuid.NewString()
	expectExecInTx(mocker, 1, sqlClusterSoftDelete, dbtesting.AnyTime(), clusterId, clusterTestTenantId)
	clusterDao := NewClusterDao()

	require.Nil(t, clusterDao.DeleteCluster(context.Background(), clusterId, clusterTestTenantId))
}

func TestClusterDaoDeleteCluster_DbFailureIs500(t *testing.T) {
	mocker := newSQLMock(t)
	clusterId := uuid.NewString()
	expectExecErrorInTx(mocker, sqlClusterSoftDelete, dbtesting.AnyTime(), clusterId, clusterTestTenantId)
	clusterDao := NewClusterDao()

	err := clusterDao.DeleteCluster(context.Background(), clusterId, clusterTestTenantId)

	require.NotNil(t, err)
	require.Equal(t, http.StatusInternalServerError, int(err.Code))
}

func TestClusterDaoHardDeleteAllTenantClusters_RemovesAllClustersWithUnscopedDelete(t *testing.T) {
	mocker := newSQLMock(t)
	rows := []models.Cluster{newClusterRow(clusterTestTenantId, "2.20"), newClusterRow(clusterTestTenantId, "2.21")}
	mocker.ExpectQuery(sqlClustersMetadataAll, clusterTestTenantId).Returns(rows)
	expectExecInTx(mocker, 3, sqlClusterHardDeleteTenant, clusterTestTenantId)
	clusterDao := NewClusterDao()

	require.NoError(t, clusterDao.HardDeleteAllTenantClusters(context.Background(), clusterTestTenantId))
}

func TestClusterDaoHardDeleteAllTenantClusters_InvalidatesTenantListAndEveryClusterInCache(t *testing.T) {
	mocker := newSQLMock(t)
	cacheMock := newClustersCacheMock(t)
	rows := []models.Cluster{newClusterRow(clusterTestTenantId, "2.20"), newClusterRow(clusterTestTenantId, "2.21")}
	allKey := clusterCacheKey(clusterTestTenantId, "all")
	cacheMock.On("Get", mock.Anything, cacheTesting.KeyFromType[[]models.Cluster](), allKey).Return(nil, nil).Once()
	cacheMock.On("Set", mock.Anything, cacheTesting.KeyFromType[[]models.Cluster](), allKey, mock.Anything).Return(nil).Once()
	cacheMock.On("Del", mock.Anything, cacheTesting.KeyFromType[[]models.Cluster](), allKey).Return(nil).Once()
	for _, row := range rows {
		cacheMock.On("Del", mock.Anything, cacheTesting.KeyFromType[models.Cluster](), clusterCacheKey(clusterTestTenantId, row.ID.String())).Return(nil).Once()
	}
	mocker.ExpectQuery(sqlClustersMetadataAll, clusterTestTenantId).Returns(rows)
	expectExecInTx(mocker, 2, sqlClusterHardDeleteTenant, clusterTestTenantId)
	clusterDao := NewClusterDao()

	require.NoError(t, clusterDao.HardDeleteAllTenantClusters(context.Background(), clusterTestTenantId))
}

func TestClusterDaoHardDeleteAllTenantClusters_SucceedsForTenantWithoutClusters(t *testing.T) {
	mocker := newSQLMock(t)
	mocker.ExpectQuery(sqlClustersMetadataAll, clusterTestTenantId).Returns([]models.Cluster{})
	expectExecInTx(mocker, 0, sqlClusterHardDeleteTenant, clusterTestTenantId)
	clusterDao := NewClusterDao()

	require.NoError(t, clusterDao.HardDeleteAllTenantClusters(context.Background(), clusterTestTenantId))
}

func TestClusterDaoHardDeleteAllTenantClusters_LoadFailureStopsBeforeDelete(t *testing.T) {
	mocker := newSQLMock(t)
	mocker.ExpectQuery(sqlClustersMetadataAll, clusterTestTenantId).ReturnsError(errDB)
	clusterDao := NewClusterDao()

	require.Error(t, clusterDao.HardDeleteAllTenantClusters(context.Background(), clusterTestTenantId))
}

func TestClusterDaoHardDeleteAllTenantClusters_DeleteFailureIsReturned(t *testing.T) {
	mocker := newSQLMock(t)
	mocker.ExpectQuery(sqlClustersMetadataAll, clusterTestTenantId).Returns([]models.Cluster{})
	expectExecErrorInTx(mocker, sqlClusterHardDeleteTenant, clusterTestTenantId)
	clusterDao := NewClusterDao()

	require.ErrorIs(t, clusterDao.HardDeleteAllTenantClusters(context.Background(), clusterTestTenantId), errDB)
}

func TestClusterDaoUpdateClusterLiveness_NoMatchingRowIsNotAnError(t *testing.T) {
	mocker := newSQLMock(t)
	clusterId := uuid.NewString()
	liveness := time.Now()
	expectExecInTx(mocker, 0, sqlClusterUpdateLiveness, liveness, clusterTestTenantId, clusterId)
	clusterDao := NewClusterDao()

	require.Nil(t, clusterDao.UpdateClusterLiveness(context.Background(), clusterId, clusterTestTenantId, liveness))
}

func TestClusterDaoUpdateClusterLiveness_DbFailureIs500(t *testing.T) {
	mocker := newSQLMock(t)
	clusterId := uuid.NewString()
	liveness := time.Now()
	expectExecErrorInTx(mocker, sqlClusterUpdateLiveness, liveness, clusterTestTenantId, clusterId)
	clusterDao := NewClusterDao()

	err := clusterDao.UpdateClusterLiveness(context.Background(), clusterId, clusterTestTenantId, liveness)

	require.NotNil(t, err)
	require.Equal(t, http.StatusInternalServerError, int(err.Code))
}

func TestClusterDaoGetClustersWithoutDefaultNodepool_KeepsClustersWithoutDefaultNodepool(t *testing.T) {
	mocker := newSQLMock(t)
	rows := []models.Cluster{newClusterRow(clusterTestTenantId, "2.20")}
	mocker.ExpectQuery(sqlClustersNoDefaultNp, "7", "8").Returns(rows)
	clusterDao := NewClusterDao()

	got, err := clusterDao.GetClustersWithoutDefaultNodepool(context.Background(), []string{"7", "8"})

	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, rows[0].ID, got[0].ID)
}

func TestClusterDaoGetClustersWithoutDefaultNodepool_ReturnsNothingWhenAllHaveDefaultNodepool(t *testing.T) {
	mocker := newSQLMock(t)
	mocker.ExpectQuery(sqlClustersNoDefaultNp, "7", "8").Returns([]models.Cluster{})
	clusterDao := NewClusterDao()

	got, err := clusterDao.GetClustersWithoutDefaultNodepool(context.Background(), []string{"7", "8"})

	require.NoError(t, err)
	require.Empty(t, got)
}

func TestClusterDaoGetClustersWithoutDefaultNodepool_DbFailureIsReturned(t *testing.T) {
	mocker := newSQLMock(t)
	mocker.ExpectQuery(sqlClustersNoDefaultNp, "7", "8").ReturnsError(errDB)
	clusterDao := NewClusterDao()

	_, err := clusterDao.GetClustersWithoutDefaultNodepool(context.Background(), []string{"7", "8"})

	require.ErrorIs(t, err, errDB)
}

func TestClusterDaoGetTenantsWithConnectedClusters_ReturnsDistinctTenantsOfLiveClusters(t *testing.T) {
	mocker := newSQLMock(t)
	mocker.ExpectQuery(sqlTenantsWithClusters).Returns([]clusterTenantIdRow{{TenantId: "7"}, {TenantId: "8"}})
	clusterDao := NewClusterDao()

	got, err := clusterDao.GetTenantsWithConnectedClusters(context.Background())

	require.NoError(t, err)
	require.ElementsMatch(t, []string{"7", "8"}, got)
}

func TestClusterDaoGetTenantsWithConnectedClusters_DbFailureIsReturned(t *testing.T) {
	mocker := newSQLMock(t)
	mocker.ExpectQuery(sqlTenantsWithClusters).ReturnsError(errDB)
	clusterDao := NewClusterDao()

	_, err := clusterDao.GetTenantsWithConnectedClusters(context.Background())

	require.ErrorIs(t, err, errDB)
}
