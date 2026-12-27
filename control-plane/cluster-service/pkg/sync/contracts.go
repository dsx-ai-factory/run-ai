/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package sync

import (
	"context"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
)

type NodepoolsClient interface {
	ClusterNotification(ctx context.Context, clusterNotification api.ClusterNotification) (api.ImplResponse, error)
}

type ClusterDao interface {
	GetTenantsWithConnectedClusters(ctx context.Context) ([]string, error)
	GetClustersWithoutDefaultNodepool(ctx context.Context, tenantIds []string) ([]models.Cluster, error)
}
