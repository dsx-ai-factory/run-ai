/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package pod

import (
	"context"
	"errors"
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/dra"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/status-updater/pkg/controllers/metadata"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

const a100GpuProductName = "NVIDIA-A100-SXM4-40GB"

func TestGetDeviceComputePortions_A100(t *testing.T) {
	portion, err := getDeviceComputePortions(a100GpuProductName)
	assert.Nil(t, err)
	assert.Equal(t, defaultComputePortions, portion)
}

func TestGetDeviceComputePortions_H100(t *testing.T) {
	portion, err := getDeviceComputePortions("NVIDIA-H100-80GB-HBM3")
	require.NoError(t, err)
	assert.Equal(t, defaultComputePortions, portion)
}

func TestGetDeviceComputePortions_NotMIG(t *testing.T) {
	_, err := getDeviceComputePortions("Tesla-T4")
	assert.NotNil(t, err)
}

func TestGetGpuRequest_NoGpuRequest(t *testing.T) {
	assert.Equal(t, float64(0), GetGpuRequest(&v1.Pod{}))
}

func TestGetGpuRequest_NvidiaGpu(t *testing.T) {
	pod := &v1.Pod{
		Spec: v1.PodSpec{
			Containers: []v1.Container{{
				Resources: v1.ResourceRequirements{
					Requests: v1.ResourceList{gpuResourceName: resource.MustParse("2")},
				},
			}},
		},
	}
	assert.Equal(t, float64(2), GetGpuRequest(pod))
}

func TestGetGpuRequest_AmdGpu(t *testing.T) {
	pod := &v1.Pod{
		Spec: v1.PodSpec{
			Containers: []v1.Container{{
				Resources: v1.ResourceRequirements{
					Requests: v1.ResourceList{amdGpuResourceName: resource.MustParse("3")},
				},
			}},
		},
	}
	assert.Equal(t, float64(3), GetGpuRequest(pod))
}

func TestGetGpuRequest_ValidFractionAnnotation(t *testing.T) {
	pod := &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Annotations: map[string]string{gpuFractionAnnotation: "0.5"},
		},
	}
	assert.Equal(t, 0.5, GetGpuRequest(pod))
}

func TestGetGpuRequest_OutOfRangeFractionAnnotationIgnored(t *testing.T) {
	pod := &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Annotations: map[string]string{gpuFractionAnnotation: "1.5"},
		},
	}
	assert.Equal(t, float64(0), GetGpuRequest(pod))
}

func TestGetGpuRequest_InvalidFractionAnnotationIgnored(t *testing.T) {
	pod := &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Annotations: map[string]string{gpuFractionAnnotation: "not-a-float"},
		},
	}
	assert.Equal(t, float64(0), GetGpuRequest(pod))
}

func TestGetGpuFractionsCount_MissingAnnotationDefaultsTo1(t *testing.T) {
	assert.Equal(t, int64(1), GetGpuFractionsCount(&v1.Pod{}))
}

func TestGetGpuFractionsCount_PositiveInteger(t *testing.T) {
	pod := &v1.Pod{ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{gpuFractionsCountName: "4"}}}
	assert.Equal(t, int64(4), GetGpuFractionsCount(pod))
}

func TestGetGpuFractionsCount_ZeroDefaultsTo1(t *testing.T) {
	pod := &v1.Pod{ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{gpuFractionsCountName: "0"}}}
	assert.Equal(t, int64(1), GetGpuFractionsCount(pod))
}

func TestGetGpuFractionsCount_NegativeDefaultsTo1(t *testing.T) {
	pod := &v1.Pod{ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{gpuFractionsCountName: "-2"}}}
	assert.Equal(t, int64(1), GetGpuFractionsCount(pod))
}

func TestGetGpuFractionsCount_InvalidStringDefaultsTo1(t *testing.T) {
	pod := &v1.Pod{ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{gpuFractionsCountName: "abc"}}}
	assert.Equal(t, int64(1), GetGpuFractionsCount(pod))
}

func TestGetRequestedMigDevices(t *testing.T) {
	pod := &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Annotations: map[string]string{
				"nvidia.com/mig-1g.5gb":  "2",
				"nvidia.com/mig-3g.20gb": "invalid",
				"other-annotation":       "1",
			},
		},
	}

	got := GetRequestedMigDevices(pod)
	assert.Equal(t, map[string]int64{"1g.5gb": 2}, got)
}

func TestSumGpuInventory_Empty(t *testing.T) {
	count, mem := sumGpuInventory(nil)
	assert.Equal(t, int64(0), count)
	assert.Equal(t, float64(0), mem)
}

func TestSumGpuInventory_AllEntriesHaveMemory(t *testing.T) {
	const gib = int64(1024 * 1024 * 1024)
	count, mem := sumGpuInventory([]dra.GpuInventory{
		{Count: 2, MemoryBytes: ptr.To(16 * gib)},
		{Count: 1, MemoryBytes: ptr.To(32 * gib)},
	})
	assert.Equal(t, int64(3), count)
	assert.Equal(t, float64(64*gib), mem)
}

func TestSumGpuInventory_MissingMemoryZeroesTotalMemory(t *testing.T) {
	const gib = int64(1024 * 1024 * 1024)
	count, mem := sumGpuInventory([]dra.GpuInventory{
		{Count: 2, MemoryBytes: ptr.To(16 * gib)},
		{Count: 1, MemoryBytes: nil},
	})
	assert.Equal(t, int64(3), count)
	assert.Equal(t, float64(0), mem)
}

func TestExtractGpuAndMemoryFromMigResourceName_Valid(t *testing.T) {
	gpu, mem, err := extractGpuAndMemoryFromMigResourceName("nvidia.com/mig-3g.20gb")
	require.NoError(t, err)
	assert.Equal(t, 3, gpu)
	assert.Equal(t, 20, mem)
}

func TestExtractGpuAndMemoryFromMigResourceName_Invalid(t *testing.T) {
	_, _, err := extractGpuAndMemoryFromMigResourceName("invalid-mig-name")
	require.Error(t, err)
}

func TestCalcPodGpuResources_UnknownResourceType(t *testing.T) {
	pod := &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:        "pod-1",
			Namespace:   "ns-1",
			Annotations: map[string]string{receivedResourceAnnotationName: "UnknownType"},
		},
		Spec:   v1.PodSpec{NodeName: "node-1"},
		Status: v1.PodStatus{Phase: v1.PodRunning},
	}

	err := CalcPodGpuResources(context.Background(), pod, &metadata.PodMetadata{}, nil, nil)
	require.Error(t, err)
}

func newCoreV1Scheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	require.NoError(t, v1.AddToScheme(scheme))
	return scheme
}

func TestGetNodeSingleGpuMemory_GfdLabelInMib(t *testing.T) {
	node := &v1.Node{
		ObjectMeta: metav1.ObjectMeta{
			Name:   "node-1",
			Labels: map[string]string{nodeGpuMemoryLabelName: "16384"},
		},
	}
	c := fake.NewClientBuilder().WithScheme(newCoreV1Scheme(t)).WithObjects(node).Build()

	got, err := getNodeSingleGpuMemory(context.Background(), &v1.Pod{Spec: v1.PodSpec{NodeName: "node-1"}}, c)
	require.NoError(t, err)
	assert.InDelta(t, convertMibToMb(16384), got, 1e-6)
}

func TestGetNodeSingleGpuMemory_GfdLabelInBytesOver1TibConvertedToMib(t *testing.T) {
	node := &v1.Node{
		ObjectMeta: metav1.ObjectMeta{
			Name:   "node-1",
			Labels: map[string]string{nodeGpuMemoryLabelName: "17179869184"}, // 16 GiB in bytes
		},
	}
	c := fake.NewClientBuilder().WithScheme(newCoreV1Scheme(t)).WithObjects(node).Build()

	got, err := getNodeSingleGpuMemory(context.Background(), &v1.Pod{Spec: v1.PodSpec{NodeName: "node-1"}}, c)
	require.NoError(t, err)
	assert.InDelta(t, convertMibToMb(16384), got, 1e-6)
}

func TestGetNodeSingleGpuMemory_NodeNotFoundReturnsError(t *testing.T) {
	c := fake.NewClientBuilder().WithScheme(newCoreV1Scheme(t)).Build()
	_, err := getNodeSingleGpuMemory(context.Background(), &v1.Pod{Spec: v1.PodSpec{NodeName: "missing-node"}}, c)
	require.Error(t, err)
}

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

// Value of nvidia.com/gpu.product published by GPU Feature Discovery on an RTX PRO 6000 Max-Q node.
const rtxPro6000GpuProductName = "NVIDIA-RTX-PRO-6000-Blackwell-Max-Q-Workstation-Edition"

func TestGetDeviceComputePortions_RTXPro6000(t *testing.T) {
	portion, err := getDeviceComputePortions(rtxPro6000GpuProductName)
	assert.Nil(t, err)
	assert.Equal(t, float64(4), portion)
}

// newRunningMigPod returns a running pod scheduled on mixed-node that requests quantity of migResource in its limits
// (no MIG request when migResource is empty).
func newRunningMigPod(annotations map[string]string, migResource string, quantity string) *v1.Pod {
	pod := &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "mig-pod", Namespace: "ns", Annotations: annotations},
		Spec: v1.PodSpec{
			NodeName: "mixed-node",
			Containers: []v1.Container{{
				Name: "c",
				Resources: v1.ResourceRequirements{
					Limits: v1.ResourceList{},
				},
			}},
		},
		Status: v1.PodStatus{Phase: v1.PodRunning},
	}
	if migResource != "" {
		pod.Spec.Containers[0].Resources.Limits[v1.ResourceName(migResource)] = resource.MustParse(quantity)
	}
	return pod
}

// TestGetDeviceComputePortions_Blackwell checks the compute slices per GPU product against the NVIDIA MIG user guide.
func TestGetDeviceComputePortions_Blackwell(t *testing.T) {
	// Compute slices per GPU from the NVIDIA MIG user guide (supported MIG profiles).
	tests := map[string]float64{
		"NVIDIA-H200":                   7,
		"NVIDIA-B200":                   7,
		"NVIDIA-GB200":                  7,
		"NVIDIA-B300-SXM6-AC":           7,
		"NVIDIA-RTX-PRO-5000-Blackwell": 2,
		rtxPro6000GpuProductName:        4,
		"NVIDIA-RTX-PRO-6000-Blackwell-Server-Edition": 4,
	}
	for product, expected := range tests {
		t.Run(product, func(t *testing.T) {
			portion, err := getDeviceComputePortions(product)
			assert.Nil(t, err)
			assert.Equal(t, expected, portion)
		})
	}
}

// TestCalcPodGpuResources_MigOnMixedNode covers MIG accounting on a mig.strategy=mixed node, where the scheduler may
// leave the runai-mig-device annotation empty and the allocation comes from the requested MIG resources.
func TestCalcPodGpuResources_MigOnMixedNode(t *testing.T) {
	mig := map[string]string{receivedResourceAnnotationName: receivedTypeMigInstance}
	withDevice := func(device string) map[string]string {
		return map[string]string{receivedResourceAnnotationName: receivedTypeMigInstance, migDeviceAnnotationName: device}
	}

	tests := map[string]struct {
		gpuProduct  string
		annotations map[string]string
		migResource string
		quantity    string
		// second MIG profile requested by the same container, with quantity 1
		extraMigResource string
		expected         float64
		expectErr        bool
	}{
		"mig-device annotation wins over the request": {
			annotations: withDevice(`{"name":"nvidia.com/mig-2g.48gb"}`),
			migResource: "nvidia.com/mig-1g.24gb", quantity: "1", expected: 0.5,
		},
		"missing mig-device annotation falls back to the request": {
			annotations: mig, migResource: "nvidia.com/mig-1g.24gb", quantity: "1", expected: 0.25,
		},
		"empty mig-device annotation falls back to the request": {
			annotations: withDevice(""), migResource: "nvidia.com/mig-2g.48gb", quantity: "1", expected: 0.5,
		},
		"mig-device annotation without a name falls back to the request": {
			annotations: withDevice(`{}`), migResource: "nvidia.com/mig-1g.24gb", quantity: "1", expected: 0.25,
		},
		"mig-device annotation with an empty name falls back to the request": {
			annotations: withDevice(`{"name":""}`), migResource: "nvidia.com/mig-1g.24gb", quantity: "1", expected: 0.25,
		},
		"invalid mig-device annotation is an error": {
			annotations: withDevice(`{`), migResource: "nvidia.com/mig-1g.24gb", quantity: "1", expectErr: true,
		},
		"no mig-device annotation and no mig request is an error": {
			annotations: mig, expectErr: true,
		},
		"every requested mig profile is summed": {
			annotations: mig, migResource: "nvidia.com/mig-1g.24gb", quantity: "1",
			extraMigResource: "nvidia.com/mig-2g.48gb", expected: 0.75,
		},
		"requested quantity is taken into account": {
			annotations: mig, migResource: "nvidia.com/mig-1g.24gb", quantity: "2", expected: 0.5,
		},
		"whole gpu profile": {
			annotations: mig, migResource: "nvidia.com/mig-4g.96gb", quantity: "1", expected: 1,
		},
		"annotation profile with media extensions suffix": {
			annotations: withDevice(`{"name":"nvidia.com/mig-1g.24gb+me"}`),
			migResource: "nvidia.com/mig-1g.24gb.me", quantity: "1", expected: 0.25,
		},
		// the NVIDIA device plugin publishes "+" as "." in the resource name (strings.ReplaceAll in internal/rm)
		"requested profile with media extensions suffix": {
			annotations: mig, migResource: "nvidia.com/mig-1g.24gb.me", quantity: "1", expected: 0.25,
		},
		"requested profile with all media extensions suffix": {
			annotations: mig, migResource: "nvidia.com/mig-2g.48gb.me.all", quantity: "1", expected: 0.5,
		},
		"requested profile without media extensions suffix": {
			annotations: mig, migResource: "nvidia.com/mig-1g.24gb-me", quantity: "1", expected: 0.25,
		},
		"seven slice gpu": {
			gpuProduct:  "NVIDIA-B200",
			annotations: mig, migResource: "nvidia.com/mig-1g.23gb", quantity: "7", expected: 1,
		},
		"unsupported gpu product is an error": {
			gpuProduct:  "Tesla-T4",
			annotations: mig, migResource: "nvidia.com/mig-1g.5gb", quantity: "1", expectErr: true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			gpuProduct := tc.gpuProduct
			if gpuProduct == "" {
				gpuProduct = rtxPro6000GpuProductName
			}
			node := &v1.Node{ObjectMeta: metav1.ObjectMeta{
				Name:   "mixed-node",
				Labels: map[string]string{nodeGpuTypeLabelName: gpuProduct, "nvidia.com/mig.strategy": "mixed"},
			}}
			kubeClient := fake.NewClientBuilder().WithObjects(node).Build()
			pod := newRunningMigPod(tc.annotations, tc.migResource, tc.quantity)
			if tc.extraMigResource != "" {
				pod.Spec.Containers[0].Resources.Limits[v1.ResourceName(tc.extraMigResource)] = resource.MustParse("1")
			}
			podMeta := metadata.PodMetadata{Status: TranslatePodStatus(pod)}

			// MIG pods are not resolved through DRA, so no resolver is needed.
			err := CalcPodGpuResources(context.Background(), pod, &podMeta, kubeClient, nil)

			if tc.expectErr {
				assert.NotNil(t, err)
				return
			}
			assert.Nil(t, err)
			assert.InDelta(t, tc.expected, podMeta.MigGPUs, 1e-9)
			assert.Equal(t, running, podMeta.Status)
		})
	}
}
