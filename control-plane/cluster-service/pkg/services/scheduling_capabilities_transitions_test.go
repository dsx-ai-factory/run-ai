/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_test

import (
	"errors"
	"fmt"
	"net/http"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
	"k8s.io/utils/ptr"

	authorization_api "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	authorization_mocks "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/mocks"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	bc_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/mocks/pkg/clients/backend"
	cluster_config "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/settings"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/generated"
	org_unit_service_client_mock "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/mocks"
	runai_config "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	settingPkg "github.com/dsx-ai-factory/run-ai/runai-common-packages/setting"
	settingPkgMocks "github.com/dsx-ai-factory/run-ai/runai-common-packages/setting/mocks"
)

var _ = Describe("Nodepool scheduling capability transitions", Ordered, func() {
	clusterDao := dao.NewClusterDao()
	nodepoolDao := dao.NewNodepoolDao()
	nodeDao := dao.NewNodeDao()
	networkTopologyDao := dao.NewNetworkTopologyDao()

	ctx := createContext()
	var clusterId string
	var createdNodepools []api.Nodepool
	var orgClient *org_unit_service_client_mock.IOrgUnitClient
	var authorizationClient *authorization_mocks.IAuthorizationClient
	var nodepoolService api.NodePoolsAPIServicer

	BeforeAll(func() {
		cluster, err := clusterDao.CreateCluster(ctx, &models.Cluster{Name: "cluster-for-np-capabilities", TenantId: tenantId, Domain: "xyz", Version: "v2.24"})
		Expect(err).To(BeNil())
		clusterId = cluster.ID.String()
		Expect(runai_config.Set(&cluster_config.EditableNodepoolCapabilities{Enabled: true})).To(Succeed())
	})

	AfterAll(func() {
		Expect(runai_config.Set(&cluster_config.EditableNodepoolCapabilities{Enabled: false})).To(Succeed())
		deleteNodepools(createdNodepools)
		_ = clusterDao.DeleteCluster(ctx, clusterId, tenantId)
	})

	useTenantSettings := func(cpuQuota, adjustableWeights bool) {
		settingsMock := settingPkgMocks.NewSettingsManager(GinkgoT())
		settingsMock.On("Get", mock.Anything, tenantIdStr, string(api.NODEPOOLSETTINGSKEYENUM_CPU_RESOURCES_QUOTA)).
			Return(&settings.CPUResourcesQuota{Enabled: cpuQuota}, nil).Maybe()
		settingsMock.On("Get", mock.Anything, tenantIdStr, string(api.NODEPOOLSETTINGSKEYENUM_PROJECT_MANUAL_OVER_QUOTA)).
			Return(&settings.ProjectManualOverQuota{Enabled: adjustableWeights}, nil).Maybe()
		settingPkg.SetMock(settingsMock)
	}

	BeforeEach(func() {
		useTenantSettings(false, false)
		tenantSettingsClient := &bc_mocks.TenantSettingsClient{}
		tenantSettingsClient.On("GetOPRSetting", mock.Anything).Return(true, nil)
		orgClient = org_unit_service_client_mock.NewIOrgUnitClient(GinkgoT())
		orgClient.On("NodePoolCreated", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
		authorizationClient = authorization_mocks.NewIAuthorizationClient(GinkgoT())
		nodepoolService = services.NewNodePoolsApiService(tenantSettingsClient, orgClient, authorizationClient, clusterDao, nodepoolDao, nodeDao, networkTopologyDao)
	})

	createNodepool := func(onCluster string) api.Nodepool {
		suffix := fmt.Sprintf("-capabilities-%d", len(createdNodepools))
		response, err := nodepoolService.CreateNodepool(ctx, *nodepoolCreateFields(onCluster, suffix, nil))
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusCreated))
		np := response.Body.(api.Nodepool)
		createdNodepools = append(createdNodepools, np)
		return np
	}

	patchCapabilities := func(nodepoolId string, capabilities api.SchedulingCapabilitiesNullable) api.ImplResponse {
		response, err := nodepoolService.PatchNodepool(ctx, nodepoolId, api.NodepoolUpdateFields{SchedulingCapabilities: capabilities})
		Expect(err).To(BeNil())
		return response
	}

	storedCapabilities := func(nodepoolId string) api.SchedulingCapabilities {
		response, err := nodepoolService.GetNodepool(ctx, nodepoolId)
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusOK))
		return response.Body.(api.Nodepool).SchedulingCapabilities
	}

	expectSummary := func(nodepoolId string, summaryType openapi.OrgUnitsNodepoolSummaryType, result []openapi.OrgUnitsNodepoolSummaryInner, err error) {
		orgClient.On("NodePoolSummary", mock.Anything, nodepoolId, summaryType).Return(result, err).Once()
	}

	expectReset := func(nodepoolId string, action openapi.NodepoolResourcesResetAction, err error) {
		orgClient.On("NodePoolResetResources", mock.Anything, clusterId, nodepoolId, action).Return(err).Once()
	}

	expectUpdatedNotification := func(nodepoolId string, err error) {
		orgClient.On("NodePoolUpdated", mock.Anything, clusterId, nodepoolId).Return(err).Once()
	}

	permitUpdate := func(resourceType authorization_api.ResourceType, scopes authorization_api.PermittedScopes) {
		authorizationClient.On("GetPermittedScopes", mock.Anything, resourceType, ptr.To(authorization_api.ACTION_UPDATE)).
			Return(&authorization_api.PermittedScopesActions{Update: scopes}, http.StatusOK, nil).Once()
	}

	permitResets := func() {
		permitUpdate(authorization_api.RESOURCETYPE_DEPARTMENT, authorization_api.PermittedScopes{System: ptr.To(true)})
		permitUpdate(authorization_api.RESOURCETYPE_PROJECT, authorization_api.PermittedScopes{System: ptr.To(true)})
	}

	turnOnCpuQuotaAndWeights := func(nodepoolId string) {
		permitResets()
		expectReset(nodepoolId, openapi.NODEPOOLRESOURCESRESETACTION_WEIGHTS_FROM_QUOTA, nil)
		expectUpdatedNotification(nodepoolId, nil)
		response := patchCapabilities(nodepoolId, api.SchedulingCapabilitiesNullable{CpuQuota: ptr.To(true), AdjustableWeights: ptr.To(true)})
		Expect(response.Code).To(Equal(http.StatusOK))
	}

	It("creates a nodepool with the requested capabilities", func() {
		fields := nodepoolCreateFields(clusterId, fmt.Sprintf("-capabilities-%d", len(createdNodepools)), nil)
		fields.SchedulingCapabilities = api.SchedulingCapabilitiesNullable{
			AdjustableWeights: ptr.To(true), Quota: ptr.To(false), Ranks: ptr.To(false), CpuQuota: ptr.To(false),
		}
		response, err := nodepoolService.CreateNodepool(ctx, *fields)
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusCreated))
		np := response.Body.(api.Nodepool)
		createdNodepools = append(createdNodepools, np)

		Expect(np.SchedulingCapabilities).To(Equal(api.SchedulingCapabilities{AdjustableWeights: true}))
		Expect(storedCapabilities(np.Id)).To(Equal(api.SchedulingCapabilities{AdjustableWeights: true}))
	})

	It("refuses to create a nodepool with cpuQuota on and quota off", func() {
		fields := nodepoolCreateFields(clusterId, fmt.Sprintf("-capabilities-%d", len(createdNodepools)), nil)
		fields.SchedulingCapabilities = api.SchedulingCapabilitiesNullable{Quota: ptr.To(false), CpuQuota: ptr.To(true)}
		response, err := nodepoolService.CreateNodepool(ctx, *fields)
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusBadRequest))
	})

	It("turns flags on, resetting the weights from quota as they become adjustable", func() {
		np := createNodepool(clusterId)
		turnOnCpuQuotaAndWeights(np.Id)

		stored := storedCapabilities(np.Id)
		Expect(stored.CpuQuota).To(BeTrue())
		Expect(stored.AdjustableWeights).To(BeTrue())
	})

	It("falls back to the defaults on a PUT without schedulingCapabilities, keeping the weights mode", func() {
		np := createNodepool(clusterId)
		turnOnCpuQuotaAndWeights(np.Id)
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_CPU_QUOTAS_TO_DEFAULT, nil)

		response, err := nodepoolService.UpdateNodepool(ctx, np.Id, *nodepoolUpdateFields("-capabilities-put", nil))
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusOK))

		stored := storedCapabilities(np.Id)
		Expect(stored.Quota).To(BeTrue())
		Expect(stored.Ranks).To(BeTrue())
		Expect(stored.CpuQuota).To(BeFalse())
		Expect(stored.AdjustableWeights).To(BeTrue())
	})

	It("keeps automatic weights on a PUT without adjustableWeights while the tenant setting is on", func() {
		np := createNodepool(clusterId)
		useTenantSettings(false, true)

		fields := nodepoolUpdateFields(fmt.Sprintf("-capabilities-put-keep-%d", len(createdNodepools)), nil)
		fields.SchedulingCapabilities = api.SchedulingCapabilitiesNullable{Ranks: ptr.To(true)}
		response, err := nodepoolService.UpdateNodepool(ctx, np.Id, *fields)
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusOK))

		Expect(storedCapabilities(np.Id).AdjustableWeights).To(BeFalse())
		orgClient.AssertNotCalled(GinkgoT(), "NodePoolResetResources", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})

	It("resets the weights from quota when quota and custom weights turn on together", func() {
		fields := nodepoolCreateFields(clusterId, fmt.Sprintf("-capabilities-%d", len(createdNodepools)), nil)
		fields.SchedulingCapabilities = api.SchedulingCapabilitiesNullable{Quota: ptr.To(false), AdjustableWeights: ptr.To(false)}
		response, err := nodepoolService.CreateNodepool(ctx, *fields)
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusCreated))
		np := response.Body.(api.Nodepool)
		createdNodepools = append(createdNodepools, np)
		permitResets()
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_WEIGHTS_FROM_QUOTA, nil)
		expectUpdatedNotification(np.Id, nil)

		response = patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Quota: ptr.To(true), AdjustableWeights: ptr.To(true)})
		Expect(response.Code).To(Equal(http.StatusOK))

		stored := storedCapabilities(np.Id)
		Expect(stored.Quota).To(BeTrue())
		Expect(stored.AdjustableWeights).To(BeTrue())
	})

	It("resets the org-unit CPU quotas when cpuQuota turns off, and keeps weights when weights turn off", func() {
		np := createNodepool(clusterId)
		turnOnCpuQuotaAndWeights(np.Id)
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_CPU_QUOTAS_TO_DEFAULT, nil)
		expectUpdatedNotification(np.Id, nil)

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{CpuQuota: ptr.To(false), AdjustableWeights: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusOK))

		stored := storedCapabilities(np.Id)
		Expect(stored.CpuQuota).To(BeFalse())
		Expect(stored.AdjustableWeights).To(BeFalse())
	})

	It("does not save the nodepool when a reset fails", func() {
		np := createNodepool(clusterId)
		turnOnCpuQuotaAndWeights(np.Id)
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_CPU_QUOTAS_TO_DEFAULT, errors.New("org-unit-service is down"))

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{CpuQuota: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusServiceUnavailable))
		Expect(storedCapabilities(np.Id).CpuQuota).To(BeTrue())
	})

	It("turns weights off on a PUT without resetting any org unit", func() {
		np := createNodepool(clusterId)
		turnOnCpuQuotaAndWeights(np.Id)
		expectUpdatedNotification(np.Id, nil)

		fields := nodepoolUpdateFields(fmt.Sprintf("-capabilities-put-off-%d", len(createdNodepools)), nil)
		fields.SchedulingCapabilities = api.SchedulingCapabilitiesNullable{CpuQuota: ptr.To(true), AdjustableWeights: ptr.To(false)}
		response, err := nodepoolService.UpdateNodepool(ctx, np.Id, *fields)
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusOK))

		orgClient.AssertNumberOfCalls(GinkgoT(), "NodePoolResetResources", 1)

		stored := storedCapabilities(np.Id)
		Expect(stored.AdjustableWeights).To(BeFalse())
		Expect(stored.CpuQuota).To(BeTrue())
	})

	It("names the resets already done when the nodepool save fails", func() {
		taken := createNodepool(clusterId)
		np := createNodepool(clusterId)
		turnOnCpuQuotaAndWeights(np.Id)
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_CPU_QUOTAS_TO_DEFAULT, nil)

		fields := api.NodepoolUpdateFields{
			LabelKey:               ptr.To(taken.LabelKey),
			LabelValue:             ptr.To(taken.LabelValue),
			SchedulingCapabilities: api.SchedulingCapabilitiesNullable{CpuQuota: ptr.To(false)},
		}
		response, err := nodepoolService.UpdateNodepool(ctx, np.Id, fields)
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusConflict))
		Expect(response.Body.(api.Error).Message).To(ContainSubstring("Already reset: CPU_QUOTAS_TO_DEFAULT"))
		Expect(storedCapabilities(np.Id).CpuQuota).To(BeTrue())
	})

	It("refuses to turn quota off while cpuQuota stays on", func() {
		np := createNodepool(clusterId)
		turnOnCpuQuotaAndWeights(np.Id)

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Quota: ptr.To(false), Limits: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusBadRequest))
		Expect(storedCapabilities(np.Id).Quota).To(BeTrue())
	})

	It("refuses to turn quota off while org units have quota, and lists them", func() {
		np := createNodepool(clusterId)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_QUOTA, []openapi.OrgUnitsNodepoolSummaryInner{
			{Type: ptr.To("project"), Name: ptr.To("team-a")},
			{Type: ptr.To("department"), Name: ptr.To("research")},
		}, nil)

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Quota: ptr.To(false), Limits: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusBadRequest))
		message := response.Body.(api.Error).Message
		Expect(message).To(ContainSubstring("project team-a, department research"))
		Expect(message).To(ContainSubstring("QUOTAS_TO_DEFAULT"))
		Expect(storedCapabilities(np.Id).Quota).To(BeTrue())
	})

	It("checks every flag before it resets any org unit", func() {
		np := createNodepool(clusterId)
		turnOnCpuQuotaAndWeights(np.Id)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_QUOTA, []openapi.OrgUnitsNodepoolSummaryInner{
			{Type: ptr.To("project"), Name: ptr.To("team-a")},
		}, nil)

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Quota: ptr.To(false), CpuQuota: ptr.To(false), Limits: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusBadRequest))
		orgClient.AssertNumberOfCalls(GinkgoT(), "NodePoolResetResources", 1)
		Expect(storedCapabilities(np.Id).CpuQuota).To(BeTrue())
	})

	It("turns quota and cpuQuota off together when no org unit has quota", func() {
		np := createNodepool(clusterId)
		turnOnCpuQuotaAndWeights(np.Id)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_QUOTA, nil, nil)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_LIMIT, nil, nil)
		permitResets()
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_CPU_QUOTAS_TO_DEFAULT, nil)
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_NEGATIVE_WEIGHTS_TO_DEFAULT, nil)

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Quota: ptr.To(false), CpuQuota: ptr.To(false), Limits: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusOK))

		stored := storedCapabilities(np.Id)
		Expect(stored.Quota).To(BeFalse())
		Expect(stored.CpuQuota).To(BeFalse())
		Expect(stored.Limits).To(BeFalse())
	})

	turnQuotaOff := func(nodepoolId string) {
		expectSummary(nodepoolId, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_QUOTA, nil, nil)
		expectSummary(nodepoolId, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_LIMIT, nil, nil)
		response := patchCapabilities(nodepoolId, api.SchedulingCapabilitiesNullable{Quota: ptr.To(false), Limits: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusOK))
	}

	It("resets the departments' negative weights when weights turn on for a nodepool without quota", func() {
		np := createNodepool(clusterId)
		turnQuotaOff(np.Id)
		permitResets()
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_NEGATIVE_WEIGHTS_TO_DEFAULT, nil)
		expectUpdatedNotification(np.Id, nil)

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{AdjustableWeights: ptr.To(true)})
		Expect(response.Code).To(Equal(http.StatusOK))
		Expect(storedCapabilities(np.Id).AdjustableWeights).To(BeTrue())
	})

	It("refuses to turn weights on for a nodepool without quota when the caller can't update departments at the cluster scope", func() {
		np := createNodepool(clusterId)
		turnQuotaOff(np.Id)
		permitUpdate(authorization_api.RESOURCETYPE_DEPARTMENT, authorization_api.PermittedScopes{Departments: []string{"4500001"}})

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{AdjustableWeights: ptr.To(true)})
		Expect(response.Code).To(Equal(http.StatusForbidden))
		Expect(response.Body.(api.Error).Message).To(ContainSubstring("negative department and project weight"))
		orgClient.AssertNotCalled(GinkgoT(), "NodePoolResetResources", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		Expect(storedCapabilities(np.Id).AdjustableWeights).To(BeFalse())
	})

	It("checks the department weights permission before it resets the CPU quotas", func() {
		np := createNodepool(clusterId)
		turnOnCpuQuotaAndWeights(np.Id)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_QUOTA, nil, nil)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_LIMIT, nil, nil)
		permitUpdate(authorization_api.RESOURCETYPE_DEPARTMENT, authorization_api.PermittedScopes{System: ptr.To(true)})
		permitUpdate(authorization_api.RESOURCETYPE_PROJECT, authorization_api.PermittedScopes{Departments: []string{"4500001"}})

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Quota: ptr.To(false), CpuQuota: ptr.To(false), Limits: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusForbidden))
		orgClient.AssertNumberOfCalls(GinkgoT(), "NodePoolResetResources", 1)
		Expect(storedCapabilities(np.Id).Quota).To(BeTrue())
	})

	It("leaves the departments' weights alone when quota turns off with weights off", func() {
		np := createNodepool(clusterId)
		turnQuotaOff(np.Id)
		Expect(storedCapabilities(np.Id).Quota).To(BeFalse())
	})

	It("resets every weight from its quota before weights turn on for a nodepool with quota", func() {
		np := createNodepool(clusterId)
		permitResets()
		saved := false
		orgClient.On("NodePoolResetResources", mock.Anything, clusterId, np.Id, openapi.NODEPOOLRESOURCESRESETACTION_WEIGHTS_FROM_QUOTA).
			Run(func(mock.Arguments) { saved = storedCapabilities(np.Id).AdjustableWeights }).Return(nil).Once()
		expectUpdatedNotification(np.Id, nil)

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{AdjustableWeights: ptr.To(true)})
		Expect(response.Code).To(Equal(http.StatusOK))
		Expect(saved).To(BeFalse())
		Expect(storedCapabilities(np.Id).AdjustableWeights).To(BeTrue())
	})

	It("resets every weight from its quota when a PUT turns weights on for a nodepool with quota", func() {
		np := createNodepool(clusterId)
		permitResets()
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_WEIGHTS_FROM_QUOTA, nil)
		expectUpdatedNotification(np.Id, nil)

		fields := nodepoolUpdateFields(fmt.Sprintf("-capabilities-put-quota-weights-%d", len(createdNodepools)), nil)
		fields.SchedulingCapabilities = api.SchedulingCapabilitiesNullable{AdjustableWeights: ptr.To(true)}
		response, err := nodepoolService.UpdateNodepool(ctx, np.Id, *fields)
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusOK))
		Expect(storedCapabilities(np.Id).AdjustableWeights).To(BeTrue())
	})

	It("refuses to turn on weights for a nodepool with quota when the caller can't update every project in the cluster", func() {
		np := createNodepool(clusterId)
		permitUpdate(authorization_api.RESOURCETYPE_DEPARTMENT, authorization_api.PermittedScopes{System: ptr.To(true)})
		permitUpdate(authorization_api.RESOURCETYPE_PROJECT, authorization_api.PermittedScopes{Departments: []string{"4500001"}})

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{AdjustableWeights: ptr.To(true)})
		Expect(response.Code).To(Equal(http.StatusForbidden))
		Expect(response.Body.(api.Error).Message).To(ContainSubstring("weight from its quota"))
		orgClient.AssertNotCalled(GinkgoT(), "NodePoolResetResources", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		Expect(storedCapabilities(np.Id).AdjustableWeights).To(BeFalse())
	})

	It("keeps weights derived from quota when resetting them fails", func() {
		np := createNodepool(clusterId)
		permitResets()
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_WEIGHTS_FROM_QUOTA, errors.New("org-unit-service is down"))

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{AdjustableWeights: ptr.To(true)})
		Expect(response.Code).To(Equal(http.StatusServiceUnavailable))
		Expect(storedCapabilities(np.Id).AdjustableWeights).To(BeFalse())
	})

	It("keeps the weights set without quota when quota turns on", func() {
		np := createNodepool(clusterId)
		turnQuotaOff(np.Id)
		permitResets()
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_NEGATIVE_WEIGHTS_TO_DEFAULT, nil)
		expectUpdatedNotification(np.Id, nil)
		Expect(patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{AdjustableWeights: ptr.To(true)}).Code).To(Equal(http.StatusOK))

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Quota: ptr.To(true)})
		Expect(response.Code).To(Equal(http.StatusOK))
		Expect(storedCapabilities(np.Id).Quota).To(BeTrue())
	})

	It("does not save the nodepool when the department weights reset fails", func() {
		np := createNodepool(clusterId)
		turnQuotaOff(np.Id)
		permitResets()
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_NEGATIVE_WEIGHTS_TO_DEFAULT, errors.New("org-unit-service is down"))

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{AdjustableWeights: ptr.To(true)})
		Expect(response.Code).To(Equal(http.StatusServiceUnavailable))
		Expect(storedCapabilities(np.Id).AdjustableWeights).To(BeFalse())
	})

	It("resets the departments' negative weights when a PUT turns weights on for a nodepool without quota", func() {
		np := createNodepool(clusterId)
		turnQuotaOff(np.Id)
		permitResets()
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_NEGATIVE_WEIGHTS_TO_DEFAULT, nil)
		expectUpdatedNotification(np.Id, nil)

		fields := nodepoolUpdateFields(fmt.Sprintf("-capabilities-put-weights-%d", len(createdNodepools)), nil)
		fields.SchedulingCapabilities = api.SchedulingCapabilitiesNullable{Quota: ptr.To(false), Limits: ptr.To(false), AdjustableWeights: ptr.To(true)}
		response, err := nodepoolService.UpdateNodepool(ctx, np.Id, *fields)
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusOK))
		Expect(storedCapabilities(np.Id).AdjustableWeights).To(BeTrue())
	})

	It("names the CPU quota reset already done when the department weights reset fails", func() {
		np := createNodepool(clusterId)
		turnOnCpuQuotaAndWeights(np.Id)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_QUOTA, nil, nil)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_LIMIT, nil, nil)
		permitResets()
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_CPU_QUOTAS_TO_DEFAULT, nil)
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_NEGATIVE_WEIGHTS_TO_DEFAULT, errors.New("org-unit-service is down"))

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Quota: ptr.To(false), CpuQuota: ptr.To(false), Limits: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusServiceUnavailable))
		Expect(response.Body.(api.Error).Message).To(ContainSubstring("Already reset: CPU_QUOTAS_TO_DEFAULT"))
		Expect(storedCapabilities(np.Id).Quota).To(BeTrue())
	})

	withLimits := []openapi.OrgUnitsNodepoolSummaryInner{{Type: ptr.To("project"), Name: ptr.To("team-c")}}

	It("resets the org units' limits when limits turns off and the caller may update departments and projects at the cluster scope", func() {
		np := createNodepool(clusterId)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_LIMIT, withLimits, nil)
		permitUpdate(authorization_api.RESOURCETYPE_DEPARTMENT, authorization_api.PermittedScopes{Clusters: []string{clusterId}})
		permitUpdate(authorization_api.RESOURCETYPE_PROJECT, authorization_api.PermittedScopes{Tenants: []string{tenantIdStr}})
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_LIMITS_TO_DEFAULT, nil)

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Limits: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusOK))
		Expect(storedCapabilities(np.Id).Limits).To(BeFalse())
	})

	It("refuses to turn limits off when the caller can't update projects at the cluster scope, and lists the org units", func() {
		np := createNodepool(clusterId)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_LIMIT, withLimits, nil)
		permitUpdate(authorization_api.RESOURCETYPE_DEPARTMENT, authorization_api.PermittedScopes{System: ptr.To(true)})
		permitUpdate(authorization_api.RESOURCETYPE_PROJECT, authorization_api.PermittedScopes{Departments: []string{"4500001"}})

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Limits: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusForbidden))
		Expect(response.Body.(api.Error).Message).To(ContainSubstring("project team-c"))
		Expect(response.Body.(api.Error).Message).To(ContainSubstring("at the cluster scope or wider"))
		orgClient.AssertNotCalled(GinkgoT(), "NodePoolResetResources", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		Expect(storedCapabilities(np.Id).Limits).To(BeTrue())
	})

	It("does not save the nodepool when the limits reset fails", func() {
		np := createNodepool(clusterId)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_LIMIT, withLimits, nil)
		permitUpdate(authorization_api.RESOURCETYPE_DEPARTMENT, authorization_api.PermittedScopes{System: ptr.To(true)})
		permitUpdate(authorization_api.RESOURCETYPE_PROJECT, authorization_api.PermittedScopes{System: ptr.To(true)})
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_LIMITS_TO_DEFAULT, errors.New("boom"))

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Limits: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusServiceUnavailable))
		Expect(storedCapabilities(np.Id).Limits).To(BeTrue())
	})

	It("turns limits off and on again when no org unit has limits", func() {
		np := createNodepool(clusterId)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_LIMIT, nil, nil)

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Limits: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusOK))
		Expect(storedCapabilities(np.Id).Limits).To(BeFalse())

		response = patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Limits: ptr.To(true)})
		Expect(response.Code).To(Equal(http.StatusOK))
		Expect(storedCapabilities(np.Id).Limits).To(BeTrue())
	})

	It("turns quota off and keeps the org units' GPU limits while limits stays on", func() {
		np := createNodepool(clusterId)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_QUOTA, nil, nil)

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Quota: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusOK))
		orgClient.AssertNotCalled(GinkgoT(), "NodePoolResetResources", mock.Anything, mock.Anything, mock.Anything, mock.Anything)

		stored := storedCapabilities(np.Id)
		Expect(stored.Quota).To(BeFalse())
		Expect(stored.Limits).To(BeTrue())
	})

	It("resets the org units' limits when quota and limits turn off together", func() {
		np := createNodepool(clusterId)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_QUOTA, nil, nil)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_LIMIT, withLimits, nil)
		permitUpdate(authorization_api.RESOURCETYPE_DEPARTMENT, authorization_api.PermittedScopes{System: ptr.To(true)})
		permitUpdate(authorization_api.RESOURCETYPE_PROJECT, authorization_api.PermittedScopes{System: ptr.To(true)})
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_LIMITS_TO_DEFAULT, nil)

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Quota: ptr.To(false), Limits: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusOK))

		stored := storedCapabilities(np.Id)
		Expect(stored.Quota).To(BeFalse())
		Expect(stored.Limits).To(BeFalse())
	})

	It("resets the org units' limits when limits turns off on a nodepool without quota", func() {
		np := createNodepool(clusterId)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_QUOTA, nil, nil)
		Expect(patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Quota: ptr.To(false)}).Code).To(Equal(http.StatusOK))

		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_HAS_LIMIT, withLimits, nil)
		permitUpdate(authorization_api.RESOURCETYPE_DEPARTMENT, authorization_api.PermittedScopes{System: ptr.To(true)})
		permitUpdate(authorization_api.RESOURCETYPE_PROJECT, authorization_api.PermittedScopes{System: ptr.To(true)})
		expectReset(np.Id, openapi.NODEPOOLRESOURCESRESETACTION_LIMITS_TO_DEFAULT, nil)

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Limits: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusOK))
		Expect(storedCapabilities(np.Id).Limits).To(BeFalse())
	})

	It("turns limits on for a nodepool without quota", func() {
		fields := nodepoolCreateFields(clusterId, fmt.Sprintf("-capabilities-%d", len(createdNodepools)), nil)
		fields.SchedulingCapabilities = api.SchedulingCapabilitiesNullable{Quota: ptr.To(false)}
		response, err := nodepoolService.CreateNodepool(ctx, *fields)
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusCreated))
		np := response.Body.(api.Nodepool)
		createdNodepools = append(createdNodepools, np)
		Expect(np.SchedulingCapabilities.Limits).To(BeFalse())

		Expect(patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Limits: ptr.To(true)}).Code).To(Equal(http.StatusOK))

		stored := storedCapabilities(np.Id)
		Expect(stored.Quota).To(BeFalse())
		Expect(stored.Limits).To(BeTrue())
	})

	It("creates a nodepool with limits on and quota off", func() {
		fields := nodepoolCreateFields(clusterId, fmt.Sprintf("-capabilities-%d", len(createdNodepools)), nil)
		fields.SchedulingCapabilities = api.SchedulingCapabilitiesNullable{Quota: ptr.To(false), Limits: ptr.To(true)}
		response, err := nodepoolService.CreateNodepool(ctx, *fields)
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusCreated))
		np := response.Body.(api.Nodepool)
		createdNodepools = append(createdNodepools, np)

		Expect(np.SchedulingCapabilities.Quota).To(BeFalse())
		Expect(np.SchedulingCapabilities.Limits).To(BeTrue())
	})

	It("refuses to turn ranks off while org units have a non-default rank", func() {
		np := createNodepool(clusterId)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_NON_DEFAULT_RANK, []openapi.OrgUnitsNodepoolSummaryInner{
			{Type: ptr.To("project"), Name: ptr.To("team-b")},
		}, nil)

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Ranks: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusBadRequest))
		Expect(response.Body.(api.Error).Message).To(ContainSubstring("RANKS_TO_DEFAULT"))
		Expect(storedCapabilities(np.Id).Ranks).To(BeTrue())
	})

	It("fails with 503 when the summary API fails", func() {
		np := createNodepool(clusterId)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_NON_DEFAULT_RANK, nil, errors.New("org-unit-service is down"))

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Ranks: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusServiceUnavailable))
		Expect(storedCapabilities(np.Id).Ranks).To(BeTrue())
	})

	It("turns ranks off and on again", func() {
		np := createNodepool(clusterId)
		expectSummary(np.Id, openapi.ORGUNITSNODEPOOLSUMMARYTYPE_NON_DEFAULT_RANK, nil, nil)

		Expect(patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Ranks: ptr.To(false)}).Code).To(Equal(http.StatusOK))
		Expect(patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Ranks: ptr.To(true)}).Code).To(Equal(http.StatusOK))
		Expect(storedCapabilities(np.Id).Ranks).To(BeTrue())
	})

	It("notifies org-unit-service after the nodepool is saved when weights turn off", func() {
		np := createNodepool(clusterId)
		turnOnCpuQuotaAndWeights(np.Id)
		saved := true
		orgClient.On("NodePoolUpdated", mock.Anything, clusterId, np.Id).
			Run(func(mock.Arguments) { saved = storedCapabilities(np.Id).AdjustableWeights }).Return(nil).Once()

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{AdjustableWeights: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusOK))
		Expect(saved).To(BeFalse())
	})

	It("does not notify org-unit-service when the request leaves weights out", func() {
		np := createNodepool(clusterId)

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Limits: ptr.To(true)})
		Expect(response.Code).To(Equal(http.StatusOK))
		orgClient.AssertNotCalled(GinkgoT(), "NodePoolUpdated", mock.Anything, mock.Anything, mock.Anything)
	})

	It("fails with 503 and keeps the nodepool saved when the notification fails, and notifies again on a retry", func() {
		np := createNodepool(clusterId)
		turnOnCpuQuotaAndWeights(np.Id)
		expectUpdatedNotification(np.Id, errors.New("org-unit-service is down"))

		response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{AdjustableWeights: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusServiceUnavailable))
		Expect(response.Body.(api.Error).Message).To(ContainSubstring("was saved, but its departments and projects were not synced"))
		Expect(storedCapabilities(np.Id).AdjustableWeights).To(BeFalse())

		expectUpdatedNotification(np.Id, nil)
		response = patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{AdjustableWeights: ptr.To(false)})
		Expect(response.Code).To(Equal(http.StatusOK))
	})

	Context("while editing capabilities is turned off", func() {
		BeforeEach(func() {
			Expect(runai_config.Set(&cluster_config.EditableNodepoolCapabilities{Enabled: false})).To(Succeed())
		})

		AfterEach(func() {
			Expect(runai_config.Set(&cluster_config.EditableNodepoolCapabilities{Enabled: true})).To(Succeed())
		})

		It("ignores the flags in a PATCH", func() {
			np := createNodepool(clusterId)

			response := patchCapabilities(np.Id, api.SchedulingCapabilitiesNullable{Ranks: ptr.To(false)})
			Expect(response.Code).To(Equal(http.StatusOK))
			Expect(storedCapabilities(np.Id).Ranks).To(BeTrue())
		})

		It("ignores the flags in a PUT and takes cpuQuota and weights from the tenant settings", func() {
			np := createNodepool(clusterId)
			useTenantSettings(true, true)
			expectUpdatedNotification(np.Id, nil)

			fields := nodepoolUpdateFields(fmt.Sprintf("-capabilities-gated-%d", len(createdNodepools)), nil)
			fields.SchedulingCapabilities = api.SchedulingCapabilitiesNullable{CpuQuota: ptr.To(false), AdjustableWeights: ptr.To(false)}
			response, err := nodepoolService.UpdateNodepool(ctx, np.Id, *fields)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			stored := storedCapabilities(np.Id)
			Expect(stored.CpuQuota).To(BeTrue())
			Expect(stored.AdjustableWeights).To(BeTrue())
			orgClient.AssertNotCalled(GinkgoT(), "NodePoolResetResources", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		})
	})
})
