/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"context"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Cluster Histories DB tests", Ordered, func() {
	clustersHistoriesDao := NewClustersHistoriesDao()
	clusterDao := NewClusterDao()

	var historiesTenantId int32 = 12345
	historiesCtx := context.Background()
	Context("test nodes service and db", func() {
		It("test create/get cluster histories/s", func() {
			newCluster := &models.Cluster{
				Common:   models.Common{},
				Name:     "cluster-histories-1",
				Version:  "2.11",
				TenantId: historiesTenantId,
			}
			cluster, _ := clusterDao.CreateCluster(historiesCtx, newCluster)
			_ = clusterDao.UpdateClusterInfo(historiesCtx, cluster)
			histories, err := clustersHistoriesDao.GetClustersHistoriesByIds(historiesCtx, historiesTenantId, []string{cluster.ID.String()})
			Expect(err).To(BeNil())
			Expect(histories).To(HaveLen(1))
			Expect(histories[0].ClusterID.String()).To(Equal(cluster.ID.String()))
			Expect(histories[0].Version).To(Equal(cluster.Version))
		})

		It("test update cluster will create new cluster history", func() {
			newCluster := &models.Cluster{
				Common:   models.Common{},
				Name:     "cluster-histories-2",
				Version:  "2.11",
				TenantId: historiesTenantId,
			}
			cluster, _ := clusterDao.CreateCluster(historiesCtx, newCluster)
			_ = clusterDao.UpdateClusterInfo(historiesCtx, cluster)
			cluster.Version = "2.12"
			_ = clusterDao.UpdateClusterInfo(historiesCtx, cluster)

			histories, err := clustersHistoriesDao.GetClustersHistoriesByIds(historiesCtx, historiesTenantId, []string{cluster.ID.String()})
			Expect(err).To(BeNil())
			Expect(histories).To(HaveLen(2))
			Expect(histories[0].ClusterID.String()).To(Equal(cluster.ID.String()))
			Expect(histories[0].Version).To(Equal("2.11"))

			Expect(histories[1].ClusterID.String()).To(Equal(cluster.ID.String()))
			Expect(histories[1].Version).To(Equal("2.12"))
		})
	})
})
