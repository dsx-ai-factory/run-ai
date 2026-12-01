/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package client

import (
	"net/http"
	"os"
	"testing"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/onsi/gomega"
)

func TestAcceptedTrainingWithWarnings(t *testing.T) {
	g := gomega.NewWithT(t)
	stderr, err := os.CreateTemp(t.TempDir(), "stderr")
	g.Expect(err).NotTo(gomega.HaveOccurred())
	original := os.Stderr
	os.Stderr = stderr
	t.Cleanup(func() { os.Stderr = original; _ = stderr.Close() })

	warnings := []openapi.SubmissionWarning{
		{Code: "GPU_TYPE_NOT_FOUND_IN_PROJECT_POOLS", Field: "spec.gpuType", Message: "No node with the requested model."},
		{Code: "GPU_INVENTORY_UNAVAILABLE", Field: "spec.accelerator.resourceName", Message: "Resource inventory unavailable."},
	}
	name, err := handleSubmitResponse(&openapi.Training{Name: "train", Warnings: warnings}, &http.Response{StatusCode: http.StatusAccepted}, nil)
	g.Expect(err).NotTo(gomega.HaveOccurred())
	g.Expect(name).To(gomega.Equal("train"))
	output, err := os.ReadFile(stderr.Name())
	g.Expect(err).NotTo(gomega.HaveOccurred())
	g.Expect(string(output)).To(gomega.Equal("Warning (GPU_TYPE_NOT_FOUND_IN_PROJECT_POOLS, spec.gpuType): No node with the requested model.\n" +
		"Warning (GPU_INVENTORY_UNAVAILABLE, spec.accelerator.resourceName): Resource inventory unavailable.\n"))
}
