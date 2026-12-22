/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package testing

import (
	"fmt"
	"net/http"

	clustersOpenapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/mocks"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/services"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/services/departments"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/services/projects"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
	checkerClusterClient "github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/clients/cluster"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
	"k8s.io/utils/ptr"
)

var _ = Describe("Resources reset QUOTAS_TO_DEFAULT quota checks", Ordered, func() {
	ctx := SetContext(TestTenant, TestUser)

	const (
		defaultPoolName = "default"
		defaultPoolId   = "1"
		otherPoolName   = "pool2"
		otherPoolId     = "20"
	)

	var (
		projectApiService    api.ProjectsAPIServicer
		departmentApiService api.DepartmentsAPIServicer
		clusterId            string

		protectedDepartment, otherDepartment api.Department
		protectedProject, otherProject       api.Project
	)

	gpuResources := func(poolId, poolName string, gpu float64) api.ResourcesNullable {
		resources := CreateNodePoolApiResources(false, poolId, poolName)
		resources.Gpu.Deserved = ptr.To(gpu)
		resources.Gpu.Limit = ptr.To(gpu)
		return resources
	}

	projectGpu := func(projectId, poolName string) float64 {
		response, err := projectApiService.GetProject(ctx, projectId)
		Expect(err).To(BeNil())
		for _, resources := range response.Body.(api.Project).Resources {
			if resources.NodePool != nil && resources.NodePool.Name == poolName {
				return resources.Gpu.Deserved
			}
		}
		Fail(fmt.Sprintf("project %s has no resources on node pool %s", projectId, poolName))
		return 0
	}

	departmentGpu := func(departmentId, poolName string) float64 {
		response, err := departmentApiService.GetDepartment(ctx, departmentId)
		Expect(err).To(BeNil())
		for _, resources := range response.Body.(api.Department).Resources {
			if resources.NodePool != nil && resources.NodePool.Name == poolName {
				return resources.Gpu.Deserved
			}
		}
		Fail(fmt.Sprintf("department %s has no resources on node pool %s", departmentId, poolName))
		return 0
	}

	setNonPreemptibleGpu := func(projectId string, gpu float64) {
		response, err := projectApiService.UpdateProjectStatus(ctx, api.ProjectStatusUpdateRequest{
			Id:        projectId,
			ClusterId: clusterId,
			Status: api.ProjectStatus{
				Phase: "Ready",
				NodePoolQuotaStatuses: []api.QuotaStatusNodePool{{
					NodePoolName:            defaultPoolName,
					NodePoolId:              defaultPoolId,
					AllocatedNonPreemptible: api.QuotaStatusResource{Gpu: gpu},
				}},
			},
		})
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusOK))
	}

	resetProjectQuotas := func(parentId string, poolIds ...string) api.ImplResponse {
		response, err := projectApiService.ProjectsResetResources(ctx, api.ProjectsResourcesResetRequest{
			ClusterId:   clusterId,
			ParentId:    parentId,
			NodePoolIds: poolIds,
			Action:      api.RESOURCESRESETACTION_QUOTAS_TO_DEFAULT,
		})
		Expect(err).To(BeNil())
		return response
	}

	resetDepartmentQuotas := func(poolIds ...string) api.ImplResponse {
		response, err := departmentApiService.DepartmentsResetResources(ctx, api.DepartmentsResourcesResetRequest{
			ClusterId:   clusterId,
			NodePoolIds: poolIds,
			Action:      api.RESOURCESRESETACTION_QUOTAS_TO_DEFAULT,
		})
		Expect(err).To(BeNil())
		return response
	}

	errorMessage := func(response api.ImplResponse) string {
		apiErr, ok := response.Body.(api.Error)
		Expect(ok).To(BeTrue(), fmt.Sprintf("unexpected body: %+v", response.Body))
		return apiErr.Message
	}

	BeforeAll(func() {
		clusterId = uuid.New().String()

		checkerClusterClient.SetMock(checkerClusterClient.NewSimpleMockClient().
			WithCluster(clusterId, buildDisplayedCluster(clusterId, "2.21.0")))
		checker.InitClusterCapabilitiesChecker("", getDefaultClustersCacheConfig(), "")

		clusterServiceClient := mocks.IClusterClient{}
		clusterServiceClient.On("GetClusterMinimalDataById", mock.Anything, mock.Anything).Return(&clustersOpenapi.ClustersMinimalData{
			Uuid:    clusterId,
			Version: *clustersOpenapi.NewNullableString(ptr.To("2.22")),
		}, nil)
		clusterServiceClient.On("GetNodePoolsMinimalByCluster", mock.Anything, clusterId).Return(&clustersOpenapi.GetNodepoolsMinimal200Response{
			Nodepools: []clustersOpenapi.NodepoolMinimal{
				{
					Name: defaultPoolName, Id: defaultPoolId, ClusterId: clusterId,
					Phase:                  ptr.To(clustersOpenapi.NODEPOOLPHASE_READY),
					SchedulingCapabilities: NpSchedCapabilitiesDefault(true, true),
				},
				{
					Name: otherPoolName, Id: otherPoolId, ClusterId: clusterId,
					Phase:                  ptr.To(clustersOpenapi.NODEPOOLPHASE_READY),
					SchedulingCapabilities: NpSchedCapabilitiesDefault(true, true),
				},
			},
		}, nil)

		projectApiService = projects.NewProjectApiService(services.NewProjectDeletionService(&clusterServiceClient, nil, nil), &clusterServiceClient, nil)
		departmentApiService = departments.NewDepartmentApiService(&clusterServiceClient, nil)

		createDepartment := func(resources ...api.ResourcesNullable) api.Department {
			request := getDepartmentCreateRequest(createDepName(), clusterId)
			request.Resources = resources
			response, err := departmentApiService.CreateDepartment(ctx, request)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusCreated), fmt.Sprintf("%+v", response.Body))
			return response.Body.(api.Department)
		}
		createProject := func(parentId string, resources ...api.ResourcesNullable) api.Project {
			request := getProjectCreateRequest(createProjName(), "", parentId, clusterId)
			request.Resources = resources
			response, err := projectApiService.CreateProject(ctx, request)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusCreated), fmt.Sprintf("%+v", response.Body))
			return response.Body.(api.Project)
		}

		protectedDepartment = createDepartment(gpuResources(defaultPoolId, defaultPoolName, 4), gpuResources(otherPoolId, otherPoolName, 4))
		otherDepartment = createDepartment(gpuResources(defaultPoolId, defaultPoolName, 4), gpuResources(otherPoolId, otherPoolName, 0))
		protectedProject = createProject(protectedDepartment.Id, gpuResources(defaultPoolId, defaultPoolName, 2), gpuResources(otherPoolId, otherPoolName, 2))
		otherProject = createProject(otherDepartment.Id, gpuResources(defaultPoolId, defaultPoolName, 2), gpuResources(otherPoolId, otherPoolName, 0))

		setLimitQuotaOverSubscription(true)
		setNonPreemptibleGpu(protectedProject.Id, 1)
	})

	AfterAll(func() {
		setLimitQuotaOverSubscription(false)
		for _, id := range []string{protectedProject.Id, otherProject.Id} {
			_, _ = projectApiService.DeleteProject(ctx, id, api.DELETIONTYPES_ORPHAN, true)
		}
		for _, id := range []string{protectedDepartment.Id, otherDepartment.Id} {
			_, _ = departmentApiService.DeleteDepartment(ctx, id)
		}
	})

	It("refuses the projects reset while non-preemptible workloads use the quota, and changes no pool", func() {
		response := resetProjectQuotas("", defaultPoolId, otherPoolId)

		Expect(response.Code).To(Equal(http.StatusBadRequest))
		Expect(errorMessage(response)).To(Equal(fmt.Sprintf(
			"Cannot reset the GPU quotas because non-preemptive workloads use them: project '%s' on node pool '%s' (1.00 GPUs). Stop those workloads, then try again.",
			protectedProject.Name, defaultPoolName)))
		Expect(projectGpu(protectedProject.Id, defaultPoolName)).To(Equal(float64(2)))
		Expect(projectGpu(protectedProject.Id, otherPoolName)).To(Equal(float64(2)))
		Expect(projectGpu(otherProject.Id, defaultPoolName)).To(Equal(float64(2)))
	})

	It("keeps the ranks reset independent of the quota checks", func() {
		response, err := projectApiService.ProjectsResetResources(ctx, api.ProjectsResourcesResetRequest{
			ClusterId:   clusterId,
			NodePoolIds: []string{defaultPoolId},
			Action:      api.RESOURCESRESETACTION_RANKS_TO_DEFAULT,
		})
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusNoContent))
	})

	It("resets the projects of another department on the same pool", func() {
		response := resetProjectQuotas(otherDepartment.Id, defaultPoolId)

		Expect(response.Code).To(Equal(http.StatusNoContent), fmt.Sprintf("%+v", response.Body))
		Expect(projectGpu(otherProject.Id, defaultPoolName)).To(Equal(float64(0)))
		Expect(projectGpu(protectedProject.Id, defaultPoolName)).To(Equal(float64(2)))
	})

	It("resets a pool where the project has no non-preemptible usage", func() {
		response := resetProjectQuotas("", otherPoolId)

		Expect(response.Code).To(Equal(http.StatusNoContent), fmt.Sprintf("%+v", response.Body))
		Expect(projectGpu(protectedProject.Id, otherPoolName)).To(Equal(float64(0)))
		Expect(projectGpu(protectedProject.Id, defaultPoolName)).To(Equal(float64(2)))
	})

	It("refuses the departments reset while their projects have GPU quota, and changes no department", func() {
		response := resetDepartmentQuotas(defaultPoolId)

		Expect(response.Code).To(Equal(http.StatusBadRequest))
		Expect(errorMessage(response)).To(Equal(fmt.Sprintf(
			"Cannot reset the GPU quotas because the departments' projects still have GPU quota: department '%s' on node pool '%s' (projects: %s). Reset the projects' quotas first, then try again.",
			protectedDepartment.Name, defaultPoolName, protectedProject.Name)))
		Expect(departmentGpu(protectedDepartment.Id, defaultPoolName)).To(Equal(float64(4)))
		Expect(departmentGpu(otherDepartment.Id, defaultPoolName)).To(Equal(float64(4)))
	})

	It("succeeds on retry once the non-preemptible workloads are gone", func() {
		setNonPreemptibleGpu(protectedProject.Id, 0)

		projectsResponse := resetProjectQuotas("", defaultPoolId)
		Expect(projectsResponse.Code).To(Equal(http.StatusNoContent), fmt.Sprintf("%+v", projectsResponse.Body))
		Expect(projectGpu(protectedProject.Id, defaultPoolName)).To(Equal(float64(0)))

		departmentsResponse := resetDepartmentQuotas(defaultPoolId, otherPoolId)
		Expect(departmentsResponse.Code).To(Equal(http.StatusNoContent), fmt.Sprintf("%+v", departmentsResponse.Body))
		Expect(departmentGpu(protectedDepartment.Id, defaultPoolName)).To(Equal(float64(0)))
		Expect(departmentGpu(protectedDepartment.Id, otherPoolName)).To(Equal(float64(0)))
		Expect(departmentGpu(otherDepartment.Id, defaultPoolName)).To(Equal(float64(0)))
	})

	It("keeps resetting without checks when quota oversubscription isn't limited", func() {
		setLimitQuotaOverSubscription(false)

		updateRequest := getProjectUpdateRequest(protectedProject)
		updateRequest.Resources = []api.ResourcesNullable{
			gpuResources(defaultPoolId, defaultPoolName, 2),
			gpuResources(otherPoolId, otherPoolName, 0),
		}
		updateResponse, err := projectApiService.UpdateProject(ctx, protectedProject.Id, updateRequest)
		Expect(err).To(BeNil())
		Expect(updateResponse.Code).To(Equal(http.StatusOK), fmt.Sprintf("%+v", updateResponse.Body))
		setNonPreemptibleGpu(protectedProject.Id, 1)

		response := resetProjectQuotas("", defaultPoolId)

		Expect(response.Code).To(Equal(http.StatusNoContent), fmt.Sprintf("%+v", response.Body))
		Expect(projectGpu(protectedProject.Id, defaultPoolName)).To(Equal(float64(0)))
	})
})
