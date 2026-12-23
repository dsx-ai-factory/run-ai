/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package parsers_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/config"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/handlers/parsers"
)

const (
	toolkit  = "container-toolkit"
	exporter = "dcgm-exporter"
)

func nodeWithLabels(labels map[string]string) *corev1.Node {
	return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "node", Labels: labels}}
}

func gpuClusterNode() *corev1.Node {
	return nodeWithLabels(map[string]string{"nvidia.com/gpu.deploy.dra-driver": "true"})
}

func hasSelector(selectors []client.MatchingLabels, key, value string) bool {
	for _, selector := range selectors {
		if selector[key] == value {
			return true
		}
	}
	return false
}

func TestIsDeployedClusterPolicyMode(t *testing.T) {
	reader := parsers.NewNodeNvidiaComponentsReader(&config.ClusterSyncConfig{
		NodeLabelNvidiaContainerToolkit: "custom/toolkit",
		NodeLabelNvidiaDcgmExporter:     "custom/exporter",
	})

	tests := []struct {
		name      string
		labels    map[string]string
		component string
		want      bool
	}{
		{"no labels", nil, toolkit, false},
		{"gpu operator deploy label", map[string]string{"nvidia.com/gpu.deploy.container-toolkit": "true"}, toolkit, true},
		{"configured deploy label", map[string]string{"custom/exporter": "true"}, exporter, true},
		{"label not true", map[string]string{"nvidia.com/gpu.deploy.container-toolkit": "false"}, toolkit, false},
		{"label of the other component", map[string]string{"nvidia.com/gpu.deploy.dcgm-exporter": "true"}, toolkit, false},
		{"dra-driver false stays in this mode", map[string]string{"nvidia.com/gpu.deploy.dra-driver": "false", "nvidia.com/gpu.deploy.dcgm-exporter": "true"}, exporter, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, reader.IsDeployed(nodeWithLabels(tc.labels), tc.component))
		})
	}
}

func TestIsDeployedGPUClusterMode(t *testing.T) {
	reader := parsers.NewNodeNvidiaComponentsReader(&config.ClusterSyncConfig{})

	tests := []struct {
		name      string
		labels    map[string]string
		component string
		want      bool
	}{
		{"kubelet plugin is never marked by a label", map[string]string{"nvidia.com/gpu.deploy.dra-driver": "true"}, toolkit, false},
		{"dra exporter label", map[string]string{"nvidia.com/gpu.deploy.dra-driver": "true", "nvidia.com/gpu.deploy.dcgm-exporter-dra": "true"}, exporter, true},
		{"cluster policy exporter label is ignored", map[string]string{"nvidia.com/gpu.deploy.dra-driver": "true", "nvidia.com/gpu.deploy.dcgm-exporter": "true"}, exporter, false},
		{"cluster policy toolkit label is ignored", map[string]string{"nvidia.com/gpu.deploy.dra-driver": "true", "nvidia.com/gpu.deploy.container-toolkit": "true"}, toolkit, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, reader.IsDeployed(nodeWithLabels(tc.labels), tc.component))
		})
	}
}

func TestPodNameClusterPolicyMode(t *testing.T) {
	reader := parsers.NewNodeNvidiaComponentsReader(&config.ClusterSyncConfig{})
	node := nodeWithLabels(nil)

	tests := []struct {
		name      string
		component string
		want      string
	}{
		{"container toolkit", toolkit, "nvidia-container-toolkit"},
		{"dcgm exporter", exporter, "nvidia-dcgm-exporter"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, reader.PodName(node, tc.component))
		})
	}
}

func TestPodNameGPUClusterMode(t *testing.T) {
	reader := parsers.NewNodeNvidiaComponentsReader(&config.ClusterSyncConfig{})
	node := gpuClusterNode()

	tests := []struct {
		name      string
		component string
		want      string
	}{
		{"dra driver kubelet plugin", toolkit, "nvidia-dra-driver-kubelet-plugin"},
		{"dcgm exporter dra", exporter, "nvidia-dcgm-exporter-dra"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, reader.PodName(node, tc.component))
		})
	}
}

func TestPodSelectorsClusterPolicyMode(t *testing.T) {
	reader := parsers.NewNodeNvidiaComponentsReader(&config.ClusterSyncConfig{})
	node := nodeWithLabels(nil)

	t.Run("container toolkit", func(t *testing.T) {
		selectors := reader.PodSelectors(node, toolkit)
		require.Len(t, selectors, 8, "4 app values x 2 label keys")
		require.True(t, hasSelector(selectors, "app", "nvidia-container-toolkit-daemonset"))
		require.True(t, hasSelector(selectors, "app.kubernetes.io/name", "container-toolkit"))
		require.False(t, hasSelector(selectors, "app", "nvidia-dra-driver-kubelet-plugin"))
	})

	t.Run("dcgm exporter", func(t *testing.T) {
		selectors := reader.PodSelectors(node, exporter)
		require.Len(t, selectors, 8, "4 app values x 2 label keys")
		require.True(t, hasSelector(selectors, "app", "nvidia-dcgm-exporter-daemonset"))
		require.True(t, hasSelector(selectors, "app.kubernetes.io/name", "dcgm-exporter"))
		require.False(t, hasSelector(selectors, "app", "nvidia-dcgm-exporter-dra"))
	})
}

func TestPodSelectorsGPUClusterMode(t *testing.T) {
	reader := parsers.NewNodeNvidiaComponentsReader(&config.ClusterSyncConfig{})
	node := gpuClusterNode()

	t.Run("dra driver kubelet plugin", func(t *testing.T) {
		selectors := reader.PodSelectors(node, toolkit)
		require.Len(t, selectors, 2, "1 app value x 2 label keys")
		require.True(t, hasSelector(selectors, "app", "nvidia-dra-driver-kubelet-plugin"))
		require.True(t, hasSelector(selectors, "app.kubernetes.io/name", "nvidia-dra-driver-kubelet-plugin"))
		require.False(t, hasSelector(selectors, "app.kubernetes.io/name", "nvidia-dra-driver"))
		require.False(t, hasSelector(selectors, "app.kubernetes.io/name", "nvidia-dra-driver-gpu"))
		require.False(t, hasSelector(selectors, "app", "nvidia-container-toolkit"))
	})

	t.Run("dcgm exporter dra", func(t *testing.T) {
		selectors := reader.PodSelectors(node, exporter)
		require.Len(t, selectors, 4, "2 app values x 2 label keys")
		require.True(t, hasSelector(selectors, "app", "nvidia-dcgm-exporter-dra"))
		require.True(t, hasSelector(selectors, "app.kubernetes.io/name", "dcgm-exporter-dra"))
		require.False(t, hasSelector(selectors, "app", "nvidia-dcgm-exporter"))
	})
}
