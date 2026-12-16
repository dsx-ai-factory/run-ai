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

func TestNodePoolSummaryAcceptsLegacyNull(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(`{"orgUnitsNodepoolSummary":null}`)); err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	defer server.Close()
	rows, err := NewOrgUnitClient(server.URL).NodePoolSummary(t.Context(), "1", api.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_QUOTA)
	if err != nil || rows != nil {
		t.Fatalf("legacy empty summary returned %v, %v", rows, err)
	}
}
