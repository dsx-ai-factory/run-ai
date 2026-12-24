/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package composer

import (
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/itemized"
	api "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

var _ = Describe("Extended resource quantity", func() {
	const migResource = "nvidia.com/mig-1g.10gb"

	compose := func(name, quantity string, exclude bool) (*api.Error, corev1.ResourceRequirements) {
		entry := api.ExtendedResource{}
		entry.SetResource(name)
		entry.SetQuantity(quantity)
		if exclude {
			entry.SetExclude(true)
		}
		fc := FieldsComposer{ItemizedNumbering: make(itemized.ItemizedNumbering)}
		var resources corev1.ResourceRequirements
		err := fc.ComposeExtendedResources("extendedResource", []api.ExtendedResource{entry}, &resources, ExtendedResourcesToK8sResources, nil)()
		return err, resources
	}

	DescribeTable("rejects a quantity that is not a whole number for an extended resource",
		func(quantity string) {
			err, resources := compose(migResource, quantity, false)
			Expect(err).NotTo(BeNil())
			Expect(err.Code).To(Equal(int32(http.StatusBadRequest)))
			Expect(err.Message).To(ContainSubstring("must be a whole number"))
			Expect(err.Message).To(ContainSubstring(migResource))
			Expect(resources.Requests).To(BeEmpty())
			Expect(resources.Limits).To(BeEmpty())
		},
		Entry("decimal below one", "0.5"),
		Entry("decimal above one", "2.5"),
		Entry("milli units", "1500m"),
	)

	DescribeTable("composes a whole-number quantity for an extended resource",
		func(quantity string) {
			err, resources := compose(migResource, quantity, false)
			Expect(err).To(BeNil())
			expected := resource.MustParse(quantity)
			request := resources.Requests[corev1.ResourceName(migResource)]
			limit := resources.Limits[corev1.ResourceName(migResource)]
			Expect(request.Cmp(expected)).To(Equal(0))
			Expect(limit.Cmp(expected)).To(Equal(0))
		},
		Entry("integer", "2"),
		Entry("zero", "0"),
		Entry("whole number in milli units", "2000m"),
		Entry("decimal suffix", "1k"),
	)

	It("does not check the quantity of an excluded entry", func() {
		err, resources := compose(migResource, "0.5", true)
		Expect(err).To(BeNil())
		Expect(resources.Limits).NotTo(HaveKey(corev1.ResourceName(migResource)))
	})

	It("leaves native resource names to the Kubernetes rules, which allow fractions", func() {
		err, resources := compose(string(corev1.ResourceCPU), "500m", false)
		Expect(err).To(BeNil())
		Expect(resources.Limits).To(HaveKey(corev1.ResourceCPU))
	})

	It("still reports a malformed quantity as malformed", func() {
		err, _ := compose(migResource, "one", false)
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(Equal(int32(http.StatusBadRequest)))
		Expect(err.Message).To(HavePrefix("malformed quantity:"))
	})
})
