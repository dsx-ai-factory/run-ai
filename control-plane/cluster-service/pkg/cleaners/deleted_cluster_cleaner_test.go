/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package cleaners_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	clusterdeletemocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-delete/mocks"

	authorization_client "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	clustercleaner "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/cleaners"
	cleanermocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/cleaners/mocks"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/config"
	runai_config "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
	"k8s.io/utils/ptr"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
)

const (
	tenantId = 1
)

type ClusterCleanerMocks struct {
	pendingDeletionClustersGetter *cleanermocks.PendingDeletionClustersGetter
	clusterDeleter                *clusterdeletemocks.ClusterDeleter
}

func initService() (*clustercleaner.ClusterCleaner, *ClusterCleanerMocks) {
	mocks := &ClusterCleanerMocks{
		pendingDeletionClustersGetter: cleanermocks.NewPendingDeletionClustersGetter(GinkgoT()),
		clusterDeleter:                clusterdeletemocks.NewClusterDeleter(GinkgoT()),
	}
	return clustercleaner.NewClusterCleaner(mocks.pendingDeletionClustersGetter, mocks.clusterDeleter, 30*time.Minute, 3*time.Second), mocks
}

func newPendingDeletionCluster(name string, deleteRequestedAt time.Time) models.Cluster {
	return models.Cluster{
		ID:                uuid.New(),
		Name:              name,
		TenantId:          tenantId,
		DeleteRequestedAt: ptr.To(deleteRequestedAt),
	}
}

func matchClusterID(id uuid.UUID) interface{} {
	return mock.MatchedBy(func(cluster *models.Cluster) bool {
		return cluster.ID == id
	})
}

func TestServices(t *testing.T) {
	RegisterFailHandler(Fail)
	defer runai_config.FlushAll()

	authorization_client.Init(nil)

	// Register config types needed for tests
	_ = runai_config.Register[*config.Service]()

	_ = runai_config.Register[*authorization_client.Config]()

	RunSpecs(t, "Cluster cleaner Suite")
}

var _ = Describe("CleanClusters", func() {
	var ctx context.Context
	BeforeEach(func() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(context.Background())
		DeferCleanup(cancel)
	})
	Describe("cluster cleaner", func() {
		It("One cluster should be deleted", func() {
			clusterCleaner, mocks := initService()
			expiredCluster := newPendingDeletionCluster("clusterDeleted1", time.Now().Add(-5*time.Hour))
			recentCluster := newPendingDeletionCluster("clusterDeleted2", time.Now())
			clusters := []models.Cluster{expiredCluster, recentCluster}
			mocks.pendingDeletionClustersGetter.On("GetPendingDeletionClusters", mock.Anything).Return(clusters, nil).Once()
			mocks.clusterDeleter.On("ForceDeleteCluster", mock.Anything, matchClusterID(expiredCluster.ID)).Return(nil).Once()

			clusterCleaner.Init(ctx)

			mocks.clusterDeleter.AssertNotCalled(GinkgoT(), "ForceDeleteCluster", mock.Anything, matchClusterID(recentCluster.ID))
		})
		It("No clusters should be deleted", func() {
			clusterCleaner, mocks := initService()
			clusters := []models.Cluster{
				newPendingDeletionCluster("clusterDeleted1", time.Now()),
				newPendingDeletionCluster("clusterDeleted2", time.Now()),
			}
			mocks.pendingDeletionClustersGetter.On("GetPendingDeletionClusters", mock.Anything).Return(clusters, nil).Once()

			clusterCleaner.Init(ctx)

			mocks.clusterDeleter.AssertNotCalled(GinkgoT(), "ForceDeleteCluster", mock.Anything, mock.Anything)
		})
		It("No clusters should be deleted when getting pending deletion clusters fails", func() {
			clusterCleaner, mocks := initService()
			getErr := &api.Error{Code: http.StatusInternalServerError, Message: "failed"}
			mocks.pendingDeletionClustersGetter.On("GetPendingDeletionClusters", mock.Anything).Return(nil, getErr).Once()

			clusterCleaner.Init(ctx)

			mocks.clusterDeleter.AssertNotCalled(GinkgoT(), "ForceDeleteCluster", mock.Anything, mock.Anything)
		})
		It("Stops deleting after a force delete failure", func() {
			clusterCleaner, mocks := initService()
			failingCluster := newPendingDeletionCluster("clusterDeleted1", time.Now().Add(-5*time.Hour))
			nextCluster := newPendingDeletionCluster("clusterDeleted2", time.Now().Add(-5*time.Hour))
			clusters := []models.Cluster{failingCluster, nextCluster}
			deleteErr := &api.Error{Code: http.StatusInternalServerError, Message: "failed"}
			mocks.pendingDeletionClustersGetter.On("GetPendingDeletionClusters", mock.Anything).Return(clusters, nil).Once()
			mocks.clusterDeleter.On("ForceDeleteCluster", mock.Anything, matchClusterID(failingCluster.ID)).Return(deleteErr).Once()

			clusterCleaner.Init(ctx)

			mocks.clusterDeleter.AssertNotCalled(GinkgoT(), "ForceDeleteCluster", mock.Anything, matchClusterID(nextCluster.ID))
		})
	})
})
