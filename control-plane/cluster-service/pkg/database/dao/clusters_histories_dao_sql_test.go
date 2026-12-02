/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	cacheTesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2/testing"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	dbtesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/testing"
	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const (
	chdSqlSelectOne       = `SELECT * FROM cluster_histories WHERE cluster_id::text in (?) AND tenant_id = ? AND cluster_histories.deleted_at IS NULL`
	chdSqlSelectTwo       = `SELECT * FROM cluster_histories WHERE cluster_id::text in (?,?) AND tenant_id = ? AND cluster_histories.deleted_at IS NULL`
	chdSqlSelectTwoNoTnt  = `SELECT * FROM cluster_histories WHERE cluster_id::text in (?,?) AND cluster_histories.deleted_at IS NULL`
	chdSqlInsertHistory   = `INSERT INTO cluster_histories (created_at,updated_at,deleted_at,tenant_id,cluster_id,version,update_timestamp) VALUES (?,?,?,?,?,?,?) RETURNING id`
	chdHistoriesKeyFormat = "%d-clusters-histories-%s"

	chdTenantID   = int32(9)
	chdOldVersion = "2.20"
	chdNewVersion = "2.21"
)

var (
	chdErrDB    = errors.New("db down")
	chdErrCache = errors.New("cache down")
	chdID1      = uuid.MustParse("0b9f3c4e-1d2a-4c5b-8e6f-7a8b9c0d1e2f")
	chdID2      = uuid.MustParse("5d6e7f80-91a2-4b3c-9d4e-5f60718293a4")
)

func chdKey(id uuid.UUID) string {
	return fmt.Sprintf(chdHistoriesKeyFormat, chdTenantID, id.String())
}

func chdHistory(id uuid.UUID, version string) models.ClusterHistory {
	return models.ClusterHistory{ClusterID: id, TenantId: chdTenantID, Version: version}
}

func chdExpectCacheGet(c *cacheTesting.MockCacher, id uuid.UUID, ret any, err error) {
	c.On("Get", mock.Anything, cacheTesting.KeyFromType[models.ClusterHistories](), chdKey(id)).Return(ret, err).Once()
}

func chdExpectCacheSet(c *cacheTesting.MockCacher, id uuid.UUID, versions []string, err error) {
	c.On("Set", mock.Anything, cacheTesting.KeyFromType[models.ClusterHistories](), chdKey(id), mock.MatchedBy(func(v any) bool {
		hs, ok := v.(models.ClusterHistories)
		if !ok || len(hs) != len(versions) {
			return false
		}
		for i, h := range hs {
			if h.ClusterID != id || h.Version != versions[i] {
				return false
			}
		}
		return true
	})).Return(err).Once()
}

func chdVersions(hs []*models.ClusterHistory) []string {
	out := make([]string, 0, len(hs))
	for _, h := range hs {
		out = append(out, h.ClusterID.String()+"/"+h.Version)
	}
	return out
}

func chdMgmtCtx() context.Context {
	return context.WithValue(context.Background(), runaictx.CfIsManagementTenant, "true")
}

func TestClustersHistoriesDao_GetClustersHistoriesByIds(t *testing.T) {
	ids := []string{chdID1.String(), chdID2.String()}
	h1, h2 := chdHistory(chdID1, chdOldVersion), chdHistory(chdID2, chdNewVersion)
	bothRows := []models.ClusterHistory{h1, h2}
	bothVersions := []string{chdID1.String() + "/" + chdOldVersion, chdID2.String() + "/" + chdNewVersion}

	for _, tc := range []struct {
		name    string
		ctx     context.Context
		setup   func(c *cacheTesting.MockCacher, m dbtesting.Mocker)
		want    []string
		wantErr error
	}{
		{
			name: "all ids cached runs no SQL",
			ctx:  context.Background(),
			setup: func(c *cacheTesting.MockCacher, _ dbtesting.Mocker) {
				chdExpectCacheGet(c, chdID1, &models.ClusterHistories{h1}, nil)
				chdExpectCacheGet(c, chdID2, &models.ClusterHistories{h2}, nil)
			},
			want: bothVersions,
		},
		{
			name: "partial cache hit selects all ids and caches them",
			ctx:  context.Background(),
			setup: func(c *cacheTesting.MockCacher, m dbtesting.Mocker) {
				chdExpectCacheGet(c, chdID1, &models.ClusterHistories{h1}, nil)
				chdExpectCacheGet(c, chdID2, nil, nil)
				m.ExpectQuery(chdSqlSelectTwo, ids[0], ids[1], chdTenantID).Returns(bothRows)
				chdExpectCacheSet(c, chdID1, []string{chdOldVersion}, nil)
				chdExpectCacheSet(c, chdID2, []string{chdNewVersion}, nil)
			},
			want: bothVersions,
		},
		{
			name: "cache get error falls back to SQL",
			ctx:  context.Background(),
			setup: func(c *cacheTesting.MockCacher, m dbtesting.Mocker) {
				chdExpectCacheGet(c, chdID1, nil, chdErrCache)
				chdExpectCacheGet(c, chdID2, &models.ClusterHistories{h2}, nil)
				m.ExpectQuery(chdSqlSelectTwo, ids[0], ids[1], chdTenantID).Returns(bothRows)
				chdExpectCacheSet(c, chdID1, []string{chdOldVersion}, nil)
				chdExpectCacheSet(c, chdID2, []string{chdNewVersion}, nil)
			},
			want: bothVersions,
		},
		{
			name: "management tenant drops the tenant filter",
			ctx:  chdMgmtCtx(),
			setup: func(c *cacheTesting.MockCacher, m dbtesting.Mocker) {
				chdExpectCacheGet(c, chdID1, nil, nil)
				chdExpectCacheGet(c, chdID2, nil, nil)
				m.ExpectQuery(chdSqlSelectTwoNoTnt, ids[0], ids[1]).Returns(bothRows)
				chdExpectCacheSet(c, chdID1, []string{chdOldVersion}, nil)
				chdExpectCacheSet(c, chdID2, []string{chdNewVersion}, nil)
			},
			want: bothVersions,
		},
		{
			name: "no rows returns empty and caches nothing",
			ctx:  context.Background(),
			setup: func(c *cacheTesting.MockCacher, m dbtesting.Mocker) {
				chdExpectCacheGet(c, chdID1, nil, nil)
				chdExpectCacheGet(c, chdID2, nil, nil)
				m.ExpectQuery(chdSqlSelectTwo, ids[0], ids[1], chdTenantID).Returns([]models.ClusterHistory{})
			},
			want: []string{},
		},
		{
			name: "cache set error after SQL is ignored",
			ctx:  context.Background(),
			setup: func(c *cacheTesting.MockCacher, m dbtesting.Mocker) {
				chdExpectCacheGet(c, chdID1, nil, nil)
				chdExpectCacheGet(c, chdID2, nil, nil)
				m.ExpectQuery(chdSqlSelectTwo, ids[0], ids[1], chdTenantID).Returns(bothRows)
				chdExpectCacheSet(c, chdID1, []string{chdOldVersion}, chdErrCache)
				chdExpectCacheSet(c, chdID2, []string{chdNewVersion}, nil)
			},
			want: bothVersions,
		},
		{
			name: "db error is returned and caches nothing",
			ctx:  context.Background(),
			setup: func(c *cacheTesting.MockCacher, m dbtesting.Mocker) {
				chdExpectCacheGet(c, chdID1, nil, nil)
				chdExpectCacheGet(c, chdID2, nil, nil)
				m.ExpectQuery(chdSqlSelectTwo, ids[0], ids[1], chdTenantID).ReturnsError(chdErrDB)
			},
			wantErr: chdErrDB,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mocker := dbtesting.SetSQLMock(t)
			cacheMock := cacheTesting.SetMock(t)
			tc.setup(cacheMock, mocker)

			got, err := GetClustersHistoriesByIds(tc.ctx, chdTenantID, ids)

			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.Nil(t, got)
				return
			}
			require.NoError(t, err)
			require.ElementsMatch(t, tc.want, chdVersions(got))
		})
	}
}

func TestClustersHistoriesDao_InsertClusterHistory(t *testing.T) {
	cluster := func(version string) *models.Cluster {
		return &models.Cluster{ID: chdID1, TenantId: chdTenantID, Version: version}
	}
	expectLookupMiss := func(c *cacheTesting.MockCacher) {
		chdExpectCacheGet(c, chdID1, nil, nil)
	}
	expectInsert := func(m dbtesting.Mocker) {
		m.ExpectQuery(chdSqlInsertHistory, dbtesting.AnyTime(), dbtesting.AnyTime(), nil, chdTenantID, chdID1, chdNewVersion, dbtesting.AnyTime()).
			Returns([]struct{ ID uint }{{ID: 1}})
	}

	for _, tc := range []struct {
		name       string
		version    string
		setup      func(c *cacheTesting.MockCacher, m dbtesting.Mocker)
		wantErr    error
		wantErrIs  string
		wantAnyErr bool
	}{
		{
			name:      "empty version fails without SQL",
			version:   "",
			setup:     func(*cacheTesting.MockCacher, dbtesting.Mocker) {},
			wantErrIs: "not saved history, empty version",
		},
		{
			name:    "version found in cache skips SQL",
			version: chdOldVersion,
			setup: func(c *cacheTesting.MockCacher, _ dbtesting.Mocker) {
				chdExpectCacheGet(c, chdID1, &models.ClusterHistories{chdHistory(chdID1, chdOldVersion)}, nil)
			},
		},
		{
			name:    "version found in db skips the insert",
			version: chdOldVersion,
			setup: func(c *cacheTesting.MockCacher, m dbtesting.Mocker) {
				expectLookupMiss(c)
				m.ExpectQuery(chdSqlSelectOne, chdID1.String(), chdTenantID).Returns([]models.ClusterHistory{chdHistory(chdID1, chdOldVersion)})
				chdExpectCacheSet(c, chdID1, []string{chdOldVersion}, nil)
			},
		},
		{
			name:    "existence lookup error is returned without insert",
			version: chdNewVersion,
			setup: func(c *cacheTesting.MockCacher, m dbtesting.Mocker) {
				expectLookupMiss(c)
				m.ExpectQuery(chdSqlSelectOne, chdID1.String(), chdTenantID).ReturnsError(chdErrDB)
			},
			wantErr: chdErrDB,
		},
		{
			name:    "new version is inserted and cache miss is left alone",
			version: chdNewVersion,
			setup: func(c *cacheTesting.MockCacher, m dbtesting.Mocker) {
				expectLookupMiss(c)
				m.ExpectQuery(chdSqlSelectOne, chdID1.String(), chdTenantID).Returns([]models.ClusterHistory{})
				tx := m.ExpectTransaction()
				tx.Begin()
				expectInsert(m)
				tx.Commit()
				chdExpectCacheGet(c, chdID1, nil, nil)
			},
		},
		{
			name:    "new version is inserted and appended to cached histories",
			version: chdNewVersion,
			setup: func(c *cacheTesting.MockCacher, m dbtesting.Mocker) {
				expectLookupMiss(c)
				m.ExpectQuery(chdSqlSelectOne, chdID1.String(), chdTenantID).Returns([]models.ClusterHistory{chdHistory(chdID1, chdOldVersion)})
				chdExpectCacheSet(c, chdID1, []string{chdOldVersion}, nil)
				tx := m.ExpectTransaction()
				tx.Begin()
				expectInsert(m)
				tx.Commit()
				chdExpectCacheGet(c, chdID1, &models.ClusterHistories{chdHistory(chdID1, chdOldVersion)}, nil)
				chdExpectCacheSet(c, chdID1, []string{chdOldVersion, chdNewVersion}, nil)
			},
		},
		{
			name:    "insert error rolls back",
			version: chdNewVersion,
			setup: func(c *cacheTesting.MockCacher, m dbtesting.Mocker) {
				expectLookupMiss(c)
				m.ExpectQuery(chdSqlSelectOne, chdID1.String(), chdTenantID).Returns([]models.ClusterHistory{})
				tx := m.ExpectTransaction()
				tx.Begin()
				m.ExpectQuery(chdSqlInsertHistory, dbtesting.AnyTime(), dbtesting.AnyTime(), nil, chdTenantID, chdID1, chdNewVersion, dbtesting.AnyTime()).
					ReturnsError(chdErrDB)
				tx.Rollback()
			},
			wantErr: chdErrDB,
		},
		{
			name:    "commit error is returned and cache is not touched",
			version: chdNewVersion,
			setup: func(c *cacheTesting.MockCacher, m dbtesting.Mocker) {
				expectLookupMiss(c)
				m.ExpectQuery(chdSqlSelectOne, chdID1.String(), chdTenantID).Returns([]models.ClusterHistory{})
				tx := m.ExpectTransaction()
				tx.Begin()
				expectInsert(m)
			},
			wantAnyErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mocker := dbtesting.SetSQLMock(t)
			cacheMock := cacheTesting.SetMock(t)
			tc.setup(cacheMock, mocker)

			err := InsertClusterHistory(context.Background(), cluster(tc.version))

			switch {
			case tc.wantErrIs != "":
				require.EqualError(t, err, tc.wantErrIs)
			case tc.wantErr != nil:
				require.ErrorIs(t, err, tc.wantErr)
			case tc.wantAnyErr:
				require.Error(t, err)
			default:
				require.NoError(t, err)
			}
		})
	}
}

func TestClustersHistoriesDao_ParseToMapByIds(t *testing.T) {
	a1, a2, b1 := chdHistory(chdID1, chdOldVersion), chdHistory(chdID1, chdNewVersion), chdHistory(chdID2, chdOldVersion)

	got := parseToMapByIds([]*models.ClusterHistory{&a1, &b1, &a2})

	require.Len(t, got, 2)
	require.Equal(t, models.ClusterHistories{a1, a2}, got[chdID1.String()])
	require.Equal(t, models.ClusterHistories{b1}, got[chdID2.String()])
	require.Empty(t, parseToMapByIds(nil))
}

func TestClustersHistoriesDao_ParseResponseFromCacheToArray(t *testing.T) {
	a1, a2, b1 := chdHistory(chdID1, chdOldVersion), chdHistory(chdID1, chdNewVersion), chdHistory(chdID2, chdOldVersion)
	a1.UpdateTimestamp = time.Unix(1, 0)

	got := parseResponseFromCacheToArray(&[]models.ClusterHistories{{a1, a2}, {b1}, {}})

	require.Equal(t, []*models.ClusterHistory{&a1, &a2, &b1}, got)
	require.Nil(t, parseResponseFromCacheToArray(&[]models.ClusterHistories{}))
}
