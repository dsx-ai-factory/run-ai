/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	authorizationclient "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	authorizationinternal "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/clientinternal"
	authorizationapi "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	"github.com/stretchr/testify/require"
)

func TestWorkflowBatchAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name       string
		permission int
		wantStatus int
	}{
		{name: "workflow update allowed", permission: http.StatusNoContent, wantStatus: http.StatusAccepted},
		{name: "workload-only permission denied", permission: http.StatusForbidden, wantStatus: http.StatusForbidden},
		{name: "unauthenticated", permission: http.StatusUnauthorized, wantStatus: http.StatusUnauthorized},
		{name: "authorization unavailable", permission: http.StatusServiceUnavailable, wantStatus: http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			evaluator := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var evaluation authorizationapi.BackendEvaluationRequest
				if err := json.NewDecoder(r.Body).Decode(&evaluation); err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if evaluation.GetResourceType() != authorizationapi.RESOURCETYPE_WORKFLOWS || evaluation.GetRequestAction() != authorizationapi.ACTION_UPDATE {
					t.Errorf("unexpected workflow batch authorization: %+v", evaluation)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				w.WriteHeader(tc.permission)
			}))
			t.Cleanup(evaluator.Close)
			previous := authorizationclient.NewAuthorizationClient()
			config := authorizationapi.NewConfiguration()
			config.Servers = authorizationapi.ServerConfigurations{{URL: evaluator.URL}}
			authorizationclient.SetMockAuthorizationClient(&authorizationinternal.AuthorizationClient{
				PermissionsAPI: authorizationapi.NewAPIClient(config).PermissionsAPI,
			})
			t.Cleanup(func() { authorizationclient.SetMockAuthorizationClient(previous) })

			service := &workflowBatchHTTPService{}
			router := api.NewRouter(api.NewWorkflowsAPIController(service))
			request := httptest.NewRequest(http.MethodPost, "/api/v1/workflows/batch", strings.NewReader(`{"ids":["11111111-1111-4111-8111-111111111111"],"action":"cancel"}`))
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			require.Equal(t, tc.wantStatus, response.Code, response.Body.String())
			require.Equal(t, tc.wantStatus == http.StatusAccepted, service.called)
		})
	}
}

type workflowBatchHTTPService struct {
	api.WorkflowsAPIServicer
	called bool
}

func (s *workflowBatchHTTPService) BatchWorkflows(context.Context, api.WorkflowBatch) (api.ImplResponse, error) {
	s.called = true
	return api.Response(http.StatusAccepted, api.BatchResponse{Id: "batch-id"}), nil
}
