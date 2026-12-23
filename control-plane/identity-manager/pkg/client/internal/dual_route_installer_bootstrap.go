/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package internal

// TEMPORARY version-skew shim. Delete this file, and the fallback branch in
// MintInstallerBootstrapToken, once every supported identity-manager serves the
// path route and the generated client has been regenerated from that spec.
//
// The installer bootstrap mint endpoint is moving its cluster id from the query
// string (POST /internal/installer-bootstrap?clusterId=...) into the path
// (POST /internal/clusters/{clusterId}/installer-bootstrap) so authorization can
// bind cluster:create to that cluster. The generated client only knows the
// query-string route, so the path route is called by hand here. That lets a
// cluster-service built against this client talk to an identity-manager from
// either side of the change, before and after the route moves.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/client/generated"
	runaictx "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx/http"
	tracing "github.com/dsx-ai-factory/run-ai/runai-common-packages/tracing/http"
)

const (
	// Same operation key the generated client uses to pick the server URL, so
	// per-operation server overrides keep applying to the hand-written call.
	mintInstallerBootstrapTokenOperation = "ServiceAccountsAPIService.MintInstallerBootstrapToken"
)

// isRouteMissing reports whether an identity-manager answered that it does not
// serve the requested route. It is the only status that justifies trying the
// other route: 401/403 are authorization decisions, and the query-string route
// of an older identity-manager has no authorization, so retrying a denial there
// would bypass the check.
func isRouteMissing(statusCode int) bool {
	return statusCode == http.StatusNotFound || statusCode == http.StatusMethodNotAllowed
}

// mintInstallerBootstrapTokenByPath calls the path route. It returns the HTTP
// status (0 when no response was received) so the caller can decide whether to
// fall back.
func (client *IdmClient) mintInstallerBootstrapTokenByPath(ctx context.Context, tenantId string, clusterId string) (string, int, error) {
	cfg := client.ApiClient.GetConfig()
	baseURL, err := cfg.ServerURLWithContext(ctx, mintInstallerBootstrapTokenOperation)
	if err != nil {
		return "", 0, fmt.Errorf("resolve identity-manager server url: %w", err)
	}

	target := baseURL + "/internal/clusters/" + url.PathEscape(clusterId) + "/installer-bootstrap"
	if tenantId != "" {
		target += "?" + url.Values{"tenantId": {tenantId}}.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, nil)
	if err != nil {
		return "", 0, fmt.Errorf("build installer bootstrap request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if jwt, ok := ctx.Value(openapi.ContextAccessToken).(string); ok {
		req.Header.Set("Authorization", "Bearer "+jwt)
	}
	for header, value := range cfg.DefaultHeader {
		req.Header.Set(header, value)
	}
	if cfg.UserAgent != "" {
		req.Header.Set("User-Agent", cfg.UserAgent)
	}
	runaictx.SetHeaders(ctx, req)
	tracing.SetHeaders(ctx, req)

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("call installer bootstrap route: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", resp.StatusCode, fmt.Errorf("read installer bootstrap response: %w", err)
	}
	if resp.StatusCode >= http.StatusMultipleChoices {
		return "", resp.StatusCode, fmt.Errorf("installer bootstrap route returned %s: %s", resp.Status, string(body))
	}

	var minted openapi.InstallerBootstrapResponse
	if err := json.Unmarshal(body, &minted); err != nil {
		return "", resp.StatusCode, fmt.Errorf("decode installer bootstrap response: %w", err)
	}
	return minted.Token, resp.StatusCode, nil
}
