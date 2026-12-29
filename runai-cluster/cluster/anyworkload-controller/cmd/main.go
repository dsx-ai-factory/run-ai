/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

// Run:ai's anyworkload-controller binary: a thin consumer of the dromos library
// that wires the Run:AI / KAI conventions the dromos plugins do not own.
package main

import (
	"fmt"
	"os"
	"time"

	rcpconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/rs/zerolog/log"
	ctrl "sigs.k8s.io/controller-runtime"

	snapshotv1alpha1 "github.com/ai-dynamo/snapshot/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/anyworkload-controller/internal/argoworkflows"
	anyworkloadconfig "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/anyworkload-controller/internal/config"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/anyworkload-controller/internal/mnnvlconv"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/anyworkload-controller/internal/ownership"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/anyworkload-controller/internal/restart"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/anyworkload-controller/internal/snapshotrestore"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/anyworkload-controller/plugins/networking"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/anyworkload-controller/plugins/personalcreds"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/anyworkload-controller/plugins/restartrules"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/anyworkload-controller/plugins/snapshots"
	scheme_init "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/scheme-init"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/app"
	dromosconfig "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/config"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/plugins/mnnvl"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/plugins/nodeaffinity"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/plugins/storage"

	_ "github.com/dsx-ai-factory/run-ai/runai-common-packages/fips"
)

func main() {
	if err := run(); err != nil {
		log.Error().Err(err).Msg("anyworkload-controller exited with error")
		os.Exit(1)
	}
}

func run() error {
	if err := rcpconfig.Register[*dromosconfig.DromosConfig](); err != nil {
		return fmt.Errorf("register dromos config: %w", err)
	}
	if err := rcpconfig.Register[*anyworkloadconfig.Config](); err != nil {
		return fmt.Errorf("register anyworkload-controller config: %w", err)
	}
	cfg := rcpconfig.Get[*anyworkloadconfig.Config]()
	networkingIntegration := networking.NewIntegration()

	options := []app.Option{
		app.WithScheme(scheme_init.Scheme()),
		app.WithConfig(rcpconfig.Get[*dromosconfig.DromosConfig]()),
		app.WithPlugins(networkingIntegration.Build, personalcreds.New, argoworkflows.NewImagePullPlugin, storage.New, nodeaffinity.New, mnnvl.NewBuilder(
			mnnvl.WithPodAffinityProvider(mnnvlconv.ProvidePodAffinity),
			mnnvl.WithWorkloadLabelStampDisabled(),
		)),
		app.WithManagerSetup(
			argoworkflows.NewSetup(),
			networkingIntegration.NewSetup(),
			ownership.NewSetup(),
		),
	}
	if cfg.RestartEnabled {
		log.Info().Msg("restart reconcilers enabled")
		options = append(options,
			app.WithManagerSetup(restart.NewSetup(
				cfg.RestartMaxConcurrentReconciles,
				time.Duration(cfg.RestartFrameworkDeletionTimeoutSec)*time.Second,
			)),
			app.WithPlugins(restartrules.NewBuilder(cfg.RestartAllowedServiceAccounts)),
		)
	}

	// Before the plugin checks a workload: a profile is refused on a Snapshot too old for it.
	snapshots.InstalledSnapshot = cfg.SnapshotVersion

	// Registered with or without Snapshot: the pod labels it stamps depend only on
	// the workload's opt-in, so installing or removing Snapshot never rolls a workload.
	snapshotIntegration := snapshots.NewIntegration(cfg.SnapshotEnabled, cfg.AgentNodeSelector())
	options = append(options, app.WithPlugins(snapshotIntegration.Build))

	// Set by the operator from Snapshot's CRDs being present — the same fact that
	// gates the webhook configuration, so the configuration and the path it
	// routes to appear and disappear together.
	if cfg.SnapshotEnabled {
		log.Info().
			Str("agentNodeSelector", cfg.SnapshotAgentNodeSelector).
			Bool("seccompProfileApplied", cfg.SnapshotSeccompProfileApplied).
			Msg("snapshot integration enabled")
		options = append(options,
			// Before the plugin builds its watches on Snapshot's kinds; manager setups run later.
			app.WithSchemeBuilders(snapshotv1alpha1.AddToScheme),
			app.WithManagerSetup(snapshotrestore.NewSetup(cfg.AgentNodeSelector(), cfg.SnapshotSeccompProfileApplied)),
			app.WithManagerSetup(snapshotIntegration.NewSetup()),
		)
	} else {
		log.Debug().Msg("snapshot integration inactive")
	}

	return app.RunController(ctrl.SetupSignalHandler(), options...)
}
