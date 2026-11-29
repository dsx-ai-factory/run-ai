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

	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
)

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
		err = json.NewEncoder(w).Encode(map[string]any{
			"id":           id,
			"uuid":         fmt.Sprintf("00000000-0000-0000-0000-%012d", id),
			"name":         fmt.Sprintf("tenant-%d", id),
			"smg":          false,
			"status":       "Ready",
			"createdAt":    now,
			"updatedAt":    now,
			"contractType": "normal",
		})
		if err != nil {
			logging.Errorf("tenants-manager stub failed to encode tenant %d: %v", id, err)
		}
	})

	go func() {
		if err := http.Serve(listener, mux); err != nil {
			logging.Errorf("tenants-manager stub stopped serving: %v", err)
		}
	}()
	return "http://" + listener.Addr().String(), nil
}
