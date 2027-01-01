/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package inference_workloads

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Extended resources with a fractional GPU", func() {
	It("rejects the GPU device resource when the accelerator is explicit", func() {
		var src workloadsApi.WorkspaceSpecSpecAllOfCompute
		Expect(json.Unmarshal([]byte(`{"gpuMemoryPortionRequest":0.5,"extendedResources":[{"resource":"nvidia.com/gpu","quantity":"1"}]}`), &src)).To(Succeed())
		var accelerator workloadsApi.AcceleratorSelection
		Expect(json.Unmarshal([]byte(`{"resourceName":"nvidia.com/gpu","deviceLabelKey":"nvidia.com/gpu.product"}`), &accelerator)).To(Succeed())
		c := NewInferenceToKnativeComposer("example", "p1", "runai-p1", "user", nil, composer.FieldsComposerOptions{})
		err := c.processComputeFields(context.Background(), &src, &accelerator, NewMinimalKnativeServiceTarget())()
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(Equal(int32(http.StatusBadRequest)))
		Expect(err.Message).To(ContainSubstring("together with a fractional GPU"))
	})
})
