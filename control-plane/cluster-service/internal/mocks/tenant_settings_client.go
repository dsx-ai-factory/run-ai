/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package mocks

import (
	"context"

	clients "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/clients/backend"
	metrics_api "github.com/dsx-ai-factory/run-ai/control-plane/metrics-service/pkg/client/generated"
)

type TenantSettingsClient struct{}

func NewTenantSettingsClient() clients.TenantSettingsClient { return TenantSettingsClient{} }

func (TenantSettingsClient) GetOPRSetting(_ context.Context) (bool, error) { return false, nil }

func (TenantSettingsClient) GetTenantMetricStore(_ context.Context, _ int32) (*metrics_api.MetricStore, error) {
	return &metrics_api.MetricStore{}, nil
}
