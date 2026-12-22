/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package compliance

import (
	"context"
	"net/http"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// A policy is not bound to one cluster version, so a scaleWindowSeconds default is accepted
// here and range-checked. The legacy cluster rejection happens when a workload is submitted.
var _ = DescribeTable("effective policy scaleWindowSeconds default",
	func(value int, wantErr string) {
		defaults := map[string]any{"autoscaling": map[string]any{"minReplicas": 1, "maxReplicas": 3, "scaleWindowSeconds": value}}
		err := ValidateEffectivePolicy(context.Background(), "Inference", nil, defaults)
		if wantErr == "" {
			Expect(err).To(BeNil())
			return
		}
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
		Expect(err.Message).To(ContainSubstring(wantErr))
	},
	Entry("minimum", 6, ""),
	Entry("in range", 300, ""),
	Entry("maximum", 3600, ""),
	Entry("below the minimum", 5, "scaleWindowSeconds (5) must be between 6 and 3600"),
	Entry("above the maximum", 3601, "scaleWindowSeconds (3601) must be between 6 and 3600"),
)
