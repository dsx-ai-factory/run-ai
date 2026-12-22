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

// stubInventoryResolver is a DRAGpuResolver that also returns a fixed node GPU inventory.
type stubInventoryResolver struct {
	stubDRAResolver
	inventories    []dra.GpuInventory
	err            error
	inventoryCalls int
}

func (s *stubInventoryResolver) GetNodeGpuInventory(_ context.Context, _ string) ([]dra.GpuInventory, error) {
	s.inventoryCalls++
	return s.inventories, s.err
}

func TestCalcPodGpuResourcesNodeMemoryFromDRAInventory(t *testing.T) {
	sixteenGib := []dra.GpuInventory{{Count: 1, Product: "NVIDIA-A10G", MemoryBytes: ptr.To(draTestSixteenGibBytes)}}

	for _, tc := range []struct {
		name               string
		nodeLabelMiB       string
		resolver           *stubInventoryResolver
		wantMemoryMb       int64
		wantErr            bool
		wantInventoryCalls int
	}{
		{
			name:               "Node without the memory label: memory comes from the ResourceSlices",
			resolver:           &stubInventoryResolver{stubDRAResolver: stubDRAResolver{gpus: 2}, inventories: sixteenGib},
			wantMemoryMb:       draTestMemoryOfTwoGpusMb,
			wantInventoryCalls: 1,
		},
		{
			name:         "Node with the memory label: the label wins and the ResourceSlices are not read",
			nodeLabelMiB: draTestNodeGpuMemoryMiB,
			resolver: &stubInventoryResolver{stubDRAResolver: stubDRAResolver{gpus: 2},
				inventories: []dra.GpuInventory{{Count: 1, MemoryBytes: ptr.To(int64(1) << 40 / 1024)}}},
			wantMemoryMb: draTestMemoryOfTwoGpusMb,
		},
		{
			name: "Several GPU models on the node: the largest memory is used",
			resolver: &stubInventoryResolver{stubDRAResolver: stubDRAResolver{gpus: 2}, inventories: []dra.GpuInventory{
				{Count: 2, Product: "A", MemoryBytes: ptr.To(draTestSixteenGibBytes / 2)},
				{Count: 1, Product: "B", MemoryBytes: ptr.To(draTestSixteenGibBytes)},
				{Count: 1, Product: "C"},
			}},
			wantMemoryMb:       draTestMemoryOfTwoGpusMb,
			wantInventoryCalls: 1,
		},
		{
			name:               "ResourceSlices without memory: memory stays 0",
			resolver:           &stubInventoryResolver{stubDRAResolver: stubDRAResolver{gpus: 2}, inventories: []dra.GpuInventory{{Count: 1}}},
			wantMemoryMb:       0,
			wantInventoryCalls: 1,
		},
		{
			name: "ResourceSlices cannot be read: the error is returned so the reconcile is retried",
			resolver: &stubInventoryResolver{stubDRAResolver: stubDRAResolver{gpus: 2},
				err: errors.New("pool is incomplete")},
			wantErr:            true,
			wantInventoryCalls: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pod := draTestPod(v1.PodRunning, receivedTypeRegular, draTestClaimRef("claim"))
			kubeClient := fake.NewClientBuilder().WithObjects(draTestNodeObject(tc.nodeLabelMiB)).Build()

			podMetrics, err := calcDraTestMetrics(t, pod, kubeClient, tc.resolver)

			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, float64(2), podMetrics.GPUs)
				require.Equal(t, tc.wantMemoryMb, podMetrics.GpuMemory)
			}
			require.Equal(t, tc.wantInventoryCalls, tc.resolver.inventoryCalls)
		})
	}
}

func TestCalcPodGpuResourcesNodeMemoryWithoutInventoryGetter(t *testing.T) {
	pod := draTestPod(v1.PodRunning, receivedTypeRegular, draTestClaimRef("claim"))
	kubeClient := fake.NewClientBuilder().WithObjects(draTestNodeObject("")).Build()

	podMetrics, err := calcDraTestMetrics(t, pod, kubeClient, &stubDRAResolver{gpus: 2})

	require.NoError(t, err)
	require.Equal(t, int64(0), podMetrics.GpuMemory)
}

type stubAllocatedResolver struct {
	stubInventoryResolver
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
	return s.stubInventoryResolver.GetPodGpuInventories(ctx, pod)
}

func TestCalcPodGpuResourcesFromAllocatedDRAClaims(t *testing.T) {
	for _, tc := range []struct {
		name               string
		phase              v1.PodPhase
		nodeName           string
		resolver           *stubAllocatedResolver
		wantGpus           float64
		wantMemoryMb       int64
		wantErr            bool
		wantInventoryCalls int
	}{
		{
			name:     "allocated DRA claims provide exact count and summed memory without querying node inventory",
			phase:    v1.PodRunning,
			nodeName: draTestNode,
			resolver: &stubAllocatedResolver{
				allocated: []dra.GpuInventory{
					{Count: 1, Product: "NVIDIA-A10G", MemoryBytes: ptr.To(draTestSixteenGibBytes)},
					{Count: 1, Product: "NVIDIA-H100", MemoryBytes: ptr.To(draTestSixteenGibBytes)},
				},
			},
			wantGpus:           2,
			wantMemoryMb:       draTestMemoryOfTwoGpusMb,
			wantInventoryCalls: 0,
		},
		{
			name:     "allocated DRA claims without memory fall back to node inventory",
			phase:    v1.PodRunning,
			nodeName: draTestNode,
			resolver: &stubAllocatedResolver{
				stubInventoryResolver: stubInventoryResolver{
					inventories: []dra.GpuInventory{{Count: 1, Product: "NVIDIA-A10G", MemoryBytes: ptr.To(draTestSixteenGibBytes)}},
				},
				allocated: []dra.GpuInventory{{Count: 2, Product: "NVIDIA-A10G"}},
			},
			wantGpus:           2,
			wantMemoryMb:       draTestMemoryOfTwoGpusMb,
			wantInventoryCalls: 1,
		},
		{
			name:     "allocated DRA claims with partial memory across products fall back to node inventory",
			phase:    v1.PodRunning,
			nodeName: draTestNode,
			resolver: &stubAllocatedResolver{
				stubInventoryResolver: stubInventoryResolver{
					inventories: []dra.GpuInventory{{Count: 1, Product: "NVIDIA-A10G", MemoryBytes: ptr.To(draTestSixteenGibBytes)}},
				},
				allocated: []dra.GpuInventory{
					{Count: 1, Product: "NVIDIA-A10G", MemoryBytes: ptr.To(draTestSixteenGibBytes)},
					{Count: 1, Product: "NVIDIA-H100"},
				},
			},
			wantGpus:           2,
			wantMemoryMb:       draTestMemoryOfTwoGpusMb,
			wantInventoryCalls: 1,
		},
		{
			name:     "allocated DRA lookup error is returned",
			phase:    v1.PodRunning,
			nodeName: draTestNode,
			resolver: &stubAllocatedResolver{allocatedErr: errors.New("claim read failed")},
			wantErr:  true,
		},
		{
			name:     "scheduled pod with no allocated claims yet falls back to requested DRA claims",
			phase:    v1.PodRunning,
			nodeName: draTestNode,
			resolver: &stubAllocatedResolver{
				stubInventoryResolver: stubInventoryResolver{stubDRAResolver: stubDRAResolver{gpus: 3}},
			},
			wantGpus:           3,
			wantMemoryMb:       0,
			wantInventoryCalls: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pod := draTestPod(tc.phase, receivedTypeRegular, draTestClaimRef("claim"))
			pod.Spec.NodeName = tc.nodeName
			kubeClient := fake.NewClientBuilder().WithObjects(draTestNodeObject("")).Build()

			podMetrics, err := calcDraTestMetrics(t, pod, kubeClient, tc.resolver)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantGpus, podMetrics.GPUs)
			require.Equal(t, tc.wantMemoryMb, podMetrics.GpuMemory)
			require.Equal(t, tc.wantInventoryCalls, tc.resolver.inventoryCalls)
		})
	}
}
