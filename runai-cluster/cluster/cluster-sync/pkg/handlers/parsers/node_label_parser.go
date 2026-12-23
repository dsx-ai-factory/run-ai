/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package parsers

import (
	"fmt"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/config"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	nvidiaComponentContainerToolkit = "container-toolkit"
	nvidiaComponentDcgmExporter     = "dcgm-exporter"

	gpuClusterNodeLabelKey = "nvidia.com/gpu.deploy.dra-driver"
	gpuOperatorDeployLabel = "nvidia.com/gpu.deploy."
)

var nvidiaComponentNameToConditionType = map[string]string{
	nvidiaComponentContainerToolkit: MissingNvidiaContainerToolkit,
	nvidiaComponentDcgmExporter:     MissingNvidiaDcgmExporter,
}

type NvidiaComponentsReader interface {
	DeployedLabels(component string) []string
	PodSelectors(component string) []client.MatchingLabels
	PodName(component string) string
}

// NodeNvidiaComponentsReader unites the readers of both modes and picks the one that fits the node.
type NodeNvidiaComponentsReader struct {
	gpuClusterNodeLabelKey string
	clusterPolicy          NvidiaComponentsReader
	gpuCluster             NvidiaComponentsReader
}

func NewNodeNvidiaComponentsReader(cfg *config.ClusterSyncConfig) *NodeNvidiaComponentsReader {
	draDriverLabel := gpuClusterNodeLabelKey
	if cfg.NodeLabelNvidiaDraDriver != "" {
		draDriverLabel = cfg.NodeLabelNvidiaDraDriver
	}
	return &NodeNvidiaComponentsReader{
		gpuClusterNodeLabelKey: draDriverLabel,
		clusterPolicy:          NewClusterPolicyNodeLabelsReader(cfg.NodeLabelNvidiaContainerToolkit, cfg.NodeLabelNvidiaDcgmExporter),
		gpuCluster:             NewGPUClusterNodeLabelsReader(cfg.NodeLabelNvidiaDcgmExporterDra),
	}
}

func (r *NodeNvidiaComponentsReader) readerFor(node *corev1.Node) NvidiaComponentsReader {
	if node.Labels[r.gpuClusterNodeLabelKey] == "true" {
		return r.gpuCluster
	}
	return r.clusterPolicy
}

// IsDeployed tells whether one of the node labels that mark the component as deployed is set to "true".
func (r *NodeNvidiaComponentsReader) IsDeployed(node *corev1.Node, component string) bool {
	for _, label := range r.readerFor(node).DeployedLabels(component) {
		if node.Labels[label] == "true" {
			return true
		}
	}
	return false
}

func (r *NodeNvidiaComponentsReader) PodSelectors(node *corev1.Node, component string) []client.MatchingLabels {
	return r.readerFor(node).PodSelectors(component)
}

func (r *NodeNvidiaComponentsReader) PodName(node *corev1.Node, component string) string {
	return r.readerFor(node).PodName(component)
}

type nvidiaComponentSpec struct {
	deployedLabels []string
	podSelectors   []client.MatchingLabels
	podName        string
}

func deployLabels(defaultLabel, configuredLabel string) []string {
	labels := []string{defaultLabel}
	if configuredLabel != "" {
		labels = append(labels, configuredLabel)
	}
	return labels
}

// ClusterPolicyNodeLabelsReader is the mode with a device plugin: container-toolkit and dcgm-exporter.
type ClusterPolicyNodeLabelsReader struct {
	components map[string]nvidiaComponentSpec
}

func NewClusterPolicyNodeLabelsReader(containerToolkitLabel, dcgmExporterLabel string) *ClusterPolicyNodeLabelsReader {
	return &ClusterPolicyNodeLabelsReader{
		components: map[string]nvidiaComponentSpec{
			nvidiaComponentContainerToolkit: {
				deployedLabels: deployLabels(gpuOperatorDeployLabel+nvidiaComponentContainerToolkit, containerToolkitLabel),
				podSelectors:   clusterPolicyPodSelectors(nvidiaComponentContainerToolkit),
				podName:        "nvidia-" + nvidiaComponentContainerToolkit,
			},
			nvidiaComponentDcgmExporter: {
				deployedLabels: deployLabels(gpuOperatorDeployLabel+nvidiaComponentDcgmExporter, dcgmExporterLabel),
				podSelectors:   clusterPolicyPodSelectors(nvidiaComponentDcgmExporter),
				podName:        "nvidia-" + nvidiaComponentDcgmExporter,
			},
		},
	}
}

func (r *ClusterPolicyNodeLabelsReader) DeployedLabels(component string) []string {
	return r.components[component].deployedLabels
}

func (r *ClusterPolicyNodeLabelsReader) PodSelectors(component string) []client.MatchingLabels {
	return r.components[component].podSelectors
}

func (r *ClusterPolicyNodeLabelsReader) PodName(component string) string {
	return r.components[component].podName
}

func clusterPolicyPodSelectors(component string) []client.MatchingLabels {
	// different gpu-operator versions have different labels on the components
	return appLabelSelectors(
		fmt.Sprintf("nvidia-%s", component), fmt.Sprintf("nvidia-%s-daemonset", component),
		fmt.Sprintf("%s-daemonset", component), component,
	)
}

type GPUClusterNodeLabelsReader struct {
	components map[string]nvidiaComponentSpec
}

func NewGPUClusterNodeLabelsReader(dcgmExporterDraLabel string) *GPUClusterNodeLabelsReader {
	return &GPUClusterNodeLabelsReader{
		components: map[string]nvidiaComponentSpec{
			nvidiaComponentContainerToolkit: {
				podSelectors: appLabelSelectors("nvidia-dra-driver-kubelet-plugin", "nvidia-dra-driver", "nvidia-dra-driver-gpu"),
				podName:      "nvidia-dra-driver-kubelet-plugin",
			},
			nvidiaComponentDcgmExporter: {
				deployedLabels: deployLabels(gpuOperatorDeployLabel+"dcgm-exporter-dra", dcgmExporterDraLabel),
				podSelectors:   appLabelSelectors("nvidia-dcgm-exporter-dra", "dcgm-exporter-dra"),
				podName:        "nvidia-dcgm-exporter-dra",
			},
		},
	}
}

func (r *GPUClusterNodeLabelsReader) DeployedLabels(component string) []string {
	return r.components[component].deployedLabels
}

func (r *GPUClusterNodeLabelsReader) PodSelectors(component string) []client.MatchingLabels {
	return r.components[component].podSelectors
}

func (r *GPUClusterNodeLabelsReader) PodName(component string) string {
	return r.components[component].podName
}

func appLabelSelectors(appValues ...string) []client.MatchingLabels {
	appKeys := []string{"app", "app.kubernetes.io/name"}

	result := []client.MatchingLabels{}
	for _, appValue := range appValues {
		for _, appKey := range appKeys {
			result = append(result, client.MatchingLabels{appKey: appValue})
		}
	}

	return result
}
