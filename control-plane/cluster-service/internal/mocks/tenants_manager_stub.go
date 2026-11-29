/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package mocks

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"
)

// StartTenantsManagerStub serves the one tenants-manager endpoint that cluster-service
// calls through a concrete generated client, so it cannot be swapped for an in-process
// fake. Every tenant id resolves to a ready tenant. It returns the stub's base URL.
func StartTenantsManagerStub() (string, error) {
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("listen for tenants-manager stub: %w", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /internal/api/v1/tenants/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil {
			http.Error(w, `{"message": "invalid tenant id"}`, http.StatusBadRequest)
			return
		}
		now := time.Now().UTC()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":           id,
			"uuid":         fmt.Sprintf("00000000-0000-0000-0000-%012d", id),
			"name":         fmt.Sprintf("tenant-%d", id),
			"smg":          false,
			"status":       "Ready",
			"createdAt":    now,
			"updatedAt":    now,
			"contractType": "Standard",
		})
	})

	go func() { _ = http.Serve(listener, mux) }()
	return "http://" + listener.Addr().String(), nil
}
