/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workloadutils

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
)

func servingTimeouts(request, responseStart, idle *int32) *workloadsApi.ServingConfiguration {
	sc := &workloadsApi.ServingConfiguration{}
	if request != nil {
		sc.RequestTimeoutSeconds.Set(request)
	}
	if responseStart != nil {
		sc.ResponseStartTimeoutSeconds.Set(responseStart)
	}
	if idle != nil {
		sc.IdleTimeoutSeconds.Set(idle)
	}
	return sc
}

func int32Ref(v int32) *int32 { return &v }

var _ = DescribeTable("ValidateServingTimeouts",
	func(sc *workloadsApi.ServingConfiguration, wantErr string) {
		err := ValidateServingTimeouts(sc)
		if wantErr == "" {
			Expect(err).NotTo(HaveOccurred())
			return
		}
		Expect(err).To(MatchError(wantErr))
	},
	Entry("no serving configuration", nil, ""),
	Entry("all omitted", servingTimeouts(nil, nil, nil), ""),
	Entry("only the request timeout", servingTimeouts(int32Ref(120), nil, nil), ""),
	Entry("both below the request timeout", servingTimeouts(int32Ref(120), int32Ref(60), int32Ref(30)), ""),
	Entry("both equal to the request timeout", servingTimeouts(int32Ref(120), int32Ref(120), int32Ref(120)), ""),
	// without an explicit request timeout Knative's revision timeout applies; nothing to compare
	Entry("no request timeout", servingTimeouts(nil, int32Ref(900), int32Ref(900)), ""),
	Entry("response start above the request timeout", servingTimeouts(int32Ref(120), int32Ref(121), nil),
		"servingConfiguration.responseStartTimeoutSeconds (121) must not be larger than servingConfiguration.requestTimeoutSeconds (120)"),
	Entry("idle above the request timeout", servingTimeouts(int32Ref(120), nil, int32Ref(121)),
		"servingConfiguration.idleTimeoutSeconds (121) must not be larger than servingConfiguration.requestTimeoutSeconds (120)"),
)
