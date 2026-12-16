/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workloadutils

import (
	"testing"

	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
)

func TestValidateServingTimeouts(t *testing.T) {
	timeouts := func(request, responseStart, idle *int32) *workloadsApi.ServingConfiguration {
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
	ref := func(v int32) *int32 { return &v }

	for _, tc := range []struct {
		name    string
		sc      *workloadsApi.ServingConfiguration
		wantErr string
	}{
		{name: "no serving configuration", sc: nil},
		{name: "all omitted", sc: timeouts(nil, nil, nil)},
		{name: "only the request timeout", sc: timeouts(ref(120), nil, nil)},
		{name: "both below the request timeout", sc: timeouts(ref(120), ref(60), ref(30))},
		{name: "both equal to the request timeout", sc: timeouts(ref(120), ref(120), ref(120))},
		// without an explicit request timeout Knative's revision timeout applies; nothing to compare
		{name: "no request timeout", sc: timeouts(nil, ref(900), ref(900))},
		{
			name:    "response start above the request timeout",
			sc:      timeouts(ref(120), ref(121), nil),
			wantErr: "servingConfiguration.responseStartTimeoutSeconds (121) must not be larger than servingConfiguration.requestTimeoutSeconds (120)",
		},
		{
			name:    "idle above the request timeout",
			sc:      timeouts(ref(120), nil, ref(121)),
			wantErr: "servingConfiguration.idleTimeoutSeconds (121) must not be larger than servingConfiguration.requestTimeoutSeconds (120)",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateServingTimeouts(tc.sc)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || err.Error() != tc.wantErr {
				t.Fatalf("want %q, got %v", tc.wantErr, err)
			}
		})
	}
}
