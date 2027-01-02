/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"testing"

	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	rclient "sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	scheme_init "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/scheme-init"
	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
)

type podMonitorFixture struct {
	k8s         rclient.Client
	runaiConfig *runv1.RunaiConfig
	ctx         context.Context
}

func newPodMonitorFixture() *podMonitorFixture {
	runaiConfig := &runv1.RunaiConfig{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "runai",
			Namespace: "runai",
		},
	}
	runaiConfig.SetDefaultsWhereNeeded()
	return &podMonitorFixture{
		k8s:         fake.NewClientBuilder().WithScheme(scheme_init.Scheme()).Build(),
		runaiConfig: runaiConfig,
		ctx:         context.Background(),
	}
}

func (f *podMonitorFixture) buildPodMonitor(t *testing.T) *monitoringv1.PodMonitor {
	t.Helper()
	object, err := PodMonitorForRunaiConfig(f.ctx, f.k8s, f.runaiConfig)
	require.NoError(t, err)
	podMonitor, ok := object.(*monitoringv1.PodMonitor)
	require.True(t, ok)
	return podMonitor
}

func TestPodMonitor(t *testing.T) {
	t.Run("is created in the RunaiConfig namespace", func(t *testing.T) {
		podMonitor := newPodMonitorFixture().buildPodMonitor(t)

		assert.Equal(t, "runai", podMonitor.Namespace)
		assert.Equal(t, "gpu-fractioning-metrics", podMonitor.Name)
	})

	t.Run("selects the fractiond pods metricsd runs inside", func(t *testing.T) {
		podMonitor := newPodMonitorFixture().buildPodMonitor(t)

		assert.Equal(t, map[string]string{
			"app.kubernetes.io/component":  "fractiond",
			"app.kubernetes.io/managed-by": "gpu-fractioning",
		}, podMonitor.Spec.Selector.MatchLabels)
	})

	t.Run("targets the namespace gpu-fractioning is installed into", func(t *testing.T) {
		podMonitor := newPodMonitorFixture().buildPodMonitor(t)

		assert.Equal(t, []string{"runai"}, podMonitor.Spec.NamespaceSelector.MatchNames)
	})

	t.Run("scrapes the metricsd endpoint", func(t *testing.T) {
		podMonitor := newPodMonitorFixture().buildPodMonitor(t)

		require.Len(t, podMonitor.Spec.PodMetricsEndpoints, 1)
		endpoint := podMonitor.Spec.PodMetricsEndpoints[0]
		require.NotNil(t, endpoint.Port)
		assert.Equal(t, "metrics", *endpoint.Port)
		assert.Equal(t, "/metrics", endpoint.Path)
	})

	// Without this the scrape replaces pod and namespace with metricsd's own, and the
	// pod-to-GPU mapping the recording rules join on is lost.
	t.Run("keeps the labels metricsd puts on the series", func(t *testing.T) {
		podMonitor := newPodMonitorFixture().buildPodMonitor(t)

		assert.True(t, podMonitor.Spec.PodMetricsEndpoints[0].HonorLabels)
	})

	// The metric names are set on GpuFractioningConfig, not rewritten at scrape time.
	t.Run("does not relabel the metrics", func(t *testing.T) {
		podMonitor := newPodMonitorFixture().buildPodMonitor(t)

		assert.Empty(t, podMonitor.Spec.PodMetricsEndpoints[0].MetricRelabelConfigs)
		assert.Empty(t, podMonitor.Spec.PodMetricsEndpoints[0].RelabelConfigs)
	})

	t.Run("follows the RunaiConfig namespace rather than a fixed one", func(t *testing.T) {
		f := newPodMonitorFixture()
		f.runaiConfig.Namespace = "runai-tenant"

		podMonitor := f.buildPodMonitor(t)

		assert.Equal(t, "runai-tenant", podMonitor.Namespace)
		assert.Equal(t, []string{"runai-tenant"}, podMonitor.Spec.NamespaceSelector.MatchNames)
	})

	t.Run("Status", func(t *testing.T) {
		t.Run("is not ready while the pod monitor is absent from the cluster", func(t *testing.T) {
			f := newPodMonitorFixture()

			status, err := PodMonitorStatus(f.ctx, f.k8s, f.runaiConfig)

			require.NoError(t, err)
			assert.False(t, status.Ready)
		})

		t.Run("is ready once the pod monitor exists", func(t *testing.T) {
			f := newPodMonitorFixture()
			existing := f.buildPodMonitor(t)
			existing.UID = types.UID("a-uid")
			require.NoError(t, f.k8s.Create(f.ctx, existing))

			status, err := PodMonitorStatus(f.ctx, f.k8s, f.runaiConfig)

			require.NoError(t, err)
			assert.True(t, status.Ready)
		})
	})
}
