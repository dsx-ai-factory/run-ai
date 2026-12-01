/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package client

import (
	"net/http"
	"os"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/onsi/gomega"
)

func TestAcceptedTrainingWithWarnings(t *testing.T) {
	warnings := []openapi.SubmissionWarning{
		{Code: "GPU_TYPE_NOT_FOUND_IN_PROJECT_POOLS", Field: "spec.gpuType", Message: "No node with the requested model."},
		{Code: "GPU_INVENTORY_UNAVAILABLE", Field: "spec.accelerator.resourceName", Message: "Resource inventory unavailable."},
	}
	for _, tc := range []struct {
		name  string
		quiet bool
		want  string
	}{
		{name: "default", want: "Warning (GPU_TYPE_NOT_FOUND_IN_PROJECT_POOLS, spec.gpuType): No node with the requested model.\n" +
			"Warning (GPU_INVENTORY_UNAVAILABLE, spec.accelerator.resourceName): Resource inventory unavailable.\n"},
		{name: "quiet", quiet: true, want: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			dir := t.TempDir()
			g.Expect(config.GetInstance().Initializing(config.Options{ConfigPath: dir, ConfigFile: "test.json", Quiet: tc.quiet})).To(gomega.Succeed())
			stderr, err := os.CreateTemp(dir, "stderr")
			g.Expect(err).NotTo(gomega.HaveOccurred())
			original := os.Stderr
			os.Stderr = stderr
			t.Cleanup(func() { os.Stderr = original; _ = stderr.Close() })

			name, err := handleSubmitResponse(&openapi.Training{Name: "train", Warnings: warnings}, &http.Response{StatusCode: http.StatusAccepted}, nil)
			g.Expect(err).NotTo(gomega.HaveOccurred())
			g.Expect(name).To(gomega.Equal("train"))
			output, err := os.ReadFile(stderr.Name())
			g.Expect(err).NotTo(gomega.HaveOccurred())
			g.Expect(string(output)).To(gomega.Equal(tc.want))
		})
	}
}
