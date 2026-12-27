/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package provider

import (
	"context"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	ext_api "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
)

type ClusterGetter interface {
	GetClusterByIdAndTenantId(ctx context.Context, clusterId string, tenantId int32, verbosity ext_api.Verbosity) (*models.Cluster, *api.Error)
}
