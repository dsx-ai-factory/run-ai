/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package cleaners_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	clustercleaner "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/cleaners"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	clusterdeletemocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-delete/mocks"
	dbtesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/testing"
)

const (
	sqlSelectPendingDeletionClusters = `SELECT id,tenant_id,delete_requested_at FROM clusters WHERE deleted_at IS NULL AND delete_requested_at IS NOT NULL AND clusters.deleted_at IS NULL`

	tenantId = int32(1)
)

type pendingDeletionRow struct {
	ID                string
	TenantId          int32
	DeleteRequestedAt any
}

func pendingDeletion(requestedAt time.Time) pendingDeletionRow {
	return pendingDeletionRow{ID: uuid.NewString(), TenantId: tenantId, DeleteRequestedAt: requestedAt}
}

func TestCleaners(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Cluster cleaner Suite")
}

var _ = Describe("ClusterCleaner", func() {
	var (
		ctx            context.Context
		mocker         dbtesting.Mocker
		clusterDeleter *clusterdeletemocks.ClusterDeleter
		clusterCleaner *clustercleaner.ClusterCleaner
	)

	BeforeEach(func() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(context.Background())
		DeferCleanup(cancel)

		mocker = dbtesting.SetSQLMock(GinkgoT())
		clusterDeleter = clusterdeletemocks.NewClusterDeleter(GinkgoT())
		clusterCleaner = clustercleaner.NewClusterCleaner(clusterDeleter, 30*time.Minute, time.Hour)
	})

	It("force deletes clusters whose deletion was requested before the graceful wait", func() {
		expired := pendingDeletion(time.Now().Add(-5 * time.Hour))
		recent := pendingDeletion(time.Now())
		mocker.ExpectQuery(sqlSelectPendingDeletionClusters).Returns([]pendingDeletionRow{expired, recent})
		clusterDeleter.On("ForceDeleteCluster", mock.Anything, mock.MatchedBy(func(c *models.Cluster) bool {
			return c.ID.String() == expired.ID && c.TenantId == tenantId
		})).Return(nil).Once()

		clusterCleaner.Init(ctx)
	})

	It("stops and logs when force delete fails", func() {
		mocker.ExpectQuery(sqlSelectPendingDeletionClusters).Returns([]pendingDeletionRow{
			pendingDeletion(time.Now().Add(-5 * time.Hour)),
			pendingDeletion(time.Now().Add(-5 * time.Hour)),
		})
		clusterDeleter.On("ForceDeleteCluster", mock.Anything, mock.Anything).
			Return(api.NewError(http.StatusInternalServerError, "failed", nil)).Once()

		clusterCleaner.Init(ctx)
	})

	It("does not delete clusters still within the graceful wait", func() {
		mocker.ExpectQuery(sqlSelectPendingDeletionClusters).Returns([]pendingDeletionRow{pendingDeletion(time.Now())})

		clusterCleaner.Init(ctx)
	})

	It("does nothing when no cluster is pending deletion", func() {
		mocker.ExpectQuery(sqlSelectPendingDeletionClusters).Returns([]models.Cluster{})

		clusterCleaner.Init(ctx)
	})

	It("does not delete when the pending clusters query fails", func() {
		mocker.ExpectQuery(sqlSelectPendingDeletionClusters).ReturnsError(errors.New("db down"))

		clusterCleaner.Init(ctx)
	})
})
