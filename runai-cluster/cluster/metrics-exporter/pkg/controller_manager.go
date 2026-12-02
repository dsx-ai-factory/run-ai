/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package pkg

import (
	"fmt"
	"log"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/metrics_exporter/pkg/reconcilers"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/scheduling/v2alpha2"
	kaiv2 "github.com/kai-scheduler/KAI-scheduler/pkg/apis/scheduling/v2"
	kubeaischedv2alpha2 "github.com/kai-scheduler/KAI-scheduler/pkg/apis/scheduling/v2alpha2"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	v1 "k8s.io/api/core/v1"
	resourcev1 "k8s.io/api/resource/v1"
	resourcev1beta1 "k8s.io/api/resource/v1beta1"
	resourcev1beta2 "k8s.io/api/resource/v1beta2"
	k8sschedulingv1 "k8s.io/api/scheduling/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/manager"
)

var scheme = runtime.NewScheme()

func registerSchemes(s *runtime.Scheme) {
	utilruntime.Must(v1.AddToScheme(s))
	// The DRA client falls back from v1 to v1beta2 and v1beta1 when a claim is not found. A version missing from
	// the scheme makes that fallback fail with an error that is not "not found", and the client then keeps using
	// that version, so later lookups keep failing even after the claim exists.
	utilruntime.Must(resourcev1.AddToScheme(s))
	utilruntime.Must(resourcev1beta2.AddToScheme(s))
	utilruntime.Must(resourcev1beta1.AddToScheme(s))
	utilruntime.Must(v2alpha2.AddToScheme(s))
	utilruntime.Must(k8sschedulingv1.AddToScheme(s))
	utilruntime.Must(kubeaischedv2alpha2.AddToScheme(s))
	utilruntime.Must(kaiv2.AddToScheme(s))
}

func CreateControllerManager(metricsListenPort string, enableLeaderElection bool) (manager.Manager, error) {
	registerSchemes(scheme)

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme: scheme,
		Metrics: metricsserver.Options{
			BindAddress: fmt.Sprintf(":%s", metricsListenPort),
		},
		LeaderElection:   enableLeaderElection,
		LeaderElectionID: "metrics-exporter.run.ai",
	})

	return mgr, err
}

func SetUpReconcilers(mgr ctrl.Manager, reconcilers []reconcilers.Reconciler) error {
	for _, r := range reconcilers {
		err := r.SetupWithManager(mgr)
		if err != nil {
			log.Printf("Failed to setup reconciler with manager, error: %v", err)
			return err
		}
	}
	return nil
}
