/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"k8s.io/utils/ptr"

	iamModels "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/internal/iam/models"
	realm_client "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/realm/client"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
)

func getInstallerClientForCluster(t *testing.T, ctx context.Context, clusterUuid string) *iamModels.Client {
	t.Helper()
	clients, err := IamServices.ClientService.GetClients(ctx, BaseRealmName, &iamModels.ClientFilter{
		ClusterId:  &clusterUuid,
		ClientType: ptr.To(realm_client.ClientTypeInstaller),
	})
	require.NoError(t, err)
	require.Len(t, clients, 1)
	return &clients[0]
}

func TestServiceAccount_MintInstallerBootstrapToken_RotatesSecretEachCall(t *testing.T) {
	ctx := newTestContext()
	clusterUuid := uuid.New().String()

	resp1, httpResp1, err := OpenapiClient.ServiceAccountsAPI.MintInstallerBootstrapToken(ctx).ClusterId(clusterUuid).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp1.StatusCode)
	require.NotEmpty(t, resp1.Token)

	installerClient := getInstallerClientForCluster(t, ctx, clusterUuid)
	firstSecret, err := IamServices.ClientService.GetClientSecret(ctx, BaseRealmName, *installerClient.ID)
	require.NoError(t, err)

	resp2, httpResp2, err := OpenapiClient.ServiceAccountsAPI.MintInstallerBootstrapToken(ctx).ClusterId(clusterUuid).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp2.StatusCode)
	require.NotEmpty(t, resp2.Token)

	secondSecret, err := IamServices.ClientService.GetClientSecret(ctx, BaseRealmName, *installerClient.ID)
	require.NoError(t, err)
	require.NotEqual(t, firstSecret, secondSecret)
}

func TestServiceAccount_MintInstallerBootstrapToken_OldSecretInvalidatedAfterMint(t *testing.T) {
	ctx := newTestContext()
	clusterUuid := uuid.New().String()

	_, httpResp, err := OpenapiClient.ServiceAccountsAPI.MintInstallerBootstrapToken(ctx).ClusterId(clusterUuid).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp.StatusCode)

	installerClient := getInstallerClientForCluster(t, ctx, clusterUuid)
	require.NotNil(t, installerClient.ClientID)
	oldSecret, err := IamServices.ClientService.GetClientSecret(ctx, BaseRealmName, *installerClient.ID)
	require.NoError(t, err)

	_, err = IamServices.AuthService.AuthenticateClient(ctx, BaseRealmName, *installerClient.ClientID, oldSecret)
	require.NoError(t, err)

	_, httpResp, err = OpenapiClient.ServiceAccountsAPI.MintInstallerBootstrapToken(ctx).ClusterId(clusterUuid).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp.StatusCode)

	_, err = IamServices.AuthService.AuthenticateClient(ctx, BaseRealmName, *installerClient.ClientID, oldSecret)
	require.Error(t, err)
}

func TestServiceAccount_MintInstallerBootstrapToken_TokenIsUsable(t *testing.T) {
	ctx := newTestContext()
	clusterUuid := uuid.New().String()

	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.MintInstallerBootstrapToken(ctx).ClusterId(clusterUuid).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp.StatusCode)
	require.NotEmpty(t, resp.Token)

	installerClient := getInstallerClientForCluster(t, ctx, clusterUuid)
	require.NotNil(t, installerClient.ClientID)

	parser := jwt.NewParser()
	parsedToken, _, err := parser.ParseUnverified(resp.Token, &jwt.MapClaims{})
	require.NoError(t, err)

	claims, ok := parsedToken.Claims.(*jwt.MapClaims)
	require.True(t, ok)

	azp, _ := (*claims)["azp"].(string)
	require.Equal(t, *installerClient.ClientID, azp)

	exp, err := claims.GetExpirationTime()
	require.NoError(t, err)
	require.NotNil(t, exp)
	require.True(t, exp.Time.After(time.Now()))
	require.True(t, exp.Time.Before(time.Now().Add(3*time.Hour)))
}

func TestServiceAccount_MintInstallerBootstrapToken_ConcurrentMintsAllSucceed(t *testing.T) {
	ctx := newTestContext()
	clusterUuid := uuid.New().String()

	const concurrentMints = 5
	var wg sync.WaitGroup
	errs := make([]error, concurrentMints)
	statusCodes := make([]int, concurrentMints)
	tokens := make([]string, concurrentMints)

	for i := 0; i < concurrentMints; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.MintInstallerBootstrapToken(ctx).ClusterId(clusterUuid).Execute()
			errs[idx] = err
			if httpResp != nil {
				statusCodes[idx] = httpResp.StatusCode
			}
			if resp != nil {
				tokens[idx] = resp.Token
			}
		}(i)
	}
	wg.Wait()

	for i := range errs {
		require.NoError(t, errs[i], "mint %d failed", i)
		require.Equal(t, http.StatusOK, statusCodes[i], "mint %d returned unexpected status", i)
		require.NotEmpty(t, tokens[i], "mint %d returned an empty token", i)
	}
}

func createTargetTenantRealm(t *testing.T) (realmName string, tenantId string) {
	t.Helper()
	realmName, tenantId, err := TestStepsClient.CreateRealm(newTestContext(), nil, nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = TestStepsClient.DeleteRealm(newTestContext(), realmName, true)
	})
	return realmName, tenantId
}

func installerClientsForCluster(t *testing.T, realmName string, clusterUuid string) []iamModels.Client {
	t.Helper()
	clients, err := IamServices.ClientService.GetClients(newTestContext(), realmName, &iamModels.ClientFilter{
		ClusterId:  &clusterUuid,
		ClientType: ptr.To(realm_client.ClientTypeInstaller),
	})
	require.NoError(t, err)
	return clients
}

// cluster-service passes the cluster's owning tenant when a management caller asks for install info. The route
// authorizes cluster:create, which puts the caller's scopes in context so the system-scope gate on the cross-tenant
// lookup passes, and the installer client is created in the target tenant's realm, not the caller's.
func TestServiceAccount_MintInstallerBootstrapToken_CrossTenant_ManagementCaller(t *testing.T) {
	targetRealm, targetTenantId := createTargetTenantRealm(t)
	mgmtCtx := context.WithValue(newTestContext(), runaictx.CfIsManagementTenant, "true")
	clusterUuid := uuid.New().String()

	resp, httpResp, err := OpenapiClient.ServiceAccountsAPI.MintInstallerBootstrapToken(mgmtCtx).
		ClusterId(clusterUuid).TenantId(targetTenantId).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp.StatusCode)
	require.NotEmpty(t, resp.Token)

	require.Len(t, installerClientsForCluster(t, targetRealm, clusterUuid), 1)
	require.Empty(t, installerClientsForCluster(t, BaseRealmName, clusterUuid))
}

// A caller outside the management tenant must not reach another tenant's realm, and nothing may be created there.
func TestServiceAccount_MintInstallerBootstrapToken_CrossTenant_NonManagementCaller(t *testing.T) {
	targetRealm, targetTenantId := createTargetTenantRealm(t)
	clusterUuid := uuid.New().String()

	_, httpResp, err := OpenapiClient.ServiceAccountsAPI.MintInstallerBootstrapToken(newTestContext()).
		ClusterId(clusterUuid).TenantId(targetTenantId).Execute()
	require.Error(t, err)
	require.Equal(t, http.StatusUnauthorized, httpResp.StatusCode)

	require.Empty(t, installerClientsForCluster(t, targetRealm, clusterUuid))
}
