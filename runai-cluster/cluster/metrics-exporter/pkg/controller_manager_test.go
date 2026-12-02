/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package pkg

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	resourcev1 "k8s.io/api/resource/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	kubefake "k8s.io/client-go/kubernetes/fake"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/dra"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/metrics_exporter/pkg/exporters/pod_exporter"
)

const draTestNamespace = "dra-ns"

func newPodWithGpuClaim(name, claimName string) *v1.Pod {
	return &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:        name,
			Namespace:   draTestNamespace,
			UID:         types.UID(name + "-uid"),
			Annotations: map[string]string{},
		},
		Spec: v1.PodSpec{
			NodeName:       "gpu-node",
			Containers:     []v1.Container{{Name: "main"}},
			ResourceClaims: []v1.PodResourceClaim{{Name: claimName, ResourceClaimName: &claimName}},
		},
		Status: v1.PodStatus{Phase: v1.PodRunning},
	}
}

func newGpuClaim(name string, gpus int64) *resourcev1.ResourceClaim {
	return &resourcev1.ResourceClaim{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: draTestNamespace},
		Spec: resourcev1.ResourceClaimSpec{Devices: resourcev1.DeviceClaim{Requests: []resourcev1.DeviceRequest{{
			Name: "gpu",
			Exactly: &resourcev1.ExactDeviceRequest{
				DeviceClassName: "gpu.nvidia.com",
				AllocationMode:  resourcev1.DeviceAllocationModeExactCount,
				Count:           gpus,
			},
		}}}},
	}
}

func gpuNumDevices(t *testing.T, parser *dra.DRAParser, cachedClient client.Client, pod *v1.Pod) (string, error) {
	t.Helper()
	exporter := pod_exporter.NewPodExporter(context.TODO(), cachedClient, pod, pod_exporter.WithDRAGpuResolver(parser))
	return exporter.GetGpuNumDevices()
}

// The cache of the manager only serves the types registered in its scheme, so this test builds its client with the
// scheme that the manager uses.
func TestManagerSchemeLetsTheParserRecoverFromAMissingClaim(t *testing.T) {
	testScheme := runtime.NewScheme()
	registerSchemes(testScheme)
	cachedClient := fake.NewClientBuilder().WithScheme(testScheme).WithObjects(newGpuClaim("other-claim", 1)).Build()
	parser := dra.NewDRAParser(cachedClient, kubefake.NewClientset())

	_, err := gpuNumDevices(t, parser, cachedClient, newPodWithGpuClaim("late-pod", "late-claim"))
	require.Error(t, err, "Claim that is not in the cache yet: returns an error")

	numDevices, err := gpuNumDevices(t, parser, cachedClient, newPodWithGpuClaim("other-pod", "other-claim"))
	require.NoError(t, err, "Other pod after a missing claim: lookup is not affected")
	require.Equal(t, "1", numDevices)

	require.NoError(t, cachedClient.Create(context.TODO(), newGpuClaim("late-claim", 2)))

	numDevices, err = gpuNumDevices(t, parser, cachedClient, newPodWithGpuClaim("late-pod", "late-claim"))
	require.NoError(t, err, "Claim that appeared in the cache: lookup succeeds with the same parser")
	require.Equal(t, "2", numDevices)
}
