/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package data

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func runningPod(name, nodePool string, gpus int64) corev1.Pod {
	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: "ns",
			Labels:    map[string]string{"runai/node-pool": nodePool},
		},
		Spec: corev1.PodSpec{
			NodeName:   "node-" + nodePool,
			Containers: []corev1.Container{{Name: "c"}},
		},
		Status: corev1.PodStatus{Phase: corev1.PodRunning},
	}
	if gpus > 0 {
		q := *resource.NewQuantity(gpus, resource.DecimalSI)
		pod.Spec.Containers[0].Resources = corev1.ResourceRequirements{
			Requests: corev1.ResourceList{"nvidia.com/gpu": q},
			Limits:   corev1.ResourceList{"nvidia.com/gpu": q},
		}
	}
	return pod
}

var _ = Describe("GetNodePoolOfWorkload", func() {
	var master, worker1, worker2 corev1.Pod

	BeforeEach(func() {
		master = runningPod("wl-master-0", "cpu-pool", 0)
		worker1 = runningPod("wl-worker-0", "gpu-pool", 1)
		worker2 = runningPod("wl-worker-1", "gpu-pool", 1)
	})

	get := func(pods ...corev1.Pod) string {
		pool, err := GetNodePoolOfWorkload(context.Background(), pods, fake.NewClientBuilder().Build())
		Expect(err).NotTo(HaveOccurred())
		return pool
	}

	It("returns empty for no pods", func() {
		Expect(get()).To(Equal(""))
	})

	It("reports the GPU pool regardless of pod order when a GPU-less master is in another pool", func() {
		Expect(get(master, worker1, worker2)).To(Equal("gpu-pool"))
		Expect(get(worker1, master, worker2)).To(Equal("gpu-pool"))
		Expect(get(worker2, worker1, master)).To(Equal("gpu-pool"))
	})

	It("ignores a pending GPU-less master when GPU workers are bound", func() {
		pending := master
		pending.Labels = nil
		pending.Spec.NodeName = ""
		pending.Status.Phase = corev1.PodPending
		Expect(get(pending, worker1, worker2)).To(Equal("gpu-pool"))
	})

	It("falls back to all pods when none request GPUs", func() {
		other := runningPod("wl-other", "cpu-pool", 0)
		Expect(get(master, other)).To(Equal("cpu-pool"))
	})

	It("is stable across orders when GPU pods disagree, using the first by name", func() {
		a := runningPod("a", "pool-b", 1)
		b := runningPod("b", "pool-a", 1)
		Expect(get(a, b)).To(Equal("pool-b"))
		Expect(get(b, a)).To(Equal("pool-b"))
	})
})
