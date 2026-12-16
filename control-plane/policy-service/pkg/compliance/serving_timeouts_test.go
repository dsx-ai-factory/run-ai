/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package compliance

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// The legacy composer used to check policy defaults ignores the response-start and idle
// timeouts, so a default above the default request timeout is rejected separately.
func TestEffectivePolicyServingTimeoutDefaults(t *testing.T) {
	for _, tc := range []struct {
		name    string
		sc      map[string]any
		wantErr string
	}{
		{name: "both below the request timeout", sc: map[string]any{"requestTimeoutSeconds": 600, "responseStartTimeoutSeconds": 60, "idleTimeoutSeconds": 30}},
		{name: "both equal to the request timeout", sc: map[string]any{"requestTimeoutSeconds": 600, "responseStartTimeoutSeconds": 600, "idleTimeoutSeconds": 600}},
		{name: "no request timeout default", sc: map[string]any{"responseStartTimeoutSeconds": 900, "idleTimeoutSeconds": 900}},
		{
			name:    "response start above the request timeout",
			sc:      map[string]any{"requestTimeoutSeconds": 600, "responseStartTimeoutSeconds": 601},
			wantErr: "servingConfiguration.responseStartTimeoutSeconds (601) must not be larger than servingConfiguration.requestTimeoutSeconds (600)",
		},
		{
			name:    "idle above the request timeout",
			sc:      map[string]any{"requestTimeoutSeconds": 600, "idleTimeoutSeconds": 601},
			wantErr: "servingConfiguration.idleTimeoutSeconds (601) must not be larger than servingConfiguration.requestTimeoutSeconds (600)",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defaults := map[string]any{"servingConfiguration": tc.sc}
			err := ValidateEffectivePolicy(context.Background(), "Inference", nil, defaults)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err.Message)
				}
				return
			}
			if err == nil || err.Code != http.StatusBadRequest || !strings.Contains(err.Message, tc.wantErr) {
				t.Fatalf("want 400 %q, got %v", tc.wantErr, err)
			}
		})
	}
}
