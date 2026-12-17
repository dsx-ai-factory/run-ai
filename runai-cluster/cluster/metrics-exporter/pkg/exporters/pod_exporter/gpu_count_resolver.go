/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package pod_exporter

import (
	"context"
	"fmt"
	"strconv"

	v1 "k8s.io/api/core/v1"

	clustercommonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
)

// GPUResolver returns the number of GPUs a pod requests through its DRA claims.
type GPUResolver interface {
	ResolvePodRequestedGpuCount(ctx context.Context, pod *v1.Pod) (int64, error)
}

// gpuSource counts the GPUs that one source gives to a pod.
type gpuSource interface {
	count(ctx context.Context, pod *v1.Pod) (int64, error)
}

// GpuCountResolver counts the GPUs of a pod and owns the precedence between the sources. Supporting a new source,
// or a new combination of sources, only changes this file.
type GpuCountResolver struct {
	fraction gpuSource
	// requested sources add up: a pod can have a GPU in its spec and another in a claim.
	requested []gpuSource
}

func NewGpuCountResolver(draResolver GPUResolver) *GpuCountResolver {
	return &GpuCountResolver{
		fraction: fractionDevicesSource{},
		requested: []gpuSource{
			specRequestSource{},
			draClaimSource{resolver: draResolver},
		},
	}
}

// Resolve applies the precedence rules:
//  1. A pod that does not hold GPUs yet, or anymore, has none.
//  2. A fraction pod has the devices of its fraction. Its spec and claims are not added.
//  3. Any other pod has the sum of the GPUs it requested.
func (r *GpuCountResolver) Resolve(ctx context.Context, pod *v1.Pod) (int64, error) {
	if !isActivePod(pod) {
		return 0, nil
	}

	if isFractionPod(pod) {
		return r.fraction.count(ctx, pod)
	}

	total := int64(0)
	for _, source := range r.requested {
		gpus, err := source.count(ctx, pod)
		if err != nil {
			return 0, err
		}
		total += gpus
	}
	return total, nil
}

type fractionDevicesSource struct{}

func (fractionDevicesSource) count(_ context.Context, pod *v1.Pod) (int64, error) {
	numDevices, found := pod.Annotations[numberOfDevicesAnnotationName]
	if !found {
		return 1, nil
	}

	gpus, err := strconv.ParseInt(numDevices, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s annotation %q of pod %s/%s: %w",
			numberOfDevicesAnnotationName, numDevices, pod.Namespace, pod.Name, err)
	}
	return gpus, nil
}

type specRequestSource struct{}

func (specRequestSource) count(_ context.Context, pod *v1.Pod) (int64, error) {
	return specRequestedGpus(pod), nil
}

type draClaimSource struct {
	resolver GPUResolver
}

func (s draClaimSource) count(ctx context.Context, pod *v1.Pod) (int64, error) {
	if s.resolver == nil || len(pod.Spec.ResourceClaims) == 0 {
		return 0, nil
	}

	gpus, err := s.resolver.ResolvePodRequestedGpuCount(ctx, pod)
	if err != nil {
		return 0, fmt.Errorf("failed to resolve DRA gpus of pod %s/%s: %w", pod.Namespace, pod.Name, err)
	}
	return gpus, nil
}

func specRequestedGpus(pod *v1.Pod) int64 {
	gpus := int64(0)
	for _, container := range pod.Spec.Containers {
		nvidiaGpuRequest := container.Resources.Requests[clustercommonconstants.NvidiaGpuResourceName]
		gpus += nvidiaGpuRequest.Value()
		amdGpuRequest := container.Resources.Requests[constants.AmdGpuResourceName]
		gpus += amdGpuRequest.Value()
	}
	return gpus
}

func isActivePod(pod *v1.Pod) bool {
	podStatus := getPodStatus(pod)
	for _, status := range activeUsedStatuses {
		if podStatus == status {
			return true
		}
	}
	return false
}

func isFractionPod(pod *v1.Pod) bool {
	return pod.Annotations[receivedResourceTypeAnnotationName] == clustercommonconstants.ReceivedTypeFraction
}
