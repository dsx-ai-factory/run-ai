/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package composer

import (
	"net/http"

	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
)

var _ = Describe("drop capabilities", func() {
	var (
		fc     FieldsComposer
		target *corev1.Capabilities
	)

	BeforeEach(func() {
		fc = FieldsComposer{}
		target = nil
	})

	composeDrop := func(src ...workloadsApi.DropCapability) *workloadsApi.Error {
		return fc.ComposeDropCapabilities(src, &target, MapToK8sDropCapabilities, nil)()
	}

	It("leaves the target untouched when nothing is dropped", func() {
		Expect(composeDrop()).To(BeNil())
		Expect(target).To(BeNil())
	})

	It("drops capabilities in the requested order", func() {
		Expect(composeDrop(workloadsApi.DROPCAPABILITY_NET_RAW, workloadsApi.DROPCAPABILITY_CHOWN)).To(BeNil())
		Expect(target.Drop).To(Equal([]corev1.Capability{"NET_RAW", "CHOWN"}))
		Expect(target.Add).To(BeEmpty())
	})

	It("keeps the added capabilities", func() {
		target = &corev1.Capabilities{Add: []corev1.Capability{"NET_BIND_SERVICE"}}

		Expect(composeDrop(workloadsApi.DROPCAPABILITY_ALL)).To(BeNil())
		Expect(target.Add).To(Equal([]corev1.Capability{"NET_BIND_SERVICE"}))
		Expect(target.Drop).To(Equal([]corev1.Capability{"ALL"}))
	})

	It("rejects a value outside the enum", func() {
		err := composeDrop(workloadsApi.DropCapability("INVALID"))
		Expect(err).ToNot(BeNil())
		Expect(err.Code).To(Equal(int32(http.StatusBadRequest)))
		Expect(target).To(BeNil())
	})

	It("rejects a target of the wrong type even with nothing to drop", func() {
		Expect(MapToK8sDropCapabilities(nil, &corev1.PodSpec{}, nil)).ToNot(BeNil())
	})

	It("rejects a target of the wrong type", func() {
		err := fc.ComposeDropCapabilities([]workloadsApi.DropCapability{workloadsApi.DROPCAPABILITY_ALL},
			&corev1.PodSpec{}, MapToK8sDropCapabilities, nil)()
		Expect(err).ToNot(BeNil())
	})
})
