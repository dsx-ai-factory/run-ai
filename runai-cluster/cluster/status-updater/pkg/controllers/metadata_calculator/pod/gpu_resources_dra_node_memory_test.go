/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package pod

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/dra"
)

const draTestSixteenGibBytes = int64(16384) * 1024 * 1024

type stubAllocatedResolver struct {
	stubDRAResolver
	allocated    []dra.GpuInventory
	allocatedErr error
}

func (s *stubAllocatedResolver) GetPodGpuInventories(ctx context.Context, pod *v1.Pod) ([]dra.GpuInventory, error) {
	if len(pod.Spec.NodeName) > 0 {
		if s.allocatedErr != nil {
			return nil, s.allocatedErr
		}
		if len(s.allocated) > 0 {
			return s.allocated, nil
		}
	}
	return s.stubDRAResolver.GetPodGpuInventories(ctx, pod)
}

func TestCalcPodGpuResourcesFromAllocatedDRAClaims_ExactCountAndSummedMemory(t *testing.T) {
	pod := draTestPod(v1.PodRunning, receivedTypeRegular, draTestClaimRef("claim"))
	pod.Spec.NodeName = draTestNode
	kubeClient := fake.NewClientBuilder().WithObjects(draTestNodeObject("")).Build()
	resolver := &stubAllocatedResolver{
		allocated: []dra.GpuInventory{
			{Count: 1, Product: "NVIDIA-A10G", MemoryBytes: ptr.To(draTestSixteenGibBytes)},
			{Count: 1, Product: "NVIDIA-H100", MemoryBytes: ptr.To(draTestSixteenGibBytes)},
		},
	}

	podMetrics, err := calcDraTestMetrics(t, pod, kubeClient, resolver)
	require.NoError(t, err)
	require.Equal(t, float64(2), podMetrics.GPUs)
	require.Equal(t, draTestMemoryOfTwoGpusMb, podMetrics.GpuMemory)
}

func TestCalcPodGpuResourcesFromAllocatedDRAClaims_WithoutMemoryLeavesMemoryZero(t *testing.T) {
	pod := draTestPod(v1.PodRunning, receivedTypeRegular, draTestClaimRef("claim"))
	pod.Spec.NodeName = draTestNode
	kubeClient := fake.NewClientBuilder().WithObjects(draTestNodeObject("")).Build()
	resolver := &stubAllocatedResolver{
		allocated: []dra.GpuInventory{{Count: 2, Product: "NVIDIA-A10G"}},
	}

	podMetrics, err := calcDraTestMetrics(t, pod, kubeClient, resolver)
	require.NoError(t, err)
	require.Equal(t, float64(2), podMetrics.GPUs)
	require.Equal(t, int64(0), podMetrics.GpuMemory)
}

func TestCalcPodGpuResourcesFromAllocatedDRAClaims_PartialMemoryLeavesMemoryZero(t *testing.T) {
	pod := draTestPod(v1.PodRunning, receivedTypeRegular, draTestClaimRef("claim"))
	pod.Spec.NodeName = draTestNode
	kubeClient := fake.NewClientBuilder().WithObjects(draTestNodeObject("")).Build()
	resolver := &stubAllocatedResolver{
		allocated: []dra.GpuInventory{
			{Count: 1, Product: "NVIDIA-A10G", MemoryBytes: ptr.To(draTestSixteenGibBytes)},
			{Count: 1, Product: "NVIDIA-H100"},
		},
	}

	podMetrics, err := calcDraTestMetrics(t, pod, kubeClient, resolver)
	require.NoError(t, err)
	require.Equal(t, float64(2), podMetrics.GPUs)
	require.Equal(t, int64(0), podMetrics.GpuMemory)
}

func TestCalcPodGpuResourcesFromAllocatedDRAClaims_LookupErrorReturned(t *testing.T) {
	pod := draTestPod(v1.PodRunning, receivedTypeRegular, draTestClaimRef("claim"))
	pod.Spec.NodeName = draTestNode
	kubeClient := fake.NewClientBuilder().WithObjects(draTestNodeObject("")).Build()
	resolver := &stubAllocatedResolver{allocatedErr: errors.New("claim read failed")}

	_, err := calcDraTestMetrics(t, pod, kubeClient, resolver)
	require.Error(t, err)
}

func TestCalcPodGpuResourcesFromAllocatedDRAClaims_NoAllocatedClaimsFallsBackToRequested(t *testing.T) {
	pod := draTestPod(v1.PodRunning, receivedTypeRegular, draTestClaimRef("claim"))
	pod.Spec.NodeName = draTestNode
	kubeClient := fake.NewClientBuilder().WithObjects(draTestNodeObject("")).Build()
	resolver := &stubAllocatedResolver{
		stubDRAResolver: stubDRAResolver{gpus: 3},
	}

	podMetrics, err := calcDraTestMetrics(t, pod, kubeClient, resolver)
	require.NoError(t, err)
	require.Equal(t, float64(3), podMetrics.GPUs)
	require.Equal(t, int64(0), podMetrics.GpuMemory)
}
