/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package org_unit_service_client

import (
	"net/http"
	"net/http/httptest"
	"testing"

	api "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/generated"
)

func TestNodePoolSummary(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		wantErr    bool
	}{
		{"missing", `{}`, true},
		{"null", `{"orgUnitsNodepoolSummary":null}`, true},
		{"empty", `{"orgUnitsNodepoolSummary":[]}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if _, err := w.Write([]byte(tc.body)); err != nil {
					t.Errorf("write response: %v", err)
				}
			}))
			defer server.Close()
			rows, err := NewOrgUnitClient(server.URL).NodePoolSummary(t.Context(), "1", api.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_GPU_LIMIT)
			if (err != nil) != tc.wantErr {
				t.Fatalf("NodePoolSummary error = %v, wantErr = %t", err, tc.wantErr)
			}
			if !tc.wantErr && (rows == nil || len(rows) != 0) {
				t.Fatalf("expected an empty array, got %#v", rows)
			}
		})
	}
}
