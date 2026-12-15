/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"fmt"

	kaicommon "github.com/kai-scheduler/KAI-scheduler/pkg/apis/kai/v1/common"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const gpuFractioningConfigName = "default"

var (
	// gpuClusterListGVK is the GPU Operator's GPUCluster, which exists only when the operator runs
	// in GPUCluster (DRA-only) mode. A cluster runs either a ClusterPolicy or a GPUCluster.
	gpuClusterListGVK = schema.GroupVersionKind{
		Group:   "nvidia.com",
		Version: "v1alpha1",
		Kind:    "GPUClusterList",
	}

	gpuFractioningConfigGVK = schema.GroupVersionKind{
		Group:   "gpu-fractioning.kai.scheduler",
		Version: "v1alpha1",
		Kind:    "GpuFractioningConfig",
	}
)

// gpuSharingModeFor picks the GPU sharing mode kai-config is given.
//
// It is Disabled where GPU fractions cannot work, so KAI neither waits for a GpuFractioningConfig
// that will never be ready nor admits fractional pods that would stay Pending: on a GPUCluster
// (DRA-only) cluster, which supports whole GPUs only, and where the GpuFractioningConfig API is
// not installed. Everywhere else it is NvFractions.
//
// Both signals are read as unstructured objects, which the client reads straight from the API
// server, so no informer or watch permission is needed. A missing API (meta.IsNoMatchError) is the
// signal; a missing object is not. A ClusterPolicy cluster has the GpuFractioningConfig API while
// its default object is still being created, and reading that gap as "no fractions" would flip
// kai-config from Disabled to NvFractions on every fresh install.
func gpuSharingModeFor(ctx context.Context, k8sReader client.Reader) (kaicommon.GpuSharingMode, error) {
	gpuClusterMode, err := isGPUClusterMode(ctx, k8sReader)
	if err != nil {
		return "", err
	}
	if gpuClusterMode {
		return kaicommon.GpuSharingModeDisabled, nil
	}

	fractioningAvailable, err := isGpuFractioningAPIInstalled(ctx, k8sReader)
	if err != nil {
		return "", err
	}
	if !fractioningAvailable {
		return kaicommon.GpuSharingModeDisabled, nil
	}

	return kaicommon.GpuSharingModeNvFractions, nil
}

func isGPUClusterMode(ctx context.Context, k8sReader client.Reader) (bool, error) {
	gpuClusters := &unstructured.UnstructuredList{}
	gpuClusters.SetGroupVersionKind(gpuClusterListGVK)

	if err := k8sReader.List(ctx, gpuClusters); err != nil {
		if meta.IsNoMatchError(err) {
			return false, nil
		}
		return false, fmt.Errorf("failed to list GPUClusters: %w", err)
	}

	return len(gpuClusters.Items) > 0, nil
}

func isGpuFractioningAPIInstalled(ctx context.Context, k8sReader client.Reader) (bool, error) {
	config := &unstructured.Unstructured{}
	config.SetGroupVersionKind(gpuFractioningConfigGVK)

	err := k8sReader.Get(ctx, types.NamespacedName{Name: gpuFractioningConfigName}, config)
	switch {
	case err == nil, kerrors.IsNotFound(err):
		return true, nil
	case meta.IsNoMatchError(err):
		return false, nil
	default:
		return false, fmt.Errorf("failed to read GpuFractioningConfig %q: %w", gpuFractioningConfigName, err)
	}
}
