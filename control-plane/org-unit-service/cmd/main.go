/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub"

	audit "github.com/dsx-ai-factory/run-ai/control-plane/audit-service/pkg/client"
	auth_client "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	clusters_api "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/scheduling"
	clients "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/clients/backend"
	org_unit_config "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/database"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/helper_job"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/overtime_metrics_writer"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/pubsub"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/resources_sync"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/router"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/settings"
	tenants_api "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/client"
	workloads_client "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client"
	datavolumes_service_client "github.com/dsx-ai-factory/run-ai/runai-clients/datavolumes-service-client"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaihttp"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/s3"
	setting "github.com/dsx-ai-factory/run-ai/runai-common-packages/setting"

	"github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/metrics"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/tracing"

	_ "github.com/dsx-ai-factory/run-ai/runai-common-packages/fips"
)

func init() {
	logging.Init(nil)
	metrics.Init(nil)
	tracing.Init(nil)
	audit.Init(nil)
	if err := org_unit_config.Init(); err != nil {
		logging.Fatalf("failed to init configuration: %v", err)
	}
	runaidb.SetLogger(logging.Actual())
	if err := runaidb.Init(nil); err != nil {
		logging.Fatalf("failed to initialize database: %v", err)
	}
	sqlDB, err := runaidb.DB().Actual().DB()
	if err != nil {
		logging.Fatalf("Failed to initialize scheduling guard: %v", err)
	}
	scheduling.Default = scheduling.NewOrgUnitGuard(sqlDB)

	backendClient := clients.NewBackendClient(config.Get[*org_unit_config.Server]().TempBackendSettingsUrl)
	setting.Init(&setting.SettingConfig{
		BackendClient: backendClient,
	}, nil)
	if err := setting.Register[*settings.LimitQuotaOverSubscription](); err != nil {
		logging.Errorf("Failed to register LimitQuotaOverSubscription setting: %v", err)
	}

	err = cache.Init(nil)
	if err != nil {
		logging.Errorf("Failed to initialize cache: %v", err)
	}
	database.ClearCache()
	auth_client.Init(nil)
	if !helper_job.ShouldRunAsJob() {
		pubsub.Init()
	}
	s3.Init(nil)
	logging.Infof("Initializing cluster capabilities checker")
	serverConf := config.Get[*org_unit_config.Server]()
	generalConf := config.Get[*org_unit_config.General]()
	checker.InitClusterCapabilitiesChecker(serverConf.ClustersServiceUrl, nil, generalConf.LogLevel)
}

func main() {
	serverConf := config.Get[*org_unit_config.Server]()

	tmClient := tenants_api.NewTenantsManagerClient(serverConf.TenantsManagerUrl)
	clusterClient := clusters_api.NewClusterClient(serverConf.ClustersServiceUrl)

	if helper_job.ShouldRunAsJob() {
		startHelperJob(tmClient, clusterClient)
	}

	runSettingsMigration()

	logging.Infof("Starting Run:AI org-unit-service")

	var wait time.Duration
	flag.DurationVar(&wait, "graceful-timeout", time.Second*15, "the duration for which the server gracefully wait for existing connections to finish - e.g. 15s or 1m")
	flag.Parse()

	clustersClient := clusters_api.NewCachedClusterClient(serverConf.ClustersServiceUrl)
	workloadsClient := workloads_client.NewWorkloadsClient(serverConf.WorkloadsServiceUrl)
	dvsClient := datavolumes_service_client.NewDatavolumesClient(serverConf.DatavolumesServiceUrl)

	authorizationClient := auth_client.NewAuthorizationClient()

	runaihttp.ServeHTTP(
		router.CreateRouter(authorizationClient, clustersClient, tmClient, workloadsClient, dvsClient),
		nil,
	)

	logging.Infof("Shutting down org-unit-service")
	runaipubsub.Close()
	os.Exit(0)
}

func runSettingsMigration() {
	logging.Infof("running settings migration...")
	var errs []error
	if err := setting.Migrate[*settings.LimitQuotaOverSubscription](); err != nil {
		errs = append(errs, fmt.Errorf("LimitQuotaOverSubscription: %s", err.Error()))
	}
	if len(errs) > 0 {
		logging.Fatalf("failed to migrate settings: %v", errors.Join(errs...))
	}
	logging.Infof("settings migration completed successfully")
}

func startHelperJob(tenantsClient tenants_api.ITenantsManager, clusterClient clusters_api.IClusterClient) {
	logging.Infof("Starting Run:AI org-unit-helper")

	stopper := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	defer func() {
		close(stopper)
		cancel()
	}()

	overtime_metrics_writer.InitGoRoutines(ctx, stopper, tenantsClient)
	resources_sync.InitGoRoutines(ctx, stopper, tenantsClient, clusterClient)
	database.InitCleaner(stopper)

	<-stopper
	os.Exit(0)
}
