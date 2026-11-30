/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package mocks

import (
	"context"
	"fmt"
	"net/http"
	"time"

	tmclient "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/client/generated"
)

type TenantsManagerClient struct{}

func (TenantsManagerClient) GetTenantByIdInternal(_ context.Context, tenantID int32) (*tmclient.Tenant, *http.Response, error) {
	now := time.Now().UTC()
	tenant := tmclient.NewTenant(
		tenantID,
		fmt.Sprintf("00000000-0000-0000-0000-%012d", tenantID),
		fmt.Sprintf("tenant-%d", tenantID),
		false,
		"Ready",
		now,
		now,
		"normal",
	)
	return tenant, &http.Response{StatusCode: http.StatusOK}, nil
}

func (TenantsManagerClient) GetTenantDomain(_ context.Context, tenantID int32) (string, *http.Response, error) {
	return fmt.Sprintf("tenant-%d.runai.local", tenantID), &http.Response{StatusCode: http.StatusOK}, nil
}
