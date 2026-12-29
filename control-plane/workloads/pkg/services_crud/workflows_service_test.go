/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	authClient "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	authApi "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/auth"
	"github.com/go-chi/chi/v5"

	clusterApi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	clientsclusterservice "github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/clients/clusterservice"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	bc_mocks "github.com/dsx-ai-factory/run-ai/control-plane/workloads/mocks/pkg/clients/backend"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/clients/assets"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/clients/clusterservice"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/clients/org_unit"
	workloadsMgrClient "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/clients/workloads_mgr"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/dao_crud"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models_crud"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/services"
	testing "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/test"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/testing_crud"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/testutils"
	assetsApi "github.com/dsx-ai-factory/run-ai/runai-clients/assets-service-client/generated"
	workloads_mgr_api "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
	checkerClusterClient "github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/clients/cluster"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

// The Argo Workflow workload type's category and priority, as seeded by the database migrations.
const (
	workflowDefaultCategory = "Deploy"
	workflowDefaultPriority = "very-high"
)

func createWorkflowRequest(name, projectId, clusterId, priorityClassName, category string) *api.WorkflowCreationRequest {
	request := &api.WorkflowCreationRequest{
		Name:      name,
		ProjectId: projectId,
		ClusterId: clusterId,
		Spec: api.WorkflowSpecSpec{
			Groups: []api.WorkflowGroupsInner{{
				Name: convutils.Ref("hello"),
				Tasks: []api.WorkflowTask{{
					Name:    convutils.Ref("hello"),
					Image:   convutils.Ref("busybox:1.37"),
					Command: convutils.Ref("echo"),
				}},
			}},
		},
	}
	if category != "" {
		request.Spec.Category = &category
	}
	if priorityClassName != "" {
		request.Spec.PriorityClass = &priorityClassName
	}
	return request
}

var _ = Describe("workflows service validations", func() {
	var ctx context.Context
	var randoms *testutils.RandomValues
	var managerMock *workloadsMgrMock
	var managerWorkloadId string
	var reportedCluster *clusterApi.DisplayedCluster

	mockTenantSettingsClient := &bc_mocks.TenantSettingsClient{}

	workflowsService := NewWorkflowsService(mockTenantSettingsClient)
	workloadPropertiesService := services.NewWorkloadPropertiesService()

	countActions := func() int64 {
		var count int64
		Expect(runaidb.DB().Model(&models.WorkloadActionHistory{}).
			Where(fmt.Sprintf("%s = ?", dao.TenantIdColumn), randoms.TenantId).Count(&count)).To(Succeed())
		return count
	}

	checkCancellationHistory := func(ids ...string) {
		for _, id := range ids {
			var actions []models.WorkloadActionHistory
			Expect(runaidb.DB().Where(&models.WorkloadActionHistory{
				WorkloadActionScope: models.WorkloadActionScope{TenantID: randoms.TenantId},
				WorkloadID:          uuid.MustParse(id),
			}).Find(&actions)).To(Succeed())
			Expect(actions).To(ConsistOf(
				HaveField("Action", string(api.WORKLOADACTIONTYPE_CREATE)),
				HaveField("Action", string(api.WORKLOADACTIONTYPE_CANCEL)),
			))
		}
	}

	// submitWorkflow submits the workflow, and creates its workloads row as workloads-manager does.
	submitWorkflow := func(request *api.WorkflowCreationRequest) string {
		workloadId := insertV2Workload(randoms.TenantId, randoms.ClusterId, randoms.ProjectIdStr, false)
		managerMock.createResponse.Metadata.Id = workloadId

		response, _ := workflowsService.CreateWorkflow(ctx, *request)
		Expect(response.Code).To(Equal(http.StatusAccepted))
		return workloadId
	}

	BeforeEach(func() {
		randoms = testutils.NewRandomValues()
		ctx = testing.SetContext(randoms.TenantIdStr, testing.TestUser, []string{})

		authMock := testing_crud.NewRandomsBasedAuthMockClient().With(randoms)
		authMock.AllowedProjectsToContext(&ctx)

		checkerClusterClient.SetMock(checkerClusterClient.NewSimpleMockClient().
			WithCluster(randoms.ClusterId, testing.BuildDisplayedCluster(randoms.ClusterId, testing.TestClusterVersionWorkflows, nil)))
		checker.InitClusterCapabilitiesChecker("", testing.GetDefaultClustersCacheConfig(), "")

		org_unit.SetMock(org_unit.NewSimpleMock().WithProject(randoms.ProjectIdStr, GetProjectResponse(*randoms)))

		reportedConfig := clusterApi.ClusterReportedConfig{}
		reportedConfig.SetWorkflowWrapperImage("registry.example.com/workflow-wrapper:test")
		reportedStatus := clusterApi.ClusterDisplayedStatus{}
		reportedStatus.SetConfig(reportedConfig)
		reportedCluster = &clusterApi.DisplayedCluster{}
		reportedCluster.Status.Set(&reportedStatus)
		clusterservice.SetMock(clientsclusterservice.NewSimpleMock().WithDefaultNodePool(randoms.ClusterId).WithCluster(randoms.ClusterId, reportedCluster))

		originalManager := workloadsMgrClient.Get()
		DeferCleanup(func() { workloadsMgrClient.SetMock(originalManager) })
		managerWorkloadId = uuid.NewString()
		managerMock = &workloadsMgrMock{createResponse: &workloads_mgr_api.WorkloadV2{
			DesiredPhase: workloads_mgr_api.DESIREDPHASE_RUNNING,
			Metadata:     workloads_mgr_api.WorkloadV2Metadata{Id: managerWorkloadId, ProjectId: randoms.ProjectIdStr, ClusterId: randoms.ClusterId},
		}}
		workloadsMgrClient.SetMock(managerMock)

		syncPriorityAndValidate(ctx, workloadPropertiesService, randoms.TenantIdStr, workflowDefaultPriority, randoms.ClusterId)
	})

	AfterEach(func() {
		testing.CleanTables()
	})

	Context("create", func() {
		It("submits the workflow to workloads-manager with the workload type's defaults", func() {
			response, err := workflowsService.CreateWorkflow(ctx, *createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "", ""))
			Expect(err).NotTo(HaveOccurred())
			Expect(response.Code).To(Equal(http.StatusAccepted))

			created := response.Body.(workloadsApi.Workflow)
			Expect(created.WorkloadId).To(Equal(managerWorkloadId))
			Expect(created.Name).To(Equal("wf-1"))
			Expect(created.RequestedName).To(Equal("wf-1"))
			Expect(created.ProjectId).To(Equal(randoms.ProjectIdStr))
			Expect(created.ClusterId).To(Equal(randoms.ClusterId))
			Expect(created.CreatedBy).To(Equal(testing.TestUser))
			Expect(created.DesiredPhase).To(Equal(workloadsApi.WORKLOADDESIREDPHASE_RUNNING))
			Expect(*created.Spec.Category.Get()).To(Equal(workflowDefaultCategory))
			Expect(*created.Spec.PriorityClass.Get()).To(Equal(workflowDefaultPriority))

			Expect(managerMock.createRequest).NotTo(BeNil())
			metadata := managerMock.createRequest.Metadata
			Expect(*metadata.Name).To(Equal("wf-1"))
			Expect(*metadata.ProjectId).To(Equal(randoms.ProjectIdStr))
			Expect(*metadata.Category.Get()).To(Equal(workflowDefaultCategory))
			Expect(*metadata.Priority.Get()).To(Equal(workflowDefaultPriority))
			Expect(managerMock.createRequest.Manifest).NotTo(HaveKey("status"))
			manifest, marshalErr := json.Marshal(managerMock.createRequest.Manifest)
			Expect(marshalErr).NotTo(HaveOccurred())
			Expect(string(manifest)).To(ContainSubstring("registry.example.com/workflow-wrapper:test"))
			Expect(string(manifest)).To(ContainSubstring(`"command":["/runai/bin/runai-wrapper"]`))
			Expect(string(manifest)).To(ContainSubstring(`"args":["--exit-markers-dir","/runai","--","echo"]`))
		})

		It("rejects a cluster that has not reported a wrapper image before queueing", func() {
			reportedCluster.Status.Get().Config.Get().SetWorkflowWrapperImage("")
			response, _ := workflowsService.CreateWorkflow(ctx, *createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "", ""))
			Expect(response.Code).To(Equal(http.StatusServiceUnavailable))
			Expect(managerMock.createRequest).To(BeNil())
		})

		It("rejects a cluster older than 3.1 before queueing", func() {
			checkerClusterClient.SetMock(checkerClusterClient.NewSimpleMockClient().
				WithCluster(randoms.ClusterId, testing.BuildDisplayedCluster(randoms.ClusterId, "3.0.99", nil)))
			checker.InitClusterCapabilitiesChecker("", testing.GetDefaultClustersCacheConfig(), "")

			response, _ := workflowsService.CreateWorkflow(ctx, *createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "", ""))
			Expect(response.Code).To(Equal(http.StatusBadRequest))
			Expect(managerMock.createRequest).To(BeNil())
		})

		It("does not queue a workflow when fetching the cluster configuration fails", func() {
			clusterservice.SetMock(clientsclusterservice.NewSimpleMock().WithDefaultNodePool(randoms.ClusterId))
			response, _ := workflowsService.CreateWorkflow(ctx, *createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "", ""))
			Expect(response.Code).To(Equal(http.StatusServiceUnavailable))
			Expect(managerMock.createRequest).To(BeNil())
		})

		It("generates the name from the requested prefix", func() {
			request := createWorkflowRequest("wf", randoms.ProjectIdStr, randoms.ClusterId, "", "")
			request.UseGivenNameAsPrefix = true

			response, _ := workflowsService.CreateWorkflow(ctx, *request)
			Expect(response.Code).To(Equal(http.StatusAccepted))

			created := response.Body.(workloadsApi.Workflow)
			Expect(created.RequestedName).To(Equal("wf"))
			Expect(created.Name).To(HavePrefix("wf-"))
			Expect(*managerMock.createRequest.Metadata.Name).To(Equal(created.Name))
		})

		It("records the create with the manager-assigned ID", func() {
			response, _ := workflowsService.CreateWorkflow(ctx, *createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "", ""))
			Expect(response.Code).To(Equal(http.StatusAccepted))

			actions, _, actionErr := dao.DbGetWorkloadActions(ctx, uuid.MustParse(managerWorkloadId), 0, 0, "desc", "accepted_at", nil, "")
			Expect(actionErr).To(BeNil())
			Expect(actions).To(HaveLen(1))
			Expect(actions[0].Action).To(Equal("create"))
			Expect(actions[0].Subject).To(Equal(testing.TestUser))
			Expect(actions[0].WorkloadName).To(Equal("wf-1"))
			Expect(actions[0].ProjectID).To(Equal(randoms.ProjectIdStr))
		})

		It("saves the workflow spec with the manager-assigned update count", func() {
			managerMock.createResponse.Metadata.SetUpdateCount(130)
			response, _ := workflowsService.CreateWorkflow(ctx, *createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "", ""))
			Expect(response.Code).To(Equal(http.StatusAccepted))

			var snapshot models_crud.WorkflowSnapshot
			Expect(runaidb.DB().Table(models_crud.WorkloadV2SnapshotsTableName).
				Where("id = ? AND snapshot_kind = ?", managerWorkloadId, "workflow_spec").First(&snapshot)).To(Succeed())
			Expect(snapshot.UpdateCount).To(Equal(int64(130)))
			Expect(snapshot.WorkloadType).To(Equal(Workflow))
			Expect(snapshot.Name).To(Equal("wf-1"))
			Expect(snapshot.Namespace).To(Equal(RunaiNsPrefix + "project-1"))
			Expect(snapshot.CreatedBy).To(Equal(testing.TestUser))
			Expect(snapshot.Spec.Groups).To(HaveLen(1))
			Expect(*snapshot.Spec.Groups[0].Name.Get()).To(Equal("hello"))
			Expect(*snapshot.Spec.Category.Get()).To(Equal(workflowDefaultCategory))
		})

		It("references a user credential through the WorkloadRunner's copy of its secret", func() {
			originalAssets := assets.Get()
			DeferCleanup(func() { assets.SetMock(originalAssets) })
			assets.SetMock(assets.NewSimpleMock().WithCredentials([]assetsApi.CredentialsListResponseEntry{{
				Meta: assetsApi.AssetMeta{
					Name:    "my-token",
					Id:      "8a2e6d1b-3f7c-4e9a-b5d0-6c4a2f8e1b93",
					Kind:    assetsApi.ASSETKIND_PASSWORD,
					Private: *assetsApi.NewNullableBool(convutils.Ref(true)),
				},
			}}))

			request := createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "", "")
			request.Spec.Groups[0].Tasks[0].EnvironmentVariables = &[]api.EnvironmentVariable{{
				Name: convutils.Ref("API_TOKEN"),
				UserCredential: convutils.Ref(api.EnvironmentVariableUserCredential{
					Name: convutils.Ref("my-token"),
					Key:  convutils.Ref("password"),
				}),
			}}

			response, _ := workflowsService.CreateWorkflow(ctx, *request)
			Expect(response.Code).To(Equal(http.StatusAccepted))

			configuration := managerMock.createRequest.Metadata.Configuration
			Expect(configuration).NotTo(BeNil())
			Expect(configuration.UserCredentials.Get().Sources).To(ConsistOf(
				workloads_mgr_api.WorkloadV2UpdateConfigurationUserCredentialSource{Ref: "my-token-8a2e6d1b-3"},
			))
			manifest, marshalErr := json.Marshal(managerMock.createRequest.Manifest)
			Expect(marshalErr).NotTo(HaveOccurred())
			Expect(string(manifest)).To(ContainSubstring(`"secretKeyRef":{"key":"password","name":"pc-wf-1-my-token-8a2e6d1b-3"}`))
		})

		It("places a group's tasks in the group's node pools", func() {
			clusterservice.SetMock(clientsclusterservice.NewSimpleMock().WithDefaultNodePool(randoms.ClusterId).
				WithNodePools(randoms.ClusterId, "robotics").WithCluster(randoms.ClusterId, reportedCluster))
			request := createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "", "")
			request.Spec.Groups[0].NodePools = &[]string{"robotics"}

			response, _ := workflowsService.CreateWorkflow(ctx, *request)
			Expect(response.Code).To(Equal(http.StatusAccepted))

			manifest, marshalErr := json.Marshal(managerMock.createRequest.Manifest)
			Expect(marshalErr).NotTo(HaveOccurred())
			Expect(string(manifest)).To(ContainSubstring(`"runai-nodepools":"robotics"`))
		})

		It("uploads a task's outputs to the workflow's S3 storage", func() {
			request := createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "", "")
			request.Spec.Storage = &api.WorkflowStorageProfile{S3: &[]api.WorkflowS3Instance{{
				Name:            convutils.Ref("data"),
				Bucket:          convutils.Ref("robotics-data"),
				AccessKeySecret: convutils.Ref("robotics-s3"),
			}}}
			request.Spec.Groups[0].Tasks[0].StorageRef = &[]api.WorkflowS3StorageRef{{
				Name:   convutils.Ref("data"),
				Type:   convutils.Ref(api.WORKFLOWSTORAGETYPE_S3),
				Output: &api.WorkflowS3StorageRefOutput{MountPath: convutils.Ref("/mnt/out")},
			}}

			response, _ := workflowsService.CreateWorkflow(ctx, *request)
			Expect(response.Code).To(Equal(http.StatusAccepted))

			manifest, marshalErr := json.Marshal(managerMock.createRequest.Manifest)
			Expect(marshalErr).NotTo(HaveOccurred())
			Expect(string(manifest)).To(ContainSubstring(`"key":"{{workflow.namespace}}/{{workflow.name}}/hello/hello/0/"`))
		})

		It("drops the portion limit of a whole GPU", func() {
			request := createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "", "")
			request.Spec.Compute = []api.WorkflowComputeProfile{{
				Name:                    convutils.Ref("gpu"),
				GpuMemoryPortionRequest: convutils.Ref(1.0),
				GpuMemoryPortionLimit:   convutils.Ref(1.0),
			}}
			request.Spec.Groups[0].Tasks[0].ComputeRef = convutils.Ref("gpu")

			response, _ := workflowsService.CreateWorkflow(ctx, *request)
			Expect(response.Code).To(Equal(http.StatusAccepted))

			Expect(response.Body.(workloadsApi.Workflow).Spec.Compute[0].GpuMemoryPortionLimit.IsSet()).To(BeFalse())
			manifest, marshalErr := json.Marshal(managerMock.createRequest.Manifest)
			Expect(marshalErr).NotTo(HaveOccurred())
			Expect(string(manifest)).To(ContainSubstring(`"nvidia.com/gpu":"1"`))
			Expect(string(manifest)).NotTo(ContainSubstring("gpu-memory.portion.limit"))
		})

		It("returns the workloads-manager error and does not record the create", func() {
			managerMock.returnErr = &workloads_mgr_api.Error{Code: http.StatusBadRequest, Message: "rejected by workloads-manager"}

			response, err := workflowsService.CreateWorkflow(ctx, *createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "", ""))
			Expect(err).NotTo(HaveOccurred())
			Expect(response.Code).To(Equal(http.StatusBadRequest))
			Expect(response.Body.(*workloadsApi.SubmissionErrorV2).Message).To(Equal("rejected by workloads-manager"))
			Expect(countActions()).To(BeZero())
		})
	})

	Context("validations", func() {
		It("does not submit or record a workflow with an unknown priorityClass", func() {
			response, err := workflowsService.CreateWorkflow(ctx, *createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "not-existing-priority-class", ""))
			Expect(err).NotTo(HaveOccurred())
			Expect(response.Code).To(Equal(http.StatusBadRequest))
			Expect(managerMock.createRequest).To(BeNil())
			Expect(countActions()).To(BeZero())
		})

		It("rejects a non existing category", func() {
			response, _ := workflowsService.CreateWorkflow(ctx, *createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "", "not-existing-category"))
			Expect(response.Code).To(Equal(http.StatusBadRequest))
			Expect(managerMock.createRequest).To(BeNil())
		})

		It("rejects an invalid workflow name", func() {
			response, _ := workflowsService.CreateWorkflow(ctx, *createWorkflowRequest("Invalid_Name", randoms.ProjectIdStr, randoms.ClusterId, "", ""))
			Expect(response.Code).To(Equal(http.StatusBadRequest))
			Expect(managerMock.createRequest).To(BeNil())
		})

		It("rejects a cluster that is not the project's", func() {
			response, _ := workflowsService.CreateWorkflow(ctx, *createWorkflowRequest("wf-1", randoms.ProjectIdStr, uuid.NewString(), "", ""))
			Expect(response.Code).To(Equal(http.StatusBadRequest))
			Expect(managerMock.createRequest).To(BeNil())
		})

		It("rejects a compute profile with a GPU memory portion above 1", func() {
			request := createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "", "")
			request.Spec.Compute = []api.WorkflowComputeProfile{{Name: convutils.Ref("gpu"), GpuMemoryPortionRequest: convutils.Ref(1.5)}}

			response, _ := workflowsService.CreateWorkflow(ctx, *request)
			Expect(response.Code).To(Equal(http.StatusBadRequest))
			Expect(response.Body.(*workloadsApi.SubmissionErrorV2).Message).To(ContainSubstring("compute[0].gpuMemoryPortionRequest"))
			Expect(managerMock.createRequest).To(BeNil())
		})

		It("rejects a GPU limit when the tenant's GPU optimization setting is disabled", func() {
			mockTenantSettingsClient.On("GetGpuResourceOptimization", mock.Anything).Return(false, nil).Once()
			request := createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "", "")
			request.Spec.Compute = []api.WorkflowComputeProfile{{
				Name:                    convutils.Ref("half-gpu"),
				GpuDevicesRequest:       convutils.Ref(int32(1)),
				GpuMemoryPortionRequest: convutils.Ref(0.5),
				GpuMemoryPortionLimit:   convutils.Ref(0.8),
			}}
			request.Spec.Groups[0].Tasks[0].ComputeRef = convutils.Ref("half-gpu")

			response, _ := workflowsService.CreateWorkflow(ctx, *request)
			Expect(response.Code).To(Equal(http.StatusBadRequest))
			Expect(response.Body.(*workloadsApi.SubmissionErrorV2).Message).
				To(Equal("gpuPortionLimit and gpuMemoryLimit require GPU Optimization settings to be enabled"))
			Expect(managerMock.createRequest).To(BeNil())
		})

		It("rejects a group node pool that does not exist in the cluster", func() {
			request := createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "", "")
			request.Spec.Groups[0].NodePools = &[]string{"not-existing-node-pool"}

			response, _ := workflowsService.CreateWorkflow(ctx, *request)
			Expect(response.Code).To(Equal(http.StatusBadRequest))
			Expect(managerMock.createRequest).To(BeNil())
		})
	})

	Context("run state", func() {
		requestStop := func(requestCtx context.Context, id, body string) *httptest.ResponseRecorder {
			router := chi.NewRouter()
			router.Patch("/api/v1/workflows/{workloadId}/runState", api.NewWorkflowsAPIController(workflowsService).SetWorkflowRunState)
			request := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/v1/workflows/%s/runState", id), strings.NewReader(body)).WithContext(requestCtx)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			return response
		}

		DescribeTable("enforces ownership protection before cancellation", func(protection, owner bool, want int) {
			id := submitWorkflow(createWorkflowRequest("wf-ownership", randoms.ProjectIdStr, randoms.ClusterId, "", ""))
			if !owner {
				_, err := runaidb.DB().Table("workloads_v2_snapshots").Where("id = ?", id).Update("created_by", "other-user")
				Expect(err).NotTo(HaveOccurred())
			}
			checkerClusterClient.SetMock(checkerClusterClient.NewSimpleMockClient().WithCluster(randoms.ClusterId, testing.BuildDisplayedCluster(randoms.ClusterId, testing.TestClusterVersionWorkflows, convutils.Ref(protection))))
			checker.InitClusterCapabilitiesChecker("", testing.GetDefaultClustersCacheConfig(), "")
			authClient.SetMockAuthorizationClient(&workflowPermissionMock{scopes: authApi.PermittedScopes{Projects: []string{randoms.ProjectIdStr}}})
			DeferCleanup(func() { authClient.SetMockAuthorizationClient(auth.SimpleMockAuthService{}) })
			response := requestStop(ctx, id, `{"value":"cancel"}`)
			Expect(response.Code).To(Equal(want), response.Body.String())
			if want == http.StatusForbidden {
				Expect(managerMock.lastIds).To(BeEmpty())
			} else {
				Expect(managerMock.lastIds).To(ConsistOf(id))
			}
		},
			Entry("owner may cancel a protected workflow", true, true, http.StatusAccepted),
			Entry("another project user cannot cancel a protected workflow", true, false, http.StatusForbidden),
			Entry("disabled ownership protection permits cancellation", false, false, http.StatusAccepted),
		)

		It("accepts stop through the workflow endpoint and delegates cancellation once", func() {
			id := submitWorkflow(createWorkflowRequest("wf-stop", randoms.ProjectIdStr, randoms.ClusterId, "", ""))
			actionsBefore := countActions()
			response := requestStop(ctx, id, `{"value":"cancel"}`)
			Expect(response.Code).To(Equal(http.StatusAccepted), response.Body.String())
			Expect(managerMock.lastIds).To(Equal([]string{id}))
			Expect(managerMock.lastAction).To(Equal(workloads_mgr_api.WORKLOADSV2BATCHACTION_SUSPEND))
			Expect(countActions()).To(Equal(actionsBefore+1), "the workflow endpoint records cancellation once")
			checkCancellationHistory(id)
		})

		DescribeTable("rejects invalid run state requests before contacting the manager", func(body string) {
			response := requestStop(ctx, uuid.NewString(), body)
			Expect(response.Code).To(Equal(http.StatusBadRequest), response.Body.String())
			Expect(managerMock.lastIds).To(BeEmpty())
		},
			Entry("old stop action", `{"value":"stop"}`),
			Entry("resume", `{"value":"resume"}`),
			Entry("suspend", `{"value":"suspend"}`),
			Entry("missing value", `{}`),
			Entry("unknown field", `{"value":"cancel","other":true}`),
			Entry("malformed JSON", `{`),
		)

		It("does not stop an ordinary YAML workflow", func() {
			id := insertV2Workload(randoms.TenantId, randoms.ClusterId, randoms.ProjectIdStr, true)
			response := requestStop(ctx, id, `{"value":"cancel"}`)
			Expect(response.Code).To(Equal(http.StatusNotFound), response.Body.String())
			Expect(managerMock.lastIds).To(BeEmpty())
		})

		It("does not stop another tenant's workflow", func() {
			id := submitWorkflow(createWorkflowRequest("wf-stop", randoms.ProjectIdStr, randoms.ClusterId, "", ""))
			otherCtx := testing.SetContext(fmt.Sprint(randoms.TenantId+1), testing.TestUser, nil)
			response := requestStop(otherCtx, id, `{"value":"cancel"}`)
			Expect(response.Code).To(Equal(http.StatusNotFound), response.Body.String())
			Expect(managerMock.lastIds).To(BeEmpty())
		})

		It("does not stop a workflow outside the permitted projects", func() {
			id := submitWorkflow(createWorkflowRequest("wf-stop", randoms.ProjectIdStr, randoms.ClusterId, "", ""))
			restrictedCtx := ctx
			testing_crud.NewRandomsBasedAuthMockClient().With(testutils.NewRandomValues()).AllowedProjectsToContext(&restrictedCtx)
			response := requestStop(restrictedCtx, id, `{"value":"cancel"}`)
			Expect(response.Code).To(Equal(http.StatusNotFound), response.Body.String())
			Expect(managerMock.lastIds).To(BeEmpty())
		})

		It("preserves internal batch failures without recording cancellation", func() {
			id := submitWorkflow(createWorkflowRequest("wf-batch-failure", randoms.ProjectIdStr, randoms.ClusterId, "", ""))
			actionsBefore := countActions()
			managerMock.batchResponse = &workloads_mgr_api.BatchResponse{Failed: []workloads_mgr_api.BatchResponseFailureItem{{Id: id, Code: http.StatusConflict, Message: "concurrent cancellation"}}}
			response := requestStop(ctx, id, `{"value":"cancel"}`)
			Expect(response.Code).To(Equal(http.StatusConflict), response.Body.String())
			Expect(countActions()).To(Equal(actionsBefore))
		})

		It("requires explicit cancellation acknowledgement from the internal batch", func() {
			id := submitWorkflow(createWorkflowRequest("wf-no-ack", randoms.ProjectIdStr, randoms.ClusterId, "", ""))
			actionsBefore := countActions()
			managerMock.batchResponse = &workloads_mgr_api.BatchResponse{}
			response := requestStop(ctx, id, `{"value":"cancel"}`)
			Expect(response.Code).To(Equal(http.StatusServiceUnavailable), response.Body.String())
			Expect(countActions()).To(Equal(actionsBefore))
		})

		DescribeTable("preserves manager errors", func(code int) {
			id := submitWorkflow(createWorkflowRequest("wf-stop", randoms.ProjectIdStr, randoms.ClusterId, "", ""))
			managerMock.returnErr = workloads_mgr_api.NewError(int32(code), "stop rejected")
			response := requestStop(ctx, id, `{"value":"cancel"}`)
			Expect(response.Code).To(Equal(code), response.Body.String())
			Expect(response.Body.String()).To(ContainSubstring("stop rejected"))
			Expect(managerMock.lastIds).To(Equal([]string{id}))
		},
			Entry("deletion or phase rejection", http.StatusBadRequest),
			Entry("concurrent update", http.StatusConflict),
			Entry("manager unavailable", http.StatusServiceUnavailable),
		)
	})

	Context("batch cancellation", func() {
		requestBatch := func(requestCtx context.Context, body string) *httptest.ResponseRecorder {
			router := chi.NewRouter()
			router.Post("/api/v1/workflows/batch", api.NewWorkflowsAPIController(workflowsService).BatchWorkflows)
			request := httptest.NewRequest(http.MethodPost, "/api/v1/workflows/batch", strings.NewReader(body)).WithContext(requestCtx)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			return response
		}
		cancelBatch := func(requestCtx context.Context, ids ...string) workloadsApi.BatchResponse {
			body, err := json.Marshal(api.WorkflowBatch{Ids: ids, Action: api.WORKFLOWBATCHACTION_CANCEL})
			Expect(err).NotTo(HaveOccurred())
			response := requestBatch(requestCtx, string(body))
			Expect(response.Code).To(Equal(http.StatusAccepted), response.Body.String())
			var result workloadsApi.BatchResponse
			Expect(json.Unmarshal(response.Body.Bytes(), &result)).To(Succeed())
			Expect(uuid.Validate(result.Id)).To(Succeed())
			return result
		}
		newWorkflow := func(name string) string {
			return submitWorkflow(createWorkflowRequest(name, randoms.ProjectIdStr, randoms.ClusterId, "", ""))
		}

		It("delegates eligible workflows in one batch and records each accepted action once", func() {
			first, second := newWorkflow("wf-first"), newWorkflow("wf-second")
			actionsBefore := countActions()
			result := cancelBatch(ctx, first, second)
			Expect(result.Succeeded).To(ConsistOf(first, second))
			Expect(result.Failed).To(BeEmpty())
			Expect(managerMock.batchCalls).To(Equal(1))
			Expect(managerMock.lastIds).To(Equal([]string{first, second}))
			Expect(managerMock.lastAction).To(Equal(workloads_mgr_api.WORKLOADSV2BATCHACTION_SUSPEND))
			Expect(countActions()).To(Equal(actionsBefore + 2))
			checkCancellationHistory(first, second)
		})

		DescribeTable("rejects invalid batch requests without manager calls", func(body string) {
			response := requestBatch(ctx, body)
			Expect(response.Code).To(Equal(http.StatusBadRequest), response.Body.String())
			Expect(managerMock.batchCalls).To(BeZero())
		},
			Entry("empty IDs", `{"ids":[],"action":"cancel"}`),
			Entry("missing IDs", `{"action":"cancel"}`),
			Entry("missing action", `{"ids":["11111111-1111-4111-8111-111111111111"]}`),
			Entry("resume", `{"ids":["11111111-1111-4111-8111-111111111111"],"action":"resume"}`),
			Entry("suspend", `{"ids":["11111111-1111-4111-8111-111111111111"],"action":"suspend"}`),
			Entry("delete", `{"ids":["11111111-1111-4111-8111-111111111111"],"action":"delete"}`),
			Entry("unknown field", `{"ids":["11111111-1111-4111-8111-111111111111"],"action":"cancel","other":true}`),
			Entry("malformed JSON", `{`),
		)

		It("accepts the 100-ID limit and rejects larger requests", func() {
			ids := make([]string, 100)
			for i := range ids {
				ids[i] = uuid.NewString()
			}
			result := cancelBatch(ctx, ids...)
			Expect(result.Failed).To(HaveLen(100))
			ids = append(ids, uuid.NewString())
			body, err := json.Marshal(api.WorkflowBatch{Ids: ids, Action: api.WORKFLOWBATCHACTION_CANCEL})
			Expect(err).NotTo(HaveOccurred())
			Expect(requestBatch(ctx, string(body)).Code).To(Equal(http.StatusBadRequest))
			Expect(managerMock.batchCalls).To(BeZero())
		})

		It("returns single-item failures as HTTP errors like the workloads batch API", func() {
			id := uuid.NewString()
			response := requestBatch(ctx, fmt.Sprintf(`{"ids":[%q],"action":"cancel"}`, id))
			Expect(response.Code).To(Equal(http.StatusNotFound), response.Body.String())
			Expect(managerMock.batchCalls).To(BeZero())
		})

		It("does not forward YAML or missing workflows while accepting eligible native workflows", func() {
			id := newWorkflow("wf-native")
			yamlID := insertV2Workload(randoms.TenantId, randoms.ClusterId, randoms.ProjectIdStr, true)
			missingID := uuid.NewString()
			actionsBefore := countActions()
			result := cancelBatch(ctx, yamlID, id, missingID)
			Expect(result.Succeeded).To(Equal([]string{id}))
			Expect(result.Failed).To(ConsistOf(
				HaveField("Id", yamlID), HaveField("Id", missingID),
			))
			for _, failure := range result.Failed {
				Expect(failure.Code).To(Equal(int32(http.StatusNotFound)))
			}
			Expect(managerMock.lastIds).To(Equal([]string{id}))
			Expect(countActions()).To(Equal(actionsBefore + 1))
			checkCancellationHistory(id)
		})

		DescribeTable("hides workflows outside the caller's tenant or project scopes", func(otherTenant bool) {
			id := newWorkflow("wf-hidden")
			restrictedCtx := ctx
			if otherTenant {
				restrictedCtx = testing.SetContext(fmt.Sprint(randoms.TenantId+1), testing.TestUser, nil)
			} else {
				testing_crud.NewRandomsBasedAuthMockClient().With(testutils.NewRandomValues()).AllowedProjectsToContext(&restrictedCtx)
			}
			result := cancelBatch(restrictedCtx, id, uuid.NewString())
			Expect(result.Succeeded).To(BeEmpty())
			Expect(result.Failed).To(HaveLen(2))
			for _, failure := range result.Failed {
				Expect(failure.Code).To(Equal(int32(http.StatusNotFound)))
			}
			Expect(managerMock.batchCalls).To(BeZero())
		}, Entry("another tenant", true), Entry("another project", false))

		It("enforces ownership for every item and cancels only the caller's workflow", func() {
			ownID, otherID := newWorkflow("wf-owned"), newWorkflow("wf-other-owner")
			_, err := runaidb.DB().Table("workloads_v2_snapshots").Where("id = ?", otherID).Update("created_by", "other-user")
			Expect(err).NotTo(HaveOccurred())
			checkerClusterClient.SetMock(checkerClusterClient.NewSimpleMockClient().WithCluster(randoms.ClusterId, testing.BuildDisplayedCluster(randoms.ClusterId, testing.TestClusterVersionWorkflows, convutils.Ref(true))))
			checker.InitClusterCapabilitiesChecker("", testing.GetDefaultClustersCacheConfig(), "")
			authClient.SetMockAuthorizationClient(&workflowPermissionMock{scopes: authApi.PermittedScopes{Projects: []string{randoms.ProjectIdStr}}})
			DeferCleanup(func() { authClient.SetMockAuthorizationClient(auth.SimpleMockAuthService{}) })
			actionsBefore := countActions()
			result := cancelBatch(ctx, ownID, otherID)
			Expect(result.Succeeded).To(Equal([]string{ownID}))
			Expect(result.Failed).To(ConsistOf(And(HaveField("Id", otherID), HaveField("Code", int32(http.StatusForbidden)))))
			Expect(managerMock.lastIds).To(Equal([]string{ownID}))
			Expect(countActions()).To(Equal(actionsBefore + 1))
			checkCancellationHistory(ownID)
		})

		It("preserves partial manager failures and fails closed on unacknowledged items", func() {
			first, rejected, missing := newWorkflow("wf-success"), newWorkflow("wf-rejected"), newWorkflow("wf-unacknowledged")
			managerMock.batchResponse = &workloads_mgr_api.BatchResponse{
				Succeeded: []string{first, rejected, uuid.NewString()},
				Failed:    []workloads_mgr_api.BatchResponseFailureItem{{Id: rejected, Code: http.StatusConflict, Message: "concurrent cancellation"}},
			}
			actionsBefore := countActions()
			result := cancelBatch(ctx, first, rejected, missing)
			Expect(result.Succeeded).To(Equal([]string{first}))
			Expect(result.Failed).To(ConsistOf(
				And(HaveField("Id", rejected), HaveField("Code", int32(http.StatusConflict)), HaveField("Message", "concurrent cancellation")),
				And(HaveField("Id", missing), HaveField("Code", int32(http.StatusServiceUnavailable))),
			))
			Expect(countActions()).To(Equal(actionsBefore + 1))
			checkCancellationHistory(first)
		})

		DescribeTable("preserves request-wide manager failures for each item", func(code int) {
			first, second := newWorkflow("wf-first"), newWorkflow("wf-second")
			managerMock.returnErr = workloads_mgr_api.NewError(int32(code), "manager rejected cancellation")
			actionsBefore := countActions()
			result := cancelBatch(ctx, first, second)
			Expect(result.Succeeded).To(BeEmpty())
			Expect(result.Failed).To(HaveLen(2))
			for _, failure := range result.Failed {
				Expect(failure.Code).To(Equal(int32(code)))
				Expect(failure.Message).To(Equal("manager rejected cancellation"))
			}
			Expect(countActions()).To(Equal(actionsBefore))
		}, Entry("bad request", http.StatusBadRequest), Entry("conflict", http.StatusConflict), Entry("unavailable", http.StatusServiceUnavailable))

		It("requires a manager response before recording cancellation", func() {
			first, second := newWorkflow("wf-first"), newWorkflow("wf-second")
			managerMock.returnNilBatchResult = true
			actionsBefore := countActions()
			result := cancelBatch(ctx, first, second)
			Expect(result.Succeeded).To(BeEmpty())
			Expect(result.Failed).To(HaveLen(2))
			for _, failure := range result.Failed {
				Expect(failure.Code).To(Equal(int32(http.StatusServiceUnavailable)))
			}
			Expect(countActions()).To(Equal(actionsBefore))
		})

		It("does not cancel or record the same workflow twice when IDs repeat", func() {
			id := newWorkflow("wf-repeated")
			actionsBefore := countActions()
			result := cancelBatch(ctx, id, id)
			Expect(result.Succeeded).To(Equal([]string{id}))
			Expect(result.Failed).To(BeEmpty())
			Expect(managerMock.lastIds).To(Equal([]string{id}))
			Expect(countActions()).To(Equal(actionsBefore + 1))
			checkCancellationHistory(id)
		})
	})

	Context("get and delete", func() {
		// insertOtherWorkload inserts a workload of another type, with a snapshot of its own.
		insertOtherWorkload := func() string {
			workloadId := insertV2Workload(randoms.TenantId, randoms.ClusterId, randoms.ProjectIdStr, false)
			Expect(dao_crud.DbUpsertWorkloadV2Snapshot(ctx, &models_crud.WorkloadV2Snapshot{SnapshotBase: models_crud.SnapshotBase{
				ID:           uuid.MustParse(workloadId),
				TenantId:     int32(randoms.TenantId),
				ClusterId:    randoms.ClusterId,
				ProjectId:    randoms.ProjectIdStr,
				WorkloadType: "GenericJob",
				Name:         "other",
				CreatedBy:    testing.TestUser,
			}, Spec: &workloadsApi.SupersetSpec{}})).To(BeNil())
			return workloadId
		}

		requestWithCredentials := func() *api.WorkflowCreationRequest {
			originalAssets := assets.Get()
			DeferCleanup(func() { assets.SetMock(originalAssets) })
			assets.SetMock(assets.NewSimpleMock().WithCredentials([]assetsApi.CredentialsListResponseEntry{{
				Meta: assetsApi.AssetMeta{
					Name:    "my-token",
					Id:      "8a2e6d1b-3f7c-4e9a-b5d0-6c4a2f8e1b93",
					Kind:    assetsApi.ASSETKIND_PASSWORD,
					Private: *assetsApi.NewNullableBool(convutils.Ref(true)),
				},
			}}))

			request := createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "", "")
			request.Spec.Groups[0].Tasks[0].EnvironmentVariables = &[]api.EnvironmentVariable{
				{
					Name: convutils.Ref("API_TOKEN"),
					UserCredential: convutils.Ref(api.EnvironmentVariableUserCredential{
						Name: convutils.Ref("my-token"),
						Key:  convutils.Ref("password"),
					}),
				},
				{Name: convutils.Ref("HF_TOKEN"), Value: convutils.Ref("hf_redacted")},
				{Name: convutils.Ref("LOG_LEVEL"), Value: convutils.Ref("debug")},
			}
			return request
		}

		envVarNames := func(workflow workloadsApi.Workflow) []string {
			var names []string
			for _, envVar := range workflow.Spec.Groups[0].Tasks[0].EnvironmentVariables {
				names = append(names, *envVar.Name.Get())
			}
			return names
		}

		It("gets the workflow's spec and actual phase", func() {
			workloadId := submitWorkflow(createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "", ""))

			response, err := workflowsService.GetWorkflow(ctx, workloadId)
			Expect(err).NotTo(HaveOccurred())
			Expect(response.Code).To(Equal(http.StatusOK))

			workflow := response.Body.(workloadsApi.Workflow)
			Expect(workflow.WorkloadId).To(Equal(workloadId))
			Expect(workflow.Name).To(Equal("wf-1"))
			Expect(workflow.RequestedName).To(Equal("wf-1"))
			Expect(workflow.ProjectId).To(Equal(randoms.ProjectIdStr))
			Expect(workflow.ClusterId).To(Equal(randoms.ClusterId))
			Expect(workflow.CreatedBy).To(Equal(testing.TestUser))
			Expect(*workflow.ActualPhase).To(Equal(workloadsApi.PHASE_RUNNING))
			Expect(*workflow.Spec.Groups[0].Tasks[0].Image.Get()).To(Equal("busybox:1.37"))
			Expect(*workflow.Spec.PriorityClass.Get()).To(Equal(workflowDefaultPriority))
		})

		It("keeps the creator's user credentials and redacts plaintext tokens", func() {
			workloadId := submitWorkflow(requestWithCredentials())

			response, _ := workflowsService.GetWorkflow(ctx, workloadId)
			Expect(response.Code).To(Equal(http.StatusOK))

			workflow := response.Body.(workloadsApi.Workflow)
			Expect(envVarNames(workflow)).To(Equal([]string{"API_TOKEN", "HF_TOKEN", "LOG_LEVEL"}))
			Expect(workflow.Spec.Groups[0].Tasks[0].EnvironmentVariables[1].Value.IsSet()).To(BeFalse())
			Expect(*workflow.Spec.Groups[0].Tasks[0].EnvironmentVariables[2].Value.Get()).To(Equal("debug"))
		})

		It("hides user credentials from a user who is not the creator", func() {
			workloadId := submitWorkflow(requestWithCredentials())

			otherUserCtx := context.WithValue(ctx, runaictx.CfSubjectID, "other-user@run.ai")
			response, _ := workflowsService.GetWorkflow(otherUserCtx, workloadId)
			Expect(response.Code).To(Equal(http.StatusOK))

			workflow := response.Body.(workloadsApi.Workflow)
			Expect(envVarNames(workflow)).To(Equal([]string{"HF_TOKEN", "LOG_LEVEL"}))
			Expect(workflow.Spec.Groups[0].Tasks[0].EnvironmentVariables[0].Value.IsSet()).To(BeFalse())
		})

		It("deletes the workflow through workloads-manager", func() {
			workloadId := submitWorkflow(createWorkflowRequest("wf-1", randoms.ProjectIdStr, randoms.ClusterId, "", ""))

			response, err := workflowsService.DeleteWorkflow(ctx, workloadId)
			Expect(err).NotTo(HaveOccurred())
			Expect(response.Code).To(Equal(http.StatusAccepted))
			Expect(response.Body).To(BeNil())
			Expect(managerMock.lastAction).To(Equal(workloads_mgr_api.WORKLOADSV2BATCHACTION_DELETE))
			Expect(managerMock.lastIds).To(ConsistOf(workloadId))
		})

		DescribeTable("doesn't get a workload that is not a workflow",
			func(insertWorkload func() string) {
				response, _ := workflowsService.GetWorkflow(ctx, insertWorkload())
				Expect(response.Code).To(Equal(http.StatusNotFound))
			},
			Entry("a workload without a snapshot", func() string {
				return insertV2Workload(randoms.TenantId, randoms.ClusterId, randoms.ProjectIdStr, false)
			}),
			Entry("a workload whose snapshot is of another type", func() string { return insertOtherWorkload() }),
			Entry("an unknown ID", uuid.NewString),
		)

		DescribeTable("deletes a workload without a workflow snapshot through workloads-manager",
			func(insertWorkload func() string) {
				workloadId := insertWorkload()

				response, err := workflowsService.DeleteWorkflow(ctx, workloadId)
				Expect(err).NotTo(HaveOccurred())
				Expect(response.Code).To(Equal(http.StatusAccepted))
				Expect(managerMock.lastAction).To(Equal(workloads_mgr_api.WORKLOADSV2BATCHACTION_DELETE))
				Expect(managerMock.lastIds).To(ConsistOf(workloadId))
			},
			Entry("a workflow whose snapshot was not saved", func() string {
				workloadId := insertV2Workload(randoms.TenantId, randoms.ClusterId, randoms.ProjectIdStr, false)
				_, updateErr := runaidb.DB().Table("workloads").Where("id = ?", workloadId).Update("type", Workflow)
				Expect(updateErr).To(BeNil())
				return workloadId
			}),
			Entry("a workload whose snapshot is of another type", func() string { return insertOtherWorkload() }),
		)

		It("doesn't delete an unknown ID", func() {
			response, _ := workflowsService.DeleteWorkflow(ctx, uuid.NewString())
			Expect(response.Code).To(Equal(http.StatusNotFound))
			Expect(managerMock.lastIds).To(BeEmpty())
		})
	})

	Context("progress", func() {
		startedAt := time.Date(2026, 11, 18, 12, 54, 13, 0, time.UTC)
		podId := uuid.NewString()

		// progressRequest is a workflow whose prepare group has a single task that omits its name, and whose train group
		// has two tasks and starts after prepare.
		progressRequest := func(name string) *api.WorkflowCreationRequest {
			task := func(taskName *string) api.WorkflowTask {
				return api.WorkflowTask{
					Name:    taskName,
					Image:   convutils.Ref("busybox:1.37"),
					Command: convutils.Ref("echo"),
				}
			}
			request := createWorkflowRequest(name, randoms.ProjectIdStr, randoms.ClusterId, "", "")
			request.Spec.Groups = []api.WorkflowGroupsInner{
				{
					Name:  convutils.Ref("prepare"),
					Tasks: []api.WorkflowTask{task(nil)},
				},
				{
					Name:      convutils.Ref("train"),
					DependsOn: &[]*string{convutils.Ref("prepare")},
					Tasks:     []api.WorkflowTask{task(convutils.Ref("leader")), task(convutils.Ref("worker"))},
				},
			}
			return request
		}

		// preparing is the progress of the prepare group while its task runs.
		preparing := func() []api.WorkflowProgressEntry {
			return []api.WorkflowProgressEntry{
				{
					Path:      "prepare",
					Type:      api.WORKFLOWPROGRESSENTRYTYPE_GROUP,
					Name:      "prepare",
					Status:    "Running",
					StartedAt: &startedAt,
				},
				{
					Path:       "prepare(1)",
					Type:       api.WORKFLOWPROGRESSENTRYTYPE_ATTEMPT,
					Name:       "prepare",
					ParentPath: convutils.Ref("prepare"),
					Attempt:    convutils.Ref(int32(1)),
					Status:     "Running",
					StartedAt:  &startedAt,
				},
				{
					Path:       "prepare(1).prepare",
					Type:       api.WORKFLOWPROGRESSENTRYTYPE_TASK,
					Name:       "prepare",
					ParentPath: convutils.Ref("prepare(1)"),
					Status:     "Running",
					StartedAt:  &startedAt,
					PodId:      convutils.Ref(podId),
					NodeName:   convutils.Ref("node-1"),
				},
			}
		}

		getProgress := func(workloadId string, offset, limit int32) api.WorkflowProgressResponse {
			response, err := workflowsService.GetWorkflowProgress(ctx, workloadId, offset, limit)
			Expect(err).NotTo(HaveOccurred())
			Expect(response.Code).To(Equal(http.StatusOK))
			return response.Body.(api.WorkflowProgressResponse)
		}

		updateProgress := func(workloadId string, entries []api.WorkflowProgressEntry) int {
			response, err := workflowsService.UpdateWorkflowProgress(ctx, workloadId, api.WorkflowProgressUpdateRequest{Entries: entries})
			Expect(err).NotTo(HaveOccurred())
			return response.Code
		}

		paths := func(entries []api.WorkflowProgressEntry) []string {
			var result []string
			for _, entry := range entries {
				result = append(result, entry.Path)
			}
			return result
		}

		It("adds the groups and tasks of the spec that haven't started", func() {
			workloadId := submitWorkflow(progressRequest("wf-1"))

			entries := getProgress(workloadId, 0, 50).Entries
			Expect(paths(entries)).To(Equal([]string{"prepare", "prepare.prepare", "train", "train.leader", "train.worker"}))
			Expect(entries).To(HaveEach(HaveField("Status", api.WORKFLOWPROGRESSENTRYSTATUS_NOT_STARTED)))
			Expect(entries[1]).To(Equal(api.WorkflowProgressEntry{
				Path:       "prepare.prepare",
				Type:       api.WORKFLOWPROGRESSENTRYTYPE_TASK,
				Name:       "prepare",
				ParentPath: convutils.Ref("prepare"),
				Status:     api.WORKFLOWPROGRESSENTRYSTATUS_NOT_STARTED,
			}))
			Expect(entries[2].DependsOn).To(HaveValue(Equal([]string{"prepare"})))
		})

		It("shows the entries that the cluster reported instead of the spec's entries of a started group", func() {
			workloadId := submitWorkflow(progressRequest("wf-1"))
			Expect(updateProgress(workloadId, preparing())).To(Equal(http.StatusNoContent))

			entries := getProgress(workloadId, 0, 50).Entries
			Expect(paths(entries)).To(Equal([]string{"prepare", "prepare(1)", "prepare(1).prepare", "train", "train.leader", "train.worker"}))
			Expect(entries[1].Attempt).To(HaveValue(Equal(int32(1))))
			task := entries[2]
			Expect(task.Type).To(Equal(api.WORKFLOWPROGRESSENTRYTYPE_TASK))
			Expect(task.ParentPath).To(HaveValue(Equal("prepare(1)")))
			Expect(task.StartedAt).To(HaveValue(BeTemporally("==", startedAt)))
			Expect(task.PodId).To(HaveValue(Equal(podId)))
			Expect(task.NodeName).To(HaveValue(Equal("node-1")))
		})

		It("updates the sent entries and keeps the others", func() {
			workloadId := submitWorkflow(progressRequest("wf-1"))
			Expect(updateProgress(workloadId, preparing())).To(Equal(http.StatusNoContent))

			completed := preparing()[2]
			completed.Status = "Completed"
			completed.ExitCode = convutils.Ref(int32(0))
			completed.NodeName = nil
			Expect(updateProgress(workloadId, []api.WorkflowProgressEntry{completed})).To(Equal(http.StatusNoContent))

			entries := getProgress(workloadId, 0, 50).Entries
			Expect(paths(entries)).To(Equal([]string{"prepare", "prepare(1)", "prepare(1).prepare", "train", "train.leader", "train.worker"}))
			Expect(entries[0].Status).To(Equal(api.WORKFLOWPROGRESSENTRYSTATUS_RUNNING))
			Expect(entries[2].Status).To(Equal(api.WORKFLOWPROGRESSENTRYSTATUS_COMPLETED))
			Expect(entries[2].ExitCode).To(HaveValue(Equal(int32(0))))
			Expect(entries[2].NodeName).To(BeNil())
		})

		It("keeps only the reported entries of a workflow without a snapshot", func() {
			workloadId := insertV2Workload(randoms.TenantId, randoms.ClusterId, randoms.ProjectIdStr, false)
			Expect(updateProgress(workloadId, preparing())).To(Equal(http.StatusNoContent))

			Expect(paths(getProgress(workloadId, 0, 50).Entries)).To(Equal([]string{"prepare", "prepare(1)", "prepare(1).prepare"}))
		})

		It("pages the entries", func() {
			workloadId := submitWorkflow(progressRequest("wf-1"))

			first := getProgress(workloadId, 0, 2)
			Expect(paths(first.Entries)).To(Equal([]string{"prepare", "prepare.prepare"}))
			Expect(first.Next).To(Equal(int32(2)))

			last := getProgress(workloadId, 4, 2)
			Expect(paths(last.Entries)).To(Equal([]string{"train.worker"}))
			Expect(last.Next).To(BeZero())
		})

		DescribeTable("doesn't get the progress",
			func(workloadId string, code int) {
				response, _ := workflowsService.GetWorkflowProgress(ctx, workloadId, 0, 50)
				Expect(response.Code).To(Equal(code))
			},
			Entry("of an unknown workflow", uuid.NewString(), http.StatusNotFound),
			Entry("of an invalid ID", "not-a-uuid", http.StatusBadRequest),
		)

		It("rejects an update with the same entry twice", func() {
			workloadId := submitWorkflow(progressRequest("wf-1"))
			entries := append(preparing(), preparing()[0])

			Expect(updateProgress(workloadId, entries)).To(Equal(http.StatusBadRequest))
		})

		It("rejects an update of a workflow that isn't in the control plane", func() {
			Expect(updateProgress(uuid.NewString(), preparing())).To(Equal(http.StatusPreconditionFailed))
		})

		It("doesn't update the progress of another tenant's workflow", func() {
			otherTenantId := randoms.TenantId + 1
			otherCtx := testing.SetContext(fmt.Sprint(otherTenantId), testing.TestUser, []string{})
			workloadId := insertV2Workload(otherTenantId, randoms.ClusterId, randoms.ProjectIdStr, false)
			response, _ := workflowsService.UpdateWorkflowProgress(otherCtx, workloadId, api.WorkflowProgressUpdateRequest{Entries: preparing()[:1]})
			Expect(response.Code).To(Equal(http.StatusNoContent))

			failed := preparing()[0]
			failed.Status = "Failed"
			Expect(updateProgress(workloadId, []api.WorkflowProgressEntry{failed})).To(Equal(http.StatusPreconditionFailed))

			stored, apiErr := dao.DbGetWorkflowProgressEntries(otherCtx, otherTenantId, uuid.MustParse(workloadId))
			Expect(apiErr).To(BeNil())
			Expect(stored).To(ConsistOf(HaveField("Status", "Running")))
		})

		It("replaces the progress of each workflow in a sync", func() {
			first := submitWorkflow(progressRequest("wf-1"))
			Expect(updateProgress(first, preparing())).To(Equal(http.StatusNoContent))
			second := submitWorkflow(progressRequest("wf-2"))

			response, err := workflowsService.SyncWorkflowProgress(ctx, []api.WorkflowProgressSyncRequest{
				{WorkloadId: first, Entries: preparing()[:1]},
				{WorkloadId: second, Entries: preparing()},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(response.Code).To(Equal(http.StatusNoContent))

			Expect(paths(getProgress(first, 0, 50).Entries)).To(Equal([]string{"prepare", "train", "train.leader", "train.worker"}))
			Expect(paths(getProgress(second, 0, 50).Entries)).To(Equal([]string{"prepare", "prepare(1)", "prepare(1).prepare", "train", "train.leader", "train.worker"}))
		})

		It("syncs the other workflows when one fails", func() {
			workloadId := submitWorkflow(progressRequest("wf-1"))
			unknownId := uuid.NewString()
			invalidId := uuid.NewString()
			invalid := preparing()
			invalid[1].Type = "step"
			otherTenantWorkloadId := insertV2Workload(randoms.TenantId+1, randoms.ClusterId, randoms.ProjectIdStr, false)

			response, _ := workflowsService.SyncWorkflowProgress(ctx, []api.WorkflowProgressSyncRequest{
				{WorkloadId: unknownId, Entries: preparing()},
				{WorkloadId: workloadId, Entries: preparing()},
				{WorkloadId: invalidId, Entries: invalid},
				{WorkloadId: otherTenantWorkloadId, Entries: preparing()},
			})
			Expect(response.Code).To(Equal(http.StatusMultiStatus))
			body := response.Body.(api.WorkflowProgressSyncResponse)
			Expect(body.SuccessfullySyncedWorkloads).To(ConsistOf(workloadId))
			Expect(body.FailedWorkloads).To(ConsistOf(unknownId, invalidId, otherTenantWorkloadId))

			Expect(getProgress(workloadId, 0, 50).Entries).To(HaveLen(6))
		})

		It("rejects a sync with a malformed workload ID", func() {
			workloadId := submitWorkflow(progressRequest("wf-1"))

			response, _ := workflowsService.SyncWorkflowProgress(ctx, []api.WorkflowProgressSyncRequest{
				{WorkloadId: workloadId, Entries: preparing()},
				{WorkloadId: "not-a-uuid", Entries: preparing()},
			})
			Expect(response.Code).To(Equal(http.StatusBadRequest))
			Expect(getProgress(workloadId, 0, 50).Entries).To(HaveEach(HaveField("Status", api.WORKFLOWPROGRESSENTRYSTATUS_NOT_STARTED)))
		})
	})
})
