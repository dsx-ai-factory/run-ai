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

// A policy is not bound to one cluster version, so a scaleWindowSeconds default is accepted
// here and range-checked. The legacy cluster rejection happens when a workload is submitted.
func TestEffectivePolicyScaleWindowDefault(t *testing.T) {
	for _, tc := range []struct {
		name    string
		value   int
		wantErr string
	}{
		{name: "minimum", value: 6},
		{name: "in range", value: 300},
		{name: "maximum", value: 3600},
		{name: "below the minimum", value: 5, wantErr: "scaleWindowSeconds (5) must be between 6 and 3600"},
		{name: "above the maximum", value: 3601, wantErr: "scaleWindowSeconds (3601) must be between 6 and 3600"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defaults := map[string]any{"autoscaling": map[string]any{"minReplicas": 1, "maxReplicas": 3, "scaleWindowSeconds": tc.value}}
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
