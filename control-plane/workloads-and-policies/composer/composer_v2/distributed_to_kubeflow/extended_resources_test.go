/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package distributed_to_kubeflow

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
)

var _ = Describe("Extended resources with a fractional GPU", func() {
	It("rejects the GPU device resource", func() {
		var src workloadsApi.WorkspaceSpecSpecAllOfCompute
		Expect(json.Unmarshal([]byte(`{"gpuMemoryPortionRequest":0.5,"extendedResources":[{"resource":"nvidia.com/gpu","quantity":"1"}]}`), &src)).To(Succeed())
		c := NewDistributedToKubeflowComposer(composer.Distributed, "example", "p1", "runai-p1", "user", nil, nil, composer.FieldsComposerOptions{}, nil)
		target := &corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "main"}}}}
		var sizing composer.GpuSizingInfo
		err := c.processComputeFields(context.Background(), &src, nil, target, &sizing)()
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(Equal(int32(http.StatusBadRequest)))
		Expect(err.Message).To(ContainSubstring("together with a fractional GPU"))
	})
})
