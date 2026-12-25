/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package pod_exporter

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	clustercommonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
)

func asFractionPod(pod *v1.Pod, numDevices string) *v1.Pod {
	pod.Annotations[receivedResourceTypeAnnotationName] = clustercommonconstants.ReceivedTypeFraction
	if numDevices != "" {
		pod.Annotations[numberOfDevicesAnnotationName] = numDevices
	}
	return pod
}

func TestGpuCountResolverPrecedence(t *testing.T) {
	for _, tc := range []struct {
		name         string
		pod          *v1.Pod
		draGpus      int64
		want         int64
		wantResolves int
	}{
		{
			name:         "Pod that is not scheduled yet with a spec GPU and a claim: has no GPUs and DRA is not read",
			pod:          newUnscheduledDRATestPod(),
			draGpus:      2,
			want:         0,
			wantResolves: 0,
		},
		{
			name:         "Succeeded pod with a spec GPU and a claim: has no GPUs and DRA is not read",
			pod:          withFirstContainerGPURequest(newDRATestPod(v1.PodSucceeded, draClaimRef("claim")), "1"),
			draGpus:      2,
			want:         0,
			wantResolves: 0,
		},
		{
			name: "Fraction pod with 2 devices, a spec GPU and a claim: has 2 GPUs and DRA is not read",
			pod: asFractionPod(
				withFirstContainerGPURequest(newDRATestPod(v1.PodRunning, draClaimRef("claim")), "1"), "2"),
			draGpus:      4,
			want:         2,
			wantResolves: 0,
		},
		{
			name:         "Fraction pod without the devices annotation: has 1 GPU",
			pod:          asFractionPod(newDRATestPod(v1.PodRunning), ""),
			draGpus:      4,
			want:         1,
			wantResolves: 0,
		},
		{
			name:         "Pod with only a spec request of 3 GPUs: has 3 GPUs and DRA is not read",
			pod:          withFirstContainerGPURequest(newDRATestPod(v1.PodRunning), "3"),
			draGpus:      4,
			want:         3,
			wantResolves: 0,
		},
		{
			name:         "Pod with only a claim of 2 GPUs: has 2 GPUs",
			pod:          newDRATestPod(v1.PodRunning, draClaimRef("claim")),
			draGpus:      2,
			want:         2,
			wantResolves: 1,
		},
		{
			name:         "Pod with a spec request of 1 GPU and a claim of 2 GPUs: has 3 GPUs",
			pod:          withFirstContainerGPURequest(newDRATestPod(v1.PodRunning, draClaimRef("claim")), "1"),
			draGpus:      2,
			want:         3,
			wantResolves: 1,
		},
		{
			name: "Pod with an AMD request of 2 GPUs: has 2 GPUs",
			pod: func() *v1.Pod {
				pod := newDRATestPod(v1.PodRunning)
				pod.Spec.Containers[0].Resources.Requests = v1.ResourceList{
					constants.AmdGpuResourceName: resource.MustParse("2"),
				}
				return pod
			}(),
			draGpus:      4,
			want:         2,
			wantResolves: 0,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &draStubResolver{gpus: tc.draGpus}

			gpus, err := NewGpuCountResolver(stub).Resolve(context.TODO(), tc.pod)

			require.NoError(t, err)
			require.Equal(t, tc.want, gpus)
			require.Equal(t, tc.wantResolves, stub.calls)
		})
	}
}

func TestGpuCountResolverReturnsDRALookupFailureAndRecovers(t *testing.T) {
	pod := withFirstContainerGPURequest(newDRATestPod(v1.PodRunning, draClaimRef("claim")), "1")
	stub := &draStubResolver{gpus: 2, failures: 1}
	resolver := NewGpuCountResolver(stub)

	gpus, err := resolver.Resolve(context.TODO(), pod)
	require.Error(t, err)
	require.Contains(t, err.Error(), "failed to resolve DRA gpus of pod")
	require.Equal(t, int64(0), gpus, "a failed lookup must not report the spec GPUs alone")

	gpus, err = resolver.Resolve(context.TODO(), pod)
	require.NoError(t, err)
	require.Equal(t, int64(3), gpus)
}

func TestGpuCountResolverWithoutDRAResolverIgnoresClaims(t *testing.T) {
	pod := withFirstContainerGPURequest(newDRATestPod(v1.PodRunning, draClaimRef("claim")), "1")

	gpus, err := NewGpuCountResolver(nil).Resolve(context.TODO(), pod)

	require.NoError(t, err)
	require.Equal(t, int64(1), gpus)
}

func TestGpuCountResolverRejectsInvalidFractionDevices(t *testing.T) {
	pod := asFractionPod(newDRATestPod(v1.PodRunning), "two")

	gpus, err := NewGpuCountResolver(nil).Resolve(context.TODO(), pod)

	require.Error(t, err)
	require.Contains(t, err.Error(), numberOfDevicesAnnotationName)
	require.Equal(t, int64(0), gpus)
}

func newUnscheduledDRATestPod() *v1.Pod {
	pod := withFirstContainerGPURequest(newDRATestPod(v1.PodPending, draClaimRef("claim")), "1")
	pod.Spec.NodeName = ""
	return pod
}
