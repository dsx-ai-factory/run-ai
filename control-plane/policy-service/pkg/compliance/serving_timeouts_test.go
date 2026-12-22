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

// The legacy composer used to check policy defaults ignores the response-start and idle
// timeouts, so a default above the default request timeout is rejected separately.
var _ = DescribeTable("effective policy serving timeout defaults",
	func(sc map[string]any, wantErr string) {
		err := ValidateEffectivePolicy(context.Background(), "Inference", nil, map[string]any{"servingConfiguration": sc})
		if wantErr == "" {
			Expect(err).To(BeNil())
			return
		}
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
		Expect(err.Message).To(ContainSubstring(wantErr))
	},
	Entry("both below the request timeout",
		map[string]any{"requestTimeoutSeconds": 600, "responseStartTimeoutSeconds": 60, "idleTimeoutSeconds": 30}, ""),
	Entry("both equal to the request timeout",
		map[string]any{"requestTimeoutSeconds": 600, "responseStartTimeoutSeconds": 600, "idleTimeoutSeconds": 600}, ""),
	Entry("no request timeout default",
		map[string]any{"responseStartTimeoutSeconds": 900, "idleTimeoutSeconds": 900}, ""),
	Entry("response start above the request timeout",
		map[string]any{"requestTimeoutSeconds": 600, "responseStartTimeoutSeconds": 601},
		"servingConfiguration.responseStartTimeoutSeconds (601) must not be larger than servingConfiguration.requestTimeoutSeconds (600)"),
	Entry("idle above the request timeout",
		map[string]any{"requestTimeoutSeconds": 600, "idleTimeoutSeconds": 601},
		"servingConfiguration.idleTimeoutSeconds (601) must not be larger than servingConfiguration.requestTimeoutSeconds (600)"),
)
