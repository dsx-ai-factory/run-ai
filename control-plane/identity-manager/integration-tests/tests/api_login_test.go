/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetLoginURL_MissingUserAgent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	_, err := OpenapiClient.LoginsAPI.GetLoginScreenURL(ctx).AuthenticationFlow("test").RedirectUrl("").Execute()
	require.NotNil(t, err)
	require.Equal(t, "userAgent is required and must be specified", err.Error())
}

func TestGetLoginURL_HappyFlow(t *testing.T) {
	t.Parallel()
	// The endpoint answers with a redirect to the IdP login screen. Do not follow it: the
	// Keycloak host in the Location header is not resolvable from the test runner.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequest(http.MethodGet, hostUrl+"/api/v1/login?authentication_flow=test&user_agent=test", nil)
	require.NoError(t, err)
	req.Header.Set(FakeHostHeader, BaseRealmName+".fake.run.ai")

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusTemporaryRedirect, resp.StatusCode)
	require.Contains(t, resp.Header.Get("Location"), "/realms/"+BaseRealmName+"/protocol/openid-connect/auth")
}
