/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package auth

import (
	"context"
	"errors"
	"net/http"

	authorization_api "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	auth_mocks "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/mocks"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"k8s.io/utils/ptr"
)

type MockService struct {
	*auth_mocks.IAuthorizationClient
}

func (m MockService) AuthorizeMiddleware(next http.Handler, _ string, _ string, _ bool, _ string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader, err := runaictx.ParseSubjectId(r.Context())
		if err != nil || authHeader == "" {
			http.Error(w, "{ \"message\" : \"forbidden\"", http.StatusForbidden)
		} else {
			next.ServeHTTP(w, r.WithContext(r.Context()))
		}
	}
}

func (m MockService) GetPermittedScopes(_ context.Context, _ authorization_api.ResourceType, _ *authorization_api.Action) (*authorization_api.PermittedScopesActions, int, error) {
	permittedScopes := &authorization_api.PermittedScopesActions{
		Read: authorization_api.PermittedScopes{
			Tenants: []string{"1"},
			System:  ptr.To(true),
		},
	}
	return permittedScopes, 0, nil
}

func (m MockService) GetGroupsForTenant(_ context.Context, _ string) ([]string, error) {
	return []string{"group1", "group2"}, nil
}

func (m MockService) DeleteSubjectAccessRules(_ context.Context) authorization_api.ApiDeleteSubjectAccessRulesRequest {
	return authorization_api.ApiDeleteSubjectAccessRulesRequest{}
}

func (m MockService) DeleteSubjectAccessRulesExecute(_ authorization_api.ApiDeleteSubjectAccessRulesRequest) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK}, nil
}

func (m MockService) SetServiceAccountPermissions(_ context.Context, _ string, _ string, _ authorization_api.InternalCreateAccessRuleRequestScope, _ authorization_api.AllowedInternalCreateRoles) error {
	return nil
}

func (m MockService) PrivilegeEscalationEvaluate(_ context.Context) authorization_api.ApiPrivilegeEscalationEvaluateRequest {
	return authorization_api.ApiPrivilegeEscalationEvaluateRequest{
		ApiService: m,
	}
}

func (m MockService) PrivilegeEscalationEvaluateExecute(_ authorization_api.ApiPrivilegeEscalationEvaluateRequest) (*http.Response, error) {
	return &http.Response{StatusCode: 204, Body: http.NoBody}, nil
}

// EvaluatePermission mirrors the real authorization client for handlers (such as the installer
// bootstrap mint) that evaluate a permission explicitly instead of relying on AuthorizeMiddleware.
// The caller context is carried on the exported ApiService field because the generated request
// keeps its own ctx private; EvaluatePermissionExecute reads it back.
func (m MockService) EvaluatePermission(ctx context.Context) authorization_api.ApiEvaluatePermissionRequest {
	return authorization_api.ApiEvaluatePermissionRequest{ApiService: ctxCarrier{ctx: ctx}}
}

func (m MockService) EvaluatePermissionExecute(r authorization_api.ApiEvaluatePermissionRequest) (*authorization_api.PermittedScopes, *http.Response, error) {
	ctx := context.Background()
	if carrier, ok := r.ApiService.(ctxCarrier); ok {
		ctx = carrier.ctx
	}
	if subjectId, err := runaictx.ParseSubjectId(ctx); err != nil || subjectId == "" {
		return nil, &http.Response{StatusCode: http.StatusForbidden}, errors.New("forbidden")
	}
	// System scope only for management-tenant callers, like cluster-service's mock, so handlers
	// that gate cross-tenant access on HasSystemPermissions can be exercised end to end.
	scopes := &authorization_api.PermittedScopes{System: ptr.To(runaictx.IsManagementTenant(ctx))}
	return scopes, &http.Response{StatusCode: http.StatusOK}, nil
}

// ctxCarrier smuggles the caller context through the generated request's exported ApiService field.
// It satisfies PermissionsAPI via the embedded (nil) interface; no method on it is ever called.
type ctxCarrier struct {
	authorization_api.PermissionsAPI
	ctx context.Context
}
