// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEstimateRoute(t *testing.T) {
	h := handler("nonexistent-hf-worker-python")
	for _, tc := range []struct {
		name, media, body string
		status            int
		reason            string
	}{
		{"bad content type", "text/plain", "{}", 415, "invalid_media_type"},
		{"bad JSON", "application/json", "{", 400, "invalid_request"},
		{"oversized", "application/json", strings.Repeat(" ", limit) + "{}", 400, "invalid_request"},
		{"missing worker", "application/json", `{"model":"example/tiny"}`, 503, "worker_unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest("POST", path, strings.NewReader(tc.body))
			request.Header.Set("Content-Type", tc.media)
			response := httptest.NewRecorder()
			h.ServeHTTP(response, request)
			var body struct{ ReasonCode string }
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if response.Code != tc.status || body.ReasonCode != tc.reason {
				t.Fatalf("got %d %s", response.Code, response.Body)
			}
		})
	}
}
