/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controller_utils

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	v1 "k8s.io/api/core/v1"
	nodev1 "k8s.io/api/node/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	clusterconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
)

func gpuStackNode(name string, gpus int64, labels map[string]string) *v1.Node {
	node := &v1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: name, Labels: labels},
	}
	if gpus > 0 {
		node.Status.Allocatable = v1.ResourceList{
			clusterconstants.NvidiaGpuResourceName: *resource.NewQuantity(gpus, resource.DecimalSI),
		}
	}
	return node
}

var _ = Describe("GPU stack detection", func() {
	scheme := runtime.NewScheme()
	Expect(v1.AddToScheme(scheme)).To(Succeed())

	It("reports the gpu-operator stack when the operand labels are present", func() {
		node := gpuStackNode("operator-node", 2, map[string]string{
			clusterconstants.NvidiaGPUProduct: "NVIDIA-A10",
			"nvidia.com/gpu.deploy.driver":    "true",
			"nvidia.com/gpu.deploy.dcgm":      "true",
			clusterconstants.GpuCountLabel:    "2",
		})
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(node).Build()

		capabilities := DetectGPUStack(context.Background(), fakeClient)

		Expect(capabilities.GPUNodes).To(BeTrue())
		Expect(capabilities.GPUNodeLabels).To(BeTrue())
		Expect(capabilities.NvidiaOperandLabels).To(BeTrue())
		Expect(capabilities.KataNodes).To(BeFalse())
		Expect(capabilities.StackName()).To(Equal(GPUStackNameOperator))
		Expect(capabilities.HasKrabGPUStack()).To(BeFalse())
	})

	It("reports the krab stack when a node runs the kata runtime without vendor labels", func() {
		node := gpuStackNode("kata-node", 1, map[string]string{
			kataRuntimeNodeLabel: "true",
		})
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(node).Build()

		capabilities := DetectGPUStack(context.Background(), fakeClient)

		Expect(capabilities.GPUNodes).To(BeTrue())
		Expect(capabilities.GPUNodeLabels).To(BeFalse())
		Expect(capabilities.NvidiaOperandLabels).To(BeFalse())
		Expect(capabilities.KataNodes).To(BeTrue())
		Expect(capabilities.HostGPUMetrics).To(BeFalse())
		Expect(capabilities.StackName()).To(Equal(GPUStackNameKrab))
		Expect(capabilities.HasKrabGPUStack()).To(BeTrue())
	})

	It("reports no krab stack for GPU nodes that carry neither kata nor vendor labels", func() {
		node := gpuStackNode("bare-gpu-node", 1, nil)
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(node).Build()

		capabilities := DetectGPUStack(context.Background(), fakeClient)

		Expect(capabilities.GPUNodes).To(BeTrue())
		Expect(capabilities.KataNodes).To(BeFalse())
		Expect(capabilities.StackName()).To(Equal(GPUStackNameNone))
		Expect(capabilities.HasKrabGPUStack()).To(BeFalse())
	})

	It("lists the runtime classes installed on the cluster", func() {
		runtimeClassScheme := runtime.NewScheme()
		Expect(nodev1.AddToScheme(runtimeClassScheme)).To(Succeed())

		fakeClient := fake.NewClientBuilder().WithScheme(runtimeClassScheme).WithObjects(
			&nodev1.RuntimeClass{ObjectMeta: metav1.ObjectMeta{Name: "nvidia"}, Handler: "nvidia"},
			&nodev1.RuntimeClass{ObjectMeta: metav1.ObjectMeta{Name: "kata-qemu-nvidia-gpu-runtime-rs"}, Handler: "kata"},
		).Build()

		Expect(RuntimeClassNames(context.Background(), fakeClient)).To(Equal(
			[]string{"kata-qemu-nvidia-gpu-runtime-rs", "nvidia"}))
	})

	It("reports no stack when the cluster has no GPU nodes", func() {
		node := gpuStackNode("cpu-node", 0, nil)
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(node).Build()

		capabilities := DetectGPUStack(context.Background(), fakeClient)

		Expect(capabilities.GPUNodes).To(BeFalse())
		Expect(capabilities.StackName()).To(Equal(GPUStackNameNone))
		Expect(capabilities.HasKrabGPUStack()).To(BeFalse())
	})
})
