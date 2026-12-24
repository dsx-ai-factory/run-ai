/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package composer

import (
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/itemized"

	api "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
)

var _ = Describe("Extended resources with GPU sizing", func() {
	const fractionalRule = "together with a fractional GPU"
	// The message names the canonical portion field; gpuPortionRequest is the
	// legacy alias that gpucompat normalizes before composition.
	const fractionalFields = "(gpuMemoryPortionRequest below 1 or gpuMemoryRequest)"

	extended := func(name, quantity string, exclude bool) api.ExtendedResource {
		entry := api.ExtendedResource{}
		entry.SetResource(name)
		entry.SetQuantity(quantity)
		if exclude {
			entry.SetExclude(true)
		}
		return entry
	}

	portion := func(value float64) *GpuSizingInfo {
		return &GpuSizingInfo{ResourceName: NvidiaResourceName, NumDevices: convutils.Ref(int32(1)), PortionRequest: convutils.Ref(value)}
	}

	memory := func(value string) *GpuSizingInfo {
		return &GpuSizingInfo{ResourceName: NvidiaResourceName, NumDevices: convutils.Ref(int32(1)), MemoryRequest: convutils.Ref(value)}
	}

	compose := func(sizing *GpuSizingInfo, entries ...api.ExtendedResource) (*api.Error, corev1.ResourceRequirements) {
		fc := FieldsComposer{ItemizedNumbering: make(itemized.ItemizedNumbering)}
		var resources corev1.ResourceRequirements
		err := fc.ComposeContainerExtendedResources("extendedResource", entries, sizing, &resources, ExtendedResourcesToK8sResources, nil)()
		return err, resources
	}

	DescribeTable("rejects the GPU resource alongside a fractional request",
		func(sizing *GpuSizingInfo, quantity string) {
			err, resources := compose(sizing, extended(NvidiaResourceName, quantity, false))
			Expect(err).NotTo(BeNil())
			Expect(err.Code).To(Equal(int32(http.StatusBadRequest)))
			Expect(err.Message).To(ContainSubstring("compute.extendedResources"))
			Expect(err.Message).To(ContainSubstring(NvidiaResourceName))
			Expect(err.Message).To(ContainSubstring(fractionalRule))
			Expect(err.Message).To(ContainSubstring(fractionalFields))
			Expect(err.Message).NotTo(ContainSubstring("gpuPortionRequest"))
			Expect(resources.Requests).To(BeEmpty())
			Expect(resources.Limits).To(BeEmpty())
		},
		Entry("portion with a different device count", portion(0.5), "2"),
		Entry("portion with a matching device count", portion(0.5), "1"),
		Entry("GPU memory request", memory("4Gi"), "1"),
	)

	DescribeTable("keeps accepting combinations that admission allows",
		func(sizing *GpuSizingInfo, entry api.ExtendedResource, expectedResource corev1.ResourceName) {
			err, resources := compose(sizing, entry)
			Expect(err).To(BeNil())
			if expectedResource == "" {
				Expect(resources.Requests).To(BeEmpty())
				return
			}
			Expect(resources.Requests).To(HaveKey(expectedResource))
			Expect(resources.Limits).To(HaveKey(expectedResource))
		},
		Entry("portion with another extended resource", portion(0.5), extended("vendor.example/nic", "1", false), corev1.ResourceName("vendor.example/nic")),
		Entry("portion with the GPU resource excluded", portion(0.5), extended(NvidiaResourceName, "1", true), corev1.ResourceName("")),
		Entry("no GPU sizing", nil, extended(NvidiaResourceName, "1", false), corev1.ResourceName(NvidiaResourceName)),
	)

	// Whether whole-device sizing may also list the GPU resource is up to the
	// whole-device duplicate check, so these cases only assert that the
	// fractional rule does not fire.
	DescribeTable("does not apply the fractional rule to whole-device sizing",
		func(sizing *GpuSizingInfo, entry api.ExtendedResource) {
			Expect(sizing.isFractionalRequest()).To(BeFalse())
			err, resources := compose(sizing, entry)
			if err != nil {
				Expect(err.Message).NotTo(ContainSubstring(fractionalRule))
				return
			}
			Expect(resources.Requests).To(HaveKey(corev1.ResourceName(NvidiaResourceName)))
			Expect(resources.Limits).To(HaveKey(corev1.ResourceName(NvidiaResourceName)))
		},
		Entry("whole-GPU portion with the GPU resource", portion(1), extended(NvidiaResourceName, "1", false)),
		Entry("whole devices without an accelerator", &GpuSizingInfo{ResourceName: NvidiaResourceName, NumDevices: convutils.Ref(int32(2))},
			extended(NvidiaResourceName, "2", false)),
		Entry("empty GPU memory request", memory(""), extended(NvidiaResourceName, "1", false)),
	)
})
