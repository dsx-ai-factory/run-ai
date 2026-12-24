/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package iw_tw_workloads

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
	It("rejects the GPU device resource", func() {
		var src workloadsApi.WorkspaceSpecSpecAllOfCompute
		Expect(json.Unmarshal([]byte(`{"gpuMemoryPortionRequest":0.5,"extendedResources":[{"resource":"nvidia.com/gpu","quantity":"1"}]}`), &src)).To(Succeed())
		for _, kind := range []string{composer.Workspace, composer.Training} {
			c := NewInterTrainJobComposer(kind, "example", "p1", "runai-p1", "user", nil, composer.FieldsComposerOptions{}, nil)
			err := c.processComputeFields(context.Background(), &src, nil, NewMinimalBatchJobTarget())()
			Expect(err).NotTo(BeNil())
			Expect(err.Code).To(Equal(int32(http.StatusBadRequest)))
			Expect(err.Message).To(ContainSubstring("together with a fractional GPU"))
		}
	})
})
