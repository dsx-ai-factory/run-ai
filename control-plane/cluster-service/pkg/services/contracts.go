/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"time"

	authorization_api "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	ext_api "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/queryapi"
	"github.com/google/uuid"
)

type ClusterDao interface {
	GetClusterByIdAndTenantId(ctx context.Context, clusterId string, tenantId int32, verbosity ext_api.Verbosity) (*models.Cluster, *api.Error)
	GetClusterDomainById(ctx context.Context, clusterId string) (string, *api.Error)
	GetClusterCountGroupBySubdomain(ctx context.Context, tenantId int32, permittedScopes authorization_api.PermittedScopes) (*models.ClustersCountSubdomainStatus, *api.Error)
	GetClusters(
		ctx context.Context, tenantId int32, verbosity ext_api.Verbosity, permittedScopes authorization_api.PermittedScopes, tenantIdsFilter []string,
		includeRequestedForDelete bool, includeDeleted bool, offset int32, limit int32, filters []queryapi.Filter,
	) (*[]models.Cluster, *api.Error)
	CreateCluster(ctx context.Context, cluster *models.Cluster) (*models.Cluster, *api.Error)
	UpdateClusterName(ctx context.Context, cluster *models.Cluster) *api.Error
	UpdateClusterLiveness(ctx context.Context, clusterId string, tenantId int32, liveness time.Time) *api.Error
	UpdateClusterInfo(ctx context.Context, c *models.Cluster) *api.Error
	GetClusterVersions(ctx context.Context, tenantId int32, clusterIds []string) ([]string, *api.Error)
	GetClusterVersion(ctx context.Context, tenantId int32, clusterId uuid.UUID) (string, error)
}

type ClusterConfigDao interface {
	GetClusterConfigByClusterId(ctx context.Context, tenantId int32, clusterIdStr string) (*models.ClusterConfig, error)
	SetClusterConfigStatus(ctx context.Context, tenantId int32, clusterId string, clusterConfigStatus *models.ClusterConfigStatus) (*models.ClusterConfig, error)
	SetClusterUserConfig(ctx context.Context, tenantId int32, clusterId string, clusterUserConfig *models.ClusterUserConfigData) (*models.ClusterConfig, error)
}

type ClustersHistoriesDao interface {
	GetClustersHistoriesByIds(ctx context.Context, tenantId int32, ids []string) ([]*models.ClusterHistory, error)
}

type NetworkTopologyDao interface {
	SyncNetworkTopologies(ctx context.Context, tenantId int32, subjectId string, clusterUuid uuid.UUID, request api.NetworkTopologySyncRequest) *api.Error
	DeleteNetworkTopology(ctx context.Context, tenantId int32, clusterUuid uuid.UUID, networkTopologyId string) *api.Error
	CreateNetworkTopology(ctx context.Context, networkTopology models.NetworkTopology) (*models.NetworkTopology, *api.Error)
	GetNetworkTopologiesView(ctx context.Context, tenantId int32, permittedScopes *authorization_api.PermittedScopes, filterBy []queryapi.Filter) ([]models.NetworkTopologyView, *api.Error)
	GetNetworkTopologyById(ctx context.Context, tenantId int32, networkTopologyId string) (*models.NetworkTopology, *api.Error)
	GetNetworkTopologyViewById(ctx context.Context, tenantId int32, networkTopologyId string) (*models.NetworkTopologyView, *api.Error)
	CountNetworkTopologies(ctx context.Context, tenantId int32, permittedScopes authorization_api.PermittedScopes, filterBy []queryapi.Filter) (int64, *api.Error)
}

type NodeDao interface {
	UpsertNode(ctx context.Context, node *models.Node) (*dao.UpsertNodeResult, *api.Error)
	UpsertNodes(ctx context.Context, nodes *[]models.Node, clusterUuid string) ([]dao.UpsertNodeResult, *api.Error)
	GetNodeById(ctx context.Context, tenantId int32, nodeId string, permittedScopes authorization_api.PermittedScopes) (*models.Node, *api.Error)
	GetNodeInternal(ctx context.Context, tenantId int32, clusterId, nodeName string, selectFields []string) (*models.Node, *api.Error)
	GetNodes(
		ctx context.Context, tenantId int32, permittedScopes *authorization_api.PermittedScopes, filterBy []queryapi.Filter, sortBy string, sortOrder string, offset int32, limit int32, search string,
	) (*[]models.Node, *api.Error)
	CountNodesByClusterUuid(ctx context.Context, tenantId int32, clusterUuid string, permittedScopes authorization_api.PermittedScopes, filterBy []queryapi.Filter, search string) (int64, *api.Error)
	CountNodes(ctx context.Context, tenantId int32, permittedScopes *authorization_api.PermittedScopes, filterBy []queryapi.Filter, search string) (int64, *api.Error)
	DeleteNode(ctx context.Context, tenantId int32, clusterUuid, nodeName string) *api.Error
	DeleteUnreferencedNodes(ctx context.Context, nodes *[]models.Node, tenantId int32, clusterUuid, from, to string) *api.Error
	GetGpuNodesCount(
		ctx context.Context, tenantId int32, tenantIds []string, clusterId string, nodepoolName string, permittedScopes *authorization_api.PermittedScopes, groupBy [][]string, onlyReadyNodes bool,
	) (*[]models.TelemetryGroupValue, *api.Error)
	GetGpuCount(
		ctx context.Context, tenantId int32, tenantIds []string, clusterId string, nodepoolName string, permittedScopes *authorization_api.PermittedScopes, groupBy [][]string, onlyReadyNodes bool,
	) (*[]models.TelemetryGroupValue, *api.Error)
	GetNodepoolsGpuTypes(ctx context.Context, tenantId int32, permittedScopes authorization_api.PermittedScopes, keys []dao.NodepoolKey) (map[dao.NodepoolKey][]api.NodepoolGpuTypeDetails, *api.Error)
	GetNodeLabelKeys(ctx context.Context, tenantID int32, clusterID, searchText string, permittedScopes authorization_api.PermittedScopes, offset, limit int32) ([]string, *api.Error)
	GetNodeLabelValues(ctx context.Context, tenantID int32, clusterID, labelKey, searchText string, permittedScopes authorization_api.PermittedScopes, offset, limit int32) ([]string, *api.Error)
	ListClusterNodes(ctx context.Context, tenantID int32, clusterID string, poolIDs []string, labelKey, labelValue *string, offset, limit int32) ([]api.NodeSummary, *api.Error)
}

type NodeNumaDao interface {
	GetNumaNodes(ctx context.Context, tenantId int32, nodeId uuid.UUID) ([]models.NodeNuma, *api.Error)
	SyncNumaNodes(ctx context.Context, snapshots []dao.NodeNumaSnapshot, tenantId int32, clusterId uuid.UUID, deleteMissing bool, from string, to string) ([]string, []string, *api.Error)
}

type NodepoolDao interface {
	CreateNodepool(ctx context.Context, nodepool models.Nodepool) (models.Nodepool, error)
	UpdateNodepool(ctx context.Context, nodepool models.Nodepool) (models.Nodepool, error)
	SyncNodepools(ctx context.Context, nodepools []models.Nodepool, tenantId int32, clusterId string, deleteMissing bool) ([]string, []string, error)
	GetNodepoolById(ctx context.Context, tenantId int32, nodepoolId string) (models.Nodepool, error)
	GetNodepools(ctx context.Context, tenantId int32, permittedScopes authorization_api.PermittedScopes, offset int32, limit int32, sortOrder string, sortBy string, filterBy []queryapi.Filter) ([]models.Nodepool, error)
	GetNodepoolsWithFields(
		ctx context.Context, tenantId int32, selectFields []string, offset int32, limit int32, sortOrder string, sortBy string, filterBy []queryapi.Filter, permittedScopes authorization_api.PermittedScopes,
	) ([]models.Nodepool, error)
	GetNodepoolMinimalById(ctx context.Context, tenantId int32, selectFields []string, nodepoolId string, permittedScopes authorization_api.PermittedScopes) (models.Nodepool, error)
	GetNodepoolsForTenants(ctx context.Context, tenantIds []string, permittedScopes *authorization_api.PermittedScopes) ([]models.Nodepool, error)
	GetNodepoolsForCluster(ctx context.Context, tenantId string, clusterId string, permittedScopes *authorization_api.PermittedScopes) ([]models.Nodepool, error)
	CountNodepools(ctx context.Context, tenantId int32, permittedScopes authorization_api.PermittedScopes, filterBy []queryapi.Filter) (int64, error)
	DeleteNodepool(ctx context.Context, tenantId int32, subjectId string, nodepoolId string) error
	SetNodepoolPhase(ctx context.Context, tenantId int32, subjectId string, nodepoolId string, phase api.NodepoolPhase) error
	DeleteClusterNodepools(ctx context.Context, tenantId int32, subjectId string, clusterId string) error
	SetPoolWeights(ctx context.Context, tenantID, poolID int32, enabled bool) error
	UpdateSystemSettingsOnTenantNodepools(ctx context.Context, tenantId int32, settingsToSet map[string]bool) error
}
