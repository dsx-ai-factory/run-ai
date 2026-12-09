/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"time"

	clusterapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	orgapi "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/clients/authorization"
	clusterMock "github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/clients/clusterservice"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/clients/orgunit"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/clients/policies"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	backendMock "github.com/dsx-ai-factory/run-ai/control-plane/workloads/mocks/pkg/clients/backend"
	workloadsapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/clients/assets"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/clients/clusterservice"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/clients/org_unit"
	workloadsMgr "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/clients/workloads_mgr"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/dao_crud"
	workloadtest "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/test"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/testing_crud"
	events "github.com/dsx-ai-factory/run-ai/runai-application-packages/async-events"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/testutils"
	assetsapi "github.com/dsx-ai-factory/run-ai/runai-clients/assets-service-client/generated"
	policyapi "github.com/dsx-ai-factory/run-ai/runai-clients/policy-service-client/generated"
	manager "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
	checkerCluster "github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/clients/cluster"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	lwsv1 "sigs.k8s.io/lws/api/leaderworkerset/v1"
)

type gpuManifestRecorder struct {
	workloadsMgrMock
	createdIDs []string
}

func (m *gpuManifestRecorder) CreateWorkloadV2(_ context.Context, req manager.WorkloadV2CreateRequest) (*manager.WorkloadV2, *manager.Error) {
	workload := *m.createResponse
	// Stand in for the separate workloads-manager creation notification, which
	// populates the tracking row used by GET, suspend, and resume.
	workload.Metadata.Id = insertV2Workload(uint(workload.Metadata.TenantId), workload.Metadata.ClusterId, workload.Metadata.ProjectId, true)
	m.createdIDs = append(m.createdIDs, workload.Metadata.Id)
	workload.Metadata.Name = req.Metadata.GetName()
	workload.WorkloadManifest = req.Manifest
	m.getResponse = &manager.WorkloadV2GetResponse{Workload: workload}
	return &workload, nil
}

func (m *gpuManifestRecorder) UpdateWorkloadInternal(_ context.Context, _ string, req manager.WorkloadV2UpdateRequest) (*manager.WorkloadV2, *manager.Error) {
	m.getResponse.Workload.WorkloadManifest = req.Manifest
	return &m.getResponse.Workload, nil
}

type placementLookup struct {
	clusterMock.ClientInterface
	clusterID   string
	nodes       []map[string]string
	selectors   []map[string]string
	poolIDCalls [][]string
	err         error
}

func (c *placementLookup) GetNodesInternal(
	_ context.Context, clusterID string, pools []string, labelKey, labelValue string, offset, limit int32,
) ([]clusterapi.NodeSummary, error) {
	GinkgoHelper()
	Expect(offset).To(BeZero())
	Expect(limit).To(Equal(int32(1)))
	c.selectors = append(c.selectors, map[string]string{labelKey: labelValue})
	c.poolIDCalls = append(c.poolIDCalls, slices.Clone(pools))
	if c.err != nil {
		return nil, c.err
	}
	Expect(clusterID).To(Equal(c.clusterID))
	if slices.Contains(pools, "eligible") {
		for _, labels := range c.nodes {
			if value, ok := labels[labelKey]; ok && value == labelValue {
				return []clusterapi.NodeSummary{{Name: "worker-07", NodePoolId: "eligible"}}, nil
			}
		}
	}
	return []clusterapi.NodeSummary{}, nil
}

var _ = Describe("GPU selection over the workload HTTP API", func() {
	var (
		ctx       context.Context
		router    http.Handler
		project   *testutils.RandomValues
		recorder  *gpuManifestRecorder
		inventory *placementLookup
		projects  *org_unit.SimpleMock
	)
	const customResource = "vendor.example/device"
	const customLabel = "vendor.example/model"
	const nvidia = "nvidia.com/gpu"
	const nvidiaLabel = "nvidia.com/gpu.product"

	BeforeEach(func() {
		project = testutils.NewRandomValues()
		ctx = workloadtest.SetContext(project.TenantIdStr, workloadtest.TestUser, nil)
		auth := testing_crud.NewRandomsBasedAuthMockClient().With(project)
		auth.AllowedProjectsToContext(&ctx)
		authorization.SetMock(auth)
		orgunit.SetMock(auth.OrgUnitMock())
		policies.SetMock(policies.SimpleMockClientFactory{})
		assets.SetMock(assets.NewSimpleMock())
		cluster := workloadtest.BuildDisplayedCluster(project.ClusterId, "3.1.0", nil)
		cluster.SetDomain("https://cluster.example.com")
		checkerCluster.SetMock(checkerCluster.NewSimpleMockClient().WithCluster(project.ClusterId, cluster))
		checker.InitClusterCapabilitiesChecker("", workloadtest.GetDefaultClustersCacheConfig(), "")
		clusterClient := clusterMock.NewSimpleMock().WithDefaultNodePool(project.ClusterId).WithNodePools(project.ClusterId, "h100", "cpu").WithCluster(project.ClusterId, &cluster)
		poolList, err := clusterClient.GetNodePoolsInternalByCluster(ctx, project.ClusterId)
		Expect(err).NotTo(HaveOccurred())
		for i := range poolList.Nodepools {
			pool := &poolList.Nodepools[i]
			if !pool.IsDefault {
				pool.LabelKey, pool.LabelValue = "pool", pool.Name
			}
		}
		inventory = &placementLookup{ClientInterface: clusterClient,
			clusterID: project.ClusterId, nodes: []map[string]string{
				{nvidiaLabel: "H100"},
				{customLabel: "Model-X"},
			}}
		clusterservice.SetMock(inventory)
		projectInfo := GetProjectResponse(*project)
		projectInfo.DefaultNodePools = []string{"cpu", "h100"}
		for _, pool := range []struct{ name, id string }{{"h100", "eligible"}, {"cpu", "other"}} {
			resource := orgapi.Resources{}
			nodePool := orgapi.NewResourcesNodePool(pool.id)
			nodePool.SetName(pool.name)
			resource.SetNodePool(*nodePool)
			resource.Gpu.SetLimit(0)
			projectInfo.Resources = append(projectInfo.Resources, resource)
		}
		projects = org_unit.NewSimpleMock().WithRandoms(project).WithProject(project.ProjectIdStr, projectInfo)
		org_unit.SetMock(projects)
		recorder = &gpuManifestRecorder{workloadsMgrMock: workloadsMgrMock{createResponse: &manager.WorkloadV2{
			Metadata:     manager.WorkloadV2Metadata{ProjectId: project.ProjectIdStr, ProjectName: GetProjectResponse(*project).Name, TenantId: int32(project.TenantId), ClusterId: project.ClusterId, DepartmentId: project.DepartmentId, CreatedBy: workloadtest.TestUser},
			DesiredPhase: manager.DESIREDPHASE_RUNNING,
		}}}
		workloadsMgr.SetMock(recorder)
		settings := &backendMock.TenantSettingsClient{}
		router = api.NewRouter(api.NewWorkspacesAPIController(NewWorkspacesService(settings)), api.NewTrainingsAPIController(NewTrainingsService(settings)),
			api.NewInferencesAPIController(NewInferencesService(settings)), api.NewWorkloadTemplatesAPIController(NewTemplatesService()),
			api.NewDistributedAPIController(NewDistributedService(settings)), api.NewDistributedInferencesAPIController(NewDistributedInferenceService(settings)))
		DeferCleanup(func() {
			Expect(dao_crud.DbDeleteWorkloadV2Snapshots(ctx, project.TenantId, recorder.createdIDs, nil)).To(BeNil())
			workloadtest.CleanTables()
		})
	})

	request := func(method, path string, body any, wantStatus int) []byte {
		GinkgoHelper()
		req := httptest.NewRequest(method, path, makePayload(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		result := httptest.NewRecorder()
		router.ServeHTTP(result, req)
		Expect(result.Code).To(Equal(wantStatus), "%s %s: %s", method, path, result.Body.String())
		return result.Body.Bytes()
	}

	submit := func(collection, name string, spec any) workloadsapi.SupersetWorkload {
		GinkgoHelper()
		raw := request(http.MethodPost, "/api/v1/workloads/"+collection, map[string]any{
			"name": name, "projectId": project.ProjectIdStr, "clusterId": project.ClusterId, "spec": spec,
		}, http.StatusAccepted)
		var created workloadsapi.SupersetWorkload
		Expect(json.Unmarshal(raw, &created)).To(Succeed())
		return created
	}

	submittedTemplate := func() corev1.PodTemplateSpec {
		GinkgoHelper()
		var manifest struct {
			Spec struct{ Template corev1.PodTemplateSpec }
		}
		Expect(recorder.getResponse).NotTo(BeNil())
		raw, err := json.Marshal(recorder.getResponse.Workload.WorkloadManifest)
		Expect(err).NotTo(HaveOccurred())
		Expect(json.Unmarshal(raw, &manifest)).To(Succeed())
		return manifest.Spec.Template
	}

	assertPlacement := func(resource, key, model string, devices int64) []corev1.NodeSelectorTerm {
		GinkgoHelper()
		template := submittedTemplate()
		Expect(template.Spec.Containers).NotTo(BeEmpty())
		for _, list := range []corev1.ResourceList{template.Spec.Containers[0].Resources.Requests, template.Spec.Containers[0].Resources.Limits} {
			quantity, ok := list[corev1.ResourceName(resource)]
			Expect(ok).To(BeTrue())
			Expect(quantity.Value()).To(Equal(devices))
			if resource != nvidia {
				Expect(list).NotTo(HaveKey(corev1.ResourceName(nvidia)))
			}
		}
		Expect(template.Spec.NodeSelector).To(BeEmpty())
		Expect(template.Spec.Affinity).NotTo(BeNil())
		Expect(template.Spec.Affinity.NodeAffinity).NotTo(BeNil())
		required := template.Spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution
		Expect(required).NotTo(BeNil())
		Expect(required.NodeSelectorTerms).NotTo(BeEmpty())
		for _, term := range required.NodeSelectorTerms {
			Expect(term.MatchFields).To(BeEmpty())
			if model == "" {
				Expect(term.MatchExpressions).To(HaveLen(1))
			} else {
				Expect(term.MatchExpressions).To(HaveLen(2))
				Expect(term.MatchExpressions).To(ContainElement(corev1.NodeSelectorRequirement{
					Key: key, Operator: corev1.NodeSelectorOpIn, Values: []string{model},
				}))
			}
		}
		return required.NodeSelectorTerms
	}

	It("returns the resource name validation error for an invalid accelerator", func() {
		raw := request(http.MethodPost, "/api/v1/workloads/trainings", map[string]any{
			"name": "invalid-resource", "clusterId": project.ClusterId, "projectId": project.ProjectIdStr,
			"spec": map[string]any{
				"image": "ubuntu", "compute": map[string]int{"gpuDevicesRequest": 1},
				"accelerator": map[string]string{"resourceName": "vendor.example/bad:name"},
			},
		}, http.StatusBadRequest)
		var problem workloadsapi.SubmissionErrorV2
		Expect(json.Unmarshal(raw, &problem)).To(Succeed())
		Expect(problem.Message).To(Equal(`spec.accelerator.resourceName "vendor.example/bad:name" is not a Kubernetes extended resource name`))
	})

	DescribeTable("rejects invalid sizing for an explicit accelerator at submission",
		func(compute map[string]any, expectedMessage string) {
			raw := request(http.MethodPost, "/api/v1/workloads/trainings", map[string]any{
				"name": "invalid-sizing", "clusterId": project.ClusterId, "projectId": project.ProjectIdStr,
				"spec": map[string]any{"image": "ubuntu", "compute": compute, "accelerator": map[string]string{"resourceName": customResource}},
			}, http.StatusBadRequest)
			var problem workloadsapi.SubmissionErrorV2
			Expect(json.Unmarshal(raw, &problem)).To(Succeed())
			Expect(problem.Message).To(ContainSubstring(expectedMessage))
			Expect(recorder.createdIDs).To(BeEmpty())
		},
		Entry("fractional custom device", map[string]any{"gpuMemoryPortionRequest": 0.5}, "non-default accelerator resources require whole GPU units"),
		Entry("custom device with a memory request", map[string]any{"gpuMemoryRequest": "1Gi"}, "non-default accelerator resources require whole GPU units"),
		Entry("custom device also listed as an extended resource", map[string]any{
			"gpuDevicesRequest": 1, "extendedResources": []map[string]string{{"resource": customResource, "quantity": "2"}},
		}, `compute.extendedResources duplicates the requested accelerator resource "vendor.example/device"`),
	)

	DescribeTable("accepts the extended resource quantity when no explicit accelerator count conflicts",
		func(explicit bool, resourceName string, devices int) {
			spec := map[string]any{"image": "ubuntu", "compute": map[string]any{
				"gpuDevicesRequest": devices, "extendedResources": []map[string]string{{"resource": resourceName, "quantity": "2"}},
			}}
			if explicit {
				spec["accelerator"] = map[string]string{"resourceName": resourceName}
			}
			submit("trainings", "extended-quantity", spec)
			resources := submittedTemplate().Spec.Containers[0].Resources
			for _, list := range []corev1.ResourceList{resources.Requests, resources.Limits} {
				quantity := list[corev1.ResourceName(resourceName)]
				Expect(quantity.Value()).To(Equal(int64(2)))
			}
		},
		Entry("legacy NVIDIA request without a model or accelerator", false, nvidia, 1),
		Entry("explicit custom resource with zero whole devices", true, customResource, 0),
	)

	DescribeTable("rejects invalid explicit device label keys before model selection",
		func(resource, model, key string) {
			accelerator := map[string]string{"deviceLabelKey": key}
			if resource != "" {
				accelerator["resourceName"] = resource
			}
			spec := map[string]any{"image": "ubuntu", "compute": map[string]int{"gpuDevicesRequest": 1}, "accelerator": accelerator}
			if model != "" {
				spec["gpuType"] = model
			}
			raw := request(http.MethodPost, "/api/v1/workloads/trainings", map[string]any{
				"name": "invalid-key", "clusterId": project.ClusterId, "projectId": project.ProjectIdStr, "spec": spec,
			}, http.StatusBadRequest)
			var problem workloadsapi.SubmissionErrorV2
			Expect(json.Unmarshal(raw, &problem)).To(Succeed())
			Expect(problem.Message).To(ContainSubstring("spec.accelerator.deviceLabelKey"))
			Expect(recorder.createdIDs).To(BeEmpty())
		},
		Entry("empty key with an otherwise discoverable model", customResource, "Model-X", ""),
		Entry("empty key without a model", customResource, "", ""),
		Entry("malformed key with any", customResource, "any", "invalid key"),
		Entry("malformed key without a resource or model", "", "", "invalid key"),
	)

	DescribeTable("checks H100 in selected or default pools even when the project GPU limit is zero",
		func(selected, expectedPoolIDs []string, expectWarning bool) {
			spec := map[string]any{"image": "ubuntu", "compute": map[string]int{"gpuDevicesRequest": 1}, "gpuType": "H100"}
			if selected != nil {
				spec["nodePools"] = selected
			}
			created := submit("trainings", "h100-placement", spec)
			Expect(created.Spec.GetGpuType()).To(Equal("H100"))
			Expect(inventory.poolIDCalls).To(Equal([][]string{expectedPoolIDs}))
			wantPools := selected
			if len(wantPools) == 0 {
				wantPools = []string{"cpu", "h100"}
			}
			terms := assertPlacement(nvidia, nvidiaLabel, "H100", 1)
			Expect(terms).To(HaveLen(len(wantPools)))
			for i, name := range wantPools {
				Expect(terms[i].MatchExpressions).To(ContainElement(corev1.NodeSelectorRequirement{
					Key: "pool", Operator: corev1.NodeSelectorOpIn, Values: []string{name},
				}))
			}
			if expectWarning {
				Expect(created.Warnings).To(HaveLen(1))
				Expect(created.Warnings[0].Code).To(Equal(gpuTypeNotFound))
			} else {
				Expect(created.Warnings).To(BeEmpty())
			}
		},
		Entry("selected zero-limit H100 pool", []string{"h100"}, []string{"eligible"}, false),
		Entry("H100 in the second selected pool", []string{"cpu", "h100"}, []string{"eligible", "other"}, false),
		Entry("omitted pools use both project defaults", []string(nil), []string{"eligible", "other"}, false),
		Entry("empty pools use both project defaults", []string{}, []string{"eligible", "other"}, false),
		Entry("H100 exists only outside the selected pool", []string{"cpu"}, []string{"other"}, true),
	)

	It("skips inventory when no project default resolves to a pool ID", func() {
		projectInfo, err := projects.GetProjectById(ctx, project.ProjectIdStr)
		Expect(err).To(BeNil())
		projectInfo.Resources = nil
		projects.WithProject(project.ProjectIdStr, *projectInfo)
		created := submit("trainings", "no-eligible-default", map[string]any{
			"image": "ubuntu", "compute": map[string]int{"gpuDevicesRequest": 1}, "gpuType": "H100",
		})
		Expect(inventory.poolIDCalls).To(BeEmpty())
		Expect(created.Warnings).To(HaveLen(1))
		Expect(created.Warnings[0].Code).To(Equal(gpuTypeNotFound))
	})

	DescribeTable("scopes inventory to the submitting project's pool IDs",
		func(requested []string, expectedCalls [][]string) {
			const foreignName = "foreign-h100"
			const foreignID = "other-project-pool-id"
			clusterPools, err := inventory.GetNodePoolsInternalByCluster(ctx, project.ClusterId)
			Expect(err).NotTo(HaveOccurred())
			clusterPools.Nodepools = append(clusterPools.Nodepools, clusterapi.Nodepool{
				Name: foreignName, Id: foreignID, LabelKey: "pool", LabelValue: foreignName,
			})
			pool := orgapi.NewResourcesNodePool(foreignID)
			pool.SetName(foreignName)
			resource := orgapi.Resources{}
			resource.SetNodePool(*pool)
			otherProject := orgapi.Project{Id: "other-project", ClusterId: project.ClusterId, Resources: []orgapi.Resources{resource}}
			projects.WithProject(otherProject.Id, otherProject)

			created := submit("trainings", "project-scoped-inventory", map[string]any{
				"image": "ubuntu", "compute": map[string]int{"gpuDevicesRequest": 1}, "gpuType": "H100", "nodePools": requested,
			})
			Expect(inventory.poolIDCalls).To(Equal(expectedCalls))
			Expect(created.Warnings).To(HaveLen(1))
			Expect(created.Warnings[0].Code).To(Equal(gpuTypeNotFound))
		},
		Entry("only a foreign pool skips inventory", []string{"foreign-h100"}, [][]string(nil)),
		Entry("mixed pools send only the project's CPU pool ID", []string{"foreign-h100", "cpu"}, [][]string{{"other"}}),
	)

	DescribeTable("preserves case-sensitive model labels",
		func(model string) {
			inventory.nodes = append(inventory.nodes, map[string]string{nvidiaLabel: model})
			created := submit("trainings", "exact-model", map[string]any{
				"image": "ubuntu", "compute": map[string]int{"gpuDevicesRequest": 1}, "gpuType": model,
			})
			Expect(created.Spec.GetGpuType()).To(Equal(model))
			Expect(inventory.selectors).To(Equal([]map[string]string{{nvidiaLabel: model}}))
			Expect(created.Warnings).To(BeEmpty())
			assertPlacement(nvidia, nvidiaLabel, model, 1)
		},
		Entry("Any", "Any"),
		Entry("ANY", "ANY"),
	)

	It("requires an explicit label key for a non-NVIDIA model", func() {
		raw := request(http.MethodPost, "/api/v1/workloads/trainings", map[string]any{
			"name": "explicit-key", "clusterId": project.ClusterId, "projectId": project.ProjectIdStr,
			"spec": map[string]any{"image": "ubuntu", "compute": map[string]int{"gpuDevicesRequest": 1}, "gpuType": "Model-X", "accelerator": map[string]string{"resourceName": customResource}},
		}, http.StatusBadRequest)
		Expect(string(raw)).To(ContainSubstring("accelerator.deviceLabelKey"))
	})
	It("preserves placement when inventory cannot be checked", func() {
		inventory.err = errors.New("unavailable")
		created := submit("trainings", "inventory-unavailable", map[string]any{"image": "ubuntu", "compute": map[string]int{"gpuDevicesRequest": 1}, "gpuType": "H100"})
		Expect(created.Warnings).To(HaveLen(1))
		Expect(created.Warnings[0].Code).To(Equal(gpuInventoryUnavailable))
		assertPlacement(nvidia, nvidiaLabel, "H100", 1)
	})

	DescribeTable("checks explicit device label keys and preserves unavailable selections",
		func(requestKey any, expectedKey string, expectWarning bool) {
			created := submit("trainings", "device-key", map[string]any{"image": "ubuntu",
				"compute": map[string]int{"gpuDevicesRequest": 1}, "gpuType": "Model-X",
				"accelerator": map[string]any{"resourceName": customResource, "deviceLabelKey": requestKey}})
			if expectWarning {
				Expect(created.Warnings).To(HaveLen(1))
				Expect(created.Warnings[0].Code).To(Equal("GPU_TYPE_NOT_FOUND_IN_PROJECT_POOLS"))
			} else {
				Expect(created.Warnings).To(BeEmpty())
			}
			assertPlacement(customResource, expectedKey, "Model-X", 1)
		},
		Entry("explicit custom model label", customLabel, customLabel, false),
		Entry("valid unavailable label is preserved with a warning", "lab.example.com/model", "lab.example.com/model", true),
	)

	DescribeTable("limits the full device label key including the prefix",
		func(length, status int) {
			const prefix = "vendor.example/"
			key := prefix + strings.Repeat("a", length-len(prefix))
			inventory.nodes = append(inventory.nodes, map[string]string{key: "Model-X"})
			raw := request(http.MethodPost, "/api/v1/workloads/trainings", map[string]any{
				"name": "device-key-length", "clusterId": project.ClusterId, "projectId": project.ProjectIdStr,
				"spec": map[string]any{
					"image": "ubuntu", "compute": map[string]int{"gpuDevicesRequest": 1}, "gpuType": "Model-X",
					"accelerator": map[string]string{"resourceName": customResource, "deviceLabelKey": key},
				},
			}, status)
			if status == http.StatusBadRequest {
				Expect(recorder.createdIDs).To(BeEmpty())
				Expect(inventory.selectors).To(BeEmpty())
				return
			}
			var created workloadsapi.SupersetWorkload
			Expect(json.Unmarshal(raw, &created)).To(Succeed())
			Expect(created.Warnings).To(BeEmpty())
			assertPlacement(customResource, key, "Model-X", 1)
		},
		Entry("accepts 63 characters", 63, http.StatusAccepted),
		Entry("rejects 64 characters", 64, http.StatusBadRequest),
	)

	It("accepts an ordinary GPU count without querying inventory or issuing a warning", func() {
		created := submit("trainings", "plain-gpu", map[string]any{
			"image": "ubuntu", "compute": map[string]int{"gpuDevicesRequest": 1},
		})
		Expect(created.Warnings).To(BeEmpty())
		Expect(inventory.selectors).To(BeEmpty())
	})

	DescribeTable("requests the exact custom resource and checks only the optional model label",
		func(model, warning string) {
			resource := map[string]string{"resourceName": customResource}
			spec := map[string]any{"image": "ubuntu", "compute": map[string]int{"gpuDevicesRequest": 2}, "accelerator": resource}
			if model != "" {
				spec["gpuType"] = model
				resource["deviceLabelKey"] = customLabel
			}
			created := submit("trainings", "custom-device", spec)
			Expect(created.Spec.Accelerator.Get().GetResourceName()).To(Equal(customResource))
			if model == "" {
				Expect(inventory.selectors).To(BeEmpty())
			} else {
				Expect(inventory.selectors).To(Equal([]map[string]string{{customLabel: model}}))
			}
			if warning == "" {
				Expect(created.Warnings).To(BeEmpty())
			} else {
				Expect(created.Warnings).To(HaveLen(1))
				Expect(created.Warnings[0].Code).To(Equal(warning))
			}
			assertPlacement(customResource, customLabel, model, 2)
		},
		Entry("resource only", "", gpuInventoryUnavailable),
		Entry("matching label", "Model-X", ""),
		Entry("missing label value", "MissingModel", gpuTypeNotFound),
	)

	DescribeTable("accepts JSON and submits the resolved Pod template",
		func(collection, model, resource, key string, warning bool) {
			spec := map[string]any{"image": "ubuntu", "compute": map[string]int{"gpuDevicesRequest": 1}, "gpuType": model}
			if resource != nvidia {
				spec["accelerator"] = map[string]string{"resourceName": resource, "deviceLabelKey": key}
			}
			if collection == "inferences" {
				spec["servingPort"] = map[string]any{"container": 8080, "protocol": "http"}
			}
			created := submit(collection, "gpu-selection", spec)
			Expect(created.Spec.GetGpuType()).To(Equal(model))
			if resource != nvidia {
				Expect(created.Spec.Accelerator.Get().GetDeviceLabelKey()).To(Equal(key))
			}
			if warning {
				Expect(created.Warnings).To(HaveLen(1))
				Expect(created.Warnings[0].Code).To(Equal("GPU_TYPE_NOT_FOUND_IN_PROJECT_POOLS"))
				Expect(created.Warnings[0].Field).To(Equal("spec.gpuType"))
			} else {
				Expect(created.Warnings).To(BeEmpty())
			}
			assertPlacement(resource, key, model, 1)
		},
		Entry("workspace defaults an H100 to NVIDIA", "workspaces", "H100", nvidia, nvidiaLabel, false),
		Entry("training honors the explicit custom device label", "trainings", "Model-X", customResource, customLabel, false),
		Entry("inference warns when H100 appears only under a different label key", "inferences", "H100", customResource, customLabel, true),
	)
	Context("compute asset GPU type", func() {
		var assetID string
		var flat assetsapi.SupersetSpec

		BeforeEach(func() {
			meta := assetsapi.NewAssetMeta("gpu-compute", assetsapi.SCOPE_TENANT, uuid.NewString(), assetsapi.ASSETKIND_COMPUTE, workloadtest.TestUser, time.Now(), workloadtest.TestUser, time.Now())
			assetID = meta.Id
			flat = assetsapi.SupersetSpec{}
			compute := assetsapi.DistributedInferenceLeaderWorkerSpecCompute{}
			compute.SetGpuDevicesRequest(1)
			flat.SetCompute(compute)
			assets.SetMock(assets.NewSimpleMock().WithAssetMeta(meta).
				WithMapping(api.WORKLOADTYPE_WORKSPACE, assetID, &flat).
				WithMapping(api.WORKLOADTYPE_DISTRIBUTED, assetID, &flat).
				WithMapping(api.WORKLOADTYPE_DISTRIBUTED_INFERENCE, assetID, &flat))
		})

		DescribeTable("resolves template GPU placement through the normal merge", func(savedModel string) {
			const templates = "/api/v1/workload-templates/workspaces"
			spec := map[string]string{"image": "ubuntu"}
			if savedModel != "" {
				spec["gpuType"] = savedModel
			}
			raw := request(http.MethodPost, templates, map[string]any{
				"meta":   map[string]string{"name": "linked-gpu", "scopeType": "project", "scopeId": project.ProjectIdStr},
				"assets": map[string]string{"compute": assetID}, "spec": spec,
			}, http.StatusOK)
			var template api.WorkspaceTemplate
			Expect(json.Unmarshal(raw, &template)).To(Succeed())
			checkModel := func(name, expected string) {
				GinkgoHelper()
				raw := request(http.MethodGet, templates+"/"+template.Meta.Id, nil, http.StatusOK)
				var saved api.WorkspaceTemplate
				Expect(json.Unmarshal(raw, &saved)).To(Succeed())
				if savedModel == "" {
					Expect(saved.Spec.GpuType).To(BeNil())
				} else {
					Expect(saved.Spec.GpuType).To(HaveValue(Equal(savedModel)))
				}
				if expected == "" {
					Expect(saved.CombinedSpec.GpuType).To(BeNil())
				} else {
					Expect(saved.CombinedSpec.GpuType).To(HaveValue(Equal(expected)))
				}
				preview, err := (UnifiedWorkloadRequest{WorkloadType: api.WORKLOADTYPE_WORKSPACE, TemplateId: &template.Meta.Id, ClusterId: &project.ClusterId}).Exec(ctx)
				Expect(err).To(BeNil())
				Expect(preview.Spec.Get().Worker.Get().GetGpuType()).To(Equal(expected))
				request(http.MethodPost, "/api/v1/workloads/workspaces", map[string]any{
					"name": name, "clusterId": project.ClusterId, "projectId": project.ProjectIdStr, "templateId": template.Meta.Id,
				}, http.StatusAccepted)
				assertPlacement(nvidia, nvidiaLabel, expected, 1)
			}
			checkModel("initial", savedModel)
			event := &events.AssetModified{TenantId: project.TenantIdStr, AssetId: assetID}
			flat.SetGpuType("A100")
			Expect(AssetModified(ctx, event)).To(Succeed())
			expected := savedModel
			if expected == "" {
				expected = "A100"
			}
			checkModel("changed", expected)
			flat.UnsetGpuType()
			Expect(AssetModified(ctx, event)).To(Succeed())
			checkModel("cleared", savedModel)
		},
			Entry("a saved model wins over the linked asset", "H100"),
			Entry("an unset model follows the linked asset", ""),
		)

		checkGPUReplica := func(spec corev1.PodSpec, model string) {
			GinkgoHelper()
			Expect(spec.Containers).NotTo(BeEmpty())
			Expect(spec.Containers[0].Resources.Requests).To(HaveKey(corev1.ResourceName(nvidia)))
			requirement := corev1.NodeSelectorRequirement{Key: nvidiaLabel, Operator: corev1.NodeSelectorOpIn, Values: []string{model}}
			terms := spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms
			Expect(terms).NotTo(BeEmpty())
			for _, term := range terms {
				Expect(term.MatchExpressions).To(ContainElement(requirement))
			}
		}

		checkCPUReplica := func(spec corev1.PodSpec) {
			GinkgoHelper()
			Expect(spec.Containers).NotTo(BeEmpty())
			Expect(spec.Containers[0].Resources.Requests).NotTo(HaveKey(corev1.ResourceName(nvidia)))
			affinity, err := json.Marshal(spec.Affinity)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(affinity)).NotTo(ContainSubstring(nvidiaLabel))
		}

		It("applies a leader-only compute asset to the distributed inference leader pod", func() {
			flat.SetGpuType("A100")
			raw := request(http.MethodPost, "/api/v1/workloads/distributed-inferences", map[string]any{
				"name": "leader-asset", "projectId": project.ProjectIdStr, "clusterId": project.ClusterId,
				"assets": map[string]any{"leader": map[string]string{"compute": assetID}},
				"spec": map[string]any{
					"workers": 1, "replicas": 1, "servingPort": map[string]any{"port": 8080, "protocol": "http"},
					"leader": map[string]string{"image": "leader-image"}, "worker": map[string]string{"image": "worker-image"},
				},
			}, http.StatusAccepted)
			var created workloadsapi.SupersetWorkload
			Expect(json.Unmarshal(raw, &created)).To(Succeed())
			Expect(created.Warnings).To(HaveLen(1))
			Expect(created.Warnings[0].Field).To(Equal("spec.leader.gpuType"))

			var submitted lwsv1.LeaderWorkerSet
			data, err := json.Marshal(recorder.getResponse.Workload.WorkloadManifest)
			Expect(err).NotTo(HaveOccurred())
			Expect(json.Unmarshal(data, &submitted)).To(Succeed())
			templates := submitted.Spec.LeaderWorkerTemplate
			checkGPUReplica(templates.LeaderTemplate.Spec, "A100")
			checkCPUReplica(templates.WorkerTemplate.Spec)
		})

		It("applies the compute asset to the MPI worker and leaves the inherited launcher CPU-only", func() {
			flat.SetGpuType("A100")
			raw := request(http.MethodPost, "/api/v1/workloads/distributed", map[string]any{
				"name": "mpi-asset", "projectId": project.ProjectIdStr, "clusterId": project.ClusterId, "masterSpecSameAsWorker": true,
				"assets": map[string]string{"compute": assetID},
				"spec":   map[string]any{"distributedFramework": "MPI", "numWorkers": 1, "image": "ubuntu"},
			}, http.StatusAccepted)
			var created workloadsapi.SupersetWorkload
			Expect(json.Unmarshal(raw, &created)).To(Succeed())
			Expect(created.Warnings).To(HaveLen(1))
			Expect(created.Warnings[0].Field).To(Equal("spec.gpuType"))
			var job struct {
				Spec struct {
					MPIReplicaSpecs map[string]struct{ Template corev1.PodTemplateSpec }
				}
			}
			data, err := json.Marshal(recorder.getResponse.Workload.WorkloadManifest)
			Expect(err).NotTo(HaveOccurred())
			Expect(json.Unmarshal(data, &job)).To(Succeed())
			checkGPUReplica(job.Spec.MPIReplicaSpecs["Worker"].Template.Spec, "A100")
			checkCPUReplica(job.Spec.MPIReplicaSpecs["Launcher"].Template.Spec)
		})

		DescribeTable("applies the existing workload submission rules", func(override, expected string, locked bool, status int) {
			flat.SetGpuType("A100")
			spec := map[string]string{"image": "ubuntu"}
			if override != "" {
				spec["gpuType"] = override
			}
			if locked {
				var policy policyapi.WorkspacePolicyDefaultsAndRulesV2
				Expect(json.Unmarshal([]byte(`{"defaults":{"gpuType":"A100"},"rules":{"gpuType":{"canEdit":false}}}`), &policy)).To(Succeed())
				policies.SetMock(policies.SimpleMockClientFactory{SimpleMockClient: policies.SimpleMockClient{EffectiveWorkspacePolicyV2: &policy}})
			}
			raw := request(http.MethodPost, "/api/v1/workloads/workspaces", map[string]any{
				"name": "asset-submission", "projectId": project.ProjectIdStr, "clusterId": project.ClusterId,
				"assets": map[string]string{"compute": assetID}, "spec": spec,
			}, status)
			if status == http.StatusBadRequest {
				Expect(string(raw)).To(ContainSubstring("gpuType"))
				return
			}
			var created workloadsapi.SupersetWorkload
			Expect(json.Unmarshal(raw, &created)).To(Succeed())
			Expect(created.Spec.GetGpuType()).To(Equal(expected))
			if expected == "A100" {
				Expect(created.Warnings).To(HaveLen(1))
				Expect(created.Warnings[0].Code).To(Equal(gpuTypeNotFound))
			} else {
				Expect(created.Warnings).To(BeEmpty())
			}
			assertPlacement(nvidia, nvidiaLabel, expected, 1)
		},
			Entry("unavailable asset model is retained with a warning", "", "A100", false, http.StatusAccepted),
			Entry("explicit model overrides the asset", "H100", "H100", false, http.StatusAccepted),
			Entry("explicit any clears the placement", "any", "", false, http.StatusAccepted),
			Entry("project policy rejects a conflicting override", "H100", "", true, http.StatusBadRequest),
		)
	})

	It("retains custom accelerator placement from template through read, copy and resume", func() {
		const templates = "/api/v1/workload-templates/workspaces"
		const workspaces = "/api/v1/workloads/workspaces"
		spec := map[string]any{
			"image": "ubuntu", "compute": map[string]int{"gpuDevicesRequest": 1},
			"gpuType": "Model-X", "accelerator": map[string]string{"resourceName": customResource, "deviceLabelKey": customLabel},
		}
		raw := request(http.MethodPost, templates, map[string]any{
			"meta": map[string]string{"name": "custom-workspace-template", "scopeType": "project", "scopeId": project.ProjectIdStr}, "spec": spec,
		}, http.StatusOK)
		var template api.WorkspaceTemplate
		Expect(json.Unmarshal(raw, &template)).To(Succeed())
		Expect(template.Meta.Id).NotTo(BeEmpty())
		raw = request(http.MethodPost, workspaces, map[string]any{
			"name": "template-workspace", "projectId": project.ProjectIdStr, "clusterId": project.ClusterId, "templateId": template.Meta.Id, "spec": map[string]any{},
		}, http.StatusAccepted)
		var created workloadsapi.Workspace
		Expect(json.Unmarshal(raw, &created)).To(Succeed())
		assertPlacement(customResource, customLabel, "Model-X", 1)
		path := workspaces + "/" + created.WorkloadId
		read := func() *workloadsapi.WorkspaceSpecSpec {
			GinkgoHelper()
			var saved struct {
				Spec *workloadsapi.WorkspaceSpecSpec `json:"spec"`
			}
			Expect(json.Unmarshal(request(http.MethodGet, path, nil, http.StatusOK), &saved)).To(Succeed())
			Expect(saved.Spec).NotTo(BeNil())
			Expect(saved.Spec.GetGpuType()).To(Equal("Model-X"))
			Expect(saved.Spec.Accelerator.Get().GetResourceName()).To(Equal(customResource))
			Expect(saved.Spec.Accelerator.Get().GetDeviceLabelKey()).To(Equal(customLabel))
			return saved.Spec
		}
		read()
		request(http.MethodPost, path+"/suspend", nil, http.StatusAccepted)
		read()
		request(http.MethodPost, path+"/resume", nil, http.StatusAccepted)
		Expect(recorder.lastIds).To(ConsistOf(created.WorkloadId))

		copied := submit("workspaces", "copied-workspace", read())
		Expect(copied.WorkloadId).NotTo(Equal(created.WorkloadId))
		Expect(copied.Warnings).To(BeEmpty())
		assertPlacement(customResource, customLabel, "Model-X", 1)
	})

	It("recomposes inference placement from the saved spec during a partial update", func() {
		created := submit("inferences", "update-inference", map[string]any{
			"image": "ubuntu", "servingPort": map[string]any{"container": 8080}, "compute": map[string]int{"gpuDevicesRequest": 1},
			"gpuType": "Model-X", "accelerator": map[string]string{"resourceName": customResource, "deviceLabelKey": customLabel},
		})
		path := "/api/v1/workloads/inferences/" + created.WorkloadId
		raw := request(http.MethodPatch, path, map[string]any{"spec": map[string]string{"image": "ubuntu:next"}}, http.StatusAccepted)
		var updated workloadsapi.SupersetWorkload
		Expect(json.Unmarshal(raw, &updated)).To(Succeed())
		Expect(updated.Spec.GetImage()).To(Equal("ubuntu:next"))
		Expect(updated.Spec.GetGpuType()).To(Equal("Model-X"))
		Expect(updated.Spec.Accelerator.Get().GetDeviceLabelKey()).To(Equal(customLabel))
		assertPlacement(customResource, customLabel, "Model-X", 1)
	})

	DescribeTable("preserves user affinity during GPU placement", func(terms []any, operators []corev1.NodeSelectorOperator) {
		submit("trainings", "affinity", map[string]any{
			"image": "ubuntu", "gpuType": "H100", "nodePools": []string{"h100"},
			"compute":              map[string]int{"gpuDevicesRequest": 1},
			"nodeAffinityRequired": map[string]any{"nodeSelectorTerms": terms},
		})
		result := submittedTemplate().Spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms
		Expect(result).To(HaveLen(1))
		expressions := result[0].MatchExpressions
		Expect(expressions).To(ContainElement(corev1.NodeSelectorRequirement{Key: nvidiaLabel, Operator: corev1.NodeSelectorOpIn, Values: []string{"H100"}}))
		Expect(expressions).To(ContainElement(corev1.NodeSelectorRequirement{Key: "pool", Operator: corev1.NodeSelectorOpIn, Values: []string{"h100"}}))
		if len(operators) == 0 {
			Expect(expressions).To(ContainElement(corev1.NodeSelectorRequirement{Key: "rack", Operator: corev1.NodeSelectorOpIn, Values: []string{"north"}}))
		}
		for _, operator := range operators {
			Expect(expressions).To(ContainElement(corev1.NodeSelectorRequirement{Key: corev1.LabelHostname, Operator: operator}))
		}
	},
		Entry("empty list remains unschedulable", []any{}, []corev1.NodeSelectorOperator{corev1.NodeSelectorOpExists, corev1.NodeSelectorOpDoesNotExist}),
		Entry("empty term remains unschedulable", []any{map[string]any{}}, []corev1.NodeSelectorOperator{corev1.NodeSelectorOpExists, corev1.NodeSelectorOpDoesNotExist}),
		Entry("drops an empty alternative beside a rack constraint", []any{
			map[string]any{}, map[string]any{"matchExpressions": []any{map[string]any{"key": "rack", "operator": "In", "values": []string{"north"}}}},
		}, []corev1.NodeSelectorOperator{}),
	)

	It("uses the saved pools on an image update and project defaults on an explicit reset", func() {
		created := submit("inferences", "reset-pools", map[string]any{
			"image": "ubuntu", "servingPort": map[string]int{"container": 8080}, "gpuType": "H100",
			"compute": map[string]int{"gpuDevicesRequest": 1}, "nodePools": []string{"cpu"},
		})
		path := "/api/v1/workloads/inferences/" + created.WorkloadId
		request(http.MethodPatch, path, map[string]any{"spec": map[string]string{"image": "ubuntu:next"}}, http.StatusAccepted)
		Expect(submittedTemplate().Annotations).To(HaveKeyWithValue("runai-nodepools", "cpu"))

		raw := request(http.MethodPatch, path, map[string]any{"spec": map[string]any{"nodePools": []string{}}}, http.StatusAccepted)
		var updated workloadsapi.SupersetWorkload
		Expect(json.Unmarshal(raw, &updated)).To(Succeed())
		Expect(updated.Spec.NodePools).To(Equal([]string{"cpu", "h100"}))
		Expect(updated.Warnings).To(BeEmpty())
		Expect(inventory.poolIDCalls).To(Equal([][]string{{"other"}, {"eligible", "other"}}))
		Expect(assertPlacement(nvidia, nvidiaLabel, "H100", 1)).To(HaveLen(2))
		Expect(submittedTemplate().Annotations).To(HaveKeyWithValue("runai-nodepools", "cpu h100"))
	})

	It("preserves a locked resource-only accelerator across an image update", func() {
		var policy policyapi.InferencePolicyDefaultsAndRulesV2
		Expect(json.Unmarshal([]byte(`{"defaults":{"accelerator":{"resourceName":"vendor.example/device","deviceLabelKey":"vendor.example/model"}},"rules":{"accelerator":{"canEdit":false}}}`), &policy)).To(Succeed())
		policies.SetMock(policies.SimpleMockClientFactory{SimpleMockClient: policies.SimpleMockClient{EffectiveInferencePolicyV2: &policy}})
		created := submit("inferences", "locked-accelerator", map[string]any{
			"image": "ubuntu", "servingPort": map[string]int{"container": 8080}, "compute": map[string]int{"gpuDevicesRequest": 1},
		})
		Expect(created.Spec.Accelerator.Get().GetDeviceLabelKey()).To(Equal(customLabel))
		request(http.MethodPatch, "/api/v1/workloads/inferences/"+created.WorkloadId, map[string]any{"spec": map[string]string{"image": "ubuntu:next"}}, http.StatusAccepted)
		assertPlacement(customResource, "", "", 1)
	})

	It("checks a template node type on submission and a saved node type on update", func() {
		setNodeTypeSupport := func(supported bool) {
			cluster := workloadtest.BuildDisplayedClusterWithKnative(project.ClusterId, "3.1.0", true, true, supported)
			checkerCluster.SetMock(checkerCluster.NewSimpleMockClient().WithCluster(project.ClusterId, cluster))
			checker.InitClusterCapabilitiesChecker("", workloadtest.GetDefaultClustersCacheConfig(), "")
		}
		raw := request(http.MethodPost, "/api/v1/workload-templates/inferences", map[string]any{
			"meta": map[string]string{"name": "research", "scopeType": "project", "scopeId": project.ProjectIdStr},
			"spec": map[string]any{"image": "ubuntu", "nodeType": "research", "servingPort": map[string]int{"container": 8080}},
		}, http.StatusOK)
		var template api.InferenceTemplate
		Expect(json.Unmarshal(raw, &template)).To(Succeed())
		body := map[string]any{"name": "templated", "projectId": project.ProjectIdStr, "clusterId": project.ClusterId, "templateId": template.Meta.Id,
			"spec": map[string]any{"gpuType": "H100", "compute": map[string]int{"gpuDevicesRequest": 1}}}
		const path = "/api/v1/workloads/inferences"
		setNodeTypeSupport(false)
		Expect(string(request(http.MethodPost, path, body, http.StatusBadRequest))).To(ContainSubstring("node type"))
		setNodeTypeSupport(true)
		var created workloadsapi.SupersetWorkload
		Expect(json.Unmarshal(request(http.MethodPost, path, body, http.StatusAccepted), &created)).To(Succeed())
		Expect(submittedTemplate().Spec.NodeSelector).To(HaveKeyWithValue("run.ai/node-type", "research"))
		setNodeTypeSupport(false)
		Expect(string(request(http.MethodPatch, path+"/"+created.WorkloadId, map[string]any{"spec": map[string]string{"image": "ubuntu:next"}}, http.StatusBadRequest))).To(ContainSubstring("node type"))
	})

	It("uses the worker pools for a separate PyTorch master", func() {
		raw := request(http.MethodPost, "/api/v1/workloads/distributed", map[string]any{
			"name": "master-pool", "projectId": project.ProjectIdStr, "clusterId": project.ClusterId, "masterSpecSameAsWorker": false,
			"spec":       map[string]any{"distributedFramework": "PyTorch", "numWorkers": 1, "image": "ubuntu", "nodePools": []string{"cpu"}},
			"masterSpec": map[string]any{"image": "ubuntu", "gpuType": "H100", "compute": map[string]int{"gpuDevicesRequest": 1}},
		}, http.StatusAccepted)
		var created workloadsapi.SupersetWorkload
		Expect(json.Unmarshal(raw, &created)).To(Succeed())
		Expect(created.Warnings).To(HaveLen(1))
		Expect(created.Warnings[0].Field).To(Equal("masterSpec.gpuType"))
		Expect(inventory.poolIDCalls).To(Equal([][]string{{"other"}}))
		var manifest struct {
			Spec struct {
				PytorchReplicaSpecs map[string]struct{ Template corev1.PodTemplateSpec }
			}
		}
		data, err := json.Marshal(recorder.getResponse.Workload.WorkloadManifest)
		Expect(err).NotTo(HaveOccurred())
		Expect(json.Unmarshal(data, &manifest)).To(Succeed())
		master := manifest.Spec.PytorchReplicaSpecs["Master"].Template
		Expect(master.Annotations).To(HaveKeyWithValue("runai-nodepools", "cpu"))
		terms := master.Spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms
		Expect(terms).To(HaveLen(1))
		Expect(terms[0].MatchExpressions).To(ContainElement(corev1.NodeSelectorRequirement{Key: "pool", Operator: corev1.NodeSelectorOpIn, Values: []string{"cpu"}}))
	})

	It("checks the MPI worker only when the launcher inherits its spec", func() {
		raw := request(http.MethodPost, "/api/v1/workloads/distributed", map[string]any{
			"name": "mpi-worker", "projectId": project.ProjectIdStr, "clusterId": project.ClusterId, "masterSpecSameAsWorker": true,
			"spec": map[string]any{"distributedFramework": "MPI", "numWorkers": 1, "image": "ubuntu", "gpuType": "unavailable", "compute": map[string]int{"gpuDevicesRequest": 1}},
		}, http.StatusAccepted)
		var created workloadsapi.SupersetWorkload
		Expect(json.Unmarshal(raw, &created)).To(Succeed())
		Expect(created.Warnings).To(HaveLen(1))
		Expect(created.Warnings[0].Field).To(Equal("spec.gpuType"))
		Expect(inventory.poolIDCalls).To(HaveLen(1))
	})

	It("checks the saved GPU type when only the inference node pools change", func() {
		created := submit("inferences", "update-pools", map[string]any{
			"image": "ubuntu", "servingPort": map[string]any{"container": 8080},
			"compute": map[string]int{"gpuDevicesRequest": 1}, "gpuType": "H100",
		})
		Expect(created.Warnings).To(BeEmpty())
		raw := request(http.MethodPatch, "/api/v1/workloads/inferences/"+created.WorkloadId,
			map[string]any{"spec": map[string]any{"nodePools": []string{"cpu"}}}, http.StatusAccepted)
		var updated workloadsapi.SupersetWorkload
		Expect(json.Unmarshal(raw, &updated)).To(Succeed())
		Expect(updated.Warnings).To(HaveLen(1))
		Expect(updated.Warnings[0].Code).To(Equal(gpuTypeNotFound))
	})
})
