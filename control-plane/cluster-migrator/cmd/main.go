/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"os/signal"
	"syscall"
	"time"

	migrator_config "github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/database"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/internal/rollout"
	nodepoolsystemsettings_migration "github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/nodepoolsystemsettings/migration"
	orgclient "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"

	_ "github.com/dsx-ai-factory/run-ai/runai-common-packages/fips"
)

var conf *migrator_config.ConfigData

func init() {
	logging.Init(nil)
	migrator_config.Init()
	conf = config.Get[*migrator_config.ConfigData]()
	runaidb.SetLogger(logging.Actual())
	if err := runaidb.Init(nil); err != nil {
		logging.Fatalf("Failed to initialize database: %v", err)
	}
	if err := database.Init(conf); err != nil {
		logging.Fatalf("Failed to initialize database clients: %v", err)
	}
}

func main() {
	defer func() {
		if err := runaidb.Close(); err != nil {
			logging.Errorf("Failed to close database: %v", err)
		}
	}()

	if conf.OrgUnitServiceURL == "" {
		logging.Fatalf("ORG_UNIT_SERVICE_URL is required for scheduling migration")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	waitCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	err := rollout.WaitForWriters(waitCtx, conf)
	cancel()
	if err != nil {
		logging.Fatalf("Waiting for scheduling writers: %v", err)
	}
	client := orgclient.NewOrgUnitClient(conf.OrgUnitServiceURL)
	if err := nodepoolsystemsettings_migration.MigrateScheduling(ctx, conf, client); err != nil {
		logging.Fatalf("Node pool scheduling migration failed: %v", err)
	}
	logging.Infof("Cluster migrator job completed.")
}
