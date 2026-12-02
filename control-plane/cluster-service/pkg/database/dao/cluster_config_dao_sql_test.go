/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"context"
	"errors"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	cachetesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2/testing"
	dbtesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/testing"
	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const (
	ccdSqlTakeConfig   = `SELECT * FROM cluster_configs WHERE (cluster_configs.cluster_id = ? AND cluster_configs.tenant_id = ?) AND cluster_configs.deleted_at IS NULL LIMIT ?`
	ccdSqlLockConfig   = `SELECT * FROM cluster_configs WHERE (cluster_configs.cluster_id = ? AND cluster_configs.tenant_id = ?) AND cluster_configs.deleted_at IS NULL AND cluster_configs.id = ? ORDER BY cluster_configs.id LIMIT ? FOR SHARE`
	ccdSqlInsertConfig = `INSERT INTO cluster_configs (created_at,updated_at,deleted_at,id,cluster_id,tenant_id,config,status) VALUES (?,?,?,?,?,?,?,?)`
	ccdSqlSaveConfig   = `UPDATE cluster_configs SET created_at=?,updated_at=?,deleted_at=?,cluster_id=?,tenant_id=?,config=?,status=? WHERE (cluster_configs.cluster_id = ? AND cluster_configs.tenant_id = ?) AND cluster_configs.deleted_at IS NULL AND id = ?`
	ccdSqlDeleteConfig = `UPDATE cluster_configs SET deleted_at=? WHERE (cluster_configs.cluster_id = ? AND cluster_configs.tenant_id = ?) AND cluster_configs.deleted_at IS NULL`
	ccdSqlUpsertConfig = `INSERT INTO cluster_configs (created_at,updated_at,deleted_at,id,cluster_id,tenant_id,config,status) VALUES (?,?,?,?,?,?,?,?) ON CONFLICT (id) DO UPDATE SET updated_at=?,deleted_at=excluded.deleted_at,cluster_id=excluded.cluster_id,tenant_id=excluded.tenant_id,config=excluded.config,status=excluded.status`

	ccdConfigDeactivated = `{"systemConfig":{"deactivated":true},"userConfig":{}}`
	ccdConfigEmpty       = `{"systemConfig":{"deactivated":false},"userConfig":{}}`

	ccdTenantID  = int32(5)
	ccdClusterID = "6f1c2d3e-4a5b-4c6d-8e7f-9a0b1c2d3e4f"
	ccdCacheKey  = "5-clusters-" + ccdClusterID
)

var ccdErrDB = errors.New("db down")

func ccdRow() models.ClusterConfig {
	return *models.NewClusterConfig(ccdTenantID, ccdClusterID)
}

func TestClusterConfigDao_GetClusterConfigByClusterId(t *testing.T) {
	clusterUUID := uuid.MustParse(ccdClusterID)

	t.Run("returns the stored config", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		row := ccdRow()
		row.Config.SystemConfig.Deactivated = true
		mocker.ExpectQuery(ccdSqlTakeConfig, clusterUUID, ccdTenantID, 1).Returns([]models.ClusterConfig{row})

		got, err := GetClusterConfigByClusterId(context.Background(), ccdTenantID, ccdClusterID)

		require.NoError(t, err)
		require.Equal(t, clusterUUID, got.ClusterID)
		require.True(t, got.Config.SystemConfig.Deactivated)
	})

	t.Run("missing config inserts the default", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(ccdSqlTakeConfig, clusterUUID, ccdTenantID, 1).Returns([]models.ClusterConfig{})
		tx := mocker.ExpectTransaction()
		tx.Begin()
		mocker.ExpectExec(ccdSqlInsertConfig, dbtesting.AnyTime(), dbtesting.AnyTime(), nil, clusterUUID, clusterUUID, ccdTenantID, dbtesting.AnyArg(), dbtesting.AnyArg()).Returns(1)
		tx.Commit()

		got, err := GetClusterConfigByClusterId(context.Background(), ccdTenantID, ccdClusterID)

		require.NoError(t, err)
		require.Equal(t, clusterUUID, got.ID)
		require.Equal(t, ccdTenantID, got.TenantID)
	})

	t.Run("insert failure is returned", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(ccdSqlTakeConfig, clusterUUID, ccdTenantID, 1).Returns([]models.ClusterConfig{})
		tx := mocker.ExpectTransaction()
		tx.Begin()
		mocker.ExpectExec(ccdSqlInsertConfig).ReturnsError(ccdErrDB)
		tx.Rollback()

		_, err := GetClusterConfigByClusterId(context.Background(), ccdTenantID, ccdClusterID)

		require.ErrorIs(t, err, ccdErrDB)
	})

	t.Run("select failure skips the insert", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		mocker.ExpectQuery(ccdSqlTakeConfig, clusterUUID, ccdTenantID, 1).ReturnsError(ccdErrDB)

		_, err := GetClusterConfigByClusterId(context.Background(), ccdTenantID, ccdClusterID)

		require.ErrorIs(t, err, ccdErrDB)
	})

	t.Run("invalid cluster id runs no SQL", func(t *testing.T) {
		dbtesting.SetSQLMock(t)

		got, err := GetClusterConfigByClusterId(context.Background(), ccdTenantID, "not-a-uuid")

		require.ErrorContains(t, err, "failed to parse clusterId")
		require.Nil(t, got)
	})
}

func ccdExpectLock(mocker dbtesting.Mocker, rows []models.ClusterConfig) {
	clusterUUID := uuid.MustParse(ccdClusterID)
	mocker.ExpectQuery(ccdSqlLockConfig, clusterUUID, ccdTenantID, clusterUUID, 1).Returns(rows)
}

func ccdExpectInsert(mocker dbtesting.Mocker) {
	clusterUUID := uuid.MustParse(ccdClusterID)
	mocker.ExpectExec(ccdSqlInsertConfig, dbtesting.AnyTime(), dbtesting.AnyTime(), nil, clusterUUID, clusterUUID, ccdTenantID, dbtesting.AnyArg(), dbtesting.AnyArg()).Returns(1)
}

func ccdExpectSave(mocker dbtesting.Mocker, config string, rowsAffected int64) {
	clusterUUID := uuid.MustParse(ccdClusterID)
	mocker.ExpectExec(ccdSqlSaveConfig, dbtesting.AnyTime(), dbtesting.AnyTime(), nil, clusterUUID, ccdTenantID, config, dbtesting.AnyArg(), clusterUUID, ccdTenantID, clusterUUID).Returns(rowsAffected)
}

func TestClusterConfigDao_SetClusterConfig(t *testing.T) {
	data := &models.ClusterConfigData{SystemConfig: models.ClusterSystemConfigData{Deactivated: true}}

	t.Run("updates the existing config", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		ccdExpectLock(mocker, []models.ClusterConfig{ccdRow()})
		ccdExpectSave(mocker, ccdConfigDeactivated, 1)
		tx.Commit()

		got, err := SetClusterConfig(context.Background(), ccdTenantID, ccdClusterID, data)

		require.NoError(t, err)
		require.True(t, got.Config.SystemConfig.Deactivated)
	})

	t.Run("creates the missing config then saves it", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		ccdExpectLock(mocker, []models.ClusterConfig{})
		ccdExpectInsert(mocker)
		ccdExpectSave(mocker, ccdConfigDeactivated, 1)
		tx.Commit()

		got, err := SetClusterConfig(context.Background(), ccdTenantID, ccdClusterID, data)

		require.NoError(t, err)
		require.True(t, got.Config.SystemConfig.Deactivated)
	})

	t.Run("save affecting no rows falls back to an upsert", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		ccdExpectLock(mocker, []models.ClusterConfig{ccdRow()})
		ccdExpectSave(mocker, ccdConfigDeactivated, 0)
		clusterUUID := uuid.MustParse(ccdClusterID)
		mocker.ExpectExec(ccdSqlUpsertConfig, dbtesting.AnyTime(), dbtesting.AnyTime(), nil, clusterUUID, clusterUUID, ccdTenantID, ccdConfigDeactivated, dbtesting.AnyArg(), dbtesting.AnyTime()).Returns(1)
		tx.Commit()

		_, err := SetClusterConfig(context.Background(), ccdTenantID, ccdClusterID, data)

		require.NoError(t, err)
	})

	t.Run("lookup failure rolls back", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		mocker.ExpectQuery(ccdSqlLockConfig).ReturnsError(ccdErrDB)
		tx.Rollback()

		_, err := SetClusterConfig(context.Background(), ccdTenantID, ccdClusterID, data)

		require.ErrorIs(t, err, ccdErrDB)
	})

	t.Run("save failure rolls back", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		ccdExpectLock(mocker, []models.ClusterConfig{ccdRow()})
		mocker.ExpectExec(ccdSqlSaveConfig).ReturnsError(ccdErrDB)
		tx.Rollback()

		_, err := SetClusterConfig(context.Background(), ccdTenantID, ccdClusterID, data)

		require.ErrorIs(t, err, ccdErrDB)
	})

	t.Run("commit failure is returned", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		ccdExpectLock(mocker, []models.ClusterConfig{ccdRow()})
		ccdExpectSave(mocker, ccdConfigDeactivated, 1)

		_, err := SetClusterConfig(context.Background(), ccdTenantID, ccdClusterID, data)

		require.ErrorContains(t, err, "Commit")
	})
}

func ccdExpectInvalidate(t *testing.T, err error) {
	cacheMock := cachetesting.SetMock(t)
	t.Cleanup(cachetesting.DisableCache)
	cacheMock.On("Del", mock.Anything, cachetesting.KeyFromType[models.Cluster](), ccdCacheKey).Return(err).Once()
	cacheMock.On("Close").Return(nil).Once()
}

func TestClusterConfigDao_SetClusterConfigStatus(t *testing.T) {
	status := &models.ClusterConfigStatus{ActualConfig: models.ClusterConfigData{SystemConfig: models.ClusterSystemConfigData{Deactivated: true}}}

	for _, tc := range []struct {
		name          string
		invalidateErr error
	}{
		{name: "lookup failure rolls back and invalidates the cache", invalidateErr: nil},
		{name: "cache invalidation failure keeps the lookup error", invalidateErr: errors.New("cache down")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ccdExpectInvalidate(t, tc.invalidateErr)
			mocker := dbtesting.SetSQLMock(t)
			tx := mocker.ExpectTransaction()
			tx.Begin()
			mocker.ExpectQuery(ccdSqlLockConfig).ReturnsError(ccdErrDB)
			tx.Rollback()

			_, err := SetClusterConfigStatus(context.Background(), ccdTenantID, ccdClusterID, status)

			require.ErrorIs(t, err, ccdErrDB)
		})
	}
}

func TestClusterConfigDao_SetClusterUserConfig(t *testing.T) {
	userConfig := &models.ClusterUserConfigData{}

	t.Run("saves the existing config", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		ccdExpectLock(mocker, []models.ClusterConfig{ccdRow()})
		ccdExpectSave(mocker, ccdConfigEmpty, 1)
		tx.Commit()

		got, err := SetClusterUserConfig(context.Background(), ccdTenantID, ccdClusterID, userConfig)

		require.NoError(t, err)
		require.Equal(t, uuid.MustParse(ccdClusterID), got.ID)
	})

	t.Run("creates the missing config then saves it", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		ccdExpectLock(mocker, []models.ClusterConfig{})
		ccdExpectInsert(mocker)
		ccdExpectSave(mocker, ccdConfigEmpty, 1)
		tx.Commit()

		_, err := SetClusterUserConfig(context.Background(), ccdTenantID, ccdClusterID, userConfig)

		require.NoError(t, err)
	})

	t.Run("lookup failure rolls back", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		mocker.ExpectQuery(ccdSqlLockConfig).ReturnsError(ccdErrDB)
		tx.Rollback()

		_, err := SetClusterUserConfig(context.Background(), ccdTenantID, ccdClusterID, userConfig)

		require.ErrorIs(t, err, ccdErrDB)
	})

	t.Run("save failure rolls back", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		ccdExpectLock(mocker, []models.ClusterConfig{ccdRow()})
		mocker.ExpectExec(ccdSqlSaveConfig).ReturnsError(ccdErrDB)
		tx.Rollback()

		_, err := SetClusterUserConfig(context.Background(), ccdTenantID, ccdClusterID, userConfig)

		require.ErrorIs(t, err, ccdErrDB)
	})

	t.Run("commit failure is returned", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		ccdExpectLock(mocker, []models.ClusterConfig{ccdRow()})
		ccdExpectSave(mocker, ccdConfigEmpty, 1)

		_, err := SetClusterUserConfig(context.Background(), ccdTenantID, ccdClusterID, userConfig)

		require.ErrorContains(t, err, "Commit")
	})
}

func TestClusterConfigDao_DeleteClusterConfig(t *testing.T) {
	clusterUUID := uuid.MustParse(ccdClusterID)

	t.Run("soft deletes the config", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		mocker.ExpectExec(ccdSqlDeleteConfig, dbtesting.AnyTime(), clusterUUID, ccdTenantID).Returns(1)
		tx.Commit()

		require.NoError(t, DeleteClusterConfig(context.Background(), ccdTenantID, ccdClusterID))
	})

	t.Run("delete failure rolls back", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		mocker.ExpectExec(ccdSqlDeleteConfig).ReturnsError(ccdErrDB)
		tx.Rollback()

		require.ErrorIs(t, DeleteClusterConfig(context.Background(), ccdTenantID, ccdClusterID), ccdErrDB)
	})

	t.Run("commit failure is returned", func(t *testing.T) {
		mocker := dbtesting.SetSQLMock(t)
		tx := mocker.ExpectTransaction()
		tx.Begin()
		mocker.ExpectExec(ccdSqlDeleteConfig, dbtesting.AnyTime(), clusterUUID, ccdTenantID).Returns(1)

		require.ErrorContains(t, DeleteClusterConfig(context.Background(), ccdTenantID, ccdClusterID), "Commit")
	})
}
