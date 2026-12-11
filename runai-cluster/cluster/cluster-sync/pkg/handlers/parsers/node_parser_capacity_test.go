/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package parsers

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	clusterconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
)

var _ = Describe("GPU info without vendor labels", func() {
	nodeWithCapacity := func(labels map[string]string, gpus int64) *corev1.Node {
		return &corev1.Node{
			ObjectMeta: metav1.ObjectMeta{Name: "node", Labels: labels},
			Status: corev1.NodeStatus{
				Capacity: corev1.ResourceList{
					clusterconstants.NvidiaGpuResourceName: *resource.NewQuantity(gpus, resource.DecimalSI),
				},
			},
		}
	}

	It("reports the advertised count when the GPU product label is missing", func() {
		gpuInfo := getGpuInfo(nodeWithCapacity(map[string]string{}, 4))

		Expect(gpuInfo).ToNot(BeNil())
		Expect(gpuInfo.GpuCount).To(Equal(int32(4)))
		Expect(gpuInfo.GpuType).To(BeEmpty())
	})

	It("prefers the vendor labels when they are present", func() {
		gpuInfo := getGpuInfo(nodeWithCapacity(map[string]string{
			NvidiaGpuTypeLabelKey:  "NVIDIA-A10",
			NvidiaGpuCountLabelKey: "2",
		}, 4))

		Expect(gpuInfo).ToNot(BeNil())
		Expect(gpuInfo.GpuType).To(Equal("NVIDIA-A10"))
		Expect(gpuInfo.GpuCount).To(Equal(int32(2)))
	})

	It("reports no GPU info for a node that advertises none", func() {
		node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "cpu-node"}}

		Expect(getGpuInfo(node)).To(BeNil())
	})
})
