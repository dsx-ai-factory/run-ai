/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	authorizationclient "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	authorizationinternal "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/clientinternal"
	authorizationapi "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
)

func TestWorkloadEndpointsAuthorizeRequestedWorkload(t *testing.T) {
	const permittedWorkload = "11111111-1111-4111-8111-111111111111"
	const otherWorkload = "22222222-2222-4222-8222-222222222222"

	authServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var evaluation authorizationapi.BackendEvaluationRequest
		if err := json.NewDecoder(r.Body).Decode(&evaluation); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if evaluation.GetResourceType() != authorizationapi.RESOURCETYPE_WORKLOADS || evaluation.GetRequestAction() != authorizationapi.ACTION_READ {
			t.Errorf("unexpected permission request: %+v", evaluation)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch evaluation.GetResourceId() {
		case permittedWorkload:
			w.WriteHeader(http.StatusNoContent)
		case otherWorkload:
			w.WriteHeader(http.StatusForbidden)
		default:
			t.Errorf("unexpected workload ID in permission request: %q", evaluation.GetResourceId())
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(authServer.Close)

	oldAuthorization := authorizationclient.NewAuthorizationClient()
	authConfig := authorizationapi.NewConfiguration()
	authConfig.Servers = authorizationapi.ServerConfigurations{{URL: authServer.URL}}
	authorizationclient.SetMockAuthorizationClient(&authorizationinternal.AuthorizationClient{
		PermissionsAPI: authorizationapi.NewAPIClient(authConfig).PermissionsAPI,
	})
	t.Cleanup(func() { authorizationclient.SetMockAuthorizationClient(oldAuthorization) })

	router := api.NewRouter(api.NewWorkloadsAPIController(workloadEndpointsHTTPService{}))
	for _, tc := range []struct {
		name       string
		workloadID string
		wantStatus int
	}{
		{name: "permitted workload", workloadID: permittedWorkload, wantStatus: http.StatusOK},
		{name: "out-of-scope workload", workloadID: otherWorkload, wantStatus: http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/workloads/"+tc.workloadID+"/endpoints", nil)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, req)
			if response.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d: %s", response.Code, tc.wantStatus, response.Body.String())
			}
		})
	}
}

type workloadEndpointsHTTPService struct {
	api.WorkloadsAPIServicer
}

func (workloadEndpointsHTTPService) GetWorkloadEndpoints(context.Context, string) (api.ImplResponse, error) {
	return api.Response(http.StatusOK, api.GetWorkloadEndpoints200Response{Endpoints: []api.Endpoint{}}), nil
}
