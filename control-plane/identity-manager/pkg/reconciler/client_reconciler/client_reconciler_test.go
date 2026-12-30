/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package client_reconciler

import (
	"context"
	"testing"

	iamMock "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/internal/iam/mocks"
	iamModels "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/internal/iam/models"
	realm_client "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/realm/client"
	reconciler_mocks "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/reconciler/client_reconciler/mocks"
	tenant_mocks "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/reconciler/mocks"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/utils"
	test_utils "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/utils/mocks"

	"errors"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

const TenantId = "1001"

func initClientReconcilerTest(t *testing.T) (iamServicesContainerMock *iamMock.MockServicesContainer, tenantResolverMock *tenant_mocks.TenantResolver, reconcilerHelperMock *reconciler_mocks.ClientReconcilerHelperInterface, testSubject *ClientsReconciler) {
	mockIamServicesContainer := iamMock.NewMockServicesContainer()
	tenantResolverMock = tenant_mocks.NewTenantResolver(t)
	reconcilerHelperMock = reconciler_mocks.NewClientReconcilerHelperInterface(t)

	testSubject = &ClientsReconciler{
		iamServices: *mockIamServicesContainer.ToServicesContainer(),
		config: ClientsReconcilerConfig{
			hostTemplate: "example-host.com",
			appHost:      "example-app-host.com",
		},
		tenantResolver:         tenantResolverMock,
		clientReconcilerHelper: reconcilerHelperMock,
	}
	return mockIamServicesContainer, tenantResolverMock, reconcilerHelperMock, testSubject
}

func defaultIamMockSetup(iamMock *iamMock.MockServicesContainer, clients []*iamModels.Client, realmName string, isClientsExist bool) {
	iamMock.MockIdpService.On("GetIdps", mock.Anything, mock.Anything).Return([]*iamModels.Idp{}, nil)

	for _, client := range clients {
		var clientRes *iamModels.Client
		if isClientsExist {
			clientRes = client
		}
		iamMock.MockClientService.On("GetClientByClientId", context.Background(), realmName, *client.ClientID).Return(clientRes, nil)
		iamMock.MockClientService.On("UpdateClient", context.Background(), realmName, mock.Anything).Return(nil)
		iamMock.MockClientService.On("CreateClient", context.Background(), realmName, mock.Anything).Return("", nil)
	}

}

func defaultTenantResolverMockSetup(tenantResolverMock *tenant_mocks.TenantResolver, tenantId string) {
	tenantResolverMock.On("GetRealmTenantId", context.Background(), mock.Anything).Return(tenantId, nil)
}

func TestNonSSOMappersWithExistsClients(t *testing.T) {
	iamMock, tenantResolverMock, reconcilerHelperMock, testSubject := initClientReconcilerTest(t)
	clients := test_utils.GetBasicReconcilerClientWithTenantIdMapperArray()
	realmName := "test-realm"
	defaultIamMockSetup(iamMock, clients, realmName, true)
	defaultTenantResolverMockSetup(tenantResolverMock, TenantId)
	reconcilerHelperMock.On("ReconcileClient", context.Background(), mock.Anything, mock.Anything).Return(nil)
	reconcilerHelperMock.On("DeleteClientIfExists", context.Background(), realmName, utils.RUNAI_CLIENT_ID).Return(nil)
	reconcilerHelperMock.On("DisableClientIfExists", context.Background(), realmName, utils.KEYCLOAK_ADMIN_CLI_CLIENT_ID).Return(nil)
	reconcilerHelperMock.On("DisableClientIfExists", context.Background(), realmName, utils.KEYCLOAK_ACCOUNT_CLIENT_ID).Return(nil)
	reconcilerHelperMock.On("DisableClientIfExists", context.Background(), realmName, utils.KEYCLOAK_ACCOUNT_CONSOLE_ID).Return(nil)
	reconcilerHelperMock.On("DeleteClientIfExists", context.Background(), realmName, utils.RUNAI_CLI_CLIENT_ID).Return(nil)

	err := testSubject.Reconcile(context.Background(), realmName, true)
	assert.Nil(t, err)
	tenantResolverMock.AssertNumberOfCalls(t, "GetRealmTenantId", 1)
	reconcilerHelperMock.AssertNumberOfCalls(t, "ReconcileClient", len(clients))
	reconcilerHelperMock.AssertNumberOfCalls(t, "DeleteClientIfExists", 2)
}

func TestNonSSOMappersWithoutPreCreatedTenantIdMapper(t *testing.T) {
	iamMock, tenantResolverMock, _, testSubject := initClientReconcilerTest(t)
	defaultTenantResolverMockSetup(tenantResolverMock, "")
	defaultIamMockSetup(iamMock, nil, "test-realm", true)
	err := testSubject.Reconcile(context.Background(), "test-realm", true)
	assert.NotNil(t, err)
}

func TestSSOMappersWithExistsClients(t *testing.T) {
	iamMock, tenantResolverMock, reconcilerHelperMock, testSubject := initClientReconcilerTest(t)
	clients := test_utils.GetBasicReconcilerClientWithTenantIdMapperArray()
	realmName := "test-realm"
	defaultIamMockSetup(iamMock, clients, realmName, true)
	defaultTenantResolverMockSetup(tenantResolverMock, TenantId)
	reconcilerHelperMock.On("ReconcileClient", context.Background(), mock.Anything, mock.Anything).Return(nil)
	reconcilerHelperMock.On("DeleteClientIfExists", context.Background(), realmName, utils.RUNAI_CLIENT_ID).Return(nil)
	reconcilerHelperMock.On("DisableClientIfExists", context.Background(), realmName, utils.KEYCLOAK_ADMIN_CLI_CLIENT_ID).Return(nil)
	reconcilerHelperMock.On("DisableClientIfExists", context.Background(), realmName, utils.KEYCLOAK_ACCOUNT_CLIENT_ID).Return(nil)
	reconcilerHelperMock.On("DisableClientIfExists", context.Background(), realmName, utils.KEYCLOAK_ACCOUNT_CONSOLE_ID).Return(nil)
	reconcilerHelperMock.On("DeleteClientIfExists", context.Background(), realmName, utils.RUNAI_CLI_CLIENT_ID).Return(nil)

	err := testSubject.Reconcile(context.Background(), realmName, true)
	assert.Nil(t, err)

	tenantResolverMock.AssertNumberOfCalls(t, "GetRealmTenantId", 1)
	reconcilerHelperMock.AssertNumberOfCalls(t, "ReconcileClient", len(clients))
	reconcilerHelperMock.AssertNumberOfCalls(t, "DeleteClientIfExists", 2)
}

func TestReconcileDefaultClients_DeleteClientIfExistsError(t *testing.T) {
	iamMock, tenantResolverMock, reconcilerHelperMock, testSubject := initClientReconcilerTest(t)
	clients := test_utils.GetBasicReconcilerClientWithTenantIdMapperArray()
	realmName := "test-realm"
	defaultIamMockSetup(iamMock, clients, realmName, true)
	defaultTenantResolverMockSetup(tenantResolverMock, TenantId)
	reconcilerHelperMock.On("ReconcileClient", context.Background(), mock.Anything, mock.Anything).Return(nil)
	reconcilerHelperMock.On("DeleteClientIfExists", context.Background(), realmName, utils.RUNAI_CLIENT_ID).Return(errors.New("delete failed"))

	err := testSubject.Reconcile(context.Background(), realmName, true)
	assert.ErrorContains(t, err, "delete failed")
}

func TestReconcileDoesNotManageSharedInstallerClient(t *testing.T) {
	iamMock, tenantResolverMock, reconcilerHelperMock, testSubject := initClientReconcilerTest(t)
	clients := test_utils.GetBasicReconcilerClientWithTenantIdMapperArray()
	realmName := "test-realm"
	defaultIamMockSetup(iamMock, clients, realmName, true)
	defaultTenantResolverMockSetup(tenantResolverMock, TenantId)
	reconcilerHelperMock.On("ReconcileClient", context.Background(), mock.Anything, mock.Anything).Return(nil)
	reconcilerHelperMock.On("DeleteClientIfExists", context.Background(), realmName, utils.RUNAI_CLIENT_ID).Return(nil)
	reconcilerHelperMock.On("DisableClientIfExists", context.Background(), realmName, utils.KEYCLOAK_ADMIN_CLI_CLIENT_ID).Return(nil)
	reconcilerHelperMock.On("DisableClientIfExists", context.Background(), realmName, utils.KEYCLOAK_ACCOUNT_CLIENT_ID).Return(nil)
	reconcilerHelperMock.On("DisableClientIfExists", context.Background(), realmName, utils.KEYCLOAK_ACCOUNT_CONSOLE_ID).Return(nil)
	reconcilerHelperMock.On("DeleteClientIfExists", context.Background(), realmName, utils.RUNAI_CLI_CLIENT_ID).Return(nil)

	err := testSubject.Reconcile(context.Background(), realmName, true)
	assert.Nil(t, err)

	// The shared installer client is neither created nor deleted: realms that have it keep it,
	// new realms never get it.
	reconcilerHelperMock.AssertNotCalled(t, "ReconcileClient", mock.Anything, mock.Anything, mock.MatchedBy(func(c realm_client.Client) bool {
		return c.GetClientID() == utils.RunaiInstallerClientId
	}))
	reconcilerHelperMock.AssertNotCalled(t, "DeleteClientIfExists", mock.Anything, mock.Anything, utils.RunaiInstallerClientId)
	iamMock.MockClientService.AssertNotCalled(t, "DeleteClient", mock.Anything, mock.Anything, mock.Anything)
}

func TestReconcileDisablesAdminCliClient(t *testing.T) {
	iamMock, tenantResolverMock, reconcilerHelperMock, testSubject := initClientReconcilerTest(t)
	clients := test_utils.GetBasicReconcilerClientWithTenantIdMapperArray()
	realmName := "test-realm"
	defaultIamMockSetup(iamMock, clients, realmName, true)
	defaultTenantResolverMockSetup(tenantResolverMock, TenantId)
	reconcilerHelperMock.On("ReconcileClient", context.Background(), mock.Anything, mock.Anything).Return(nil)
	reconcilerHelperMock.On("DeleteClientIfExists", context.Background(), realmName, utils.RUNAI_CLIENT_ID).Return(nil)
	reconcilerHelperMock.On("DeleteClientIfExists", context.Background(), realmName, utils.RUNAI_CLI_CLIENT_ID).Return(nil)
	reconcilerHelperMock.On("DisableClientIfExists", context.Background(), realmName, utils.KEYCLOAK_ADMIN_CLI_CLIENT_ID).Return(nil)
	reconcilerHelperMock.On("DisableClientIfExists", context.Background(), realmName, utils.KEYCLOAK_ACCOUNT_CLIENT_ID).Return(nil)
	reconcilerHelperMock.On("DisableClientIfExists", context.Background(), realmName, utils.KEYCLOAK_ACCOUNT_CONSOLE_ID).Return(nil)

	err := testSubject.Reconcile(context.Background(), realmName, true)
	assert.Nil(t, err)
	reconcilerHelperMock.AssertCalled(t, "DisableClientIfExists", context.Background(), realmName, utils.KEYCLOAK_ADMIN_CLI_CLIENT_ID)
}

func TestReconcileAdminCliDisableFailureDoesNotFailReconcile(t *testing.T) {
	iamMock, tenantResolverMock, reconcilerHelperMock, testSubject := initClientReconcilerTest(t)
	clients := test_utils.GetBasicReconcilerClientWithTenantIdMapperArray()
	realmName := "test-realm"
	defaultIamMockSetup(iamMock, clients, realmName, true)
	defaultTenantResolverMockSetup(tenantResolverMock, TenantId)
	reconcilerHelperMock.On("ReconcileClient", context.Background(), mock.Anything, mock.Anything).Return(nil)
	reconcilerHelperMock.On("DeleteClientIfExists", context.Background(), realmName, utils.RUNAI_CLIENT_ID).Return(nil)
	reconcilerHelperMock.On("DeleteClientIfExists", context.Background(), realmName, utils.RUNAI_CLI_CLIENT_ID).Return(nil)
	reconcilerHelperMock.On("DisableClientIfExists", context.Background(), realmName, utils.KEYCLOAK_ADMIN_CLI_CLIENT_ID).Return(errors.New("disable failed"))
	reconcilerHelperMock.On("DisableClientIfExists", context.Background(), realmName, utils.KEYCLOAK_ACCOUNT_CLIENT_ID).Return(nil)
	reconcilerHelperMock.On("DisableClientIfExists", context.Background(), realmName, utils.KEYCLOAK_ACCOUNT_CONSOLE_ID).Return(nil)

	err := testSubject.Reconcile(context.Background(), realmName, true)
	assert.Nil(t, err)
	reconcilerHelperMock.AssertCalled(t, "DisableClientIfExists", context.Background(), realmName, utils.KEYCLOAK_ACCOUNT_CLIENT_ID)
	reconcilerHelperMock.AssertCalled(t, "DisableClientIfExists", context.Background(), realmName, utils.KEYCLOAK_ACCOUNT_CONSOLE_ID)
}

func TestReconcileNeverDisablesAdminCliInMasterRealm(t *testing.T) {
	iamMock, tenantResolverMock, reconcilerHelperMock, testSubject := initClientReconcilerTest(t)
	clients := test_utils.GetBasicReconcilerClientWithTenantIdMapperArray()
	defaultIamMockSetup(iamMock, clients, utils.MASTER_REALM, true)
	defaultTenantResolverMockSetup(tenantResolverMock, TenantId)
	reconcilerHelperMock.On("ReconcileClient", context.Background(), mock.Anything, mock.Anything).Return(nil)
	reconcilerHelperMock.On("DeleteClientIfExists", context.Background(), utils.MASTER_REALM, utils.RUNAI_CLIENT_ID).Return(nil)
	reconcilerHelperMock.On("DeleteClientIfExists", context.Background(), utils.MASTER_REALM, utils.RUNAI_CLI_CLIENT_ID).Return(nil)

	err := testSubject.Reconcile(context.Background(), utils.MASTER_REALM, true)
	assert.Nil(t, err)
	reconcilerHelperMock.AssertNotCalled(t, "DisableClientIfExists", mock.Anything, mock.Anything, mock.Anything)
}
