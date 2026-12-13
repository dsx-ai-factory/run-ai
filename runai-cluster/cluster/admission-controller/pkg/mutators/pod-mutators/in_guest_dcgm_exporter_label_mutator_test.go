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

func createInGuestGpuMetricsMutator() *PodMutator {
	mutator := createMutator(testNamespaceName, false)
	mutator.params.InGuestGpuMetrics = true
	return mutator
}

func TestMutateInGuestDcgmExporterLabel(t *testing.T) {
	mutator := createInGuestGpuMetricsMutator()

	pod := podRequestingGpu("1")
	assert.NoError(t, mutator.mutateInGuestDcgmExporterLabel(pod, nil))
	assert.Equal(t, "true", pod.Labels[clusterconstants.LabelInGuestDcgmExporter])
}

func TestMutateInGuestDcgmExporterLabelWithoutGpuRequest(t *testing.T) {
	mutator := createInGuestGpuMetricsMutator()

	pod := &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: testNamespaceName},
		Spec:       v1.PodSpec{Containers: []v1.Container{{Name: "main"}}},
	}

	assert.NoError(t, mutator.mutateInGuestDcgmExporterLabel(pod, nil))
	assert.NotContains(t, pod.Labels, clusterconstants.LabelInGuestDcgmExporter)
}

func TestMutateInGuestDcgmExporterLabelWithZeroGpus(t *testing.T) {
	mutator := createInGuestGpuMetricsMutator()

	pod := podRequestingGpu("0")
	assert.NoError(t, mutator.mutateInGuestDcgmExporterLabel(pod, nil))
	assert.NotContains(t, pod.Labels, clusterconstants.LabelInGuestDcgmExporter)
}

func TestMutateInGuestDcgmExporterLabelOnAGpuOperatorCluster(t *testing.T) {
	mutator := createMutator(testNamespaceName, false)

	pod := podRequestingGpu("1")
	assert.NoError(t, mutator.mutateInGuestDcgmExporterLabel(pod, nil))
	assert.NotContains(t, pod.Labels, clusterconstants.LabelInGuestDcgmExporter)
}
