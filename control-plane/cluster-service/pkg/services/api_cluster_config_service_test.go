/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_test

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	ext_api "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services"
	statuspostupdatehandlers "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-config/status-post-update-handlers"
	clusterdelete "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-delete/mocks"
	daomocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/mocks"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

func clusterConfigTestConfig(clusterId uuid.UUID, tenantId int32, deactivated bool, status models.ClusterConfigStatus) *models.ClusterConfig {
	clusterConfig := models.NewClusterConfig(tenantId, clusterId.String())
	clusterConfig.UpdatedAt = time.Now()
	clusterConfig.Config = models.ClusterConfigData{
		SystemConfig: api.ClusterSystemConfigData{
			Deactivated: deactivated,
		},
		UserConfig: api.ClusterUserConfigData{},
	}
	clusterConfig.Status = status
	return clusterConfig
}

var _ = Describe("ApiControlPlaneConfigService", func() {
	var (
		service          api.ClusterConfigAPIServicer
		ctx              context.Context
		cluster          *models.Cluster
		clusterDeleter   *clusterdelete.ClusterDeleter
		clusterDao       *daomocks.ClusterDao
		clusterConfigDao *daomocks.ClusterConfigDao
	)

	const (
		tenantId = 1
	)
	BeforeEach(func() {
		clusterDeleter = clusterdelete.NewClusterDeleter(GinkgoT())
		clusterDao = daomocks.NewClusterDao(GinkgoT())
		clusterConfigDao = daomocks.NewClusterConfigDao(GinkgoT())
		handler := statuspostupdatehandlers.NewCompositeHandler(clusterDeleter)
		service = services.NewClusterConfigApiService(handler, clusterDao, clusterConfigDao)
		tenantIdStr := strconv.Itoa(tenantId)
		ctx = context.WithValue(context.Background(), runaictx.CfTenantId, tenantIdStr)
		cluster = &models.Cluster{
			ID:       uuid.New(),
			Name:     clusterNameGenerator.Generate("config"),
			Domain:   "cluster-11",
			TenantId: tenantId,
		}
		clusterDao.On("GetClusterByIdAndTenantId", mock.Anything, cluster.ID.String(), int32(tenantId), ext_api.VerbosityFull).Return(cluster, nil)
	})
	Describe("Get/Set config tests", func() {
		It("test config defaults", func() {
			clusterConfigDao.On("GetClusterConfigByClusterId", ctx, int32(tenantId), cluster.ID.String()).
				Return(clusterConfigTestConfig(cluster.ID, tenantId, false, models.ClusterConfigStatus{}), nil)

			config, err := service.GetClusterConfig(ctx, cluster.ID.String())
			Expect(config).ShouldNot(BeNil())
			Expect(err).Should(BeNil())
			responseBody := config.Body.(api.GetPutPatchClusterConfigResponse)
			Expect(responseBody.ClusterId).Should(Equal(cluster.ID.String()))
			Expect(responseBody.TenantId).Should(Equal(int32(tenantId)))
			Expect(responseBody.ClusterId).Should(Equal(cluster.ID.String()))
			Expect(responseBody.Status.State).Should(Equal(string(models.ClusterStateApplied)))
		})
		It("should return a valid internal config", func() {
			clusterConfigDao.On("GetClusterConfigByClusterId", ctx, int32(tenantId), cluster.ID.String()).
				Return(clusterConfigTestConfig(cluster.ID, tenantId, true, models.ClusterConfigStatus{}), nil)

			systemConfig, err := service.GetInternalClusterConfig(ctx, cluster.ID.String())
			Expect(systemConfig).ShouldNot(BeNil())
			Expect(err).Should(BeNil())
			responseBody := systemConfig.Body.(api.GetInternalClusterConfigResponse)
			Expect(responseBody.ClusterId).Should(Equal(cluster.ID.String()))
			Expect(responseBody.TenantId).Should(Equal(int32(tenantId)))
			Expect(responseBody.ClusterId).Should(Equal(cluster.ID.String()))
			Expect(responseBody.Config.SystemConfig.Deactivated).Should(BeTrue())
			Expect(responseBody.Config.UserConfig).Should(Equal(api.ClusterUserConfigData{}))

			userConf, err := service.GetClusterConfig(ctx, cluster.ID.String())
			Expect(systemConfig).ShouldNot(BeNil())
			Expect(err).Should(BeNil())
			userResponseBody := userConf.Body.(api.GetPutPatchClusterConfigResponse)
			Expect(userResponseBody.ClusterId).Should(Equal(cluster.ID.String()))
			Expect(userResponseBody.TenantId).Should(Equal(int32(tenantId)))
			Expect(userResponseBody.ClusterId).Should(Equal(cluster.ID.String()))
			Expect(userResponseBody.Config).Should(Equal(api.ClusterUserConfigData{}))
		})
		It("should return a valid user config when Cluster doesn't have a config", func() {
			clusterConfigDao.On("GetClusterConfigByClusterId", ctx, int32(tenantId), cluster.ID.String()).
				Return(models.NewClusterConfig(tenantId, cluster.ID.String()), nil)

			config, err := service.GetClusterConfig(ctx, cluster.ID.String())
			Expect(config).ShouldNot(BeNil())
			Expect(err).Should(BeNil())
			responseBody := config.Body.(api.GetPutPatchClusterConfigResponse)
			Expect(responseBody.ClusterId).Should(Equal(cluster.ID.String()))
			Expect(responseBody.TenantId).Should(Equal(int32(tenantId)))
			Expect(responseBody.ClusterId).Should(Equal(cluster.ID.String()))
			Expect(responseBody.Config).Should(Equal(api.ClusterUserConfigData{}))
			Expect(responseBody.Status.ActualConfig).Should(Equal(api.ClusterUserConfigData{}))
			Expect(responseBody.Status.State).Should(Equal(string(models.ClusterStateApplied)))
			Expect(responseBody.Status.StateMessage).Should(Equal(string(models.ClusterStateMessageApplied)))
		})

		It("should return a user config", func() {
			clusterConfigDao.On("GetClusterConfigByClusterId", ctx, int32(tenantId), cluster.ID.String()).
				Return(clusterConfigTestConfig(cluster.ID, tenantId, true, models.ClusterConfigStatus{}), nil)

			userConf, err := service.GetClusterConfig(ctx, cluster.ID.String())
			Expect(userConf).ShouldNot(BeNil())
			Expect(err).Should(BeNil())
			userResponseBody := userConf.Body.(api.GetPutPatchClusterConfigResponse)
			Expect(userResponseBody.ClusterId).Should(Equal(cluster.ID.String()))
			Expect(userResponseBody.TenantId).Should(Equal(int32(tenantId)))
			Expect(userResponseBody.ClusterId).Should(Equal(cluster.ID.String()))
			Expect(userResponseBody.Config).Should(Equal(api.ClusterUserConfigData{}))
			Expect(userResponseBody.Status.ActualConfig).Should(Equal(api.ClusterUserConfigData{}))
		})

		// The test below needs to be re-written when user config content is implemented
		It("should update a user config", func() {
			clusterConfigPutRequest := api.PutClusterConfigRequest{
				Config: api.ClusterUserConfigData{},
			}
			clusterConfigDao.On("SetClusterUserConfig", ctx, int32(tenantId), cluster.ID.String(), &clusterConfigPutRequest.Config).
				Return(clusterConfigTestConfig(cluster.ID, tenantId, true, models.ClusterConfigStatus{}), nil)

			userConf, err := service.PutClusterConfig(ctx, cluster.ID.String(), clusterConfigPutRequest)
			Expect(userConf).ShouldNot(BeNil())
			Expect(err).Should(BeNil())
			userResponseBody := userConf.Body.(api.GetPutPatchClusterConfigResponse)
			Expect(userResponseBody.ClusterId).Should(Equal(cluster.ID.String()))
			Expect(userResponseBody.TenantId).Should(Equal(int32(tenantId)))
			Expect(userResponseBody.ClusterId).Should(Equal(cluster.ID.String()))
			Expect(userResponseBody.Config).Should(Equal(api.ClusterUserConfigData{}))
		})
		// The test below needs to be re-written when user config content is implemented
		It("should update a user config partially", func() {
			clusterConfigDao.On("GetClusterConfigByClusterId", ctx, int32(tenantId), cluster.ID.String()).
				Return(clusterConfigTestConfig(cluster.ID, tenantId, true, models.ClusterConfigStatus{}), nil)
			clusterConfigDao.On("SetClusterUserConfig", ctx, int32(tenantId), cluster.ID.String(), &models.ClusterUserConfigData{}).
				Return(clusterConfigTestConfig(cluster.ID, tenantId, true, models.ClusterConfigStatus{}), nil)
			clusterConfigPatchRequest := api.PatchClusterConfigRequest{
				Config: api.ClusterUserConfigDataPartialUpdate{},
			}
			userConf, err := service.PatchClusterConfig(ctx, cluster.ID.String(), clusterConfigPatchRequest)
			Expect(userConf).ShouldNot(BeNil())
			Expect(err).Should(BeNil())
			userResponseBody := userConf.Body.(api.GetPutPatchClusterConfigResponse)
			Expect(userResponseBody.ClusterId).Should(Equal(cluster.ID.String()))
			Expect(userResponseBody.TenantId).Should(Equal(int32(tenantId)))
			Expect(userResponseBody.ClusterId).Should(Equal(cluster.ID.String()))
			Expect(userResponseBody.Config).Should(Equal(api.ClusterUserConfigData{}))
		})
	})
	Describe("Set cluster status tests", func() {
		var postUpdateLookup chan struct{}

		expectStatusUpdate := func(status models.ClusterConfigStatus) {
			updatedConfig := clusterConfigTestConfig(cluster.ID, tenantId, true, status)
			clusterConfigDao.On("SetClusterConfigStatus", ctx, int32(tenantId), cluster.ID.String(), &status).Return(updatedConfig, nil)
			clusterConfigDao.On("GetClusterConfigByClusterId", mock.Anything, int32(tenantId), cluster.ID.String()).Return(updatedConfig, nil)
			lookupSignal := postUpdateLookup
			lookedUpCluster := cluster
			clusterDao.On("GetClusterByIdAndTenantId", mock.Anything, cluster.ID.String(), int32(tenantId), ext_api.VerbosityMetadata).
				Return(func(context.Context, string, int32, ext_api.Verbosity) (*models.Cluster, *api.Error) {
					lookupSignal <- struct{}{}
					return lookedUpCluster, nil
				})
		}

		BeforeEach(func() {
			postUpdateLookup = make(chan struct{}, 1)
		})

		It("Get config fully applied state reported", func() {
			called := make(chan struct{}, 1)
			clusterDeleter.On("ForceDeleteCluster", mock.Anything, cluster).Return(nil).Run(func(args mock.Arguments) {
				called <- struct{}{}
			})
			statusRequest := api.PutClusterConfigStatusRequest{
				Status: api.PutClusterConfigStatusRequestStatus{
					ActualConfig: api.ClusterFullConfigData{
						SystemConfig: api.ClusterSystemConfigData{
							Deactivated: true,
						},
						UserConfig: api.ClusterUserConfigData{},
					},
					Conditions: []api.Condition{
						{
							Type:               "Applied",
							Status:             "True",
							LastTransitionTime: time.Now().Add(-2 * time.Minute),
						},
						{
							Type:               "Applying",
							Status:             "True",
							LastTransitionTime: time.Now().Add(-3 * time.Minute),
						},
					},
				},
			}
			expectStatusUpdate(models.ClusterConfigStatus{ActualConfig: statusRequest.Status.ActualConfig, Conditions: statusRequest.Status.Conditions})
			resp, err := service.PutClusterConfigStatus(ctx, cluster.ID.String(), statusRequest)
			Expect(err).Should(BeNil())
			Expect(resp.Code).Should(Equal(http.StatusNoContent))

			userConf, err := service.GetClusterConfig(ctx, cluster.ID.String())
			Expect(err).Should(BeNil())
			userResponseBody := userConf.Body.(api.GetPutPatchClusterConfigResponse)
			Expect(userResponseBody.Status.ActualConfig).Should(Equal(api.ClusterUserConfigData{}))
			Expect(userResponseBody.Status.State).Should(Equal(string(models.ClusterStateApplied)))
			Expect(userResponseBody.Status.StateMessage).Should(Equal(string(models.ClusterStateMessageApplied)))
			Eventually(called, 5*time.Second, time.Second).Should(Receive(), "Force delete was called since cluster in deactivated state")
		})
		It("Get Config failed state reported", func() {
			clusterDeleter.On("ForceDeleteCluster", mock.Anything, mock.Anything).Return(nil).Maybe()
			statusRequest := api.PutClusterConfigStatusRequest{
				Status: api.PutClusterConfigStatusRequestStatus{
					ActualConfig: api.ClusterFullConfigData{
						SystemConfig: api.ClusterSystemConfigData{
							Deactivated: true,
						},
						UserConfig: api.ClusterUserConfigData{},
					},
					Conditions: []api.Condition{
						{
							Type:               "Applied",
							Status:             "False",
							LastTransitionTime: time.Now().Add(-2 * time.Minute),
						},
						{
							Type:               "Applying",
							Status:             "False",
							LastTransitionTime: time.Now().Add(-2 * time.Minute),
						},
					},
				},
			}
			expectStatusUpdate(models.ClusterConfigStatus{ActualConfig: statusRequest.Status.ActualConfig, Conditions: statusRequest.Status.Conditions})
			resp, err := service.PutClusterConfigStatus(ctx, cluster.ID.String(), statusRequest)
			Expect(err).Should(BeNil())
			Expect(resp.Code).Should(Equal(http.StatusNoContent))

			userConf, err := service.GetClusterConfig(ctx, cluster.ID.String())
			Expect(err).Should(BeNil())
			userResponseBody := userConf.Body.(api.GetPutPatchClusterConfigResponse)
			Expect(userResponseBody.Status.ActualConfig).Should(Equal(api.ClusterUserConfigData{}))
			Expect(userResponseBody.Status.State).Should(Equal(string(models.ClusterStateFailed)))
			Expect(userResponseBody.Status.StateMessage).Should(Equal(fmt.Sprintf(string(models.ClusterStateMessageFailed), "")))
			Eventually(postUpdateLookup, 5*time.Second).Should(Receive())
		})
		It("Get config only applying state reported", func() {
			clusterDeleter.On("ForceDeleteCluster", mock.Anything, mock.Anything).Return(nil).Maybe()
			statusRequest := api.PutClusterConfigStatusRequest{
				Status: api.PutClusterConfigStatusRequestStatus{
					ActualConfig: api.ClusterFullConfigData{
						SystemConfig: api.ClusterSystemConfigData{
							Deactivated: true,
						},
						UserConfig: api.ClusterUserConfigData{},
					},
					Conditions: []api.Condition{
						{
							Type:               "Applying",
							Status:             "True",
							LastTransitionTime: time.Now().Add(-2 * time.Minute),
						},
						{
							Type:               "Applied",
							Status:             "False",
							LastTransitionTime: time.Now().Add(-2 * time.Minute),
						},
					},
				},
			}
			expectStatusUpdate(models.ClusterConfigStatus{ActualConfig: statusRequest.Status.ActualConfig, Conditions: statusRequest.Status.Conditions})
			resp, err := service.PutClusterConfigStatus(ctx, cluster.ID.String(), statusRequest)
			Expect(err).Should(BeNil())
			Expect(resp.Code).Should(Equal(http.StatusNoContent))

			userConf, err := service.GetClusterConfig(ctx, cluster.ID.String())
			Expect(err).Should(BeNil())
			userResponseBody := userConf.Body.(api.GetPutPatchClusterConfigResponse)
			Expect(userResponseBody.Status.ActualConfig).Should(Equal(api.ClusterUserConfigData{}))
			Expect(userResponseBody.Status.State).Should(Equal(string(models.ClusterStateApplying)))
			Expect(userResponseBody.Status.StateMessage).Should(Equal(string(models.ClusterStateMessageApplying)))
			Eventually(postUpdateLookup, 5*time.Second).Should(Receive())
		})
	})
})
