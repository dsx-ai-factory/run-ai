// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package router

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/catalog-service/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
)

// A cold multi-shard lookup can exceed the catalog server's normal 15s write
// timeout. Set the route deadline before the observability middleware wraps w.
func memoryWriteDeadline(timeout time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(timeout + 5*time.Second))
			if err != nil && !errors.Is(err, http.ErrNotSupported) {
				logging.Warnf("Cannot set model memory response deadline: %v", err)
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Bound the payload before the generated controller buffers it for validation.
func memoryRequestBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		const limit = 16 << 10
		media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		var status int
		var message string
		if media != "application/json" {
			status, message = http.StatusUnsupportedMediaType, "Use application/json."
		} else {
			data, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
			switch {
			case len(data) > limit:
				status, message = http.StatusRequestEntityTooLarge, "Estimate request exceeds 16 KiB."
			case err != nil || !json.Valid(data):
				status, message = http.StatusBadRequest, "Invalid JSON request."
			default:
				r.Body = io.NopCloser(bytes.NewReader(data))
				next.ServeHTTP(w, r)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if err := json.NewEncoder(w).Encode(api.NewError(status, message, nil)); err != nil {
			logging.Debugf("Writing model memory error response: %v", err)
		}
	})
}
