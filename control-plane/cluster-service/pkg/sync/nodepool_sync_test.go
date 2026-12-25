/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package sync

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	syncmocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/sync/mocks"
	runai_config "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

func TestDao(t *testing.T) {
	RegisterFailHandler(Fail)
	defer runai_config.FlushAll()

	// Register config types needed for tests
	if err := runai_config.Register[*config.Sync](); err != nil {
		t.Fatalf("Failed to register sync configuration: %v", err)
	}

	RunSpecs(t, "Nodepool sync tests")
}

func createNotification(cluster models.Cluster) api.ClusterNotification {
	return api.ClusterNotification{
		Operation: api.NOTIFICATIONOPERATION_CREATE,
		Id:        cluster.ID.String(),
		Name:      cluster.Name,
	}
}

func tenantCtx(tenantId string) interface{} {
	return mock.MatchedBy(func(ctx context.Context) bool {
		return ctx.Value(runaictx.CfTenantId) == tenantId
	})
}

var _ = Describe("Nodepool sync tests", func() {
	var (
		ctx             context.Context
		clusterDao      *syncmocks.ClusterDao
		nodepoolsClient *syncmocks.NodepoolsClient
		nodepoolSync    *NodePoolsSync
	)

	BeforeEach(func() {
		syncConfig := runai_config.Get[*config.Sync]()
		syncConfig.TenantsInChunk = 2
		syncConfig.IntervalMinutes = 1
		syncConfig.TenantsIntervalSeconds = 1
		runai_config.Set(syncConfig)

		ctx = context.WithValue(context.Background(), runaictx.CfSubjectID, "internal-NodePoolsSync")
		clusterDao = syncmocks.NewClusterDao(GinkgoT())
		nodepoolsClient = syncmocks.NewNodepoolsClient(GinkgoT())
		nodepoolSync = NewNodePoolsSync(nodepoolsClient, clusterDao)
	})

	It("does nothing when there are no tenants with connected clusters", func() {
		clusterDao.On("GetTenantsWithConnectedClusters", mock.Anything).Return([]string{}, nil).Once()

		err := nodepoolSync.syncClustersDefaultNodepool(ctx)

		Expect(err).To(BeNil())
	})

	It("returns the error when getting tenants fails", func() {
		getErr := errors.New("failed to get tenants")
		clusterDao.On("GetTenantsWithConnectedClusters", mock.Anything).Return(nil, getErr).Once()

		err := nodepoolSync.syncClustersDefaultNodepool(ctx)

		Expect(err).To(MatchError(getErr))
	})

	It("checks tenants in chunks and does not notify when all clusters have a default nodepool", func() {
		tenantIds := []string{"1", "2", "3"}
		firstChunk := []string{"1", "2"}
		secondChunk := []string{"3"}
		clusterDao.On("GetTenantsWithConnectedClusters", mock.Anything).Return(tenantIds, nil).Once()
		clusterDao.On("GetClustersWithoutDefaultNodepool", mock.Anything, firstChunk).Return([]models.Cluster{}, nil).Once()
		clusterDao.On("GetClustersWithoutDefaultNodepool", mock.Anything, secondChunk).Return([]models.Cluster{}, nil).Once()

		err := nodepoolSync.syncClustersDefaultNodepool(ctx)

		Expect(err).To(BeNil())
		nodepoolsClient.AssertNotCalled(GinkgoT(), "ClusterNotification", mock.Anything, mock.Anything)
	})

	It("notifies a create for each cluster without a default nodepool", func() {
		tenantIds := []string{"1", "2"}
		cluster1 := models.Cluster{ID: uuid.New(), Name: "cluster-1", TenantId: 1}
		cluster2 := models.Cluster{ID: uuid.New(), Name: "cluster-2", TenantId: 2}
		toFix := []models.Cluster{cluster1, cluster2}
		okResponse := api.ImplResponse{Code: http.StatusOK}
		clusterDao.On("GetTenantsWithConnectedClusters", mock.Anything).Return(tenantIds, nil).Once()
		clusterDao.On("GetClustersWithoutDefaultNodepool", mock.Anything, tenantIds).Return(toFix, nil).Once()
		nodepoolsClient.On("ClusterNotification", tenantCtx("1"), createNotification(cluster1)).Return(okResponse, nil).Once()
		nodepoolsClient.On("ClusterNotification", tenantCtx("2"), createNotification(cluster2)).Return(okResponse, nil).Once()

		err := nodepoolSync.syncClustersDefaultNodepool(ctx)

		Expect(err).To(BeNil())
	})

	It("tries every cluster and reports the ones it failed to fix", func() {
		tenantIds := []string{"1"}
		failedByError := models.Cluster{ID: uuid.New(), Name: "cluster-1", TenantId: 1}
		failedByCode := models.Cluster{ID: uuid.New(), Name: "cluster-2", TenantId: 1}
		fixed := models.Cluster{ID: uuid.New(), Name: "cluster-3", TenantId: 1}
		toFix := []models.Cluster{failedByError, failedByCode, fixed}
		errorResponse := api.ImplResponse{Code: http.StatusInternalServerError}
		badRequestResponse := api.ImplResponse{Code: http.StatusBadRequest}
		okResponse := api.ImplResponse{Code: http.StatusCreated}
		clusterDao.On("GetTenantsWithConnectedClusters", mock.Anything).Return(tenantIds, nil).Once()
		clusterDao.On("GetClustersWithoutDefaultNodepool", mock.Anything, tenantIds).Return(toFix, nil).Once()
		nodepoolsClient.On("ClusterNotification", mock.Anything, createNotification(failedByError)).Return(errorResponse, errors.New("failed")).Once()
		nodepoolsClient.On("ClusterNotification", mock.Anything, createNotification(failedByCode)).Return(badRequestResponse, nil).Once()
		nodepoolsClient.On("ClusterNotification", mock.Anything, createNotification(fixed)).Return(okResponse, nil).Once()

		err := nodepoolSync.syncClustersDefaultNodepool(ctx)

		Expect(err).To(MatchError("failed to create default nodepool for 2 clusters"))
	})

	It("keeps syncing the next chunks when one chunk fails", func() {
		tenantIds := []string{"1", "2", "3"}
		firstChunk := []string{"1", "2"}
		secondChunk := []string{"3"}
		cluster := models.Cluster{ID: uuid.New(), Name: "cluster-3", TenantId: 3}
		toFix := []models.Cluster{cluster}
		getErr := errors.New("failed to get clusters")
		okResponse := api.ImplResponse{Code: http.StatusOK}
		clusterDao.On("GetTenantsWithConnectedClusters", mock.Anything).Return(tenantIds, nil).Once()
		clusterDao.On("GetClustersWithoutDefaultNodepool", mock.Anything, firstChunk).Return(nil, getErr).Once()
		clusterDao.On("GetClustersWithoutDefaultNodepool", mock.Anything, secondChunk).Return(toFix, nil).Once()
		nodepoolsClient.On("ClusterNotification", tenantCtx("3"), createNotification(cluster)).Return(okResponse, nil).Once()

		err := nodepoolSync.syncClustersDefaultNodepool(ctx)

		Expect(err).To(MatchError(getErr))
	})
})
