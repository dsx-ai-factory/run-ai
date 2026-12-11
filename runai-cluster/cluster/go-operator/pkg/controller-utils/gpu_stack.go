/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controller_utils

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	v1 "k8s.io/api/core/v1"
	nodev1 "k8s.io/api/node/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	clusterconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
)

const (
	GPUStackNameOperator = "gpu-operator"
	GPUStackNameKrab     = "krab"
	GPUStackNameNone     = "none"

	nvidiaOperandLabelPrefix = "nvidia.com/gpu.deploy."
	kataRuntimeNodeLabel     = "katacontainers.io/kata-runtime"

	gpuStackCacheTTL = 5 * time.Minute
)

type GPUStackCapabilities struct {
	GPUNodes            bool
	HostGPUMetrics      bool
	GPUNodeLabels       bool
	NvidiaOperandLabels bool
	KataNodes           bool
}

func (c GPUStackCapabilities) StackName() string {
	switch {
	case c.NvidiaOperandLabels || c.HostGPUMetrics:
		return GPUStackNameOperator
	case c.KataNodes:
		return GPUStackNameKrab
	default:
		return GPUStackNameNone
	}
}

func (c GPUStackCapabilities) HasGPUStackWithoutOperator() bool {
	return c.GPUNodes && !c.HostGPUMetrics && !c.NvidiaOperandLabels
}

type gpuStackCache struct {
	mu           sync.Mutex
	capabilities GPUStackCapabilities
	detectedAt   time.Time
}

var stackCache = &gpuStackCache{}

func GPUStack(ctx context.Context, k8sReader client.Reader) GPUStackCapabilities {
	stackCache.mu.Lock()
	defer stackCache.mu.Unlock()

	if !stackCache.detectedAt.IsZero() && time.Since(stackCache.detectedAt) < gpuStackCacheTTL {
		return stackCache.capabilities
	}

	stackCache.capabilities = DetectGPUStack(ctx, k8sReader)
	stackCache.detectedAt = time.Now()
	return stackCache.capabilities
}

func InvalidateGPUStack() {
	stackCache.mu.Lock()
	defer stackCache.mu.Unlock()
	stackCache.detectedAt = time.Time{}
}

func DetectGPUStack(ctx context.Context, k8sReader client.Reader) GPUStackCapabilities {
	capabilities := GPUStackCapabilities{}

	nodes := &v1.NodeList{}
	if err := k8sReader.List(ctx, nodes); err == nil {
		for i := range nodes.Items {
			applyNodeCapabilities(&nodes.Items[i], &capabilities)
		}
	}

	if svc, err := GetDCGMExporterService(ctx, k8sReader); err == nil && svc != nil {
		capabilities.HostGPUMetrics = true
	}

	return capabilities
}

func RuntimeClassNames(ctx context.Context, k8sReader client.Reader) []string {
	runtimeClasses := &nodev1.RuntimeClassList{}
	if err := k8sReader.List(ctx, runtimeClasses); err != nil {
		return nil
	}

	names := make([]string, 0, len(runtimeClasses.Items))
	for _, runtimeClass := range runtimeClasses.Items {
		names = append(names, runtimeClass.Name)
	}
	sort.Strings(names)

	return names
}

func applyNodeCapabilities(node *v1.Node, capabilities *GPUStackCapabilities) {
	if quantity, found := node.Status.Allocatable[clusterconstants.NvidiaGpuResourceName]; found && !quantity.IsZero() {
		capabilities.GPUNodes = true
	}

	for key := range node.Labels {
		switch {
		case key == clusterconstants.NvidiaGPUProduct:
			capabilities.GPUNodeLabels = true
		case strings.HasPrefix(key, nvidiaOperandLabelPrefix):
			capabilities.NvidiaOperandLabels = true
		case key == kataRuntimeNodeLabel:
			capabilities.KataNodes = true
		}
	}
}
