/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package completion

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/filter"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/auth"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/auth/fake"

	"k8s.io/utils/ptr"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/tests/unit/cli"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/tests/unit/cli/clients"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/tests/unit/cli/factories"
	"github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	TestFilePath              = "completion"
	FlagCompletionCmd         = "exec -p"
	ArgCompletionCmdProject   = "project set"
	ArgCompletionCmdWorkspace = "workspace describe"
	ArgCompletionCmdWorkload  = "workload describe --type training"

	PrioritiesCmdComplete = "workspace submit --priority"

	WorkloadName01 = "workload-01"
	WorkloadName02 = "workload-02"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

var _ = Describe("Completion Tests", Ordered, func() {
	var (
		configPath string
		err        error
		envMap     map[string]string

		mockCtrl *gomock.Controller
	)

	BeforeAll(func() {
		configPath, err = cli.GetHomePath()
		if err != nil {
			Fail("failed to get pwd")
		}
		configPath = cli.GetConfigPath(configPath, TestFilePath)
		envMap = cli.CreateEnvMap(configPath)
		_ = os.RemoveAll(configPath)

		mockCtrl = gomock.NewController(GinkgoT())
		auth.GetManager().Init(fake.NewValidTokenBackend, nil)

		clients.MockAuthentication(mockCtrl)
		clients.MockClusters(mockCtrl)
		clients.MockProject(mockCtrl)
		clients.MockWorkloadPriorities(mockCtrl)
	})

	Context("completion error", Ordered, func() {
		It("mandatory - login validation", func() {
			err := clients.AuthValidation(configPath, cli.ConfigJson, envMap)
			if err != nil {
				Fail("authentication failed, error: " + err.Error())
			}
		})

		It("arg", func() {
			output, _ := cli.RunCommand(factories.ConvertToCompletionTestCmd(ArgCompletionCmdProject, ""), envMap)
			factories.AssertCompletionResponseStatus(output, true)
		})

		It("flag", func() {
			output, _ := cli.RunCommand(factories.ConvertToCompletionTestCmd(FlagCompletionCmd, ""), envMap)
			factories.AssertCompletionResponseStatus(output, true)
		})
	})

	Context("completion success", Ordered, func() {
		It("mandatory - cluster set", func() {
			err := clients.ClusterSet(envMap)
			if err != nil {
				Fail("authentication failed, error: " + err.Error())
			}
		})

		Context("flag", Ordered, func() {
			It("no prefix", func() {
				output, err := cli.RunCommand(factories.ConvertToCompletionTestCmd(FlagCompletionCmd, ""), envMap)
				Expect(err).To(BeNil())
				factories.AssertCompletionOptions(output, clients.ProjectNames)
				factories.AssertCompletionResponseStatus(output, false)
			})

			It("given prefix exists", func() {
				prefix := clients.ProjectNames[0][:1]
				output, err := cli.RunCommand(factories.ConvertToCompletionTestCmd(FlagCompletionCmd, prefix), envMap)
				Expect(err).To(BeNil())
				factories.AssertCompletionOptions(output, clients.ProjectNames)
				factories.AssertCompletionResponseStatus(output, false)
			})

			It("given prefix doesn't exist", func() {
				output, err := cli.RunCommand(factories.ConvertToCompletionTestCmd(FlagCompletionCmd, "bla"), envMap)
				Expect(err).To(BeNil())
				factories.AssertCompletionOptions(output, nil)
				factories.AssertCompletionResponseStatus(output, false)
			})

			DescribeTable("suggests GPU models for the selected project and pools", func(flags, defaults string, expected []string, labelStatus int) {
				inventoryCalled := false
				labelsCalled := false
				const inventory = `{"nodepools":[
					{"id":"p1","gpuTypes":[{"type":"H100"},{"type":"A100"},{"type":"other-vendor-model"},{"type":"h100"}]},
					{"id":"p2","gpuTypes":[{"type":"H100"},{"type":"B200"},{"type":"A100"}]},
					{"id":"hidden","gpuTypes":[{"type":"V100"}]},
					{"id":"fallback","gpuTypes":[{"type":"L4"}]}
				]}`
				original := http.DefaultClient
				http.DefaultClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
					var body string
					status := http.StatusOK
					switch req.URL.Path {
					case "/api/v1/cli-exposer/version":
						return nil, fmt.Errorf("CLI version service unavailable in completion fixture")
					case "/api/v1/org-unit/projects/" + clients.ProjectOneID:
						body = fmt.Sprintf(`{"defaultNodePools":%s,"resources":[
							{"nodePool":{"id":"p1","name":"first"},"gpu":{"limit":0}},
							{"nodePool":{"id":"p2","name":"second"}},
							{"nodePool":{"id":"fallback","name":"default"}}]}`, defaults)
					case "/api/v1/node-pools/minimal":
						inventoryCalled = true
						body = inventory
					case "/api/v1/clusters/" + cli.ClusterOneUuid + "/nodes/labels/values":
						labelsCalled = true
						Expect(req.URL.Query().Get("key")).To(Equal("nvidia.com/gpu.product"))
						status = labelStatus
						if status == http.StatusForbidden {
							body = `{"message":"nodes/read required"}`
						} else {
							body = `["A100","B200","H100","L4","V100"]`
						}
					default:
						return nil, fmt.Errorf("unexpected completion request %s", req.URL.Path)
					}
					return &http.Response{
						StatusCode: status,
						Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
						Header:     http.Header{"Content-Type": {"application/json"}},
						Body:       io.NopCloser(strings.NewReader(body)),
						Request:    req,
					}, nil
				})}
				DeferCleanup(func() { http.DefaultClient = original })
				command := "training submit -p " + clients.ProjectOneName + flags + " --gpu-type"
				output, err := cli.RunCommand(factories.ConvertToCompletionTestCmd(command, ""), envMap)
				Expect(err).NotTo(HaveOccurred())
				options, _, _ := strings.Cut(output, ":")
				Expect(strings.Fields(options)).To(ConsistOf(expected))
				Expect(inventoryCalled).To(Equal(labelStatus != 0))
				Expect(labelsCalled).To(Equal(labelStatus != 0))
				factories.AssertCompletionResponseStatus(output, false)
			},
				Entry("intersects default pools including zero-limit pools with exact NVIDIA label values", "", `["first","second"]`, []string{"A100", "B200", "H100"}, http.StatusOK),
				Entry("includes matching model strings in explicitly selected project pools", " --node-pools second --node-pools foreign", `["first"]`, []string{"A100", "B200", "H100"}, http.StatusOK),
				Entry("no project defaults uses default", "", `[]`, []string{"L4"}, http.StatusOK),
				Entry("returns no suggestions when the node label lookup is forbidden", "", `["first"]`, []string{}, http.StatusForbidden),
				Entry("a foreign pool skips inventory", " --node-pools foreign", `["first"]`, []string{}, 0),
				Entry("a custom label uses manual input", " --device-label-key vendor.example/model", `["first"]`, []string{}, 0),
			)

			It("Priority flag", func() {
				output, err := cli.RunCommand(factories.ConvertToCompletionTestCmd(PrioritiesCmdComplete, ""), envMap)
				Expect(err).To(BeNil())
				factories.AssertCompletionOptions(output, clients.ClusterPrioritiesNames)
				factories.AssertCompletionResponseStatus(output, false)
			})

			It("Priority flag - prefix does not exist", func() {
				output, err := cli.RunCommand(factories.ConvertToCompletionTestCmd(PrioritiesCmdComplete, "bla"), envMap)
				Expect(err).To(BeNil())
				factories.AssertCompletionOptions(output, nil)
				factories.AssertCompletionResponseStatus(output, false)
			})

			It("Priority flag - prefix does exist", func() {
				output, err := cli.RunCommand(factories.ConvertToCompletionTestCmd(PrioritiesCmdComplete, "lo"), envMap)
				Expect(err).To(BeNil())
				factories.AssertCompletionOptions(output, []string{"low"})
				factories.AssertCompletionResponseStatus(output, false)
			})
		})

		DescribeTableSubtree("arg", Ordered,
			// mockInitFn - for workload cmd tests, should set the correct project in ctx and init the mock client with the correct filters
			func(cmdStr string, options []string, mockInitFn func(*gomock.Controller, map[string]string)) {
				It("completes when has no arg", func() {
					mockInitFn(mockCtrl, envMap)
					output, err := cli.RunCommand(factories.ConvertToCompletionTestCmd(cmdStr, ""), envMap)
					Expect(err).To(BeNil())
					factories.AssertCompletionOptions(output, options)
					factories.AssertCompletionResponseStatus(output, false)
				})

				It("don't complete when has arg", func() {
					mockInitFn(mockCtrl, envMap)
					output, err := cli.RunCommand(factories.ConvertToCompletionTestCmd(fmt.Sprintf("%s arg ", cmdStr), ""), envMap)
					Expect(err).To(BeNil())
					factories.AssertCompletionOptions(output, nil)
					factories.AssertCompletionResponseStatus(output, false)
				})

				It("given prefix exists", func() {
					mockInitFn(mockCtrl, envMap)
					prefix := options[0][:1]
					output, err := cli.RunCommand(factories.ConvertToCompletionTestCmd(cmdStr, prefix), envMap)
					Expect(err).To(BeNil())
					factories.AssertCompletionOptions(output, options)
					factories.AssertCompletionResponseStatus(output, false)
				})

				It("given prefix doesn't exist", func() {
					mockInitFn(mockCtrl, envMap)
					output, err := cli.RunCommand(factories.ConvertToCompletionTestCmd(cmdStr, "bla"), envMap)
					Expect(err).To(BeNil())
					factories.AssertCompletionOptions(output, nil)
					factories.AssertCompletionResponseStatus(output, false)
				})
			},
			Entry("project", ArgCompletionCmdProject, clients.ProjectNames, func(_ *gomock.Controller, _ map[string]string) {}),
			Entry("workload", ArgCompletionCmdWorkload, []string{clients.TrainingWorkloadName}, initTrainingMock),
			Entry("workspace", ArgCompletionCmdWorkspace, []string{clients.WorkspaceWorkloadName}, initWorkspaceMock),
		)

		DescribeTable("list options override - '-p' flag", Ordered,
			func(cmdStr string, options []string, mockInitFn func(*gomock.Controller, map[string]string)) {
				mockInitFn(mockCtrl, envMap)
				output, _ := cli.RunCommand(factories.ConvertToCompletionTestCmd(fmt.Sprintf("%s -p %s", cmdStr, "projectblabla"), ""), envMap)
				// non-existing project from flag was picked instead of project from context and raises error from list command
				factories.AssertCompletionResponseStatus(output, true)
			},
			Entry("workload", ArgCompletionCmdWorkload, []string{clients.TrainingWorkloadName}, initTrainingMock),
			Entry("workspace", ArgCompletionCmdWorkspace, []string{clients.WorkspaceWorkloadName}, initWorkspaceMock),
		)
	})
})

func initTrainingMock(mockCtrl *gomock.Controller, envMap map[string]string) {
	Expect(clients.ProjectSet(clients.TrainingProjectName, envMap)).To(Succeed())
	workloadGenerator := clients.WorkloadGenerator{}
	workloadGenerator.
		SetTenant(1).
		SetType(api.Training).
		SetPods(0, ptr.To[int32](4), nil, nil).
		SetClusterID(cli.ClusterOneUuid)

	mockPaginator := clients.NewWorkloadPaginationMocker(mockCtrl)
	mockPaginator.SetAny(filter.NewBuilder().
		WithClusterID(cli.ClusterOneUuid).
		WithProject(clients.ProjectNameP302).
		WithWorkloadType("Training||Distributed"),
		int32(11), int32(0), nil, nil,
		workloadGenerator.SetNameAndUUID(WorkloadName01).Build(),
		workloadGenerator.SetNameAndUUID(WorkloadName02).Build())
}

func initWorkspaceMock(mockCtrl *gomock.Controller, envMap map[string]string) {
	Expect(clients.ProjectSet(clients.WorkspaceProjectName, envMap)).To(Succeed())
	workloadGenerator := clients.WorkloadGenerator{}
	workloadGenerator.
		SetTenant(1).
		SetType(api.Workspace).
		SetPods(0, ptr.To[int32](4), nil, nil).
		SetClusterID(cli.ClusterOneUuid)

	mockPaginator := clients.NewWorkloadPaginationMocker(mockCtrl)
	mockPaginator.SetAny(filter.NewBuilder().
		WithClusterID(cli.ClusterOneUuid).
		WithProject(clients.ProjectNameP301).
		WithWorkloadType(api.Workspace.QueryParam()).
		WithWorkloadFramework(api.Runai),
		int32(11), int32(0), nil, nil,
		workloadGenerator.SetNameAndUUID(WorkloadName01).Build(),
		workloadGenerator.SetNameAndUUID(WorkloadName02).Build())
}
