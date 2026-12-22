/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package nodepoolsystemsettings_test

import (
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/integdb"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	dbconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/config"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"k8s.io/utils/ptr"
)

func TestLegacyNodepoolSchedulingUpgrade(t *testing.T) {
	config.Init()
	conf, cleanup, err := integdb.SetupPostgresDB(&integdb.IntegdbConfig{
		Schema:           "cluster_service",
		MigrationDirPath: "file://../../cluster-service/pkg/database/migrations",
	})
	require.NoError(t, err)
	t.Cleanup(cleanup)
	conf.UseServiceSession = ptr.To(false)
	conf.Migration.TargetVersion = ptr.To("03000003")
	require.NoError(t, runaidb.Init(conf))
	t.Cleanup(func() { require.NoError(t, runaidb.Close()) })

	db := runaidb.DB().Actual()
	clusterID := uuid.NewString()
	require.NoError(t, db.Exec("INSERT INTO clusters(id, name, tenant_id, version) VALUES (?, 'legacy', 1, '3.0.30')", clusterID).Error)

	// A 3.0 writer omits allow_limits and can insert between migration files.
	const insert = `INSERT INTO nodepools
		(name, tenant_id, cluster_id, cluster_name, phase, created_at, updated_at, created_by, updated_by, allow_adjustable_weights)
		VALUES (?, 1, ?, 'legacy', 'Ready', now(), now(), 'test', 'test', ?)`
	require.NoError(t, db.Exec(insert, "before", clusterID, true).Error)
	require.NoError(t, runaidb.Migrate(&runaidb.MigrationParams{
		Direction:     dbconfig.MigrationDirectionUp,
		TargetVersion: ptr.To("03010003"),
	}))
	require.NoError(t, db.Exec(insert, "between", clusterID, false).Error)
	require.NoError(t, db.Exec(insert, "explicit", clusterID, false).Error)
	require.NoError(t, db.Exec("UPDATE nodepools SET allow_limits = false WHERE name = 'explicit'").Error)

	// Some databases already ran the original 03010003 with a false default.
	require.NoError(t, db.Exec("ALTER TABLE nodepools ALTER COLUMN allow_limits SET DEFAULT false").Error)
	require.NoError(t, runaidb.Migrate(&runaidb.MigrationParams{Direction: dbconfig.MigrationDirectionUp}))
	require.NoError(t, db.Exec(insert, "after", clusterID, false).Error)

	// Even a pool with no org unit usage must still accept the first quota, rank or limit after upgrade.
	var pools []models.Nodepool
	require.NoError(t, db.Find(&pools).Error)
	require.Len(t, pools, 4)
	for _, pool := range pools {
		require.True(t, pool.AllowQuota, pool.Name)
		require.True(t, pool.AllowRanks, pool.Name)
		require.Equal(t, pool.Name != "explicit", pool.AllowLimits, pool.Name)
		require.Equal(t, pool.Name == "before", pool.AllowAdjustableWeights, pool.Name)
		require.False(t, pool.AllowCpuQuota, pool.Name)
	}
}
