/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	ext_api "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/queryapi"
	cacheTesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2/testing"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	dbtesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/testing"
	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"k8s.io/utils/ptr"
)

const (
	cdSqlSelectClusterFull        = `SELECT * FROM clusters WHERE id = ? AND tenant_id = ? AND clusters.deleted_at IS NULL ORDER BY clusters.id LIMIT ?`
	cdSqlSelectClusterFullMgmt    = `SELECT * FROM clusters WHERE id = ? AND clusters.deleted_at IS NULL ORDER BY clusters.id LIMIT ?`
	cdSqlSelectClusterMetadata    = `SELECT id,name,tenant_id,created_at,version,delete_requested_at FROM clusters WHERE id = ? AND tenant_id = ? AND clusters.deleted_at IS NULL ORDER BY clusters.id LIMIT ?`
	cdSqlSelectDomain             = `SELECT domain FROM clusters WHERE id = ? AND clusters.deleted_at IS NULL ORDER BY clusters.id LIMIT ?`
	cdSqlCountBySubdomain         = `SELECT COUNT(*) FILTER (WHERE status->'config'->>'subdomainEnabled' = 'true') AS enabled_count,COUNT(*) FILTER (WHERE status->'config'->>'subdomainEnabled' = 'false') AS disabled_count,COUNT(*) FILTER (WHERE status IS NULL OR NOT (status ? 'config') OR NOT (status->'config' ? 'subdomainEnabled')) AS missing_count FROM clusters WHERE tenant_id = ? AND true AND delete_requested_at IS NULL`
	cdSqlCountBySubdomainScoped   = `SELECT COUNT(*) FILTER (WHERE status->'config'->>'subdomainEnabled' = 'true') AS enabled_count,COUNT(*) FILTER (WHERE status->'config'->>'subdomainEnabled' = 'false') AS disabled_count,COUNT(*) FILTER (WHERE status IS NULL OR NOT (status ? 'config') OR NOT (status->'config' ? 'subdomainEnabled')) AS missing_count FROM clusters WHERE tenant_id = ? AND ((false OR id IN ( 'c1', 'c2'))) AND delete_requested_at IS NULL`
	cdSqlSelectClusters           = `SELECT * FROM clusters WHERE tenant_id = ? AND true AND delete_requested_at IS NULL AND clusters.deleted_at IS NULL`
	cdSqlSelectClustersMgmt       = `SELECT * FROM clusters WHERE true AND delete_requested_at IS NULL AND clusters.deleted_at IS NULL`
	cdSqlSelectClustersDeleted    = `SELECT * FROM clusters WHERE tenant_id = ? AND true AND delete_requested_at IS NULL`
	cdSqlSelectClustersReqDelete  = `SELECT * FROM clusters WHERE tenant_id = ? AND true AND clusters.deleted_at IS NULL`
	cdSqlSelectClustersTenantIds  = `SELECT * FROM clusters WHERE tenant_id = ? AND true AND delete_requested_at IS NULL AND tenant_id IN (?,?) AND clusters.deleted_at IS NULL`
	cdSqlSelectClustersFilter     = `SELECT * FROM clusters WHERE tenant_id = ? AND true AND delete_requested_at IS NULL AND name = ? AND clusters.deleted_at IS NULL`
	cdSqlSelectClustersScoped     = `SELECT * FROM clusters WHERE tenant_id = ? AND ((false OR id IN ( 'c1', 'c2'))) AND delete_requested_at IS NULL AND clusters.deleted_at IS NULL`
	cdSqlSelectClustersMetadata   = `SELECT id,name,tenant_id,created_at,version,delete_requested_at FROM clusters WHERE tenant_id = ? AND true AND delete_requested_at IS NULL AND clusters.deleted_at IS NULL`
	cdSqlSelectClustersPage       = `SELECT * FROM clusters WHERE tenant_id = ? AND true AND delete_requested_at IS NULL AND clusters.deleted_at IS NULL ORDER BY id DESC LIMIT ? OFFSET ?`
	cdSqlSelectClustersPageMgmt   = `SELECT * FROM clusters WHERE true AND delete_requested_at IS NULL AND clusters.deleted_at IS NULL ORDER BY id DESC LIMIT ? OFFSET ?`
	cdSqlSelectClustersHardDelete = `SELECT id,name,tenant_id,created_at,version,delete_requested_at FROM clusters WHERE tenant_id = ? AND ((false OR tenant_id IN ( '7'))) AND clusters.deleted_at IS NULL`
	cdSqlCountName                = `SELECT count(*) FROM clusters WHERE tenant_id = ? AND name = ? AND delete_requested_at IS NULL AND clusters.deleted_at IS NULL`
	cdSqlInsertCluster            = `INSERT INTO clusters (created_at,updated_at,id,name,tenant_id,domain,deleted_at,last_liveness,status,version,delete_requested_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`
	cdSqlInsertConfig             = `INSERT INTO cluster_configs (created_at,updated_at,deleted_at,id,cluster_id,tenant_id,config,status) VALUES (?,?,?,?,?,?,?,?)`
	cdSqlSoftDeleteCluster        = `UPDATE clusters SET deleted_at=? WHERE id = ? AND tenant_id = ? AND clusters.deleted_at IS NULL`
	cdSqlHardDeleteClusters       = `DELETE FROM clusters WHERE tenant_id = ?`
	cdSqlUpdateName               = `UPDATE clusters SET name=? WHERE tenant_id = ? AND id = ?`
	cdSqlUpdateLiveness           = `UPDATE clusters SET last_liveness=? WHERE tenant_id = ? AND id = ?`
	cdSqlUpdateDeleteRequested    = `UPDATE clusters SET delete_requested_at=? WHERE tenant_id = ? AND id = ?`
	cdSqlSelectVersions           = `SELECT version FROM clusters WHERE deleted_at IS NULL AND tenant_id = ? AND id in (?,?)`
	cdSqlSelectVersionsMgmt       = `SELECT version FROM clusters WHERE deleted_at IS NULL AND id in (?)`
	cdSqlSelectVersionsAll        = `SELECT version FROM clusters WHERE deleted_at IS NULL AND tenant_id = ?`
	cdSqlSelectVersion            = `SELECT version FROM clusters WHERE deleted_at IS NULL AND tenant_id = ? AND id in (?)`
	cdSqlTakeConfig               = `SELECT * FROM cluster_configs WHERE (cluster_configs.cluster_id = ? AND cluster_configs.tenant_id = ?) AND cluster_configs.deleted_at IS NULL LIMIT ?`
	cdSqlLockConfig               = `SELECT * FROM cluster_configs WHERE (cluster_configs.cluster_id = ? AND cluster_configs.tenant_id = ?) AND cluster_configs.deleted_at IS NULL AND cluster_configs.id = ? ORDER BY cluster_configs.id LIMIT ? FOR SHARE`
	cdSqlSaveConfig               = `UPDATE cluster_configs SET created_at=?,updated_at=?,deleted_at=?,cluster_id=?,tenant_id=?,config=?,status=? WHERE (cluster_configs.cluster_id = ? AND cluster_configs.tenant_id = ?) AND cluster_configs.deleted_at IS NULL AND id = ?`
	cdSqlSelectPendingDeletion    = `SELECT id,tenant_id,delete_requested_at FROM clusters WHERE deleted_at IS NULL AND delete_requested_at IS NOT NULL AND clusters.deleted_at IS NULL`

	cdTenantID  = int32(7)
	cdClusterID = "0b7e2c1a-3d4f-4e5a-9b6c-7d8e9f0a1b2c"
	cdOtherID   = "1c8f3d2b-4e5a-4f6b-8c7d-8e9f0a1b2c3d"
)

var errCdDB = errors.New("db down")

func cdSystemScopes() openapi.PermittedScopes {
	return openapi.PermittedScopes{System: ptr.To(true)}
}

func cdRestrictedScopes() openapi.PermittedScopes {
	return openapi.PermittedScopes{Clusters: []string{"c1", "c2"}}
}

func cdMgmtCtx() context.Context {
	return context.WithValue(context.Background(), runaictx.CfIsManagementTenant, "true")
}

func cdClusterRow() models.Cluster {
	return models.Cluster{
		ID:       uuid.MustParse(cdClusterID),
		Name:     "cluster-a",
		TenantId: cdTenantID,
		Domain:   "https://cluster-a.example.com",
		Version:  "2.20",
	}
}

func cdMockCache(t *testing.T) *cacheTesting.MockCacher {
	m := cacheTesting.SetMock(t)
	m.On("Close").Return(nil).Maybe()
	t.Cleanup(cacheTesting.DisableCache)
	return m
}

func cdClusterKey(clusterId string) string {
	return "7-clusters-" + clusterId
}

func cdAllClustersKey() string {
	return "7-clusters-all"
}

func cdExpectExecInTx(mocker dbtesting.Mocker, query string, args ...any) {
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(query, args...).Returns(1)
	tx.Commit()
}

func cdExpectExecErrorInTx(mocker dbtesting.Mocker, query string, args ...any) {
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(query, args...).ReturnsError(errCdDB)
	tx.Rollback()
}

type cdVersionRow struct {
	Version string
}

type cdCountRow struct {
	Count int64
}

type cdSubdomainRow struct {
	EnabledCount  int64
	DisabledCount int64
	MissingCount  int64
}

func TestClusterDao_GetClusterByIdAndTenantId(t *testing.T) {
	clusterUUID := uuid.MustParse(cdClusterID)

	t.Run("full verbosity filters by tenant", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlSelectClusterFull, cdClusterID, cdTenantID, 1).Returns([]models.Cluster{cdClusterRow()})

		got, err := GetClusterByIdAndTenantId(context.Background(), cdClusterID, cdTenantID, ext_api.VerbosityFull)

		require.Nil(t, err)
		require.Equal(t, clusterUUID, got.ID)
		require.Equal(t, "cluster-a", got.Name)
	})

	t.Run("full verbosity for management tenant skips the tenant filter", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlSelectClusterFullMgmt, cdClusterID, 1).Returns([]models.Cluster{cdClusterRow()})

		got, err := GetClusterByIdAndTenantId(cdMgmtCtx(), cdClusterID, cdTenantID, ext_api.VerbosityFull)

		require.Nil(t, err)
		require.Equal(t, clusterUUID, got.ID)
	})

	t.Run("metadata cache miss selects basic fields and fills the cache", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		cacheMock := cdMockCache(t)
		cacheMock.On("Get", mock.Anything, cacheTesting.KeyFromType[models.Cluster](), cdClusterKey(cdClusterID)).Return(nil, nil).Once()
		cacheMock.On("Set", mock.Anything, cacheTesting.KeyFromType[models.Cluster](), cdClusterKey(cdClusterID), mock.Anything).Return(nil).Once()
		mocker.ExpectQuery(cdSqlSelectClusterMetadata, cdClusterID, cdTenantID, 1).Returns([]models.Cluster{cdClusterRow()})

		got, err := GetClusterByIdAndTenantId(context.Background(), cdClusterID, cdTenantID, ext_api.VerbosityMetadata)

		require.Nil(t, err)
		require.Equal(t, clusterUUID, got.ID)
	})

	t.Run("metadata cache hit runs no SQL", func(t *testing.T) {
		dbtesting.SetSQLMock(t)
		cacheMock := cdMockCache(t)
		cached := cdClusterRow()
		cached.Name = "cached"
		cacheMock.On("Get", mock.Anything, cacheTesting.KeyFromType[models.Cluster](), cdClusterKey(cdClusterID)).Return(&cached, nil).Once()

		got, err := GetClusterByIdAndTenantId(context.Background(), cdClusterID, cdTenantID, ext_api.VerbosityMetadata)

		require.Nil(t, err)
		require.Equal(t, "cached", got.Name)
	})

	t.Run("not found is a 404", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlSelectClusterFull, cdClusterID, cdTenantID, 1).Returns([]models.Cluster{})

		got, err := GetClusterByIdAndTenantId(context.Background(), cdClusterID, cdTenantID, ext_api.VerbosityFull)

		require.Nil(t, got)
		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusNotFound), err.Code)
	})

	t.Run("db failure is a 500", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlSelectClusterFull, cdClusterID, cdTenantID, 1).ReturnsError(errCdDB)

		got, err := GetClusterByIdAndTenantId(context.Background(), cdClusterID, cdTenantID, ext_api.VerbosityFull)

		require.Nil(t, got)
		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	})

	t.Run("unknown verbosity runs no SQL and returns nil", func(t *testing.T) {
		dbtesting.SetSQLMock(t)

		got, err := GetClusterByIdAndTenantId(context.Background(), cdClusterID, cdTenantID, ext_api.Verbosity(99))

		require.Nil(t, err)
		require.Nil(t, got)
	})
}

func TestClusterDao_GetClusterDomainById(t *testing.T) {
	t.Run("returns the domain", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlSelectDomain, cdClusterID, 1).Returns([]models.Cluster{cdClusterRow()})

		got, err := GetClusterDomainById(context.Background(), cdClusterID)

		require.Nil(t, err)
		require.Equal(t, "https://cluster-a.example.com", got)
	})

	t.Run("db failure is a 500", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlSelectDomain, cdClusterID, 1).ReturnsError(errCdDB)

		got, err := GetClusterDomainById(context.Background(), cdClusterID)

		require.Empty(t, got)
		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	})
}

func TestClusterDao_GetClusterCountGroupBySubdomain(t *testing.T) {
	for _, tc := range []struct {
		name   string
		scopes openapi.PermittedScopes
		query  string
	}{
		{name: "system scope", scopes: cdSystemScopes(), query: cdSqlCountBySubdomain},
		{name: "restricted scopes", scopes: cdRestrictedScopes(), query: cdSqlCountBySubdomainScoped},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mocker := dbtesting.SetSQLMock(t)
			mocker.ExpectQuery(tc.query, cdTenantID).Returns([]cdSubdomainRow{{EnabledCount: 2, DisabledCount: 1, MissingCount: 3}})

			got, err := GetClusterCountGroupBySubdomain(context.Background(), cdTenantID, tc.scopes)

			require.Nil(t, err)
			require.Equal(t, models.ClustersCountSubdomainStatus{EnabledCount: 2, DisabledCount: 1, MissingCount: 3}, *got)
		})
	}

	t.Run("db failure is a 500", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlCountBySubdomain, cdTenantID).ReturnsError(errCdDB)

		got, err := GetClusterCountGroupBySubdomain(context.Background(), cdTenantID, cdSystemScopes())

		require.Nil(t, got)
		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	})
}

func TestClusterDao_GetClusters(t *testing.T) {
	type getClustersArgs struct {
		ctx                       context.Context
		scopes                    openapi.PermittedScopes
		tenantIdsFilter           []string
		includeRequestedForDelete bool
		includeDeleted            bool
		offset                    int32
		limit                     int32
		filters                   []queryapi.Filter
	}
	defaults := func() getClustersArgs {
		return getClustersArgs{ctx: context.Background(), scopes: cdSystemScopes()}
	}

	for _, tc := range []struct {
		name   string
		modify func(a *getClustersArgs)
		query  string
		args   []any
	}{
		{name: "default", modify: func(a *getClustersArgs) {}, query: cdSqlSelectClusters, args: []any{cdTenantID}},
		{name: "management tenant skips the tenant filter", modify: func(a *getClustersArgs) { a.ctx = cdMgmtCtx() }, query: cdSqlSelectClustersMgmt},
		{name: "include deleted is unscoped", modify: func(a *getClustersArgs) { a.includeDeleted = true }, query: cdSqlSelectClustersDeleted, args: []any{cdTenantID}},
		{name: "include requested for delete", modify: func(a *getClustersArgs) { a.includeRequestedForDelete = true }, query: cdSqlSelectClustersReqDelete, args: []any{cdTenantID}},
		{name: "tenant ids filter", modify: func(a *getClustersArgs) { a.tenantIdsFilter = []string{"7", "8"} }, query: cdSqlSelectClustersTenantIds, args: []any{cdTenantID, "7", "8"}},
		{name: "restricted scopes", modify: func(a *getClustersArgs) { a.scopes = cdRestrictedScopes() }, query: cdSqlSelectClustersScoped, args: []any{cdTenantID}},
		{
			name: "filters",
			modify: func(a *getClustersArgs) {
				a.filters = []queryapi.Filter{{Field: "name", Operator: "=", Values: []string{"cluster-a"}}}
			},
			query: cdSqlSelectClustersFilter,
			args:  []any{cdTenantID, "cluster-a"},
		},
		{name: "pagination", modify: func(a *getClustersArgs) { a.offset, a.limit = 20, 10 }, query: cdSqlSelectClustersPage, args: []any{cdTenantID, 10, 20}},
		{
			name: "pagination for management tenant",
			modify: func(a *getClustersArgs) {
				a.ctx = cdMgmtCtx()
				a.offset, a.limit = 20, 10
			},
			query: cdSqlSelectClustersPageMgmt,
			args:  []any{10, 20},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mocker := dbtesting.SetSQLMock(t)
			a := defaults()
			tc.modify(&a)
			mocker.ExpectQuery(tc.query, tc.args...).Returns([]models.Cluster{cdClusterRow()})

			got, err := GetClusters(a.ctx, cdTenantID, ext_api.VerbosityFull, a.scopes, a.tenantIdsFilter, a.includeRequestedForDelete, a.includeDeleted, a.offset, a.limit, a.filters)

			require.Nil(t, err)
			require.Len(t, *got, 1)
			require.Equal(t, uuid.MustParse(cdClusterID), (*got)[0].ID)
		})
	}

	t.Run("metadata cache miss selects basic fields and fills the cache", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		cacheMock := cdMockCache(t)
		cacheMock.On("Get", mock.Anything, cacheTesting.KeyFromType[[]models.Cluster](), cdAllClustersKey()).Return(nil, nil).Once()
		cacheMock.On("Set", mock.Anything, cacheTesting.KeyFromType[[]models.Cluster](), cdAllClustersKey(), mock.Anything).Return(nil).Once()
		mocker.ExpectQuery(cdSqlSelectClustersMetadata, cdTenantID).Returns([]models.Cluster{cdClusterRow()})

		got, err := GetClusters(context.Background(), cdTenantID, ext_api.VerbosityMetadata, cdSystemScopes(), nil, false, false, 0, 0, nil)

		require.Nil(t, err)
		require.Len(t, *got, 1)
	})

	t.Run("metadata cache hit runs no SQL", func(t *testing.T) {
		dbtesting.SetSQLMock(t)
		cacheMock := cdMockCache(t)
		cached := []models.Cluster{cdClusterRow(), cdClusterRow()}
		cacheMock.On("Get", mock.Anything, cacheTesting.KeyFromType[[]models.Cluster](), cdAllClustersKey()).Return(&cached, nil).Once()

		got, err := GetClusters(context.Background(), cdTenantID, ext_api.VerbosityMetadata, cdSystemScopes(), nil, false, false, 0, 0, nil)

		require.Nil(t, err)
		require.Len(t, *got, 2)
	})

	t.Run("metadata with include deleted fails without SQL", func(t *testing.T) {
		dbtesting.SetSQLMock(t)

		got, err := GetClusters(context.Background(), cdTenantID, ext_api.VerbosityMetadata, cdSystemScopes(), nil, false, true, 0, 0, nil)

		require.Nil(t, got)
		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	})

	t.Run("db failure is a 500", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlSelectClusters, cdTenantID).ReturnsError(errCdDB)

		got, err := GetClusters(context.Background(), cdTenantID, ext_api.VerbosityFull, cdSystemScopes(), nil, false, false, 0, 0, nil)

		require.Nil(t, got)
		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	})
}

func TestClusterDao_CreateCluster(t *testing.T) {
	newCluster := func() *models.Cluster {
		return &models.Cluster{Name: "cluster-a", TenantId: cdTenantID, Domain: "https://cluster-a.example.com", Version: "2.20"}
	}
	expectInsertCluster := func(mocker dbtesting.Mocker) dbtesting.ExecExpectation {
		return mocker.ExpectExec(cdSqlInsertCluster, dbtesting.AnyTime(), dbtesting.AnyTime(), dbtesting.AnyArg(), "cluster-a", cdTenantID, "https://cluster-a.example.com", nil, nil, dbtesting.AnyArg(), "2.20", nil)
	}
	expectInsertConfig := func(mocker dbtesting.Mocker) dbtesting.ExecExpectation {
		return mocker.ExpectExec(cdSqlInsertConfig, dbtesting.AnyTime(), dbtesting.AnyTime(), nil, dbtesting.AnyArg(), dbtesting.AnyArg(), cdTenantID, dbtesting.AnyArg(), dbtesting.AnyArg())
	}

	t.Run("creates the cluster and its config in one transaction", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlCountName, cdTenantID, "cluster-a").Returns([]cdCountRow{{Count: 0}})
		tx := mocker.ExpectTransaction()
		tx.Begin()
		expectInsertCluster(mocker).Returns(1)
		expectInsertConfig(mocker).Returns(1)
		tx.Commit()

		got, err := CreateCluster(context.Background(), newCluster())

		require.Nil(t, err)
		require.NotEqual(t, uuid.Nil, got.ID)
	})

	t.Run("existing name is a 409 without a transaction", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlCountName, cdTenantID, "cluster-a").Returns([]cdCountRow{{Count: 1}})

		got, err := CreateCluster(context.Background(), newCluster())

		require.Nil(t, got)
		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusConflict), err.Code)
	})

	t.Run("name check failure is a 500", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlCountName, cdTenantID, "cluster-a").ReturnsError(errCdDB)

		got, err := CreateCluster(context.Background(), newCluster())

		require.Nil(t, got)
		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	})

	for _, tc := range []struct {
		name   string
		expect func(mocker dbtesting.Mocker)
	}{
		{
			name:   "insert cluster failure rolls back",
			expect: func(mocker dbtesting.Mocker) { expectInsertCluster(mocker).ReturnsError(errCdDB) },
		},
		{
			name: "insert config failure rolls back",
			expect: func(mocker dbtesting.Mocker) {
				expectInsertCluster(mocker).Returns(1)
				expectInsertConfig(mocker).ReturnsError(errCdDB)
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mocker := dbtesting.SetSQLMock(t)
			mocker.ExpectQuery(cdSqlCountName, cdTenantID, "cluster-a").Returns([]cdCountRow{{Count: 0}})
			tx := mocker.ExpectTransaction()
			tx.Begin()
			tc.expect(mocker)
			tx.Rollback()

			got, err := CreateCluster(context.Background(), newCluster())

			require.Nil(t, got)
			require.NotNil(t, err)
			require.Equal(t, int32(http.StatusInternalServerError), err.Code)
		})
	}

	t.Run("commit failure is a 500", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlCountName, cdTenantID, "cluster-a").Returns([]cdCountRow{{Count: 0}})
		mocker.ExpectTransaction().Begin()
		expectInsertCluster(mocker).Returns(1)
		expectInsertConfig(mocker).Returns(1)

		got, err := CreateCluster(context.Background(), newCluster())

		require.Nil(t, got)
		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	})
}

func TestClusterDao_DeleteCluster(t *testing.T) {
	t.Run("soft deletes inside a transaction", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		cdExpectExecInTx(mocker, cdSqlSoftDeleteCluster, dbtesting.AnyTime(), cdClusterID, cdTenantID)

		require.Nil(t, DeleteCluster(context.Background(), cdClusterID, cdTenantID))
	})

	t.Run("delete failure rolls back", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		cdExpectExecErrorInTx(mocker, cdSqlSoftDeleteCluster, dbtesting.AnyTime(), cdClusterID, cdTenantID)

		err := DeleteCluster(context.Background(), cdClusterID, cdTenantID)

		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	})

	t.Run("commit failure is a 500", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectTransaction().Begin()
		mocker.ExpectExec(cdSqlSoftDeleteCluster, dbtesting.AnyTime(), cdClusterID, cdTenantID).Returns(1)

		err := DeleteCluster(context.Background(), cdClusterID, cdTenantID)

		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	})
}

func TestClusterDao_HardDeleteAllTenantClusters(t *testing.T) {
	t.Run("loads the clusters then hard deletes them", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlSelectClustersHardDelete, cdTenantID).Returns([]models.Cluster{cdClusterRow()})
		cdExpectExecInTx(mocker, cdSqlHardDeleteClusters, cdTenantID)

		require.NoError(t, HardDeleteAllTenantClusters(context.Background(), cdTenantID))
	})

	t.Run("load failure skips the delete", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlSelectClustersHardDelete, cdTenantID).ReturnsError(errCdDB)

		require.Error(t, HardDeleteAllTenantClusters(context.Background(), cdTenantID))
	})

	t.Run("delete failure rolls back", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlSelectClustersHardDelete, cdTenantID).Returns([]models.Cluster{cdClusterRow()})
		cdExpectExecErrorInTx(mocker, cdSqlHardDeleteClusters, cdTenantID)

		require.ErrorIs(t, HardDeleteAllTenantClusters(context.Background(), cdTenantID), errCdDB)
	})

	t.Run("commit failure is returned", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlSelectClustersHardDelete, cdTenantID).Returns([]models.Cluster{cdClusterRow()})
		mocker.ExpectTransaction().Begin()
		mocker.ExpectExec(cdSqlHardDeleteClusters, cdTenantID).Returns(1)

		require.Error(t, HardDeleteAllTenantClusters(context.Background(), cdTenantID))
	})
}

func TestClusterDao_UpdateClusterName(t *testing.T) {
	cluster := func() *models.Cluster {
		c := cdClusterRow()
		c.Name = "renamed"
		return &c
	}
	clusterUUID := uuid.MustParse(cdClusterID)

	t.Run("updates the name", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlCountName, cdTenantID, "renamed").Returns([]cdCountRow{{Count: 0}})
		cdExpectExecInTx(mocker, cdSqlUpdateName, "renamed", cdTenantID, clusterUUID)

		require.Nil(t, UpdateClusterName(context.Background(), cluster()))
	})

	t.Run("existing name is a 409 without an update", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlCountName, cdTenantID, "renamed").Returns([]cdCountRow{{Count: 2}})

		err := UpdateClusterName(context.Background(), cluster())

		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusConflict), err.Code)
	})

	t.Run("name check failure is a 500", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlCountName, cdTenantID, "renamed").ReturnsError(errCdDB)

		err := UpdateClusterName(context.Background(), cluster())

		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	})

	t.Run("update failure is a 500", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlCountName, cdTenantID, "renamed").Returns([]cdCountRow{{Count: 0}})
		cdExpectExecErrorInTx(mocker, cdSqlUpdateName, "renamed", cdTenantID, clusterUUID)

		err := UpdateClusterName(context.Background(), cluster())

		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	})
}

func TestClusterDao_UpdateClusterLiveness(t *testing.T) {
	liveness := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	t.Run("updates last liveness", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		cdExpectExecInTx(mocker, cdSqlUpdateLiveness, liveness, cdTenantID, cdClusterID)

		require.Nil(t, UpdateClusterLiveness(context.Background(), cdClusterID, cdTenantID, liveness))
	})

	t.Run("update failure is a 500", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		cdExpectExecErrorInTx(mocker, cdSqlUpdateLiveness, liveness, cdTenantID, cdClusterID)

		err := UpdateClusterLiveness(context.Background(), cdClusterID, cdTenantID, liveness)

		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	})
}

func TestClusterDao_GetClusterVersions(t *testing.T) {
	for _, tc := range []struct {
		name       string
		ctx        context.Context
		clusterIds []string
		query      string
		args       []any
	}{
		{name: "filters by tenant and ids", ctx: context.Background(), clusterIds: []string{cdClusterID, cdOtherID}, query: cdSqlSelectVersions, args: []any{cdTenantID, cdClusterID, cdOtherID}},
		{name: "management tenant skips the tenant filter", ctx: cdMgmtCtx(), clusterIds: []string{cdClusterID}, query: cdSqlSelectVersionsMgmt, args: []any{cdClusterID}},
		{name: "nil ids skips the id filter", ctx: context.Background(), query: cdSqlSelectVersionsAll, args: []any{cdTenantID}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mocker := dbtesting.SetSQLMock(t)
			mocker.ExpectQuery(tc.query, tc.args...).Returns([]cdVersionRow{{Version: "2.20"}, {Version: "2.21"}})

			got, err := GetClusterVersions(tc.ctx, cdTenantID, tc.clusterIds)

			require.Nil(t, err)
			require.Equal(t, []string{"2.20", "2.21"}, got)
		})
	}

	t.Run("db failure is a 500", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlSelectVersionsAll, cdTenantID).ReturnsError(errCdDB)

		got, err := GetClusterVersions(context.Background(), cdTenantID, nil)

		require.Empty(t, got)
		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	})
}

func TestClusterDao_GetClusterVersion(t *testing.T) {
	clusterUUID := uuid.MustParse(cdClusterID)

	t.Run("returns the version", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlSelectVersion, cdTenantID, cdClusterID).Returns([]cdVersionRow{{Version: "2.20"}})

		got, err := GetClusterVersion(context.Background(), cdTenantID, clusterUUID)

		require.NoError(t, err)
		require.Equal(t, "2.20", got)
	})

	t.Run("no row is ErrClusterNotFound", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlSelectVersion, cdTenantID, cdClusterID).Returns([]cdVersionRow{})

		_, err := GetClusterVersion(context.Background(), cdTenantID, clusterUUID)

		require.ErrorIs(t, err, ErrClusterNotFound)
	})

	t.Run("db failure is returned", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlSelectVersion, cdTenantID, cdClusterID).ReturnsError(errCdDB)

		_, err := GetClusterVersion(context.Background(), cdTenantID, clusterUUID)

		require.Error(t, err)
		require.NotErrorIs(t, err, ErrClusterNotFound)
	})
}

func TestClusterDao_UpdateClusterDeleteRequestTimestamp(t *testing.T) {
	clusterUUID := uuid.MustParse(cdClusterID)
	requestedAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	configRow := func() []models.ClusterConfig {
		return []models.ClusterConfig{*models.NewClusterConfig(cdTenantID, cdClusterID)}
	}
	expectUpdate := func(mocker dbtesting.Mocker) dbtesting.ExecExpectation {
		return mocker.ExpectExec(cdSqlUpdateDeleteRequested, requestedAt, cdTenantID, cdClusterID)
	}
	expectSetConfig := func(mocker dbtesting.Mocker) dbtesting.ExecExpectation {
		mocker.ExpectTransaction().Begin()
		mocker.ExpectQuery(cdSqlLockConfig, clusterUUID, cdTenantID, clusterUUID, 1).Returns(configRow())
		return mocker.ExpectExec(cdSqlSaveConfig, dbtesting.AnyTime(), dbtesting.AnyTime(), nil, clusterUUID, cdTenantID, dbtesting.AnyArg(), dbtesting.AnyArg(), clusterUUID, cdTenantID, clusterUUID)
	}

	t.Run("marks the cluster and deactivates its config", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		expectUpdate(mocker).Returns(1)
		mocker.ExpectQuery(cdSqlTakeConfig, clusterUUID, cdTenantID, 1).Returns(configRow())
		expectSetConfig(mocker).Returns(1)
		tx.Commit()
		tx.Commit()

		require.Nil(t, UpdateClusterDeleteRequestTimestamp(context.Background(), cdClusterID, cdTenantID, requestedAt))
	})

	t.Run("update failure rolls back", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		expectUpdate(mocker).ReturnsError(errCdDB)
		tx.Rollback()

		err := UpdateClusterDeleteRequestTimestamp(context.Background(), cdClusterID, cdTenantID, requestedAt)

		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	})

	t.Run("get config failure rolls back", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		expectUpdate(mocker).Returns(1)
		mocker.ExpectQuery(cdSqlTakeConfig, clusterUUID, cdTenantID, 1).ReturnsError(errCdDB)
		tx.Rollback()

		err := UpdateClusterDeleteRequestTimestamp(context.Background(), cdClusterID, cdTenantID, requestedAt)

		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	})

	t.Run("set config failure rolls back both transactions", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		expectUpdate(mocker).Returns(1)
		mocker.ExpectQuery(cdSqlTakeConfig, clusterUUID, cdTenantID, 1).Returns(configRow())
		expectSetConfig(mocker).ReturnsError(errCdDB)
		tx.Rollback()
		tx.Rollback()

		err := UpdateClusterDeleteRequestTimestamp(context.Background(), cdClusterID, cdTenantID, requestedAt)

		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	})

	t.Run("commit failure is a 500", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		expectUpdate(mocker).Returns(1)
		mocker.ExpectQuery(cdSqlTakeConfig, clusterUUID, cdTenantID, 1).Returns(configRow())
		expectSetConfig(mocker).Returns(1)
		tx.Commit()

		err := UpdateClusterDeleteRequestTimestamp(context.Background(), cdClusterID, cdTenantID, requestedAt)

		require.NotNil(t, err)
		require.Equal(t, int32(http.StatusInternalServerError), err.Code)
	})
}

func TestClusterDao_GetPendingDeletionClusters(t *testing.T) {
	t.Run("returns clusters pending deletion", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlSelectPendingDeletion).Returns([]models.Cluster{cdClusterRow()})

		got, err := GetPendingDeletionClusters(context.Background())

		require.Nil(t, err)
		require.Len(t, got, 1)
		require.Equal(t, uuid.MustParse(cdClusterID), got[0].ID)
	})

	t.Run("db failure is returned", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(cdSqlSelectPendingDeletion).ReturnsError(errCdDB)

		got, err := GetPendingDeletionClusters(context.Background())

		require.Nil(t, got)
		require.NotNil(t, err)
	})
}
