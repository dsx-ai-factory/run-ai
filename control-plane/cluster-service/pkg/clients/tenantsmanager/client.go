/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tenantsmanager

import (
	"context"
	"net/http"

	tmclient "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/client/generated"
)

type Client interface {
	GetTenantByIdInternal(ctx context.Context, tenantID int32) (*tmclient.Tenant, *http.Response, error)
	GetTenantDomain(ctx context.Context, tenantID int32) (string, *http.Response, error)
}

type apiClient struct {
	api *tmclient.APIClient
}

func NewWithAPIClient(api *tmclient.APIClient) Client {
	return &apiClient{api: api}
}

func New(url string) Client {
	return NewWithAPIClient(tmclient.NewAPIClient(&tmclient.Configuration{
		Servers: tmclient.ServerConfigurations{{URL: url}},
	}))
}

func (c *apiClient) GetTenantByIdInternal(ctx context.Context, tenantID int32) (*tmclient.Tenant, *http.Response, error) {
	req := c.api.TenantsAPI.GetTenantByIdInternal(ctx, tenantID)
	return c.api.TenantsAPI.GetTenantByIdInternalExecute(req)
}

func (c *apiClient) GetTenantDomain(ctx context.Context, tenantID int32) (string, *http.Response, error) {
	req := c.api.InternalAPI.GetTenantDomain(ctx, tenantID)
	return c.api.InternalAPI.GetTenantDomainExecute(req)
}
