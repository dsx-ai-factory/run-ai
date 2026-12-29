/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"testing"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/client/generated"
	"github.com/stretchr/testify/require"
)

var discoveryUrl string

func init() {
	discoveryUrl = "http://" + KeycloakDomain + ":8090/auth/realms/master/.well-known/openid-configuration"
}

func TestOIDCIdp_CreateAndDelete(t *testing.T) {
	t.Parallel()
	ctx, _, _ := TestStepsClient.NewTestContextWithRealm("oidc-idp-create")
	_, clientId, clientSecret, idpAlias, mappers := newRandomIdpTestData(ctx, "oidc-idp-create")
	idpRequest := makeOidcIdpRequest(idpAlias, clientId, clientSecret, discoveryUrl, []string{"openid"}, mappers)
	resp, httpResp, err := OpenapiClient.IdpsAPI.CreateIdp(ctx).IdpCreationRequest(idpRequest).Execute()
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.Equal(t, http.StatusOK, httpResp.StatusCode)
	require.Equal(t, idpAlias, resp.Alias)

	httpResp, err = OpenapiClient.IdpsAPI.DeleteIdp(ctx, idpAlias).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, httpResp.StatusCode)
}

func TestOIDCIdp_Get(t *testing.T) {
	t.Parallel()
	ctx, _, _ := TestStepsClient.NewTestContextWithRealm("oidc-idp-get")
	_, clientId, clientSecret, idpAlias, mappers := newRandomIdpTestData(ctx, "oidc-idp-get")
	createOidcIdp(t, ctx, idpAlias, clientId, clientSecret, mappers)

	resp, err := OpenapiClient.IdpsAPI.GetIdp(ctx, idpAlias).Execute()
	require.NoError(t, err)
	require.NotNil(t, resp)
}

func TestOIDCIdp_Update(t *testing.T) {
	t.Parallel()
	ctx, _, _ := TestStepsClient.NewTestContextWithRealm("oidc-idp-update")
	_, clientId, clientSecret, idpAlias, mappers := newRandomIdpTestData(ctx, "oidc-idp-update")
	createOidcIdp(t, ctx, idpAlias, clientId, clientSecret, mappers)
	newSecret := fmt.Sprintf("secret-updated-%d", rand.Int())
	newScopes := []string{"openid", "profile"}
	updateRequest := makeOidcIdpRequest(idpAlias, clientId, newSecret, discoveryUrl, newScopes, mappers)

	_, err := OpenapiClient.IdpsAPI.UpdateIdp(ctx, idpAlias).IdpCreationRequest(updateRequest).Execute()
	require.NoError(t, err)
}

func TestOIDCIdp_List(t *testing.T) {
	t.Parallel()
	ctx, _, _ := TestStepsClient.NewTestContextWithRealm("oidc-idp-list")
	_, clientId, clientSecret, idpAlias, mappers := newRandomIdpTestData(ctx, "oidc-idp-list")
	createOidcIdp(t, ctx, idpAlias, clientId, clientSecret, mappers)

	listResp, httpResp, err := OpenapiClient.IdpsAPI.GetIdps(ctx).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp.StatusCode)
	found := false
	for _, idp := range listResp {
		if idp.Alias == idpAlias {
			found = true
			break
		}
	}
	require.True(t, found, "Created IdP should be in the list")
}

func TestOIDCIdp_Get_NotFound(t *testing.T) {
	t.Parallel()
	ctx, _, _ := TestStepsClient.NewTestContextWithRealm("oidc-idp-get-notfound")
	alias := "non-existent-idp-alias"
	resp, err := OpenapiClient.IdpsAPI.GetIdp(ctx, alias).Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestOIDCIdp_Delete_NotFound(t *testing.T) {
	t.Parallel()
	ctx, _, _ := TestStepsClient.NewTestContextWithRealm("oidc-idp-delete-notfound")
	alias := "non-existent-idp-alias"
	resp, err := OpenapiClient.IdpsAPI.DeleteIdp(ctx, alias).Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestOIDCIdp_Update_Invalid(t *testing.T) {
	t.Parallel()
	ctx, _, _ := TestStepsClient.NewTestContextWithRealm("oidc-idp-invalid")
	_, clientId, clientSecret, idpAlias, mappers := newRandomIdpTestData(ctx, "oidc-idp-invalid")
	createOidcIdp(t, ctx, idpAlias, clientId, clientSecret, mappers)
	invalidRequest := makeOidcIdpRequest(idpAlias, "", clientSecret, discoveryUrl, []string{"openid"}, mappers)

	httpResp, err := OpenapiClient.IdpsAPI.UpdateIdp(ctx, idpAlias).IdpCreationRequest(invalidRequest).Execute()
	requireApiError(t, err, httpResp, http.StatusBadRequest)
}

func TestOIDCIdp_Create_Conflict(t *testing.T) {
	t.Parallel()
	ctx, _, _ := TestStepsClient.NewTestContextWithRealm("oidc-idp-conflict")
	_, clientId, clientSecret, idpAlias, mappers := newRandomIdpTestData(ctx, "oidc-idp-conflict")
	createOidcIdp(t, ctx, idpAlias, clientId, clientSecret, mappers)
	idpRequest := makeOidcIdpRequest(idpAlias, clientId, clientSecret, discoveryUrl, []string{"openid"}, mappers)

	_, httpResp, err := OpenapiClient.IdpsAPI.CreateIdp(ctx).IdpCreationRequest(idpRequest).Execute()
	requireApiError(t, err, httpResp, http.StatusConflict)
}

func TestOIDCIdp_Update_NotFound(t *testing.T) {
	t.Parallel()
	ctx, _, _ := TestStepsClient.NewTestContextWithRealm("oidc-idp-update-notfound")
	_, clientId, clientSecret, idpAlias, mappers := newRandomIdpTestData(ctx, "oidc-idp-update-notfound")
	idpRequest := makeOidcIdpRequest(idpAlias, clientId, clientSecret, discoveryUrl, []string{"openid"}, mappers)
	_, err := OpenapiClient.IdpsAPI.UpdateIdp(ctx, idpAlias).IdpCreationRequest(idpRequest).Execute()
	require.Error(t, err)
}

func TestOIDCIdp_Get_AfterDelete(t *testing.T) {
	t.Parallel()
	ctx, _, _ := TestStepsClient.NewTestContextWithRealm("oidc-idp-get-after-delete")
	_, clientId, clientSecret, idpAlias, mappers := newRandomIdpTestData(ctx, "oidc-idp-get-after-delete")
	createOidcIdp(t, ctx, idpAlias, clientId, clientSecret, mappers)
	deleteIDP(t, ctx, idpAlias)
	_, err := OpenapiClient.IdpsAPI.GetIdp(ctx, idpAlias).Execute()
	require.Error(t, err)
}

func TestOIDCIdp_Create_MissingFields(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	_, httpResp, err := OpenapiClient.IdpsAPI.CreateIdp(ctx).IdpCreationRequest(openapi.IdpCreationRequest{
		Name: StrPtr("missing-clientid"),
		Type: openapi.IDPCREATIONREQUESTTYPEENUM_OIDC,
		OidcData: *openapi.NewNullableOidcCreationData(&openapi.OidcCreationData{
			ClientId:            "",
			ClientSecret:        "secret",
			DiscoverDocumentUrl: discoveryUrl,
			Scopes:              []string{"openid"},
		}),
		Mappers: GetDefaultIDPMappers(),
	}).Execute()
	requireApiError(t, err, httpResp, http.StatusBadRequest)
}

func TestOIDCIdp_List_Empty(t *testing.T) {
	t.Parallel()
	ctx, _, _ := TestStepsClient.NewTestContextWithRealm("oidc-idp-list-empty")
	idps, _, err := OpenapiClient.IdpsAPI.GetIdps(ctx).Execute()
	require.NoError(t, err)
	require.Empty(t, idps)
}

func TestOIDCIdp_Get_Mapper(t *testing.T) {
	t.Parallel()
	ctx, _, _ := TestStepsClient.NewTestContextWithRealm("oidc-idp-get-mapper")
	_, clientId, clientSecret, idpAlias, mappers := newRandomIdpTestData(ctx, "oidc-idp-get-mapper")
	createOidcIdp(t, ctx, idpAlias, clientId, clientSecret, mappers)

	idps, _, err := OpenapiClient.IdpsAPI.GetIdps(ctx).Execute()
	require.NoError(t, err)
	var found *openapi.Idp
	for _, idp := range idps {
		if idp.Alias == idpAlias {
			found = &idp
			break
		}
	}
	require.NotNil(t, found)
	require.NotNil(t, found.Mappers)
	require.Equal(t, mappers.Gid, found.Mappers.Gid)
	require.Equal(t, mappers.Uid, found.Mappers.Uid)
	require.Equal(t, mappers.Groups, found.Mappers.Groups)
	require.Equal(t, mappers.SupplementaryGroups, found.Mappers.SupplementaryGroups)
	require.Equal(t, mappers.Email, found.Mappers.Email)
	require.Equal(t, mappers.FirstName, found.Mappers.FirstName)
	require.Equal(t, mappers.LastName, found.Mappers.LastName)
}

func TestOIDCIdp_UpdateIdpMappers_FirstLastName(t *testing.T) {
	t.Parallel()
	ctx, _, _ := TestStepsClient.NewTestContextWithRealm("oidc-idp-update-mappers-name")
	_, clientId, clientSecret, idpAlias, mappers := newRandomIdpTestData(ctx, "oidc-idp-update-mappers-name")
	createOidcIdp(t, ctx, idpAlias, clientId, clientSecret, mappers)
	defer deleteIDP(t, ctx, idpAlias)

	updatedMappers := openapi.Mappers{
		Gid:                 StrPtr("GID"),
		Uid:                 StrPtr("UID"),
		Groups:              StrPtr("GROUPS"),
		SupplementaryGroups: StrPtr("SUPPLEMENTARYGROUPS"),
		Email:               StrPtr("email"),
		FirstName:           StrPtr("given_name"),
		LastName:            StrPtr("family_name"),
	}
	_, err := OpenapiClient.IdpsAPI.UpdateIdpMappers(ctx, idpAlias).Mappers(updatedMappers).Execute()
	require.NoError(t, err)

	result, _, err := OpenapiClient.IdpsAPI.GetIdpMappers(ctx, idpAlias).Execute()
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, StrPtr("given_name"), result.FirstName)
	require.Equal(t, StrPtr("family_name"), result.LastName)
}

func TestOIDCIdp_Create_WrongType(t *testing.T) {
	t.Parallel()
	ctx, _, _ := TestStepsClient.NewTestContextWithRealm("oidc-idp-wrong-type")
	_, clientId, clientSecret, idpAlias, mappers := newRandomIdpTestData(ctx, "oidc-idp-wrong-type")
	// Attempt to create an IdP with type SAML instead of OIDC
	idpRequest := openapi.IdpCreationRequest{
		Name: StrPtr(idpAlias),
		Type: openapi.IDPCREATIONREQUESTTYPEENUM_SAML, // Wrong type
		OidcData: *openapi.NewNullableOidcCreationData(&openapi.OidcCreationData{
			ClientId:            clientId,
			ClientSecret:        clientSecret,
			DiscoverDocumentUrl: discoveryUrl,
			Scopes:              []string{"openid"},
		}),
		Mappers: mappers,
	}
	_, httpResp, err := OpenapiClient.IdpsAPI.CreateIdp(ctx).IdpCreationRequest(idpRequest).Execute()
	requireApiError(t, err, httpResp, http.StatusBadRequest)
}

func randomIdpData(prefix string) (string, string, string) {
	return fmt.Sprintf("client-%d", rand.Int()), fmt.Sprintf("secret-%d", rand.Int()), fmt.Sprintf("%s-%d", prefix, rand.Int())
}

func makeOidcIdpRequest(alias, clientId, clientSecret, discoverUrl string, scopes []string, mappers *openapi.Mappers) openapi.IdpCreationRequest {
	return openapi.IdpCreationRequest{
		Name: StrPtr(alias),
		Type: openapi.IDPCREATIONREQUESTTYPEENUM_OIDC,
		OidcData: *openapi.NewNullableOidcCreationData(&openapi.OidcCreationData{
			ClientId:            clientId,
			ClientSecret:        clientSecret,
			DiscoverDocumentUrl: discoverUrl,
			Scopes:              scopes,
		}),
		Mappers: mappers,
	}
}

func newRandomIdpTestData(ctx context.Context, prefix string) (context.Context, string, string, string, *openapi.Mappers) {
	clientId, clientSecret, idpAlias := randomIdpData(prefix)
	mappers := GetDefaultIDPMappers()
	return ctx, clientId, clientSecret, idpAlias, mappers
}

func createOidcIdp(t *testing.T, ctx context.Context, idpAlias, clientId, clientSecret string, mappers *openapi.Mappers) {
	idpRequest := makeOidcIdpRequest(idpAlias, clientId, clientSecret, discoveryUrl, []string{"openid"}, mappers)
	createIDP(t, ctx, idpRequest)
}

func requireApiError(t *testing.T, err error, httpResp *http.Response, expectedStatus int) {
	require.Error(t, err)
	require.Equal(t, expectedStatus, httpResp.StatusCode)
}

// Server-side mapper defaults, applied when an IdP is created without mappers or a mapper is cleared.
var serverDefaultMappers = map[string]string{
	"email":               "email",
	"gid":                 "GID",
	"groups":              "GROUPS",
	"supplementaryGroups": "SUPPLEMENTARYGROUPS",
	"uid":                 "UID",
}

func mappersAsMap(t *testing.T, m *openapi.Mappers) map[string]string {
	t.Helper()
	require.NotNil(t, m)
	return map[string]string{
		"email":               m.GetEmail(),
		"gid":                 m.GetGid(),
		"groups":              m.GetGroups(),
		"supplementaryGroups": m.GetSupplementaryGroups(),
		"uid":                 m.GetUid(),
	}
}

func makeMappers(email, gid, groups, supplementaryGroups, uid string) openapi.Mappers {
	return openapi.Mappers{
		Email:               StrPtr(email),
		Gid:                 StrPtr(gid),
		Groups:              StrPtr(groups),
		SupplementaryGroups: StrPtr(supplementaryGroups),
		Uid:                 StrPtr(uid),
	}
}

// createOidcIdpWithServerDefaults creates an IdP without mappers and scopes so the server fills them in.
func createOidcIdpWithServerDefaults(t *testing.T, prefix string) (context.Context, string, string) {
	t.Helper()
	ctx, _, _ := TestStepsClient.NewTestContextWithRealm(prefix)
	clientId, clientSecret, idpAlias := randomIdpData(prefix)
	createIDP(t, ctx, makeOidcIdpRequest(idpAlias, clientId, clientSecret, discoveryUrl, nil, nil))
	return ctx, idpAlias, clientId
}

func findIdp(t *testing.T, ctx context.Context, alias string) openapi.Idp {
	t.Helper()
	idps, httpResp, err := OpenapiClient.IdpsAPI.GetIdps(ctx).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp.StatusCode)
	for _, idp := range idps {
		if idp.Alias == alias {
			return idp
		}
	}
	require.Failf(t, "idp not found", "alias %s not in list", alias)
	return openapi.Idp{}
}

// getIdp decodes the body of the single-IdP endpoint, which the generated client does not return as a typed value.
func getIdp(t *testing.T, ctx context.Context, alias string) openapi.Idp {
	t.Helper()
	httpResp, err := OpenapiClient.IdpsAPI.GetIdp(ctx, alias).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp.StatusCode)
	defer httpResp.Body.Close()
	var idp openapi.Idp
	require.NoError(t, json.NewDecoder(httpResp.Body).Decode(&idp))
	return idp
}

func TestOIDCIdp_Get_ReturnsOidcDetails(t *testing.T) {
	t.Parallel()
	ctx, idpAlias, _ := createOidcIdpWithServerDefaults(t, "oidc-idp-details")

	// The single-IdP endpoint and the list endpoint return the same IdP details.
	for name, idp := range map[string]openapi.Idp{
		"get":  getIdp(t, ctx, idpAlias),
		"list": findIdp(t, ctx, idpAlias),
	} {
		require.Equal(t, idpAlias, idp.Alias, name)
		require.Equal(t, "oidc", idp.Type, name)
		require.Contains(t, idp.RedirectUri, "http", name)
		require.NotNil(t, idp.OidcData.Get(), "%s: oidcData should be returned for an OIDC IdP", name)
	}
}

func TestOIDCIdp_Update_ReturnsUpdatedClientId(t *testing.T) {
	t.Parallel()
	ctx, idpAlias, _ := createOidcIdpWithServerDefaults(t, "oidc-idp-update-readback")
	updatedClientId := fmt.Sprintf("updated-client-%d", rand.Int())

	updateRequest := makeOidcIdpRequest(idpAlias, updatedClientId, fmt.Sprintf("updated-secret-%d", rand.Int()), discoveryUrl, nil, nil)
	_, err := OpenapiClient.IdpsAPI.UpdateIdp(ctx, idpAlias).IdpCreationRequest(updateRequest).Execute()
	require.NoError(t, err)

	require.Equal(t, updatedClientId, getIdp(t, ctx, idpAlias).OidcData.Get().ClientId)

	idps, _, err := OpenapiClient.IdpsAPI.GetIdps(ctx).Execute()
	require.NoError(t, err)
	require.Len(t, idps, 1, "each test realm should hold exactly one IdP")
	require.Equal(t, idpAlias, idps[0].Alias)
	require.Equal(t, "oidc", idps[0].Type)
	require.Contains(t, idps[0].RedirectUri, "http")
	require.Equal(t, updatedClientId, idps[0].OidcData.Get().ClientId)
}

// The mapper cases share one IdP and run in order: each step starts from the state the previous one left.
func TestOIDCIdp_Mappers(t *testing.T) {
	t.Parallel()
	ctx, idpAlias, _ := createOidcIdpWithServerDefaults(t, "oidc-idp-mappers")

	getMappers := func(t *testing.T) *openapi.Mappers {
		mappers, _, err := OpenapiClient.IdpsAPI.GetIdpMappers(ctx, idpAlias).Execute()
		require.NoError(t, err)
		require.NotNil(t, mappers)
		return mappers
	}

	t.Run("defaults", func(t *testing.T) {
		require.Equal(t, serverDefaultMappers, mappersAsMap(t, getMappers(t)))
	})

	for _, tc := range []struct {
		name   string
		update openapi.Mappers
		want   map[string]string
	}{
		{
			name:   "custom values",
			update: makeMappers("updatedEmail", "updatedGID", "updatedGROUPS", "updatedSUPPLEMENTARYGROUPS", "updatedUID"),
			want: map[string]string{
				"email": "updatedEmail", "gid": "updatedGID", "groups": "updatedGROUPS",
				"supplementaryGroups": "updatedSUPPLEMENTARYGROUPS", "uid": "updatedUID",
			},
		},
		{
			name:   "restore with a changed email",
			update: makeMappers("Email", "GID", "GROUPS", "SUPPLEMENTARYGROUPS", "UID"),
			want: map[string]string{
				"email": "Email", "gid": "GID", "groups": "GROUPS",
				"supplementaryGroups": "SUPPLEMENTARYGROUPS", "uid": "UID",
			},
		},
		{
			name:   "empty values reset to defaults",
			update: makeMappers("", "", "", "", ""),
			want:   serverDefaultMappers,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := OpenapiClient.IdpsAPI.UpdateIdpMappers(ctx, idpAlias).Mappers(tc.update).Execute()
			require.NoError(t, err)
			mappers := getMappers(t)
			require.Equal(t, tc.want, mappersAsMap(t, mappers))
			// The IdP list must expose the same mappers, as a whole object, as the dedicated endpoint.
			idps, _, err := OpenapiClient.IdpsAPI.GetIdps(ctx).Execute()
			require.NoError(t, err)
			require.Len(t, idps, 1, "each test realm should hold exactly one IdP")
			require.Equal(t, mappers, idps[0].Mappers)
		})
	}
}

func TestOIDCIdp_GetResources(t *testing.T) {
	t.Parallel()
	ctx, idpAlias, _ := createOidcIdpWithServerDefaults(t, "oidc-idp-resources")

	resources, httpResp, err := OpenapiClient.IdpsAPI.GetIdpResources(ctx, idpAlias).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp.StatusCode)
	require.Equal(t, "url", resources.GetType())
	require.Equal(t, "url", resources.GetResourceName())
	require.Contains(t, resources.GetResource(), "http")
}

func TestOIDCIdp_Scopes(t *testing.T) {
	t.Parallel()
	ctx, _, _ := TestStepsClient.NewTestContextWithRealm("oidc-idp-scopes")
	clientId, clientSecret, idpAlias := randomIdpData("oidc-idp-scopes")
	createIDP(t, ctx, makeOidcIdpRequest(idpAlias, clientId, clientSecret, discoveryUrl, []string{"openid", "email"}, nil))

	t.Run("read back created scopes", func(t *testing.T) {
		scopes := findIdp(t, ctx, idpAlias).OidcData.Get().Scopes
		require.Contains(t, scopes, "openid")
		require.Contains(t, scopes, "email")
	})

	t.Run("update", func(t *testing.T) {
		wantScopes := []string{"openid", "email", "profile", "offline_access"}
		updateRequest := makeOidcIdpRequest(idpAlias, clientId, "updated-secret", discoveryUrl, wantScopes, nil)
		_, err := OpenapiClient.IdpsAPI.UpdateIdp(ctx, idpAlias).IdpCreationRequest(updateRequest).Execute()
		require.NoError(t, err)
		require.ElementsMatch(t, wantScopes, findIdp(t, ctx, idpAlias).OidcData.Get().Scopes)
	})
}
