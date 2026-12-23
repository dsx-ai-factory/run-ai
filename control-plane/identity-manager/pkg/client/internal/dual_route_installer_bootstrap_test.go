/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package internal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/client/generated"
	middlewares "github.com/dsx-ai-factory/run-ai/runai-application-packages/old-auth-token-middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	bootstrapClusterId  = "9f55255e-11ed-47c7-acef-fc4054768dbc"
	bootstrapPathRoute  = "/internal/clusters/" + bootstrapClusterId + "/installer-bootstrap"
	bootstrapQueryRoute = "/internal/installer-bootstrap"
)

type recordedCall struct {
	path   string
	query  string
	bearer string
}

// fakeIdm serves the given status per path and records every call. A path with
// no entry answers 404, like an identity-manager that does not know the route.
func fakeIdm(t *testing.T, statusByPath map[string]int) (*IdmClient, func() []recordedCall) {
	t.Helper()
	var mu sync.Mutex
	var calls []recordedCall
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls = append(calls, recordedCall{path: r.URL.Path, query: r.URL.RawQuery, bearer: r.Header.Get("Authorization")})
		mu.Unlock()
		status, ok := statusByPath[r.URL.Path]
		if !ok {
			status = http.StatusNotFound
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status == http.StatusOK {
			_, _ = w.Write([]byte(`{"token":"minted-via-` + r.URL.Path + `"}`))
		} else {
			_, _ = w.Write([]byte(`{"message":"nope"}`))
		}
	}))
	t.Cleanup(srv.Close)

	cfg := openapi.NewConfiguration()
	cfg.Servers = openapi.ServerConfigurations{{URL: srv.URL}}
	client := &IdmClient{ApiClient: openapi.NewAPIClient(cfg)}
	return client, func() []recordedCall {
		mu.Lock()
		defer mu.Unlock()
		return append([]recordedCall(nil), calls...)
	}
}

func bootstrapCtx() context.Context {
	return context.WithValue(context.Background(), middlewares.ContextJwtToken, "caller-jwt")
}

func TestMintInstallerBootstrapToken_NewIdmUsesPathRoute(t *testing.T) {
	client, calls := fakeIdm(t, map[string]int{bootstrapPathRoute: http.StatusOK, bootstrapQueryRoute: http.StatusOK})

	token, err := client.MintInstallerBootstrapToken(bootstrapCtx(), "7", bootstrapClusterId)

	require.NoError(t, err)
	assert.Equal(t, "minted-via-"+bootstrapPathRoute, token)
	got := calls()
	require.Len(t, got, 1, "the query-string route must not be called when the path route works")
	assert.Equal(t, "tenantId=7", got[0].query)
	assert.Equal(t, "Bearer caller-jwt", got[0].bearer)
}

func TestMintInstallerBootstrapToken_OldIdmFallsBackToQueryRoute(t *testing.T) {
	client, calls := fakeIdm(t, map[string]int{bootstrapQueryRoute: http.StatusOK})

	token, err := client.MintInstallerBootstrapToken(bootstrapCtx(), "7", bootstrapClusterId)

	require.NoError(t, err)
	assert.Equal(t, "minted-via-"+bootstrapQueryRoute, token)
	got := calls()
	require.Len(t, got, 2)
	assert.Equal(t, bootstrapPathRoute, got[0].path)
	assert.Equal(t, bootstrapQueryRoute, got[1].path)
	assert.Contains(t, got[1].query, "clusterId="+bootstrapClusterId)
	assert.Contains(t, got[1].query, "tenantId=7")
	assert.Equal(t, "Bearer caller-jwt", got[1].bearer)
}

func TestMintInstallerBootstrapToken_SameTenantOmitsTenantId(t *testing.T) {
	client, calls := fakeIdm(t, map[string]int{bootstrapPathRoute: http.StatusOK})

	_, err := client.MintInstallerBootstrapToken(bootstrapCtx(), "", bootstrapClusterId)

	require.NoError(t, err)
	assert.Empty(t, calls()[0].query)
}

func TestMintInstallerBootstrapToken_DoesNotFallBackOnDenialsOrServerErrors(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			client, calls := fakeIdm(t, map[string]int{bootstrapPathRoute: status, bootstrapQueryRoute: http.StatusOK})

			_, err := client.MintInstallerBootstrapToken(bootstrapCtx(), "", bootstrapClusterId)

			require.Error(t, err)
			require.Len(t, calls(), 1, "the unauthenticated query-string route must never be used to retry a denial")
		})
	}
}

func TestMintInstallerBootstrapToken_ReportsBothErrorsWhenNeitherRouteWorks(t *testing.T) {
	client, calls := fakeIdm(t, map[string]int{})

	_, err := client.MintInstallerBootstrapToken(bootstrapCtx(), "", bootstrapClusterId)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "path route")
	assert.Contains(t, err.Error(), "query-string route")
	assert.Len(t, calls(), 2)
}
