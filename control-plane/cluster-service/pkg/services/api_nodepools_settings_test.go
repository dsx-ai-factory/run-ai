/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_test

import (
	"context"
	"errors"
	"net/http"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	authorization_api "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	authorization_utils "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/helpers"
	authorization_mocks "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/mocks"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	bc_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/mocks/pkg/clients/backend"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services"
	dao_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/mocks"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/settings"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/generated"
	org_unit_service_client_mock "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/mocks"
	orgunitstructs "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/structs"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	settingPkg "github.com/dsx-ai-factory/run-ai/runai-common-packages/setting"
	settingPkgMocks "github.com/dsx-ai-factory/run-ai/runai-common-packages/setting/mocks"
	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"k8s.io/utils/ptr"
)

var _ = Describe("ApiNodepoolsSettings - node pool settings from package", func() {
	var (
		ctx                context.Context
		clusterId          string
		clusterDao         *dao_mocks.ClusterDao
		nodepoolDao        *dao_mocks.NodepoolDao
		nodeDao            *dao_mocks.NodeDao
		networkTopologyDao *dao_mocks.NetworkTopologyDao
		orgClient          *org_unit_service_client_mock.IOrgUnitClient
		nodepoolService    api.NodePoolsAPIServicer
	)

	setNodepoolFlagsMock := func(cpuQuota, adjustableWeights bool) {
		settingMock := settingPkgMocks.NewSettingsManager(GinkgoT())
		settingMock.On("Get", mock.Anything, tenantIdStr, string(api.NODEPOOLSETTINGSKEYENUM_CPU_RESOURCES_QUOTA)).
			Return(&settings.CPUResourcesQuota{Enabled: cpuQuota}, nil)
		settingMock.On("Get", mock.Anything, tenantIdStr, string(api.NODEPOOLSETTINGSKEYENUM_PROJECT_MANUAL_OVER_QUOTA)).
			Return(&settings.ProjectManualOverQuota{Enabled: adjustableWeights}, nil)
		settingPkg.SetMock(settingMock)
	}

	BeforeEach(func() {
		ctx = createContext()
		clusterId = uuid.NewString()
		clusterDao = dao_mocks.NewClusterDao(GinkgoT())
		nodepoolDao = dao_mocks.NewNodepoolDao(GinkgoT())
		nodeDao = dao_mocks.NewNodeDao(GinkgoT())
		networkTopologyDao = dao_mocks.NewNetworkTopologyDao(GinkgoT())
		orgClient = org_unit_service_client_mock.NewIOrgUnitClient(GinkgoT())
		nodepoolService = services.NewNodePoolsApiService(&bc_mocks.TenantSettingsClient{}, orgClient, nil, clusterDao, nodepoolDao, nodeDao, networkTopologyDao)
	})

	Context("test cpu/weights is taken from settings on nodepool create/update", func() {
		It("retries default department initialization without recreating the configured pool", func() {
			setNodepoolFlagsMock(true, false)
			nodepoolDao.On("CreateNodepool", mock.Anything, mock.MatchedBy(func(np models.Nodepool) bool {
				return np.Name == services.NodepoolDefaultName && np.IsDefault && np.ClusterId.String() == clusterId &&
					np.AllowCpuQuota && !np.AllowAdjustableWeights && np.AllowQuota && np.AllowRanks
			})).Return(func(_ context.Context, np models.Nodepool) (models.Nodepool, error) {
				np.ID = 7
				return np, nil
			}).Once()
			orgClient.On("DefaultNodePoolCreated", mock.Anything, clusterId, "7", orgunitstructs.NodePoolCapabilities{Quota: true}).Return(errors.New("503 Service Unavailable")).Once()
			orgClient.On("DefaultNodePoolCreated", mock.Anything, clusterId, "7", orgunitstructs.NodePoolCapabilities{Quota: true}).Return(nil).Once()

			res, err := nodepoolService.ClusterNotification(ctx, api.ClusterNotification{
				Operation: api.NOTIFICATIONOPERATION_CREATE,
				Id:        clusterId,
				Name:      "cluster-for-np-setting",
			})
			Expect(err).To(BeNil(), "Expected cluster creation notification to succeed")
			Expect(res.Code).To(Equal(http.StatusNoContent), "Expected cluster creation notification to succeed")
		})

		It("nodepool create/update", func() {
			cluster := &models.Cluster{ID: uuid.MustParse(clusterId), Name: "cluster-for-np-setting", TenantId: 1}
			clusterDao.On("GetClusterByIdAndTenantId", mock.Anything, clusterId, int32(1), mock.Anything).Return(cluster, nil).Once()
			clusterDao.On("GetClusterVersion", mock.Anything, int32(1), cluster.ID).Return("", nil).Maybe()
			nodeDao.On("GetNodepoolsGpuTypes", mock.Anything, int32(1), mock.Anything, mock.Anything).Return(nil, nil)

			setNodepoolFlagsMock(true, false)
			var created models.Nodepool
			nodepoolDao.On("CreateNodepool", mock.Anything, mock.Anything).Return(func(_ context.Context, np models.Nodepool) (models.Nodepool, error) {
				np.ID = 11
				created = np
				return np, nil
			}).Once()
			orgClient.On("NodePoolCreated", mock.Anything, clusterId, "11", mock.Anything, orgunitstructs.NodePoolCapabilities{Quota: true}).Return(nil).Once()

			req := nodepoolCreateFields(clusterId, "np-weights-cpu-from-settings", nil)
			response, apiErr := nodepoolService.CreateNodepool(ctx, *req)
			Expect(apiErr).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusCreated))
			np := response.Body.(api.Nodepool)
			Expect(np.SchedulingCapabilities.CpuQuota).To(Equal(true))
			Expect(np.SchedulingCapabilities.AdjustableWeights).To(Equal(false))

			// PUT must preserve both settings without looking up tenant defaults.
			nodepoolDao.On("GetNodepoolById", mock.Anything, int32(1), np.Id).Return(created, nil).Once()
			nodepoolDao.On("UpdateNodepool", mock.Anything, mock.MatchedBy(func(updated models.Nodepool) bool {
				return updated.ID == created.ID && updated.AllowCpuQuota && !updated.AllowAdjustableWeights
			})).Return(func(_ context.Context, updated models.Nodepool) (models.Nodepool, error) {
				return updated, nil
			}).Once()

			updateReq := nodepoolUpdateFields("-ts", nil)
			updateResp, updateApiErr := nodepoolService.UpdateNodepool(ctx, np.Id, *updateReq)
			Expect(updateApiErr).To(BeNil())
			Expect(updateResp.Code).To(Equal(http.StatusOK))
			updatedNp := updateResp.Body.(api.Nodepool)
			Expect(updatedNp.SchedulingCapabilities.CpuQuota).To(BeTrue())
			Expect(updatedNp.SchedulingCapabilities.AdjustableWeights).To(BeFalse())
		})
	})

	Context("UpdateNodePoolSettingByKey propagates tenant settings to eligible node pools", func() {
		var settingsService api.SettingsAPIServicer
		var auth *authorization_mocks.IAuthorizationClient

		BeforeEach(func() {
			auth = authorization_mocks.NewIAuthorizationClient(GinkgoT())
			settingsService = services.NewSettingsService(orgClient, nodepoolDao, auth)
		})

		setNodePoolSettingMock := func(key api.NodePoolSettingsKeyEnum, expectedValue interface{}) {
			settingMock := settingPkgMocks.NewSettingsManager(GinkgoT())
			settingMock.On("Update", mock.Anything, tenantIdStr, string(key), true, expectedValue).Return(nil)
			settingPkg.SetMock(settingMock)
		}

		It("enabling cpuResourcesQuota sets AllowCpuQuota on tenant nodepools where quota is allowed", func() {
			setNodePoolSettingMock(api.NODEPOOLSETTINGSKEYENUM_CPU_RESOURCES_QUOTA, settings.CPUResourcesQuota{Enabled: true})
			nodepoolDao.On("UpdateSystemSettingsOnTenantNodepools", mock.Anything, int32(1), map[string]bool{dao.CpuQuotaSystemSettingFlag: true}).Return(nil).Once()

			resp, err := settingsService.UpdateNodePoolSettingByKey(ctx,
				api.NODEPOOLSETTINGSKEYENUM_CPU_RESOURCES_QUOTA, api.UpdateNodePoolSettingByKeyRequest{Enabled: ptr.To(true)}, "")
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusOK))
		})

		enableWeights := func() int {
			resp, err := settingsService.UpdateNodePoolSettingByKey(ctx, api.NODEPOOLSETTINGSKEYENUM_PROJECT_MANUAL_OVER_QUOTA, api.UpdateNodePoolSettingByKeyRequest{Enabled: ptr.To(true)}, "")
			Expect(err).NotTo(HaveOccurred())
			return resp.Code
		}
		It("checks every affected cluster before resetting any pool", func() {
			pools := []models.Nodepool{
				{ID: 1, TenantId: 1, ClusterId: uuid.MustParse(clusterId), AllowQuota: true},
				{ID: 2, TenantId: 1, ClusterId: uuid.New(), AllowQuota: true},
			}
			nodepoolDao.On("GetNodepoolsForTenants", mock.Anything, []string{tenantIdStr}, mock.Anything).Return(pools, nil).Once()
			auth.On("GetPermittedScopes", mock.Anything, mock.Anything, ptr.To(authorization_api.ACTION_UPDATE)).
				Return(&authorization_api.PermittedScopesActions{Update: authorization_api.PermittedScopes{Clusters: []string{clusterId}}}, http.StatusOK, nil)
			Expect(enableWeights()).To(Equal(http.StatusForbidden))
		})
		DescribeTable("resumes weight propagation only for pending quota pools", func(checkpointFails bool) {
			setNodePoolSettingMock(api.NODEPOOLSETTINGSKEYENUM_PROJECT_MANUAL_OVER_QUOTA, settings.ProjectManualOverQuota{Enabled: true})
			first := models.Nodepool{ID: 1, TenantId: 1, ClusterId: uuid.MustParse(clusterId), AllowQuota: true}
			second := first
			second.ID = 2
			other := first
			other.AllowQuota = false
			other.ID = 3
			nodepoolDao.On("GetNodepoolsForTenants", mock.Anything, []string{tenantIdStr}, mock.Anything).Return([]models.Nodepool{first, other, second}, nil).Once()
			first.AllowAdjustableWeights = true
			nodepoolDao.On("GetNodepoolsForTenants", mock.Anything, []string{tenantIdStr}, mock.Anything).Return([]models.Nodepool{first, other, second}, nil).Once()
			for _, resource := range []authorization_api.ResourceType{authorization_api.RESOURCETYPE_PROJECT, authorization_api.RESOURCETYPE_DEPARTMENT} {
				auth.On("GetPermittedScopes", mock.Anything, resource, ptr.To(authorization_api.ACTION_UPDATE)).
					Return(&authorization_api.PermittedScopesActions{Update: authorization_api.PermittedScopes{System: ptr.To(true)}}, http.StatusOK, nil).Twice()
			}
			action := openapi.NODEPOOLRESOURCESRESETACTION_WEIGHTS_FROM_QUOTA
			orgClient.On("NodePoolResetResources", mock.Anything, clusterId, "1", action).Return(nil).Once()
			nodepoolDao.On("SetPoolWeights", mock.Anything, int32(1), int32(1), true).Return(nil).Once()
			if checkpointFails {
				orgClient.On("NodePoolResetResources", mock.Anything, clusterId, "2", action).Return(nil).Once()
				nodepoolDao.On("SetPoolWeights", mock.Anything, int32(1), int32(2), true).Return(errors.New("save failed")).Once()
			} else {
				orgClient.On("NodePoolResetResources", mock.Anything, clusterId, "2", action).Return(errors.New("unavailable")).Once()
			}
			Expect(enableWeights()).To(Equal(http.StatusServiceUnavailable))
			orgClient.On("NodePoolResetResources", mock.Anything, clusterId, "2", action).Return(nil).Once()
			nodepoolDao.On("SetPoolWeights", mock.Anything, int32(1), int32(2), true).Return(nil).Once()
			Expect(enableWeights()).To(Equal(http.StatusOK))
		},
			Entry("when the reset fails", false),
			Entry("when the pool flag cannot be saved after reset", true),
		)

		It("disables adjustable weights only on quota pools and leaves stored weights intact", func() {
			key := api.NODEPOOLSETTINGSKEYENUM_PROJECT_MANUAL_OVER_QUOTA
			setNodePoolSettingMock(key, settings.ProjectManualOverQuota{Enabled: false})
			pools := []models.Nodepool{
				{ID: 1, TenantId: 1, AllowQuota: true, AllowAdjustableWeights: true},
				{ID: 2, TenantId: 1, AllowQuota: false, AllowAdjustableWeights: true},
				{ID: 3, TenantId: 1, AllowQuota: true, AllowAdjustableWeights: false},
			}
			nodepoolDao.On("GetNodepoolsForTenants", mock.Anything, []string{tenantIdStr}, mock.Anything).Return(pools, nil).Once()
			nodepoolDao.On("SetPoolWeights", mock.Anything, int32(1), int32(1), false).Return(nil).Once()

			resp, err := settingsService.UpdateNodePoolSettingByKey(ctx, key, api.UpdateNodePoolSettingByKeyRequest{Enabled: ptr.To(false)}, "")
			Expect(err).NotTo(HaveOccurred())
			Expect(resp.Code).To(Equal(http.StatusOK))
			orgClient.AssertNotCalled(GinkgoT(), "NodePoolResetResources", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		})

		It("disabling cpuResourcesQuota clears AllowCpuQuota on all tenant nodepools", func() {
			setNodePoolSettingMock(api.NODEPOOLSETTINGSKEYENUM_CPU_RESOURCES_QUOTA, settings.CPUResourcesQuota{Enabled: false})
			nodepoolDao.On("UpdateSystemSettingsOnTenantNodepools", mock.Anything, int32(1), map[string]bool{dao.CpuQuotaSystemSettingFlag: false}).Return(nil).Once()
			orgClient.On("UpdateOrgUnitSettings", mock.Anything, dao.CpuQuotaSystemSettingFlag, "false").Return(nil).Once()

			resp, err := settingsService.UpdateNodePoolSettingByKey(ctx,
				api.NODEPOOLSETTINGSKEYENUM_CPU_RESOURCES_QUOTA, api.UpdateNodePoolSettingByKeyRequest{Enabled: ptr.To(false)}, "")
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusOK))
		})
	})
})

// createContextForTenant duplicates createContext with different tenant id
func createContextForTenant(tenantIdStr string, subject string) context.Context {
	ctx := context.Background()
	ctx = context.WithValue(ctx, runaictx.CfTenantId, tenantIdStr)
	ctx = context.WithValue(ctx, runaictx.CfSubjectID, subject)
	ctx = context.WithValue(ctx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{
		Tenants: []string{tenantIdStr},
	})
	ctx = addAuditToCtx(ctx)
	return ctx
}
