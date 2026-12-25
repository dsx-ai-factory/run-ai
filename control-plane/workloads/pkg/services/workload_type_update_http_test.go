/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	authorizationclient "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	authorizationinternal "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/clientinternal"
	authorizationapi "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	contexthttp "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx/http"
	"github.com/go-chi/chi/v5"
)

// A real TCP server is used so a handler panic shows up as the client-visible
// dropped connection rather than a panic inside the test.
func TestUpdateWorkloadTypeWithoutUpdatableFieldsReturnsBadRequest(t *testing.T) {
	authServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(authServer.Close)

	oldAuthorization := authorizationclient.NewAuthorizationClient()
	authConfig := authorizationapi.NewConfiguration()
	authConfig.Servers = authorizationapi.ServerConfigurations{{URL: authServer.URL}}
	authorizationclient.SetMockAuthorizationClient(&authorizationinternal.AuthorizationClient{
		PermissionsAPI: authorizationapi.NewAPIClient(authConfig).PermissionsAPI,
	})
	t.Cleanup(func() { authorizationclient.SetMockAuthorizationClient(oldAuthorization) })

	route := api.NewWorkloadPropertiesAPIController(NewWorkloadPropertiesService()).Routes()["UpdateWorkloadType"]
	router := chi.NewRouter()
	router.Use(contexthttp.ContextMiddleware)
	router.Method(route.Method, route.Pattern, route.HandlerFunc)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	for _, tc := range []struct {
		name string
		body string
	}{
		{name: "empty body", body: `{}`},
		{name: "kartas only", body: `{"kartas":[]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodPut, server.URL+"/api/v1/workload-types/2b0b1a52-0c84-4b56-9f6e-0a0d1c6e8f11", strings.NewReader(tc.body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Runai-Tenant-Id", "1")
			resp, err := server.Client().Do(req)
			if err != nil {
				t.Fatalf("PUT %s: %v", tc.body, err)
			}
			t.Cleanup(func() { _ = resp.Body.Close() })
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d: %s", resp.StatusCode, http.StatusBadRequest, body)
			}
			if want := "at least one of categoryId, priorityId or preemptibility must be provided"; !strings.Contains(string(body), want) {
				t.Fatalf("body = %s, want it to contain %q", body, want)
			}
		})
	}
}
