/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package pod_mutators

import (
	"testing"

	"github.com/stretchr/testify/assert"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	clusterconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
)

func podRequestingGpu(gpus string) *v1.Pod {
	return &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: testNamespaceName},
		Spec: v1.PodSpec{
			Containers: []v1.Container{
				{
					Name: "main",
					Resources: v1.ResourceRequirements{
						Limits: v1.ResourceList{"nvidia.com/gpu": resource.MustParse(gpus)},
					},
				},
			},
		},
	}
}

func TestMutateGpuWorkloadLabel(t *testing.T) {
	mutator := createMutator(testNamespaceName, false)

	pod := podRequestingGpu("1")
	assert.NoError(t, mutator.mutateGpuWorkloadLabel(pod, nil))
	assert.Equal(t, "true", pod.Labels[clusterconstants.GpuWorkloadLabel])
}

func TestMutateGpuWorkloadLabelWithoutGpuRequest(t *testing.T) {
	mutator := createMutator(testNamespaceName, false)

	pod := &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: testNamespaceName},
		Spec:       v1.PodSpec{Containers: []v1.Container{{Name: "main"}}},
	}

	assert.NoError(t, mutator.mutateGpuWorkloadLabel(pod, nil))
	assert.NotContains(t, pod.Labels, clusterconstants.GpuWorkloadLabel)
}

func TestMutateGpuWorkloadLabelWithZeroGpus(t *testing.T) {
	mutator := createMutator(testNamespaceName, false)

	pod := podRequestingGpu("0")
	assert.NoError(t, mutator.mutateGpuWorkloadLabel(pod, nil))
	assert.NotContains(t, pod.Labels, clusterconstants.GpuWorkloadLabel)
}
