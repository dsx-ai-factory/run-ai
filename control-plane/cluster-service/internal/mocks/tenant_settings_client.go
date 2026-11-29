/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package mocks

import (
	"context"

	metrics_api "github.com/dsx-ai-factory/run-ai/control-plane/metrics-service/pkg/client/generated"
)

// TenantSettingsClient stands in for the backend settings and metrics-service
// lookups. Tenants have no metric store configured, so the cluster control plane
// config carries no remote write.
type TenantSettingsClient struct{}

func (TenantSettingsClient) GetOPRSetting(_ context.Context) (bool, error) { return false, nil }

func (TenantSettingsClient) GetTenantMetricStore(_ context.Context, _ int32) (*metrics_api.MetricStore, error) {
	return &metrics_api.MetricStore{}, nil
}
