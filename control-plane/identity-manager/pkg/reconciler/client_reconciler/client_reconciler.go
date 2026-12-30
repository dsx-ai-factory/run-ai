/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package client_reconciler

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/internal/iam"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/business"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/config"
	realm_client "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/realm/client"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"

	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/utils"

	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/reconciler"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
)

var obsoleteClientIDs = []string{utils.KEYCLOAK_ADMIN_CLI_CLIENT_ID}

var blockedClientIDs = []string{utils.KEYCLOAK_ACCOUNT_CLIENT_ID, utils.KEYCLOAK_ACCOUNT_CONSOLE_ID}

type ClientsReconcilerConfig struct {
	hostTemplate string
	appHost      string
}

type ClientsReconciler struct {
	iamServices            iam.IamServiceContainer
	config                 ClientsReconcilerConfig
	tenantResolver         reconciler.TenantResolver
	clientReconcilerHelper ClientReconcilerHelperInterface
}

func NewClientsReconciler(ctx context.Context, iamServices *iam.IamServiceContainer, tenantRealm *config.TenantRealm, realmDal business.RealmDal) reconciler.Reconciler {
	logging.WithCtx(runaictx.LoggerHook(ctx)).Debugf("Init Clients Reconciler")
	tenantResolver := reconciler.NewRealmTenantResolver(ctx, realmDal)
	clientReconcilerHelper := NewClientReconcilerHelper(ctx, *iamServices, tenantResolver)

	cr := ClientsReconciler{
		iamServices:            *iamServices,
		tenantResolver:         tenantResolver,
		clientReconcilerHelper: clientReconcilerHelper,
		config: ClientsReconcilerConfig{
			hostTemplate: tenantRealm.TenantDomainTemplate,
			appHost:      tenantRealm.AppHost,
		},
	}
	return &cr
}

func (cr *ClientsReconciler) Reconcile(ctx context.Context, realm string, force bool) error {
	start := time.Now()
	defer reconciler.LogReconcileDuration(ctx, start, realm, "ClientsReconciler")
	logging.WithCtx(runaictx.LoggerHook(ctx)).Infof("Reconciling clients for realm %s", realm)

	tenantId := cr.tenantResolver.GetRealmTenantId(ctx, realm)
	if tenantId == "" {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to get tenant id for realm %s", realm)
		return fmt.Errorf("failed to get tenant id for realm %s", realm)
	}
	err := cr.reconcileDefaultClients(ctx, realm, tenantId)
	if err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to reconcile default clients for realm %s: %v", realm, err)
		return err
	}

	// Disabling clients is a hardening step: a failure must not block the rest of the realm reconcile.
	if err := cr.disableClients(ctx, realm); err != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Warnf("Failed to disable clients for realm %s: %v", realm, err)
	}

	return nil
}

func (cr *ClientsReconciler) reconcileDefaultClients(ctx context.Context, realm string, tenantId string) error {
	// The shared tenant-wide installer client (utils.RunaiInstallerClientId) is intentionally not created
	// here anymore: installers authenticate with per-cluster clients. Realms that already have it keep it.
	clients := []realm_client.Client{
		realm_client.NewAdminUiClient(realm, tenantId, cr.config.appHost, cr.config.hostTemplate),
		realm_client.NewCLIClient(realm, tenantId, cr.config.appHost, cr.config.hostTemplate),
		realm_client.NewTokenExchangeClient(realm, tenantId, cr.config.appHost, cr.config.hostTemplate),
		realm_client.NewMcpClient(realm, tenantId),
	}

	for _, client := range clients {
		if err := cr.clientReconcilerHelper.ReconcileClient(ctx, realm, client); err != nil {
			logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to reconcile default client %s in realm %s: %v", client.GetClientID(), realm, err)
			return err
		}
	}

	for _, deprecatedClientID := range []string{utils.RUNAI_CLIENT_ID, utils.RUNAI_CLI_CLIENT_ID} {
		if err := cr.clientReconcilerHelper.DeleteClientIfExists(ctx, realm, deprecatedClientID); err != nil {
			logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("Failed to delete deprecated client %s in realm %s: %v", deprecatedClientID, realm, err)
			return err
		}
	}
	return nil
}

// disableClients disables Keycloak default clients that Run:ai does not use in tenant realms:
// admin-cli, and the account clients that serve the account console and its REST API, through
// which a user could otherwise edit their own profile attributes. Keycloak rejects deleting them
// with a 400, so they are disabled instead, on every reconcile. They are never touched in the
// master realm, where the identity-manager admin login still uses admin-cli. Every client is
// attempted even if an earlier one fails.
func (cr *ClientsReconciler) disableClients(ctx context.Context, realm string) error {
	if realm == utils.MASTER_REALM {
		return nil
	}
	var failures []error
	for _, clientID := range slices.Concat(obsoleteClientIDs, blockedClientIDs) {
		if err := cr.clientReconcilerHelper.DisableClientIfExists(ctx, realm, clientID); err != nil {
			failures = append(failures, fmt.Errorf("failed to disable client %s in realm %s: %w", clientID, realm, err))
		}
	}
	return errors.Join(failures...)
}
