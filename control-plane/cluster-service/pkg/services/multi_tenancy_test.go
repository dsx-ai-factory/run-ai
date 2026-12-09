/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	runai_config "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	pubsub "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub"
	pubsubmocks "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub/mocks"

	authorization_utils "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/helpers"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services"
	cdmocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-delete/mocks"
	clusterinstall "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-installation/mocks"
	daomocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/mocks"

	authorization_api "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	bc_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/mocks/pkg/clients/backend"
	smocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/mocks/pkg/services"
	csc_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/mocks/pkg/services/cluster-state-calculator"
	ext_api "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/api"
	cluster_config "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/config"
	idm_client "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/client/mocks"
	org_unit_client "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/mocks"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/queryapi"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

var _ = Describe("ApiClustersService", Ordered, func() {
	type Mocks struct {
		clusterStateCalculator      *csc_mocks.ClusterStateCalculator
		tenantSettingsClient        *bc_mocks.TenantSettingsClient
		idmClient                   *idm_client.IIdm
		orgUnitClient               *org_unit_client.IOrgUnitClient
		pubsub                      *pubsubmocks.PubSuber
		clusterAccessControlCreator *smocks.ClusterAccessControlManager
		clusterDeleter              *cdmocks.ClusterDeleter
		clusterDao                  *daomocks.ClusterDao
		nodeDao                     *daomocks.NodeDao
	}

	const (
		tenantId      = 1
		otherTenantId = 2
		mgmtTenantId  = 3
	)

	var (
		mocks              *Mocks
		clustersApiService api.ClustersAPIServicer
		nodeService        api.NodesAPIServicer
		ctx                context.Context
		otherCtx           context.Context
		mgmtCtx            context.Context

		clusters []models.Cluster
	)

	cluster1Name := clusterNameGenerator.Generate("multi-tenancy")
	cluster2Name := clusterNameGenerator.Generate("multi-tenancy")
	BeforeAll(func() {
		runai_config.Set(&config.Service{PubsubInitialized: true})
		runai_config.Set(&cluster_config.AsyncClusterDelete{Enabled: true})

		tenantIdStr := strconv.Itoa(tenantId)
		ctx = context.WithValue(context.Background(), runaictx.CfTenantId, tenantIdStr)
		ctx = context.WithValue(ctx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{
			Tenants: []string{tenantIdStr},
		})
		ctx = addAuditToCtx(ctx)

		otherTenantIdStr := strconv.Itoa(otherTenantId)
		otherCtx = context.WithValue(context.Background(), runaictx.CfTenantId, otherTenantIdStr)
		otherCtx = context.WithValue(otherCtx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{
			Tenants: []string{tenantIdStr, otherTenantIdStr},
		})
		otherCtx = addAuditToCtx(otherCtx)

		mgmtTenantIdStr := strconv.Itoa(mgmtTenantId)
		mgmtCtx = context.WithValue(context.Background(), runaictx.CfTenantId, mgmtTenantIdStr)
		mgmtCtx = context.WithValue(mgmtCtx, runaictx.CfIsManagementTenant, "true")
		mgmtCtx = context.WithValue(mgmtCtx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{
			Tenants: []string{tenantIdStr, mgmtTenantIdStr},
		})
		mgmtCtx = addAuditToCtx(mgmtCtx)

		clusters = []models.Cluster{
			{ID: uuid.New(), Name: cluster1Name, Domain: "cluster-1", TenantId: tenantId},
			{ID: uuid.New(), Name: cluster2Name, Domain: "cluster-2", TenantId: otherTenantId},
		}
	})

	BeforeEach(func() {
		mocks = &Mocks{
			clusterStateCalculator:      &csc_mocks.ClusterStateCalculator{},
			tenantSettingsClient:        &bc_mocks.TenantSettingsClient{},
			idmClient:                   &idm_client.IIdm{},
			orgUnitClient:               &org_unit_client.IOrgUnitClient{},
			pubsub:                      &pubsubmocks.PubSuber{},
			clusterAccessControlCreator: &smocks.ClusterAccessControlManager{},
			clusterDeleter:              cdmocks.NewClusterDeleter(GinkgoT()),
			clusterDao:                  daomocks.NewClusterDao(GinkgoT()),
			nodeDao:                     daomocks.NewNodeDao(GinkgoT()),
		}
		pubsub.SetMock(mocks.pubsub)
		mocks.pubsub.On("Publish", mock.Anything, mock.Anything).Return(nil)
		mocks.clusterStateCalculator.On("CalculateState", mock.Anything).Return("")

		nodepoolDao := daomocks.NewNodepoolDao(GinkgoT())
		networkTopologyDao := daomocks.NewNetworkTopologyDao(GinkgoT())
		nodeNumaDao := daomocks.NewNodeNumaDao(GinkgoT())
		clusterInstall := clusterinstall.NewClusterInstallService(GinkgoT())
		nodepoolService := services.NewNodePoolsApiService(mocks.tenantSettingsClient, mocks.orgUnitClient, nil, mocks.clusterDao, nodepoolDao, mocks.nodeDao, networkTopologyDao)

		clustersApiService = services.NewClustersApiService(mocks.clusterStateCalculator, mocks.idmClient, mocks.clusterDeleter, clusterInstall, nil, nodepoolService, mocks.orgUnitClient,
			mocks.clusterAccessControlCreator, mocks.clusterDao)
		nodeService = services.NewNodeService(mocks.tenantSettingsClient, nil, mocks.clusterDao, mocks.nodeDao, nodeNumaDao)
	})

	expectGetClusters := func(callerTenantId int32, permittedScopes authorization_api.PermittedScopes, tenantIdsFilter []string, result []models.Cluster) {
		mocks.clusterDao.On("GetClusters", mock.Anything, callerTenantId, ext_api.VerbosityFull, permittedScopes, tenantIdsFilter, false, false, int32(0), int32(0), []queryapi.Filter{}).
			Return(&result, nil).Once()
	}

	expectGetCluster := func(clusterId string, lookupTenantId int32, cluster *models.Cluster) {
		call := mocks.clusterDao.On("GetClusterByIdAndTenantId", mock.Anything, clusterId, lookupTenantId, ext_api.VerbosityFull).Once()
		if cluster == nil {
			call.Return(nil, api.NewError(http.StatusNotFound, "cluster not found", nil))
			return
		}
		call.Return(cluster, nil)
	}

	Describe("Clusters", func() {
		It("Should return correct cluster based on authentication and authorization", func() {
			expectGetClusters(mgmtTenantId, authorization_api.PermittedScopes{Tenants: []string{"1", "3"}}, []string{}, []models.Cluster{clusters[0]})
			expectGetClusters(otherTenantId, authorization_api.PermittedScopes{Tenants: []string{"1", "2"}}, []string{}, []models.Cluster{clusters[1]})

			resp, err := clustersApiService.GetClusters(mgmtCtx, "full", []string{}, false)
			Expect(err).ShouldNot(HaveOccurred())
			Expect(resp.Code).To(Equal(200))
			Expect(resp.Body).To(HaveLen(1))

			displayedClusters, ok := resp.Body.([]api.DisplayedCluster)
			Expect(ok).To(BeTrue())
			Expect(displayedClusters[0].Name).To(Equal(cluster1Name))
			Expect(*displayedClusters[0].Domain).To(Equal("cluster-1"))

			resp, err = clustersApiService.GetClusters(otherCtx, "full", []string{}, false)
			Expect(err).ShouldNot(HaveOccurred())
			Expect(resp.Code).To(Equal(200))
			Expect(resp.Body).To(HaveLen(1))

			displayedClusters, ok = resp.Body.([]api.DisplayedCluster)
			Expect(ok).To(BeTrue())
			Expect(displayedClusters[0].Name).To(Equal(cluster2Name))
			Expect(*displayedClusters[0].Domain).To(Equal("cluster-2"))
		})
		It("Filter by tenant id", func() {
			mgmtScopes := authorization_api.PermittedScopes{Tenants: []string{"1", "3"}}
			expectGetClusters(mgmtTenantId, mgmtScopes, []string{strconv.Itoa(tenantId)}, []models.Cluster{clusters[0]})
			expectGetClusters(mgmtTenantId, mgmtScopes, []string{strconv.Itoa(mgmtTenantId)}, []models.Cluster{})

			resp, err := clustersApiService.GetClusters(mgmtCtx, "full", []string{strconv.Itoa(tenantId)}, false)
			Expect(err).ShouldNot(HaveOccurred())
			Expect(resp.Code).To(Equal(200))
			Expect(resp.Body).To(HaveLen(1))

			displayedClusters, ok := resp.Body.([]api.DisplayedCluster)
			Expect(ok).To(BeTrue())
			Expect(displayedClusters[0].Name).To(Equal(cluster1Name))
			Expect(*displayedClusters[0].Domain).To(Equal("cluster-1"))

			resp, err = clustersApiService.GetClusters(mgmtCtx, "full", []string{strconv.Itoa(mgmtTenantId)}, false)
			Expect(err).ShouldNot(HaveOccurred())
			Expect(resp.Code).To(Equal(200))
			Expect(resp.Body).To(HaveLen(0))
		})
		It("Tenant cannot delete cluster of another tenant but can delete their own", func() {
			newCluster := &models.Cluster{ID: uuid.New(), Name: clusterNameGenerator.Generate("tenant-1"), Domain: "cluster-tenant-1", TenantId: tenantId}
			expectGetCluster(newCluster.ID.String(), otherTenantId, nil)
			expectGetCluster(newCluster.ID.String(), tenantId, newCluster)
			mocks.clusterDeleter.On("AttemptToGracefullyDeleteCluster", mock.Anything, newCluster).Return(nil).Once()

			resp, err := clustersApiService.DeleteCluster(otherCtx, newCluster.ID.String(), true)
			Expect(err).ShouldNot(HaveOccurred())
			Expect(resp.Code).To(Equal(http.StatusNotFound))

			resp, err = clustersApiService.DeleteCluster(ctx, newCluster.ID.String(), false)
			Expect(err).ShouldNot(HaveOccurred())
			Expect(resp.Code).To(Equal(http.StatusAccepted))
		})
		It("Management tenant can delete cluster in its permitted scope", func() {
			newCluster := &models.Cluster{ID: uuid.New(), Name: clusterNameGenerator.Generate("tenant-1"), Domain: "cluster-tenant-1", TenantId: tenantId}
			expectGetCluster(newCluster.ID.String(), mgmtTenantId, newCluster)
			expectGetCluster(newCluster.ID.String(), tenantId, newCluster)
			mocks.clusterDeleter.On("AttemptToGracefullyDeleteCluster", mock.Anything, newCluster).Return(nil).Once()

			resp, err := clustersApiService.DeleteCluster(mgmtCtx, newCluster.ID.String(), false)
			Expect(err).ShouldNot(HaveOccurred())
			Expect(resp.Code).To(Equal(http.StatusAccepted))
		})
		It("Management tenant cannot delete cluster outside its permitted scope", func() {
			newCluster := &models.Cluster{ID: uuid.New(), Name: clusterNameGenerator.Generate("tenant-2"), Domain: "cluster-tenant-2", TenantId: otherTenantId}
			expectGetCluster(newCluster.ID.String(), mgmtTenantId, newCluster)
			expectGetCluster(newCluster.ID.String(), otherTenantId, newCluster)
			mocks.clusterDeleter.On("ForceDeleteCluster", mock.Anything, newCluster).Return(nil).Once()

			resp, err := clustersApiService.DeleteCluster(mgmtCtx, newCluster.ID.String(), true)
			Expect(err).ShouldNot(HaveOccurred())
			Expect(resp.Code).To(Equal(http.StatusForbidden))

			resp, err = clustersApiService.DeleteCluster(otherCtx, newCluster.ID.String(), true)
			Expect(err).ShouldNot(HaveOccurred())
			Expect(resp.Code).To(Equal(http.StatusAccepted))
		})
	})
	Describe("Nodes", func() {
		It("Should return correct nodes based on authentication and authorization", func() {
			byCluster := func(clusterId string) interface{} {
				return mock.MatchedBy(func(filters []queryapi.Filter) bool {
					return len(filters) == 1 && slices.Contains(filters[0].Values, clusterId)
				})
			}
			mgmtScopes := &authorization_api.PermittedScopes{Tenants: []string{"1", "3"}}
			otherScopes := &authorization_api.PermittedScopes{Tenants: []string{"1", "2"}}
			node1 := []models.Node{{Name: "node-1", ClusterUuid: clusters[0].ID.String(), TenantId: tenantId}}
			node2 := []models.Node{{Name: "node-2", ClusterUuid: clusters[1].ID.String(), TenantId: otherTenantId}}
			mocks.nodeDao.On("GetNodes", mock.Anything, int32(mgmtTenantId), mgmtScopes, byCluster(clusters[0].ID.String()), mock.Anything, "", int32(0), int32(0), "").
				Return(&node1, nil).Once()
			mocks.nodeDao.On("GetNodes", mock.Anything, int32(otherTenantId), otherScopes, byCluster(clusters[0].ID.String()), mock.Anything, "", int32(0), int32(0), "").
				Return(&[]models.Node{}, nil).Twice()
			mocks.nodeDao.On("GetNodes", mock.Anything, int32(otherTenantId), otherScopes, byCluster(clusters[1].ID.String()), mock.Anything, "", int32(0), int32(0), "").
				Return(&node2, nil).Once()

			resp, err := nodeService.GetTenantNodes(mgmtCtx, []string{fmt.Sprintf("clusterUuid==%s", clusters[0].ID)}, "", "", 0, 0, "")
			Expect(err).ShouldNot(HaveOccurred())
			Expect(resp.Code).To(Equal(200))
			nodes, ok := resp.Body.(api.Nodes)
			Expect(ok).To(BeTrue())

			Expect(nodes.Nodes).To(HaveLen(1))
			resp, err = nodeService.GetTenantNodes(otherCtx, []string{fmt.Sprintf("clusterUuid==%s", clusters[0].ID)}, "", "", 0, 0, "")
			Expect(err).ShouldNot(HaveOccurred())
			Expect(resp.Code).To(Equal(200))
			nodes, ok = resp.Body.(api.Nodes)
			Expect(ok).To(BeTrue())
			Expect(nodes.Nodes).To(HaveLen(0))

			resp, err = nodeService.GetTenantNodes(otherCtx, []string{fmt.Sprintf("clusterUuid==%s", clusters[1].ID)}, "", "", 0, 0, "")
			Expect(err).ShouldNot(HaveOccurred())
			Expect(resp.Code).To(Equal(200))
			nodes, ok = resp.Body.(api.Nodes)
			Expect(ok).To(BeTrue())
			Expect(nodes.Nodes).To(HaveLen(1))

			resp, err = nodeService.GetTenantNodes(otherCtx, []string{fmt.Sprintf("clusterUuid==%s", clusters[0].ID)}, "", "", 0, 0, "")
			Expect(err).ShouldNot(HaveOccurred())
			Expect(resp.Code).To(Equal(200))
			nodes, ok = resp.Body.(api.Nodes)
			Expect(ok).To(BeTrue())
			Expect(nodes.Nodes).To(HaveLen(0))
		})
	})
})
