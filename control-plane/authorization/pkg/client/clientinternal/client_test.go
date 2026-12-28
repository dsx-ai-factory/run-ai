/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package internal

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	authorization_api "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/structs"
	"github.com/stretchr/testify/require"
)

func TestWithPermittedScopes(t *testing.T) {
	const systemScopes = `{"system":true,"tenants":[],"clusters":[],"departments":[],"projects":[]}`

	for _, tc := range []struct {
		name       string
		resourceId string
		status     int
		body       string
		wantScopes bool
		wantDenied bool
		wantErr    bool
	}{
		{name: "scopes are attached", resourceId: "cluster-1", status: http.StatusOK, body: systemScopes, wantScopes: true},
		{name: "resource id is optional", status: http.StatusOK, body: systemScopes, wantScopes: true},
		{name: "no content attaches nothing", status: http.StatusNoContent},
		{name: "forbidden", status: http.StatusForbidden, body: `{}`, wantDenied: true, wantErr: true},
		{name: "unauthorized", status: http.StatusUnauthorized, body: `{}`, wantDenied: true, wantErr: true},
		{name: "service error", status: http.StatusServiceUnavailable, body: `{}`, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewDecoder(r.Body).Decode(&got)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			cfg := authorization_api.NewConfiguration()
			cfg.Servers = authorization_api.ServerConfigurations{{URL: server.URL}}
			client := &AuthorizationClient{PermissionsAPI: authorization_api.NewAPIClient(cfg).PermissionsAPI}

			ctx, err := client.WithPermittedScopes(context.Background(), authorization_api.RESOURCETYPE_CLUSTER, tc.resourceId, authorization_api.ACTION_CREATE)

			want := map[string]any{"resourceType": "cluster", "requestAction": "create"}
			if tc.resourceId != "" {
				want["resourceId"] = tc.resourceId
			}
			require.Equal(t, want, got)

			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tc.wantDenied, err == structs.ErrPermissionDenied)

			scopes, ok := ctx.Value(structs.PermittedScopesKey).(*authorization_api.PermittedScopes)
			require.Equal(t, tc.wantScopes, ok)
			if tc.wantScopes {
				require.True(t, scopes.GetSystem())
			}
		})
	}
}
