/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	. "github.com/onsi/gomega"
)

func TestStop(t *testing.T) {
	for _, code := range []int{http.StatusAccepted, http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusServiceUnavailable} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			g := NewWithT(t)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				g.Expect(r.Method).To(Equal(http.MethodPatch))
				g.Expect(r.URL.Path).To(Equal("/api/v1/workflows/workflow-id/runState"))
				g.Expect(r.Header.Get("Authorization")).To(Equal("Bearer <test-token>"))
				var body map[string]string
				g.Expect(json.NewDecoder(r.Body).Decode(&body)).To(Succeed())
				g.Expect(body).To(Equal(map[string]string{"value": "stop"}))
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(code)
				if code != http.StatusAccepted {
					_ = json.NewEncoder(w).Encode(map[string]any{"code": code, "message": "stop rejected"})
				}
			}))
			defer server.Close()
			client, err := NewClient(server.URL, "<test-token>")
			g.Expect(err).NotTo(HaveOccurred())
			err = client.Stop(context.Background(), "workflow-id")
			if code == http.StatusAccepted {
				g.Expect(err).NotTo(HaveOccurred())
			} else {
				g.Expect(err).To(MatchError(ContainSubstring("stop rejected")))
			}
		})
	}
}
