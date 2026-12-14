/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package cluster_delete

import (
	"context"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	extapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
)

type ClusterDao interface {
	GetClusterByIdAndTenantId(ctx context.Context, clusterId string, tenantId int32, verbosity extapi.Verbosity) (*models.Cluster, *api.Error)
	DeleteCluster(ctx context.Context, clusterId string, tenantId int32) *api.Error
	HardDeleteAllTenantClusters(ctx context.Context, tenantId int32) error
	UpdateClusterDeleteRequestTimestamp(ctx context.Context, clusterId string, tenantId int32, deleteRequestTimestamp time.Time) *api.Error
}

type ClusterConfigDao interface {
	DeleteClusterConfig(ctx context.Context, tenantId int32, clusterId string) error
}

type NodeDao interface {
	HardDeleteAllTenantNodes(ctx context.Context, tenantId int32) error
	DeleteClusterNodes(ctx context.Context, tenantId int32, clusterUuid string) error
}

type NodepoolDao interface {
	DeleteClusterNodepools(ctx context.Context, tenantId int32, subjectId string, clusterId string) error
}
