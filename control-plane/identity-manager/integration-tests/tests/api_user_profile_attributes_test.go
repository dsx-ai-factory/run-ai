/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	iamUtils "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/internal/iam/utils"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/client/generated"
	"github.com/stretchr/testify/require"
)

const (
	keycloakAuthBaseURL   = "http://" + KeycloakDomain + ":8090/auth"
	reconcileWaitTimeout  = 30 * time.Second
	reconcilePollInterval = time.Second
)

var managedUserProfileAttributes = []string{
	iamUtils.IsLocalUser,
	iamUtils.LastLoginTime,
	iamUtils.CreationTime,
	iamUtils.UpdateTime,
	iamUtils.Upn,
	iamUtils.UID,
	iamUtils.GID,
	iamUtils.Groups,
	iamUtils.SupplementaryGroups,
	iamUtils.CreatedBy,
}

type userProfilePermissions struct {
	View []string `json:"view"`
	Edit []string `json:"edit"`
}

func keycloakAdminToken(t *testing.T) string {
	t.Helper()
	httpClient := NewLocalhostOverrideClient()
	resp, err := httpClient.PostForm(keycloakAuthBaseURL+"/realms/master/protocol/openid-connect/token", url.Values{
		"client_id":  {"admin-cli"},
		"username":   {iamUsername},
		"password":   {iamPassword},
		"grant_type": {"password"},
	})
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var token struct {
		AccessToken string `json:"access_token"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&token))
	require.NotEmpty(t, token.AccessToken)
	return token.AccessToken
}

func keycloakClientUUID(t *testing.T, realm, adminToken, clientID string) string {
	t.Helper()
	status, body := keycloakDo(t, http.MethodGet,
		fmt.Sprintf("%s/admin/realms/%s/clients?clientId=%s", keycloakAuthBaseURL, realm, clientID), adminToken, nil)
	require.Equal(t, http.StatusOK, status, "list clients: %s", string(body))

	var clients []struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(body, &clients))
	require.Lenf(t, clients, 1, "client %s not found in realm %s", clientID, realm)
	return clients[0].ID
}

func setClientEnabled(t *testing.T, realm, adminToken, clientID string, enabled bool) {
	t.Helper()
	uuid := keycloakClientUUID(t, realm, adminToken, clientID)
	status, body := keycloakDo(t, http.MethodPut,
		fmt.Sprintf("%s/admin/realms/%s/clients/%s", keycloakAuthBaseURL, realm, uuid), adminToken,
		map[string]any{"clientId": clientID, "enabled": enabled})
	require.Equalf(t, http.StatusNoContent, status, "set client %s enabled=%v: %s", clientID, enabled, string(body))
}

func keycloakDo(t *testing.T, method, target, token string, body any) (int, []byte) {
	t.Helper()
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		require.NoError(t, err)
		payload = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, target, payload)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := NewLocalhostOverrideClient().Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, responseBody
}

func getUserProfileConfig(t *testing.T, realm, adminToken string) map[string]any {
	t.Helper()
	status, body := keycloakDo(t, http.MethodGet,
		fmt.Sprintf("%s/admin/realms/%s/users/profile", keycloakAuthBaseURL, realm), adminToken, nil)
	require.Equal(t, http.StatusOK, status, "get user profile: %s", string(body))

	var profile map[string]any
	require.NoError(t, json.Unmarshal(body, &profile))
	return profile
}

func putUserProfileConfig(t *testing.T, realm, adminToken string, profile map[string]any) {
	t.Helper()
	status, body := keycloakDo(t, http.MethodPut,
		fmt.Sprintf("%s/admin/realms/%s/users/profile", keycloakAuthBaseURL, realm), adminToken, profile)
	require.Equal(t, http.StatusOK, status, "put user profile: %s", string(body))
}

func userProfilePermissionsByAttribute(t *testing.T, profile map[string]any) map[string]userProfilePermissions {
	t.Helper()
	attributes, ok := profile["attributes"].([]any)
	require.True(t, ok, "user profile has no attributes array")

	permissions := map[string]userProfilePermissions{}
	for _, raw := range attributes {
		attribute, ok := raw.(map[string]any)
		require.True(t, ok)
		name, ok := attribute["name"].(string)
		if !ok {
			continue
		}
		encoded, err := json.Marshal(attribute["permissions"])
		require.NoError(t, err)
		var parsed userProfilePermissions
		require.NoError(t, json.Unmarshal(encoded, &parsed))
		permissions[name] = parsed
	}
	return permissions
}

func setAttributePermissions(t *testing.T, profile map[string]any, attributeName string, permissions userProfilePermissions) {
	t.Helper()
	attributes, ok := profile["attributes"].([]any)
	require.True(t, ok)

	for _, raw := range attributes {
		attribute, ok := raw.(map[string]any)
		require.True(t, ok)
		if name, ok := attribute["name"].(string); !ok || name != attributeName {
			continue
		}
		attribute["permissions"] = map[string]any{"view": permissions.View, "edit": permissions.Edit}
		return
	}
	require.Failf(t, "attribute not found in user profile", "attribute %s", attributeName)
}

func getUserAttributes(t *testing.T, realm, adminToken, userID string) map[string][]string {
	t.Helper()
	status, body := keycloakDo(t, http.MethodGet,
		fmt.Sprintf("%s/admin/realms/%s/users/%s", keycloakAuthBaseURL, realm, userID), adminToken, nil)
	require.Equal(t, http.StatusOK, status, "get user: %s", string(body))

	var user struct {
		Attributes map[string][]string `json:"attributes"`
	}
	require.NoError(t, json.Unmarshal(body, &user))
	return user.Attributes
}

func setUserAttributeAsAdmin(t *testing.T, realm, adminToken, userID, attribute string, values []string) (int, []byte) {
	t.Helper()
	attributes := getUserAttributes(t, realm, adminToken, userID)
	if attributes == nil {
		attributes = map[string][]string{}
	}
	attributes[attribute] = values

	return keycloakDo(t, http.MethodPut,
		fmt.Sprintf("%s/admin/realms/%s/users/%s", keycloakAuthBaseURL, realm, userID), adminToken,
		map[string]any{"attributes": attributes})
}

func TestUserProfile_ManagedAttributesAreAdminOnly(t *testing.T) {
	ctx := context.Background()
	realmName, _, err := TestStepsClient.CreateRealm(ctx, nil, nil)
	defer realmCleanup(t, ctx, realmName, true)
	require.NoError(t, err)

	adminToken := keycloakAdminToken(t)
	permissions := userProfilePermissionsByAttribute(t, getUserProfileConfig(t, realmName, adminToken))

	for _, attribute := range managedUserProfileAttributes {
		attributePermissions, found := permissions[attribute]
		require.Truef(t, found, "managed attribute %s is missing from the realm user profile", attribute)
		require.Equalf(t, []string{"admin"}, attributePermissions.Edit,
			"managed attribute %s must not be editable by the user", attribute)
		require.Equalf(t, []string{"admin"}, attributePermissions.View,
			"managed attribute %s must not be viewable by the user", attribute)
	}
}

func TestUserProfile_RealmReconcileRestoresStalePermissions(t *testing.T) {
	ctx := context.Background()
	realmName, _, err := TestStepsClient.CreateRealm(ctx, nil, nil)
	defer realmCleanup(t, ctx, realmName, true)
	require.NoError(t, err)

	adminToken := keycloakAdminToken(t)
	stale := userProfilePermissions{View: []string{"admin", "user"}, Edit: []string{"admin", "user"}}

	profile := getUserProfileConfig(t, realmName, adminToken)
	for _, attribute := range managedUserProfileAttributes {
		setAttributePermissions(t, profile, attribute, stale)
	}
	putUserProfileConfig(t, realmName, adminToken, profile)

	permissions := userProfilePermissionsByAttribute(t, getUserProfileConfig(t, realmName, adminToken))
	require.Equal(t, []string{"admin", "user"}, permissions[iamUtils.Groups].Edit,
		"precondition: the realm must start with the stale permission")

	reconcilerType, err := openapi.NewReconcilerTypeFromValue(string(openapi.RECONCILERTYPE_REALMS))
	require.NoError(t, err)
	require.NoError(t, TestStepsClient.ReconcileRealmForced(ctx, realmName, reconcilerType))

	require.Eventuallyf(t, func() bool {
		current := userProfilePermissionsByAttribute(t, getUserProfileConfig(t, realmName, adminToken))
		for _, attribute := range managedUserProfileAttributes {
			if !slices.Equal(current[attribute].Edit, []string{"admin"}) {
				return false
			}
		}
		return true
	}, reconcileWaitTimeout, reconcilePollInterval,
		"realm reconcile must restore admin-only edit on every managed attribute")

	permissions = userProfilePermissionsByAttribute(t, getUserProfileConfig(t, realmName, adminToken))
	for _, attribute := range managedUserProfileAttributes {
		require.Equalf(t, []string{"admin"}, permissions[attribute].Edit,
			"realm reconcile must restore admin-only edit on %s", attribute)
		require.Equalf(t, []string{"admin"}, permissions[attribute].View,
			"realm reconcile must restore admin-only view on %s", attribute)
	}
}

func TestUserProfile_AdminCanSetGroups(t *testing.T) {
	ctx := context.Background()
	realmName, _, err := TestStepsClient.CreateRealm(ctx, nil, nil)
	defer realmCleanup(t, ctx, realmName, true)
	require.NoError(t, err)

	userID, _, _, err := TestStepsClient.CreateUser(TestStepsClient.SetContextValues(ctx, "1"), realmName, nil)
	require.NoError(t, err)

	adminToken := keycloakAdminToken(t)
	status, body := setUserAttributeAsAdmin(t, realmName, adminToken, userID, iamUtils.Groups, []string{"admin-set-group"})
	require.Equalf(t, http.StatusNoContent, status, "admin must still be able to set %s: %s", iamUtils.Groups, string(body))

	attributes := getUserAttributes(t, realmName, adminToken, userID)
	require.Equal(t, []string{"admin-set-group"}, attributes[iamUtils.Groups])
}

func TestUserProfile_AccountClientsAreDisabled(t *testing.T) {
	ctx := context.Background()
	realmName, _, err := TestStepsClient.CreateRealm(ctx, nil, nil)
	defer realmCleanup(t, ctx, realmName, true)
	require.NoError(t, err)

	adminToken := keycloakAdminToken(t)
	for _, clientID := range []string{"account", "account-console"} {
		uuid := keycloakClientUUID(t, realmName, adminToken, clientID)
		status, body := keycloakDo(t, http.MethodGet,
			fmt.Sprintf("%s/admin/realms/%s/clients/%s", keycloakAuthBaseURL, realmName, uuid), adminToken, nil)
		require.Equal(t, http.StatusOK, status, "get client: %s", string(body))

		var client struct {
			Enabled bool `json:"enabled"`
		}
		require.NoError(t, json.Unmarshal(body, &client))
		require.Falsef(t, client.Enabled, "client %s must be disabled in a tenant realm", clientID)
	}
}

func accountConsoleToken(t *testing.T, realm, username, password string) string {
	t.Helper()
	verifier := generatePKCECodeVerifier()
	redirectURI := fmt.Sprintf("http://%s:8090/auth/realms/%s/account/", KeycloakDomain, realm)
	authorizeURL := buildKeycloakAuthorizeURL(realm, "account-console", redirectURI,
		generatePKCECodeChallengeS256(verifier))
	code := simulateKeycloakBrowserLogin(t, authorizeURL, username, password)

	resp, err := NewLocalhostOverrideClient().PostForm(
		fmt.Sprintf("http://%s:8090/auth/realms/%s/protocol/openid-connect/token", KeycloakDomain, realm),
		url.Values{
			"grant_type":    {"authorization_code"},
			"client_id":     {"account-console"},
			"code":          {code},
			"redirect_uri":  {redirectURI},
			"code_verifier": {verifier},
		})
	require.NoError(t, err)
	defer resp.Body.Close()

	var token struct {
		AccessToken string `json:"access_token"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&token))
	require.NotEmpty(t, token.AccessToken, "account-console did not issue a token")
	return token.AccessToken
}

func TestUserProfile_UserCannotChangeManagedAttributesViaAccountAPI(t *testing.T) {
	ctx := context.Background()
	realmName, _, err := TestStepsClient.CreateRealm(ctx, nil, nil)
	defer realmCleanup(t, ctx, realmName, true)
	require.NoError(t, err)

	userID, username, password, err := TestStepsClient.CreateUser(
		TestStepsClient.SetContextValues(ctx, "1"), realmName, nil)
	require.NoError(t, err)

	adminToken := keycloakAdminToken(t)
	setClientEnabled(t, realmName, adminToken, "account", true)
	setClientEnabled(t, realmName, adminToken, "account-console", true)

	status, body := setUserAttributeAsAdmin(t, realmName, adminToken, userID, iamUtils.Groups, []string{"assigned-group"})
	require.Equalf(t, http.StatusNoContent, status, "seed %s: %s", iamUtils.Groups, string(body))

	userToken := accountConsoleToken(t, realmName, username, password)
	before := getUserAttributes(t, realmName, adminToken, userID)

	forged := map[string][]string{}
	for _, attribute := range managedUserProfileAttributes {
		forged[attribute] = []string{"forged-" + attribute}
	}

	accountStatus, accountBody := keycloakDo(t, http.MethodPost,
		fmt.Sprintf("%s/realms/%s/account/", keycloakAuthBaseURL, realmName), userToken, map[string]any{
			"username":   username,
			"email":      username,
			"firstName":  "Integration",
			"lastName":   "Test",
			"attributes": forged,
		})

	require.Equalf(t, http.StatusBadRequest, accountStatus,
		"the account API must reject the write: %s", string(accountBody))
	require.Containsf(t, string(accountBody), "error-user-attribute-read-only",
		"the account API must reject the write because the attribute is read-only: %s", string(accountBody))

	after := getUserAttributes(t, realmName, adminToken, userID)
	require.Equal(t, []string{"assigned-group"}, after[iamUtils.Groups])
	for _, attribute := range managedUserProfileAttributes {
		require.NotContainsf(t, after[attribute], "forged-"+attribute,
			"user stored a forged value in managed attribute %s", attribute)
		require.Equalf(t, before[attribute], after[attribute],
			"user changed managed attribute %s through the account API", attribute)
	}
}
