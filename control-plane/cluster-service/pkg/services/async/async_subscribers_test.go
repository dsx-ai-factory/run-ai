/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package async

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"testing"

	"github.com/stretchr/testify/mock"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	extapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	clusterdelete "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-delete"
	clusterdeletemocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-delete/mocks"
	events "github.com/dsx-ai-factory/run-ai/runai-application-packages/async-events"
	runai_config "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	pubsub "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub"
	pubsubmocks "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub/mocks"
	uuid2 "github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	authorization_client "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	authorizationclient "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	authorizationapi "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	authorizationUtils "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/helpers"
	orgunitclient "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/mocks"
)

const (
	tenantId = 1
)

type AsyncMocks struct {
	orgUnitClient       *orgunitclient.IOrgUnitClient
	authorizationClient authorizationclient.IAuthorizationClient
	pubsub              *pubsubmocks.PubSuber
	clusterDao          *clusterdeletemocks.ClusterDao
	clusterConfigDao    *clusterdeletemocks.ClusterConfigDao
	nodeDao             *clusterdeletemocks.NodeDao
	nodepoolDao         *clusterdeletemocks.NodepoolDao
}

func initSubscriber() (*ClusterDeleteSubscriber, *TenantDeleteSubscriber, *AsyncMocks) {
	mocks := &AsyncMocks{
		authorizationClient: authorizationclient.NewAuthorizationClient(),
		orgUnitClient:       &orgunitclient.IOrgUnitClient{},
		pubsub:              &pubsubmocks.PubSuber{},
		clusterDao:          clusterdeletemocks.NewClusterDao(GinkgoT()),
		clusterConfigDao:    clusterdeletemocks.NewClusterConfigDao(GinkgoT()),
		nodeDao:             clusterdeletemocks.NewNodeDao(GinkgoT()),
		nodepoolDao:         clusterdeletemocks.NewNodepoolDao(GinkgoT()),
	}
	pubsub.SetMock(mocks.pubsub)

	serviceConfig := runai_config.Get[*config.Service]()
	serviceConfig.PubsubInitialized = true
	runai_config.Set(serviceConfig)
	deleter := clusterdelete.NewClusterDeleter(mocks.authorizationClient, mocks.orgUnitClient, nil,
		mocks.clusterDao, mocks.clusterConfigDao, mocks.nodeDao, mocks.nodepoolDao)
	return NewClusterDeleteSubscriber(deleter), NewTenantDeleteSubscriber(deleter), mocks
}

func expectTenantHardDelete(mocks *AsyncMocks, tenantId int32) {
	mocks.clusterDao.On("HardDeleteAllTenantClusters", mock.Anything, tenantId).Return(nil).Once()
	mocks.nodeDao.On("HardDeleteAllTenantNodes", mock.Anything, tenantId).Return(nil).Once()
}

func TestAsync(t *testing.T) {
	RegisterFailHandler(Fail)
	defer runai_config.FlushAll()
	// Register config types needed for tests
	_ = runai_config.Register[*config.Service]()

	_ = runai_config.Register[*authorization_client.Config]()

	RunSpecs(t, "Cluster cleaner Suite")
}

var _ = Describe("Subscribers", func() {
	var (
		ctx                     context.Context
		clusterDeleteSubscriber *ClusterDeleteSubscriber
		tenantsSubscriber       *TenantDeleteSubscriber
		pubSubMock              *AsyncMocks
	)
	BeforeEach(func() {
		tenantIdStr := strconv.Itoa(tenantId)
		ctx = context.WithValue(context.Background(), runaictx.CfTenantId, tenantIdStr)
		ctx = context.WithValue(ctx, authorizationUtils.PermittedScopesKey, &authorizationapi.PermittedScopes{
			Tenants: []string{tenantIdStr},
		})
		clusterDeleteSubscriber, tenantsSubscriber, pubSubMock = initSubscriber()
		pubSubMock.pubsub.On("Publish", mock.Anything, mock.Anything).Return(nil)
		pubSubMock.pubsub.On("SubscribeAsync", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
		serviceConfig := runai_config.Get[*config.Service]()
		serviceConfig.PubsubInitialized = true
		runai_config.Set(serviceConfig)
	})
	Describe("ClusterCallBack test", func() {
		It("happy flow", func() {
			cluster1 := &models.Cluster{
				ID:       uuid2.New(),
				Name:     "clusterForceNewVer",
				Domain:   "cluster-11",
				Version:  "2.22",
				TenantId: tenantId,
			}
			clusterId := cluster1.ID.String()
			pubSubMock.clusterDao.On("GetClusterByIdAndTenantId", mock.Anything, clusterId, int32(tenantId), extapi.VerbosityMetadata).Return(cluster1, nil).Once()
			pubSubMock.clusterDao.On("DeleteCluster", mock.Anything, clusterId, int32(tenantId)).Return(nil).Once()
			pubSubMock.nodepoolDao.On("DeleteClusterNodepools", mock.Anything, int32(tenantId), "", clusterId).Return(nil).Once()
			pubSubMock.clusterConfigDao.On("DeleteClusterConfig", mock.Anything, int32(tenantId), clusterId).Return(nil).Once()
			pubSubMock.nodeDao.On("DeleteClusterNodes", mock.Anything, int32(tenantId), clusterId).Return(nil).Once()

			msg := events.NewClusterDelete(clusterId)
			err := clusterDeleteSubscriber.clusterDeleteSubscribeHandler(ctx, msg)
			Expect(err).Should(BeNil())
		})
		It("Delete callback cluster doesn't exist", func() {
			uuid, _ := uuid2.NewUUID()
			notFoundErr := api.NewError(http.StatusNotFound, "cluster not found", nil)
			pubSubMock.clusterDao.On("GetClusterByIdAndTenantId", mock.Anything, uuid.String(), int32(tenantId), extapi.VerbosityMetadata).Return(nil, notFoundErr).Once()

			msg := events.NewClusterDelete(uuid.String())
			err := clusterDeleteSubscriber.clusterDeleteSubscribeHandler(ctx, msg)
			Expect(err).Should(BeNil())
		})
	})
	Describe("TenantsDeleteCallBack test", func() {
		Context("Happy Path Scenarios", func() {
			It("should successfully delete all tenant clusters and nodes", func() {
				expectTenantHardDelete(pubSubMock, tenantId)

				// Trigger tenant deletion
				msg := events.NewTenantDelete(strconv.Itoa(tenantId))
				err := tenantsSubscriber.TenantDeleteSubscribeHandler(ctx, msg)
				Expect(err).Should(BeNil())
			})

			It("should handle tenant with no clusters or nodes", func() {
				emptyTenantId := 999
				tenantIdStr := strconv.Itoa(emptyTenantId)
				ctx := context.WithValue(context.Background(), runaictx.CfTenantId, tenantIdStr)
				ctx = context.WithValue(ctx, authorizationUtils.PermittedScopesKey, &authorizationapi.PermittedScopes{
					Tenants: []string{tenantIdStr},
				})
				expectTenantHardDelete(pubSubMock, int32(emptyTenantId))

				// Trigger tenant deletion
				msg := events.NewTenantDelete(strconv.Itoa(emptyTenantId))
				err := tenantsSubscriber.TenantDeleteSubscribeHandler(ctx, msg)
				Expect(err).Should(BeNil())
			})
		})

		Context("Error Scenarios", func() {
			It("should handle invalid tenant ID format", func() {
				msg := events.NewTenantDelete("invalid-tenant-id")
				err := tenantsSubscriber.TenantDeleteSubscribeHandler(ctx, msg)
				Expect(err).ShouldNot(BeNil())
				Expect(err.Error()).Should(ContainSubstring("failed to convert tenant id to int"))
			})

			It("should handle empty tenant ID", func() {
				msg := events.NewTenantDelete("")
				err := tenantsSubscriber.TenantDeleteSubscribeHandler(ctx, msg)
				Expect(err).ShouldNot(BeNil())
				Expect(err.Error()).Should(ContainSubstring("failed to convert tenant id to int"))
			})

			It("should handle non-numeric tenant ID", func() {
				msg := events.NewTenantDelete("abc123")
				err := tenantsSubscriber.TenantDeleteSubscribeHandler(ctx, msg)
				Expect(err).ShouldNot(BeNil())
				Expect(err.Error()).Should(ContainSubstring("failed to convert tenant id to int"))
			})

			It("should still delete nodes when deleting clusters fails", func() {
				clustersErr := errors.New("failed to delete clusters")
				pubSubMock.clusterDao.On("HardDeleteAllTenantClusters", mock.Anything, int32(tenantId)).Return(clustersErr).Once()
				pubSubMock.nodeDao.On("HardDeleteAllTenantNodes", mock.Anything, int32(tenantId)).Return(nil).Once()

				msg := events.NewTenantDelete(strconv.Itoa(tenantId))
				err := tenantsSubscriber.TenantDeleteSubscribeHandler(ctx, msg)
				Expect(err).Should(MatchError(clustersErr))
			})

			It("should return both errors when deleting clusters and nodes fails", func() {
				clustersErr := errors.New("failed to delete clusters")
				nodesErr := errors.New("failed to delete nodes")
				pubSubMock.clusterDao.On("HardDeleteAllTenantClusters", mock.Anything, int32(tenantId)).Return(clustersErr).Once()
				pubSubMock.nodeDao.On("HardDeleteAllTenantNodes", mock.Anything, int32(tenantId)).Return(nodesErr).Once()

				msg := events.NewTenantDelete(strconv.Itoa(tenantId))
				err := tenantsSubscriber.TenantDeleteSubscribeHandler(ctx, msg)
				Expect(err).Should(MatchError(clustersErr))
				Expect(err).Should(MatchError(nodesErr))
			})
		})

		Context("Data Integrity", func() {
			It("should not affect other tenants' data", func() {
				otherTenantId := 456
				expectTenantHardDelete(pubSubMock, tenantId)

				// Trigger deletion for test tenant
				msg := events.NewTenantDelete(strconv.Itoa(tenantId))
				err := tenantsSubscriber.TenantDeleteSubscribeHandler(ctx, msg)
				Expect(err).Should(BeNil())

				pubSubMock.clusterDao.AssertNotCalled(GinkgoT(), "HardDeleteAllTenantClusters", mock.Anything, int32(otherTenantId))
				pubSubMock.nodeDao.AssertNotCalled(GinkgoT(), "HardDeleteAllTenantNodes", mock.Anything, int32(otherTenantId))
			})

			It("should delete only targeted tenant and preserve other tenant with multiple resources", func() {
				tenant1Id := 100
				tenant2Id := 200
				expectTenantHardDelete(pubSubMock, int32(tenant1Id))

				// Delete only tenant 1
				msg := events.NewTenantDelete(strconv.Itoa(tenant1Id))
				err := tenantsSubscriber.TenantDeleteSubscribeHandler(ctx, msg)
				Expect(err).Should(BeNil())

				pubSubMock.clusterDao.AssertNotCalled(GinkgoT(), "HardDeleteAllTenantClusters", mock.Anything, int32(tenant2Id))
				pubSubMock.nodeDao.AssertNotCalled(GinkgoT(), "HardDeleteAllTenantNodes", mock.Anything, int32(tenant2Id))
			})
		})

		Describe("SubscribeTenantDelete", func() {
			It("should successfully subscribe to tenant delete events", func() {
				// Set up mock for SubscribeAsync method - use mock.Anything for all parameters
				pubSubMock.pubsub.On("SubscribeAsync", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)

				errChan := tenantsSubscriber.SubscribeTenantDelete()
				Expect(errChan).ShouldNot(BeNil())
			})
		})
	})
})
