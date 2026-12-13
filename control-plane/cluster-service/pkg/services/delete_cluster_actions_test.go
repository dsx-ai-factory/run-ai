/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_test

import (
	"context"
	"strconv"
	"time"

	runai_config "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/google/uuid"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/config"
	cluster_delete "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-delete"
	clusterdeletemocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-delete/mocks"

	authorizationUtils "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/helpers"

	authorizationclient "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	authorizationapi "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	extapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	orgunitclient "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/mocks"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	pubsub "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub"
	pubsubmocks "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub/mocks"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

const deleteClusterTenantId = 1

type DeleteClusterMocks struct {
	orgUnitClient       *orgunitclient.IOrgUnitClient
	authorizationClient authorizationclient.IAuthorizationClient
	pubsub              *pubsubmocks.PubSuber
	clusterDao          *clusterdeletemocks.ClusterDao
	clusterConfigDao    *clusterdeletemocks.ClusterConfigDao
	nodeDao             *clusterdeletemocks.NodeDao
	nodepoolDao         *clusterdeletemocks.NodepoolDao
}

func initService() (cluster_delete.ClusterDeleter, *DeleteClusterMocks) {
	mocks := &DeleteClusterMocks{
		authorizationClient: authorizationclient.NewAuthorizationClient(),
		orgUnitClient:       &orgunitclient.IOrgUnitClient{},
		pubsub:              &pubsubmocks.PubSuber{},
		clusterDao:          clusterdeletemocks.NewClusterDao(GinkgoT()),
		clusterConfigDao:    clusterdeletemocks.NewClusterConfigDao(GinkgoT()),
		nodeDao:             clusterdeletemocks.NewNodeDao(GinkgoT()),
		nodepoolDao:         clusterdeletemocks.NewNodepoolDao(GinkgoT()),
	}
	pubsub.SetMock(mocks.pubsub)
	clusterDeleter := cluster_delete.NewClusterDeleter(mocks.authorizationClient, mocks.orgUnitClient, nil,
		mocks.clusterDao, mocks.clusterConfigDao, mocks.nodeDao, mocks.nodepoolDao)
	return clusterDeleter, mocks
}

func prepareClusterDeleteMocks() (cluster_delete.ClusterDeleter, *DeleteClusterMocks) {
	clusterDeleter, mocks := initService()
	mocks.pubsub.On("Publish", mock.Anything, mock.Anything).Return(nil)
	// Setup service
	mocks.orgUnitClient.On("ClusterDeleted", mock.Anything, mock.Anything).Return(nil)
	return clusterDeleter, mocks
}

func deleteClusterNewModel(name string, version string, tenantId int32) *models.Cluster {
	cluster := &models.Cluster{
		ID:       uuid.New(),
		Name:     name,
		Domain:   "cluster-11",
		Version:  version,
		TenantId: tenantId,
	}
	return cluster
}

func deleteClusterExpectDBDelete(mocks *DeleteClusterMocks, cluster *models.Cluster) {
	clusterId := cluster.ID.String()
	mocks.clusterDao.On("GetClusterByIdAndTenantId", mock.Anything, clusterId, cluster.TenantId, extapi.VerbosityMetadata).Return(cluster, nil).Once()
	mocks.clusterDao.On("DeleteCluster", mock.Anything, clusterId, cluster.TenantId).Return(nil).Once()
	mocks.nodepoolDao.On("DeleteClusterNodepools", mock.Anything, cluster.TenantId, "", clusterId).Return(nil).Once()
	mocks.clusterConfigDao.On("DeleteClusterConfig", mock.Anything, cluster.TenantId, clusterId).Return(nil).Once()
	mocks.nodeDao.On("DeleteClusterNodes", mock.Anything, cluster.TenantId, clusterId).Return(nil).Once()
}

func deleteClusterExpectDeleteRequested(mocks *DeleteClusterMocks, cluster *models.Cluster, times int) {
	mocks.clusterDao.On("UpdateClusterDeleteRequestTimestamp", mock.Anything, cluster.ID.String(), cluster.TenantId, mock.AnythingOfType("time.Time")).
		Return(nil).
		Times(times)
}

func deleteClusterExpectTenantHardDelete(mocks *DeleteClusterMocks, tenantId int32) {
	mocks.clusterDao.On("HardDeleteAllTenantClusters", mock.Anything, tenantId).Return(nil).Once()
	mocks.nodeDao.On("HardDeleteAllTenantNodes", mock.Anything, tenantId).Return(nil).Once()
}

var _ = Describe("DeleteCluster", func() {
	var (
		ctx            context.Context
		clusterDeleter cluster_delete.ClusterDeleter
		mocks          *DeleteClusterMocks
	)
	BeforeEach(func() {
		tenantIdStr := strconv.Itoa(deleteClusterTenantId)
		ctx = context.WithValue(context.Background(), runaictx.CfTenantId, tenantIdStr)
		ctx = context.WithValue(ctx, authorizationUtils.PermittedScopesKey, &authorizationapi.PermittedScopes{
			Tenants: []string{tenantIdStr},
		})
	})
	Describe("DeleteCluster when PubsubInit=true", func() {
		BeforeEach(func() {
			serviceConfig := runai_config.Get[*config.Service]()
			serviceConfig.PubsubInitialized = true
			runai_config.Set(serviceConfig)
			clusterDeleter, mocks = prepareClusterDeleteMocks()
		})
		Describe("nonAsyncDelete", func() {
			It("nonAsyncDelete", func() {
				cluster1 := deleteClusterNewModel("clusterDeleted1", "", deleteClusterTenantId)
				cluster2 := deleteClusterNewModel("clusterDeleted2", "", deleteClusterTenantId)
				deleteClusterExpectDBDelete(mocks, cluster1)

				err := clusterDeleter.NonAsyncDelete(ctx, cluster1)
				Expect(err).Should(BeNil())

				mocks.clusterDao.AssertNotCalled(GinkgoT(), "DeleteCluster", mock.Anything, cluster2.ID.String(), mock.Anything)
				mocks.orgUnitClient.AssertCalled(GinkgoT(), "ClusterDeleted", ctx, cluster1.ID.String())
				mocks.orgUnitClient.AssertNotCalled(GinkgoT(), "ClusterDeleted", ctx, cluster2.ID.String())
			})

			Context("cluster with nodes", func() {
				var cluster *models.Cluster

				BeforeEach(func() {
					cluster = deleteClusterNewModel("clusterWithNodes", "2.22", deleteClusterTenantId)
				})

				It("deletes cluster nodes when cluster is deleted", func() {
					deleteClusterExpectDBDelete(mocks, cluster)

					err := clusterDeleter.NonAsyncDelete(ctx, cluster)
					Expect(err).Should(BeNil())
					mocks.nodeDao.AssertCalled(GinkgoT(), "DeleteClusterNodes", mock.Anything, int32(deleteClusterTenantId), cluster.ID.String())
				})
			})
		})
		Describe("AttemptToGracefullyDeleteCluster", func() {
			It("async delete attempt new cluster", func() {
				cluster1 := deleteClusterNewModel("clusterDeleted1NewVer", "2.22", deleteClusterTenantId)
				deleteClusterExpectDeleteRequested(mocks, cluster1, 1)

				err := clusterDeleter.AttemptToGracefullyDeleteCluster(ctx, cluster1)
				Expect(err).Should(BeNil())
				mocks.pubsub.AssertCalled(GinkgoT(), "Publish", "ClusterPendingDelete", mock.Anything)
				mocks.pubsub.AssertNotCalled(GinkgoT(), "Publish", "ClusterDelete", mock.Anything)
			})

			It("async delete attempt old cluster", func() {
				cluster1 := deleteClusterNewModel("clusterDeleted1OldVer", "2.17", deleteClusterTenantId)
				deleteClusterExpectDeleteRequested(mocks, cluster1, 2)

				err := clusterDeleter.AttemptToGracefullyDeleteCluster(ctx, cluster1)
				Expect(err).Should(BeNil())
				mocks.pubsub.AssertCalled(GinkgoT(), "Publish", "ClusterPendingDelete", mock.Anything)
				mocks.pubsub.AssertCalled(GinkgoT(), "Publish", "ClusterDelete", mock.Anything)
			})
		})
		Describe("ForceDeleteCluster", func() {
			It("force delete attempt new cluster version with DeleteRequestedAt", func() {
				now := time.Now()
				duration, _ := time.ParseDuration("-1.5h")
				deleteTimestamp := now.Add(duration)
				cluster1 := deleteClusterNewModel("clusterForceNewVer", "2.22", deleteClusterTenantId)
				cluster1.DeleteRequestedAt = &deleteTimestamp

				err := clusterDeleter.ForceDeleteCluster(ctx, cluster1)
				Expect(err).Should(BeNil())
				mocks.pubsub.AssertCalled(GinkgoT(), "Publish", "ClusterDelete", mock.Anything)
			})

			It("force delete attempt new cluster version with DeleteRequestedAt=nil", func() {
				cluster1 := deleteClusterNewModel("clusterForceNewVerNilTS", "2.22", deleteClusterTenantId)
				deleteClusterExpectDeleteRequested(mocks, cluster1, 1)

				err := clusterDeleter.ForceDeleteCluster(ctx, cluster1)
				Expect(err).Should(BeNil())
				mocks.pubsub.AssertCalled(GinkgoT(), "Publish", "ClusterDelete", mock.Anything)
			})

			It("force delete old cluster version", func() {
				cluster1 := deleteClusterNewModel("clusterForceOldVer", "2.17", deleteClusterTenantId)
				deleteClusterExpectDeleteRequested(mocks, cluster1, 1)

				err := clusterDeleter.ForceDeleteCluster(ctx, cluster1)
				Expect(err).Should(BeNil())
				mocks.pubsub.AssertCalled(GinkgoT(), "Publish", "ClusterDelete", mock.Anything)
			})
		})
	})
	Describe("DeleteCluster when PubsubInit=false", func() {
		BeforeEach(func() {
			serviceConfig := runai_config.Get[*config.Service]()
			serviceConfig.PubsubInitialized = false
			runai_config.Set(serviceConfig)
			clusterDeleter, mocks = prepareClusterDeleteMocks()
		})
		Describe("nonAsyncDelete", func() {
			It("nonAsyncDelete when PubsubInitialized is false", func() {
				cluster := deleteClusterNewModel("clusterDeletedPubsubFalse", "", deleteClusterTenantId)
				deleteClusterExpectDBDelete(mocks, cluster)

				err := clusterDeleter.NonAsyncDelete(ctx, cluster)
				Expect(err).Should(BeNil())

				// Verify orgUnitClient.ClusterDeleted was called
				mocks.orgUnitClient.AssertCalled(GinkgoT(), "ClusterDeleted", ctx, cluster.ID.String())

				// Verify pubsub.Publish was not called
				mocks.pubsub.AssertNotCalled(GinkgoT(), "Publish", mock.Anything, mock.Anything)
			})
		})
		Describe("AttemptToGracefullyDeleteCluster", func() {
			It("async delete attempt old cluster", func() {
				cluster1 := deleteClusterNewModel("clusterDeleted1OldVer", "2.17", deleteClusterTenantId)
				deleteClusterExpectDeleteRequested(mocks, cluster1, 2)
				deleteClusterExpectDBDelete(mocks, cluster1)

				err := clusterDeleter.AttemptToGracefullyDeleteCluster(ctx, cluster1)
				Expect(err).Should(BeNil())

				// Verify orgUnitClient.ClusterDeleted was called
				mocks.orgUnitClient.AssertCalled(GinkgoT(), "ClusterDeleted", ctx, cluster1.ID.String())

				// Verify neither ClusterPendingDelete nor ClusterDelete was published
				mocks.pubsub.AssertNotCalled(GinkgoT(), "Publish", "ClusterPendingDelete", mock.Anything)
				mocks.pubsub.AssertNotCalled(GinkgoT(), "Publish", "ClusterDelete", mock.Anything)
			})
		})
		Describe("ForceDeleteCluster", func() {
			var cluster1 *models.Cluster
			AfterEach(func() {
				// Verify orgUnitClient.ClusterDeleted was called
				mocks.orgUnitClient.AssertCalled(GinkgoT(), "ClusterDeleted", ctx, cluster1.ID.String())

				// Verify pubsub.Publish was not called
				mocks.pubsub.AssertNotCalled(GinkgoT(), "Publish", mock.Anything, mock.Anything)
			})

			It("force delete attempt new cluster version with DeleteRequestedAt", func() {
				now := time.Now()
				duration, _ := time.ParseDuration("-1.5h")
				deleteTimestamp := now.Add(duration)
				cluster1 = deleteClusterNewModel("clusterForceNewVer", "2.22", deleteClusterTenantId)
				cluster1.DeleteRequestedAt = &deleteTimestamp
				deleteClusterExpectDBDelete(mocks, cluster1)

				err := clusterDeleter.ForceDeleteCluster(ctx, cluster1)
				Expect(err).Should(BeNil())
			})

			It("force delete attempt new cluster version with DeleteRequestedAt=nil", func() {
				cluster1 = deleteClusterNewModel("clusterForceNewVerNilTS", "2.22", deleteClusterTenantId)
				deleteClusterExpectDeleteRequested(mocks, cluster1, 1)
				deleteClusterExpectDBDelete(mocks, cluster1)

				err := clusterDeleter.ForceDeleteCluster(ctx, cluster1)
				Expect(err).Should(BeNil())
			})

			It("force delete old cluster version", func() {
				cluster1 = deleteClusterNewModel("clusterForceOldVer", "2.17", deleteClusterTenantId)
				deleteClusterExpectDeleteRequested(mocks, cluster1, 1)
				deleteClusterExpectDBDelete(mocks, cluster1)

				err := clusterDeleter.ForceDeleteCluster(ctx, cluster1)
				Expect(err).Should(BeNil())
			})
		})

		Describe("Test cluster soft/hard delete", func() {
			It("delete tenant after soft delete", func() {
				cluster1 := deleteClusterNewModel("tenantDeleted1", "", deleteClusterTenantId)
				cluster2 := deleteClusterNewModel("tenantDeleted2", "", deleteClusterTenantId)
				deleteClusterExpectDBDelete(mocks, cluster1)
				deleteClusterExpectTenantHardDelete(mocks, deleteClusterTenantId)

				err := clusterDeleter.NonAsyncDelete(ctx, cluster1)
				Expect(err).Should(BeNil())
				mocks.clusterDao.AssertNotCalled(GinkgoT(), "DeleteCluster", mock.Anything, cluster2.ID.String(), mock.Anything)

				daoErr := clusterDeleter.DeleteTenantClusters(ctx, deleteClusterTenantId)
				Expect(daoErr).Should(BeNil())
			})

			It("DeleteTenantClusters success with multiple clusters and nodes", func() {
				deleteClusterExpectTenantHardDelete(mocks, deleteClusterTenantId)

				daoErr := clusterDeleter.DeleteTenantClusters(ctx, deleteClusterTenantId)
				Expect(daoErr).Should(BeNil())
			})

			It("DeleteTenantClusters success with empty tenant", func() {
				emptyTenantId := 999
				deleteClusterExpectTenantHardDelete(mocks, int32(emptyTenantId))

				daoErr := clusterDeleter.DeleteTenantClusters(ctx, emptyTenantId)
				Expect(daoErr).Should(BeNil())
			})
		})
	})

	Describe("isPubsubEnabled", func() {
		const testTenantId = 1
		var (
			testCtx            context.Context
			testClusterDeleter cluster_delete.ClusterDeleter
			testMocks          *DeleteClusterMocks
		)

		BeforeEach(func() {
			tenantIdStr := strconv.Itoa(testTenantId)
			testCtx = context.WithValue(context.Background(), runaictx.CfTenantId, tenantIdStr)
			testCtx = context.WithValue(testCtx, authorizationUtils.PermittedScopesKey, &authorizationapi.PermittedScopes{
				Tenants: []string{tenantIdStr},
			})
		})

		It("should return true when PubsubInitialized is true", func() {
			serviceConfig := runai_config.Get[*config.Service]()
			serviceConfig.PubsubInitialized = true
			runai_config.Set(serviceConfig)
			testClusterDeleter, testMocks = prepareClusterDeleteMocks()
			cluster := deleteClusterNewModel("test-pubsub-enabled", "2.22", testTenantId)
			deleteClusterExpectDeleteRequested(testMocks, cluster, 1)

			err := testClusterDeleter.ForceDeleteCluster(testCtx, cluster)
			Expect(err).Should(BeNil())

			// Verify pubsub.Publish was called (indicating isPubsubEnabled returned true)
			testMocks.pubsub.AssertCalled(GinkgoT(), "Publish", mock.Anything, mock.Anything)
		})

		It("should return false when PubsubInitialized is false", func() {
			serviceConfig := runai_config.Get[*config.Service]()
			serviceConfig.PubsubInitialized = false
			runai_config.Set(serviceConfig)
			testClusterDeleter, testMocks = prepareClusterDeleteMocks()
			cluster := deleteClusterNewModel("test-pubsub-disabled", "2.22", testTenantId)
			deleteClusterExpectDeleteRequested(testMocks, cluster, 1)
			deleteClusterExpectDBDelete(testMocks, cluster)

			err := testClusterDeleter.ForceDeleteCluster(testCtx, cluster)
			Expect(err).Should(BeNil())

			// Verify pubsub.Publish was NOT called (indicating isPubsubEnabled returned false)
			testMocks.pubsub.AssertNotCalled(GinkgoT(), "Publish", mock.Anything, mock.Anything)
			// Verify NonAsyncDelete was used (orgUnitClient.ClusterDeleted was called)
			testMocks.orgUnitClient.AssertCalled(GinkgoT(), "ClusterDeleted", testCtx, cluster.ID.String())
		})

		It("should dynamically reflect changes to PubsubInitialized config", func() {
			testClusterDeleter, testMocks = prepareClusterDeleteMocks()
			cluster := deleteClusterNewModel("test-pubsub-dynamic", "2.22", testTenantId)
			cluster2 := deleteClusterNewModel("test-pubsub-dynamic", "2.22", testTenantId)
			deleteClusterExpectDeleteRequested(testMocks, cluster, 1)
			deleteClusterExpectDBDelete(testMocks, cluster)
			deleteClusterExpectDeleteRequested(testMocks, cluster2, 1)

			// First, set pubsub to false
			serviceConfig := runai_config.Get[*config.Service]()
			serviceConfig.PubsubInitialized = false
			runai_config.Set(serviceConfig)

			err := testClusterDeleter.ForceDeleteCluster(testCtx, cluster)
			Expect(err).Should(BeNil())
			testMocks.pubsub.AssertNotCalled(GinkgoT(), "Publish", mock.Anything, mock.Anything)

			// Now set pubsub to true
			serviceConfig.PubsubInitialized = true
			runai_config.Set(serviceConfig)

			err = testClusterDeleter.ForceDeleteCluster(testCtx, cluster2)
			Expect(err).Should(BeNil())
			// Now pubsub.Publish should be called (indicating isPubsubEnabled now returns true)
			testMocks.pubsub.AssertCalled(GinkgoT(), "Publish", mock.Anything, mock.Anything)
		})
	})
})
