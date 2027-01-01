/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package data

import (
	"testing"

	corev1 "k8s.io/api/core/v1"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
)

func TestMultiDevicePodGPUMemory(t *testing.T) {
	const requestKey = "nvidia.com/container.worker.gpu-memory.request"

	t.Run("three devices with 9G each", func(t *testing.T) {
		pod := &corev1.Pod{}
		pod.Spec.Containers = []corev1.Container{{Name: "worker"}}
		pod.Annotations = map[string]string{
			constants.AnnotationGpuFractionDevices:    "3",
			requestKey:                                "9G",
			constants.PodAllocatedGpuMemoryAnnotation: "27000",
		}

		requested, limits := GetPodResources(pod)
		allocated := GetPodAllocatedResources(pod, running)
		if requested.GpuMemoryMegaBytes != 27000 || limits.GpuMemoryMegaBytes != 27000 || allocated.GpuMemoryMegaBytes != 27000 {
			t.Fatalf("got requested=%v limit=%v allocated=%v MB, want 27000 MB each",
				requested.GpuMemoryMegaBytes, limits.GpuMemoryMegaBytes, allocated.GpuMemoryMegaBytes)
		}
	})

	t.Run("two devices with legacy memory request and env limit", func(t *testing.T) {
		pod := &corev1.Pod{}
		pod.Spec.Containers = []corev1.Container{{
			Name: "worker",
			Env:  []corev1.EnvVar{{Name: constants.GpuMemoryLimitEnvVar, Value: "600M"}},
		}}
		pod.Annotations = map[string]string{
			constants.AnnotationGpuFractionDevices: "2",
			constants.AnnotationGpuMemory:          "500",
			requestKey:                             "500Mi",
		}

		requested, limits := GetPodResources(pod)
		if requested.GpuMemoryMegaBytes != 1000 || limits.GpuMemoryMegaBytes != 1200 {
			t.Fatalf("got requested=%v limit=%v MB, want 1000 and 1200 MB", requested.GpuMemoryMegaBytes, limits.GpuMemoryMegaBytes)
		}
	})
}
