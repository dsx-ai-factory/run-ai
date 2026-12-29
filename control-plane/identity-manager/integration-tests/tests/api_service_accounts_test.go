/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"k8s.io/utils/ptr"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/client/generated"
	realm_client "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/realm/client"
)

func TestServiceAccount_CreateServiceAccount_HappyFlow(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	name := GenerateRandomString(serviceAccountNamePrefix)
	serviceAccountRequest := openapi.ServiceAccountCreationRequest{
		Name: name,
	}
	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.CreateServiceAccount(ctx).ServiceAccountCreationRequest(serviceAccountRequest).Execute()
	defer serviceAccountCleanup(t, ctx, resp.Id)

	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, httpResp.StatusCode)
	require.NotNil(t, resp)

	require.NotEmpty(t, resp.Id)
	require.NotEmpty(t, resp.ClientSecret)
	require.NotNil(t, resp.ClientId)
	require.Equal(t, name, resp.Name)
	require.Equal(t, *resp.ClientId, resp.Name)

	newServiceAccount, err := IamServices.ClientService.GetClient(ctx, BaseRealmName, resp.Id)
	require.NoError(t, err)
	require.NotNil(t, newServiceAccount)
	// The generated name carries hyphens; they must be stored exactly as submitted.
	require.Contains(t, name, "-")
	require.Equal(t, name, *newServiceAccount.Name)
	require.True(t, *newServiceAccount.Attributes.IsExternal)
	require.NotNil(t, newServiceAccount.Attributes.UpdatedAt)
	require.NotNil(t, newServiceAccount.Attributes.CreatedAt)
	require.Nil(t, newServiceAccount.Attributes.LastLogin)
	require.Equal(t, 30*time.Minute, *newServiceAccount.Attributes.TokenLifespan)
	require.Equal(t, realm_client.ClientTypeServiceAccount, *newServiceAccount.Attributes.ClientType)
	require.Equal(t, createdByUser, *newServiceAccount.Attributes.CreatedBy)
}

func TestServiceAccount_CreateServiceAccount_InvalidName(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	serviceAccountRequest := openapi.ServiceAccountCreationRequest{
		Name: "",
	}
	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.CreateServiceAccount(ctx).ServiceAccountCreationRequest(serviceAccountRequest).Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, httpResp.StatusCode)
	require.Nil(t, resp)
}

func TestServiceAccount_Delete_HappyFlow(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	serviceAccountId, _ := TestStepsClient.CreateServiceAccount(ctx, BaseRealmName, BaseTenantId, nil)
	httpResp, err := OpenapiClient.ServiceAccountsAPI.DeleteServiceAccountById(ctx, serviceAccountId).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, httpResp.StatusCode)
}

func TestServiceAccount_Delete_InvalidID(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	httpResp, err := OpenapiClient.ServiceAccountsAPI.DeleteServiceAccountById(ctx, "invalid").Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, httpResp.StatusCode)
}

func TestServiceAccount_GetServiceAccountById_HappyFlow(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	name := GenerateRandomString(serviceAccountNamePrefix)
	serviceAccountId, err := TestStepsClient.CreateServiceAccount(ctx, BaseRealmName, BaseTenantId, ptr.To(name))
	require.NoError(t, err)
	defer serviceAccountCleanup(t, ctx, serviceAccountId)

	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.GetServiceAccountById(ctx, serviceAccountId).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp.StatusCode)
	require.NotNil(t, resp)

	require.Equal(t, serviceAccountId, resp.Id)
	require.Equal(t, name, resp.Name)
	require.NotNil(t, resp.ClientId)
	require.Equal(t, resp.CreatedBy, createdByUser)
	require.Equal(t, *resp.TenantId, BaseTenantId)
	require.True(t, resp.Enabled)
	require.NotNil(t, resp.CreatedAt.Get())
	require.NotNil(t, resp.UpdatedAt.Get())
	require.Nil(t, resp.LastLogin.Get(), "a service account that never authenticated has no lastLogin")
	// Tolerate minor clock skew between the test host and the service.
	notAfter := time.Now().Add(time.Minute)
	require.False(t, resp.GetCreatedAt().After(notAfter), "createdAt %s must not be in the future", resp.GetCreatedAt())
	require.False(t, resp.GetUpdatedAt().After(notAfter), "updatedAt %s must not be in the future", resp.GetUpdatedAt())
}

func TestServiceAccount_GetServiceAccountById_InvalidID(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()

	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.GetServiceAccountById(ctx, "").Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, httpResp.StatusCode)
	require.Nil(t, resp)
}

func TestServiceAccount_GetServiceAccounts_HappyFlow(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()

	name1 := GenerateRandomString(serviceAccountNamePrefix)
	name2 := GenerateRandomString(serviceAccountNamePrefix)
	serviceAccountId1, err := TestStepsClient.CreateServiceAccount(ctx, BaseRealmName, BaseTenantId, ptr.To(name1))
	require.NoError(t, err)
	serviceAccountId2, err := TestStepsClient.CreateServiceAccount(ctx, BaseRealmName, BaseTenantId, ptr.To(name2))
	require.NoError(t, err)
	defer serviceAccountCleanup(t, ctx, serviceAccountId1)
	defer serviceAccountCleanup(t, ctx, serviceAccountId2)

	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.GetServiceAccounts(ctx).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp.StatusCode)
	require.NotEmpty(t, resp)

	ids := make(map[string]bool, len(resp))
	for _, sa := range resp {
		ids[sa.Id] = true
	}
	require.True(t, ids[serviceAccountId1], "created service account %s should appear in list", name1)
	require.True(t, ids[serviceAccountId2], "created service account %s should appear in list", name2)
}

func TestServiceAccount_UpdateServiceAccount_HappyFlow(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()

	serviceAccountId, _ := TestStepsClient.CreateServiceAccount(ctx, BaseRealmName, BaseTenantId, nil)
	defer serviceAccountCleanup(t, ctx, serviceAccountId)

	httpResp, err := OpenapiClient.ServiceAccountsAPI.UpdateServiceAccountById(ctx, serviceAccountId).ServiceAccountPatchRequest(openapi.ServiceAccountPatchRequest{
		Enabled: false,
	}).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp.StatusCode)

	updatedServiceAccount, err := IamServices.ClientService.GetClient(ctx, BaseRealmName, serviceAccountId)
	require.NoError(t, err)
	require.False(t, *updatedServiceAccount.Enabled)

	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.GetServiceAccountById(ctx, serviceAccountId).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp.StatusCode)
	require.False(t, resp.Enabled)
}

func TestServiceAccount_UpdateServiceAccount_InvalidID(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()

	httpResp, err := OpenapiClient.ServiceAccountsAPI.UpdateServiceAccountById(ctx, "").ServiceAccountPatchRequest(openapi.ServiceAccountPatchRequest{
		Enabled: false,
	}).Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, httpResp.StatusCode)
}

func TestServiceAccount_RegenerateServiceAccountSecret_HappyFlow(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()

	serviceAccountId, _ := TestStepsClient.CreateServiceAccount(ctx, BaseRealmName, BaseTenantId, nil)
	defer serviceAccountCleanup(t, ctx, serviceAccountId)
	serviceAccount, err := IamServices.ClientService.GetClient(ctx, BaseRealmName, serviceAccountId)
	require.NoError(t, err)
	require.NotNil(t, serviceAccount.Secret)

	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.RegenerateServiceAccountSecret(ctx, serviceAccountId).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp.StatusCode)
	require.NotNil(t, resp)
	require.NotNil(t, resp.ClientSecret)

	require.NotEmpty(t, *resp.ClientSecret)
	require.NotEqual(t, *serviceAccount.Secret, *resp.ClientSecret)
}

func TestServiceAccount_RegenerateServiceAccountSecret_InvalidID(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()

	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.RegenerateServiceAccountSecret(ctx, "").Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, httpResp.StatusCode)
	require.Nil(t, resp)
}

func TestServiceAccount_RegenerateServiceAccountSecret_NonExistentServiceAccount(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()

	nonExistentServiceAccountId := "non-existent-service-account-id-12345"
	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.RegenerateServiceAccountSecret(ctx, nonExistentServiceAccountId).Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, httpResp.StatusCode)
	require.Nil(t, resp)
}

func TestServiceAccount_RegenerateServiceAccountSecret_Forbidden(t *testing.T) {
	t.Parallel()
	ctx := context.Background() // Using unauthorized context to trigger privilege escalation failure
	serviceAccountId, _ := TestStepsClient.CreateServiceAccount(newTestContext(), BaseRealmName, BaseTenantId, nil)
	defer serviceAccountCleanup(t, newTestContext(), serviceAccountId)

	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.RegenerateServiceAccountSecret(ctx, serviceAccountId).Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusForbidden, httpResp.StatusCode)
	require.Nil(t, resp)
}

func TestServiceAccount_Delete_VerifyGone(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	serviceAccountId, err := TestStepsClient.CreateServiceAccount(ctx, BaseRealmName, BaseTenantId, nil)
	require.NoError(t, err)

	httpResp, err := OpenapiClient.ServiceAccountsAPI.DeleteServiceAccountById(ctx, serviceAccountId).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, httpResp.StatusCode)

	_, httpResp, err = OpenapiClient.ServiceAccountsAPI.GetServiceAccountById(ctx, serviceAccountId).Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, httpResp.StatusCode)
}

func TestServiceAccount_DoubleDelete(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	serviceAccountId, err := TestStepsClient.CreateServiceAccount(ctx, BaseRealmName, BaseTenantId, nil)
	require.NoError(t, err)

	httpResp, err := OpenapiClient.ServiceAccountsAPI.DeleteServiceAccountById(ctx, serviceAccountId).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, httpResp.StatusCode)

	httpResp, err = OpenapiClient.ServiceAccountsAPI.DeleteServiceAccountById(ctx, serviceAccountId).Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, httpResp.StatusCode)
}

func TestServiceAccount_GetAll_Forbidden(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.GetServiceAccounts(ctx).Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusForbidden, httpResp.StatusCode)
	require.Nil(t, resp)
}

func TestServiceAccount_Create_Forbidden(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.CreateServiceAccount(ctx).ServiceAccountCreationRequest(openapi.ServiceAccountCreationRequest{
		Name: GenerateRandomString(serviceAccountNamePrefix),
	}).Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusForbidden, httpResp.StatusCode)
	require.Nil(t, resp)
}

func TestServiceAccount_GetById_Forbidden(t *testing.T) {
	t.Parallel()
	adminCtx := newTestContext()
	serviceAccountId, err := TestStepsClient.CreateServiceAccount(adminCtx, BaseRealmName, BaseTenantId, nil)
	require.NoError(t, err)
	defer serviceAccountCleanup(t, adminCtx, serviceAccountId)

	ctx := context.Background()
	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.GetServiceAccountById(ctx, serviceAccountId).Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusForbidden, httpResp.StatusCode)
	require.Nil(t, resp)
}

func TestServiceAccount_CreateInvalidName_LongOrSymbols(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.CreateServiceAccount(ctx).ServiceAccountCreationRequest(openapi.ServiceAccountCreationRequest{
		Name: "sdfsdfsdfsdfsdfsdfsdfdsf!@@$@$454364ehfhghjfgjfjfgjfjfgjfgjfjfjfgjgfbdfgbcdb",
	}).Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, httpResp.StatusCode)
	require.Nil(t, resp)
}

func TestServiceAccount_CreateInvalidName_CapitalLetters(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.CreateServiceAccount(ctx).ServiceAccountCreationRequest(openapi.ServiceAccountCreationRequest{
		Name: "AAAA",
	}).Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, httpResp.StatusCode)
	require.Nil(t, resp)
}

func TestServiceAccount_CreateInvalidName_StartsWithNumber(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.CreateServiceAccount(ctx).ServiceAccountCreationRequest(openapi.ServiceAccountCreationRequest{
		Name: "2serviceaccount",
	}).Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, httpResp.StatusCode)
	require.Nil(t, resp)
}

func TestServiceAccount_CreateInvalidName_XSS(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.CreateServiceAccount(ctx).ServiceAccountCreationRequest(openapi.ServiceAccountCreationRequest{
		Name: "<script>alert(123)</script>",
	}).Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, httpResp.StatusCode)
	require.Nil(t, resp)
}

func createServiceAccountViaAPI(t *testing.T, ctx context.Context, name string) *openapi.ServiceAccountPostResponse {
	t.Helper()
	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.CreateServiceAccount(ctx).ServiceAccountCreationRequest(openapi.ServiceAccountCreationRequest{Name: name}).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, httpResp.StatusCode)
	require.NotNil(t, resp.ClientId)
	require.NotEmpty(t, resp.ClientSecret)
	return resp
}

func requestServiceAccountToken(ctx context.Context, clientId, secret string) (*http.Response, error) {
	_, httpResp, err := OpenapiClient.TokensAPI.GrantToken(ctx).TokenRequest(generateClientCredentialsTokenRequest(clientId, secret)).Execute()
	return httpResp, err
}

func requireServiceAccountTokenGranted(t *testing.T, ctx context.Context, clientId, secret string) {
	t.Helper()
	httpResp, err := requestServiceAccountToken(ctx, clientId, secret)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp.StatusCode)
}

func requireServiceAccountTokenRejected(t *testing.T, ctx context.Context, clientId, secret string) {
	t.Helper()
	_, err := requestServiceAccountToken(ctx, clientId, secret)
	require.Error(t, err)
}

func setServiceAccountEnabled(t *testing.T, ctx context.Context, id string, enabled bool) {
	t.Helper()
	httpResp, err := OpenapiClient.ServiceAccountsAPI.UpdateServiceAccountById(ctx, id).ServiceAccountPatchRequest(openapi.ServiceAccountPatchRequest{Enabled: enabled}).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp.StatusCode)
}

func TestServiceAccount_RegenerateSecret_InvalidatesOldSecret(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	sa := createServiceAccountViaAPI(t, ctx, GenerateRandomString(serviceAccountNamePrefix))
	defer serviceAccountCleanup(t, ctx, sa.Id)
	requireServiceAccountTokenGranted(t, ctx, *sa.ClientId, sa.ClientSecret)

	regenerated, httpResp, err := OpenapiClient.ServiceAccountsAPI.RegenerateServiceAccountSecret(ctx, sa.Id).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp.StatusCode)
	require.NotEmpty(t, regenerated.GetClientSecret())
	require.NotEqual(t, sa.ClientSecret, regenerated.GetClientSecret())

	requireServiceAccountTokenRejected(t, ctx, *sa.ClientId, sa.ClientSecret)
	requireServiceAccountTokenGranted(t, ctx, *sa.ClientId, regenerated.GetClientSecret())
}

func TestServiceAccount_RegenerateSecret_UniqueEachTime(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	sa := createServiceAccountViaAPI(t, ctx, GenerateRandomString(serviceAccountNamePrefix))
	defer serviceAccountCleanup(t, ctx, sa.Id)

	secrets := map[string]bool{sa.ClientSecret: true}
	for i := 0; i < 3; i++ {
		regenerated, _, err := OpenapiClient.ServiceAccountsAPI.RegenerateServiceAccountSecret(ctx, sa.Id).Execute()
		require.NoError(t, err)
		secrets[regenerated.GetClientSecret()] = true
	}
	require.Len(t, secrets, 4)
}

func TestServiceAccount_GetById_DoesNotExposeSecret(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	sa := createServiceAccountViaAPI(t, ctx, GenerateRandomString(serviceAccountNamePrefix))
	defer serviceAccountCleanup(t, ctx, sa.Id)

	_, httpResp, err := OpenapiClient.ServiceAccountsAPI.GetServiceAccountById(ctx, sa.Id).Execute()
	require.NoError(t, err)
	body, err := io.ReadAll(httpResp.Body)
	require.NoError(t, err)
	require.NotContains(t, strings.ToLower(string(body)), "secret")
	require.NotContains(t, string(body), sa.ClientSecret)
}

func TestServiceAccount_DisableAndReEnable(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	sa := createServiceAccountViaAPI(t, ctx, GenerateRandomString(serviceAccountNamePrefix))
	defer serviceAccountCleanup(t, ctx, sa.Id)

	got, _, err := OpenapiClient.ServiceAccountsAPI.GetServiceAccountById(ctx, sa.Id).Execute()
	require.NoError(t, err)
	require.True(t, got.Enabled)

	setServiceAccountEnabled(t, ctx, sa.Id, false)
	got, _, err = OpenapiClient.ServiceAccountsAPI.GetServiceAccountById(ctx, sa.Id).Execute()
	require.NoError(t, err)
	require.False(t, got.Enabled)

	setServiceAccountEnabled(t, ctx, sa.Id, true)
	got, _, err = OpenapiClient.ServiceAccountsAPI.GetServiceAccountById(ctx, sa.Id).Execute()
	require.NoError(t, err)
	require.True(t, got.Enabled)
	requireServiceAccountTokenGranted(t, ctx, *sa.ClientId, sa.ClientSecret)
}

func TestServiceAccount_Update_AdvancesUpdatedAt(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	sa := createServiceAccountViaAPI(t, ctx, GenerateRandomString(serviceAccountNamePrefix))
	defer serviceAccountCleanup(t, ctx, sa.Id)
	before, _, err := OpenapiClient.ServiceAccountsAPI.GetServiceAccountById(ctx, sa.Id).Execute()
	require.NoError(t, err)

	enabled := false
	require.Eventually(t, func() bool {
		if _, err := OpenapiClient.ServiceAccountsAPI.UpdateServiceAccountById(ctx, sa.Id).ServiceAccountPatchRequest(openapi.ServiceAccountPatchRequest{Enabled: enabled}).Execute(); err != nil {
			return false
		}
		enabled = !enabled
		after, _, err := OpenapiClient.ServiceAccountsAPI.GetServiceAccountById(ctx, sa.Id).Execute()
		return err == nil && after.UpdatedAt.Get().After(*before.UpdatedAt.Get())
	}, 10*time.Second, 500*time.Millisecond)
}

func TestServiceAccount_GetServiceAccounts_ListsAllCreated(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	const count = 5
	created := make(map[string]bool, count)
	for i := 0; i < count; i++ {
		sa := createServiceAccountViaAPI(t, ctx, GenerateRandomString(serviceAccountNamePrefix))
		defer serviceAccountCleanup(t, ctx, sa.Id)
		created[sa.Id] = true
	}

	list, httpResp, err := OpenapiClient.ServiceAccountsAPI.GetServiceAccounts(ctx).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp.StatusCode)
	found := 0
	for _, sa := range list {
		if created[sa.Id] {
			found++
		}
	}
	require.Equal(t, count, found)
}

func TestServiceAccount_Disabled_CannotGetToken(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	sa := createServiceAccountViaAPI(t, ctx, GenerateRandomString(serviceAccountNamePrefix))
	defer serviceAccountCleanup(t, ctx, sa.Id)
	requireServiceAccountTokenGranted(t, ctx, *sa.ClientId, sa.ClientSecret)

	setServiceAccountEnabled(t, ctx, sa.Id, false)
	requireServiceAccountTokenRejected(t, ctx, *sa.ClientId, sa.ClientSecret)
}

func TestServiceAccount_Delete_TokenRequestFails(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	sa := createServiceAccountViaAPI(t, ctx, GenerateRandomString(serviceAccountNamePrefix))
	requireServiceAccountTokenGranted(t, ctx, *sa.ClientId, sa.ClientSecret)

	httpResp, err := OpenapiClient.ServiceAccountsAPI.DeleteServiceAccountById(ctx, sa.Id).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, httpResp.StatusCode)
	requireServiceAccountTokenRejected(t, ctx, *sa.ClientId, sa.ClientSecret)
}

func TestServiceAccount_Create_DuplicateName(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	name := GenerateRandomString(serviceAccountNamePrefix)
	first := createServiceAccountViaAPI(t, ctx, name)
	defer serviceAccountCleanup(t, ctx, first.Id)

	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.CreateServiceAccount(ctx).ServiceAccountCreationRequest(openapi.ServiceAccountCreationRequest{Name: name}).Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusConflict, httpResp.StatusCode)
	require.Nil(t, resp)
}

func TestServiceAccount_Create_NameLength(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		saName     string
		wantStatus int
	}{
		{"single character", "a", http.StatusBadRequest},
		{"two characters", "ab", http.StatusCreated},
		{"long name", "a" + strings.Repeat("b", 199), http.StatusCreated},
		{"over maximum length", strings.Repeat("a", 256), http.StatusBadRequest},
		{"hyphens and underscores", GenerateRandomString("sa-with_hyphens"), http.StatusCreated},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := newTestContext()
			resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.CreateServiceAccount(ctx).ServiceAccountCreationRequest(openapi.ServiceAccountCreationRequest{Name: tc.saName}).Execute()
			if resp != nil {
				defer serviceAccountCleanup(t, ctx, resp.Id)
			}
			require.Equal(t, tc.wantStatus, httpResp.StatusCode)
			if tc.wantStatus == http.StatusCreated {
				require.NoError(t, err)
				require.Equal(t, tc.saName, resp.Name)
			} else {
				require.Error(t, err)
			}
		})
	}
}

func TestServiceAccount_Create_Concurrent(t *testing.T) {
	t.Parallel()
	ctx := newTestContext()
	const count = 5
	ids := make([]string, count)
	errs := make([]error, count)
	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			resp, _, err := OpenapiClient.ServiceAccountsAPI.CreateServiceAccount(ctx).ServiceAccountCreationRequest(openapi.ServiceAccountCreationRequest{Name: GenerateRandomString(serviceAccountNamePrefix)}).Execute()
			errs[i] = err
			if resp != nil {
				ids[i] = resp.Id
			}
		}(i)
	}
	wg.Wait()

	unique := map[string]bool{}
	for i := 0; i < count; i++ {
		defer serviceAccountCleanup(t, ctx, ids[i])
		require.NoError(t, errs[i])
		unique[ids[i]] = true
	}
	require.Len(t, unique, count)
}

func serviceAccountCleanup(t *testing.T, ctx context.Context, serviceAccountId string) {
	if serviceAccountId == "" {
		return
	}
	err := TestStepsClient.DeleteClient(ctx, BaseRealmName, serviceAccountId)
	require.NoError(t, err)
}
