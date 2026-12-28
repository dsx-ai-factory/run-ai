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

var _ = Describe("Extended resources duplicating the GPU device count", func() {
	compose := func(sizing *GpuSizingInfo, name, quantity string) (*api.Error, corev1.ResourceRequirements) {
		entry := api.ExtendedResource{}
		entry.SetResource(name)
		entry.SetQuantity(quantity)
		fc := FieldsComposer{ItemizedNumbering: make(itemized.ItemizedNumbering)}
		var resources corev1.ResourceRequirements
		err := fc.ComposeContainerExtendedResources("extendedResource", []api.ExtendedResource{entry}, sizing, &resources, ExtendedResourcesToK8sResources, nil)()
		return err, resources
	}

	It("rejects nvidia.com/gpu that would overwrite gpuDevicesRequest without an explicit accelerator", func() {
		sizing := &GpuSizingInfo{ResourceName: NvidiaResourceName, NumDevices: convutils.Ref(int32(1))}
		err, _ := compose(sizing, NvidiaResourceName, "2")
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(Equal(int32(http.StatusBadRequest)))
	})

	It("keeps composing nvidia.com/gpu from extendedResources when no GPU is requested", func() {
		err, resources := compose(&GpuSizingInfo{ResourceName: NvidiaResourceName}, NvidiaResourceName, "2")
		Expect(err).To(BeNil())
		Expect(resources.Limits).To(HaveKey(corev1.ResourceName(NvidiaResourceName)))
	})
})
