/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_test

import (
	"context"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services"
	daomocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/mocks"
	"github.com/google/uuid"

	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("ApiClustersService", func() {
	var (
		clustersHistoriesDao        *daomocks.ClustersHistoriesDao
		clustersHistoriesApiService *services.ClustersHistoriesApiService
		ctx                         context.Context
	)

	BeforeEach(func() {
		ctx = context.WithValue(context.Background(), runaictx.CfTenantId, "12345")
		clustersHistoriesDao = daomocks.NewClustersHistoriesDao(GinkgoT())

		clustersHistoriesApiService = services.NewClustersHistoriesApiService(clustersHistoriesDao)
	})

	Describe("GetClusterHistories", func() {
		Context("When there are no clusters", func() {
			It("Should return empty list", func() {
				clustersHistoriesDao.On("GetClustersHistoriesByIds", ctx, int32(12345), []string{"full"}).Return(nil, nil)

				resp, err := clustersHistoriesApiService.GetClustersHistories(ctx,
					[]string{
						"full",
					})
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(200))
				Expect(resp.Body).To(BeEmpty())
			})
		})

		Context("When there are clusters", func() {
			It("Should return the clusters histories correctly only not empty versions", func() {
				clusterId := uuid.New()
				updated := time.Unix(1700000000, 0)
				histories := []*models.ClusterHistory{
					{TenantId: 12345, ClusterID: uuid.New(), Version: ""},
					{TenantId: 12345, ClusterID: clusterId, Version: "2.12", UpdateTimestamp: updated},
				}
				clusterIds := []string{histories[0].ClusterID.String(), clusterId.String()}
				clustersHistoriesDao.On("GetClustersHistoriesByIds", ctx, int32(12345), clusterIds).Return(histories, nil)

				resp, err := clustersHistoriesApiService.GetClustersHistories(ctx, clusterIds)
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(200))
				Expect(resp.Body).To(Equal([]api.ClusterHistory{
					{ClusterId: clusterId.String(), Version: "2.12", UpdateTimestamp: updated.Unix()},
				}))
			})

			It("Should not save cluster history, empty version", func() {
				clusterId := uuid.New()
				histories := []*models.ClusterHistory{{TenantId: 12345, ClusterID: clusterId, Version: ""}}
				clustersHistoriesDao.On("GetClustersHistoriesByIds", ctx, int32(12345), []string{clusterId.String()}).Return(histories, nil)

				resp, err := clustersHistoriesApiService.GetClustersHistories(ctx, []string{clusterId.String()})
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(200))
				Expect(resp.Body).To(HaveLen(0))
			})
		})
	})
})
