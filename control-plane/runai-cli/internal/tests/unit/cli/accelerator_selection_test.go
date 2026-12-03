/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package cli_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/cmd/runaicli"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/auth"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/auth/fake"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/consts"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/tests/unit/cli"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/tests/unit/cli/clients"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	"github.com/golang/mock/gomock"
	"github.com/onsi/gomega"
)

// Each invocation needs fresh Cobra flags and the binary's actual stdout/stderr routing.
func TestAcceleratorCLIProcess(t *testing.T) {
	endpoint := os.Getenv("RUNAI_TEST_ACCELERATOR_ENDPOINT")
	if endpoint == "" {
		t.Skip("used by TestAcceleratorWorkloadCommands")
	}
	g := gomega.NewWithT(t)
	ctrl := gomock.NewController(t)
	auth.GetManager().Init(fake.NewValidTokenBackend, nil)
	clients.MockAuthentication(ctrl)
	clients.MockClusters(ctrl)
	clients.MockProject(ctrl)
	dir := os.Getenv(consts.EnvRunaiCliConfigPath)
	env := cli.CreateEnvMap(dir)
	g.Expect(clients.AuthValidation(dir, cli.ConfigJson, env)).To(gomega.Succeed())
	g.Expect(clients.ClusterSet(env)).To(gomega.Succeed())
	g.Expect(config.GetInstance().SetCPURL(endpoint)).To(gomega.Succeed())
	args := strings.Fields(os.Getenv("RUNAI_TEST_ACCELERATOR_COMMAND"))
	os.Args = append([]string{"runai"}, args...)
	runaicli.RootCmd.SetArgs(args)
	runaicli.RootCmd.SetOut(os.Stdout)
	runaicli.Execute()
	os.Exit(0)
}

func TestAcceleratorWorkloadCommands(t *testing.T) {
	type placement struct {
		GPUType     json.RawMessage `json:"gpuType,omitempty"`
		Accelerator json.RawMessage `json:"accelerator,omitempty"`
		Leader      *placement      `json:"leader,omitempty"`
		Worker      *placement      `json:"worker,omitempty"`
	}
	type request struct {
		TemplateID string     `json:"templateId,omitempty"`
		Spec       placement  `json:"spec"`
		Master     *placement `json:"masterSpec,omitempty"`
	}
	const customFlags = " --gpu-type Model-X --accelerator vendor.example/device --device-label-key vendor.example/model"
	const custom = `{"gpuType":"Model-X","accelerator":{"resourceName":"vendor.example/device","deviceLabelKey":"vendor.example/model"}}`
	const warning = "Warning (GPU_TYPE_NOT_FOUND_IN_PROJECT_POOLS, spec.gpuType): Model unavailable.\n"
	for _, tc := range []struct {
		name, command, route, wantRequest string
		templateSpec                      string
		quiet, rejected, noWarning        bool
	}{
		{
			name:        "workspace model",
			command:     "workspace submit demo -i ubuntu --gpu-devices-request 1 --gpu-type Tesla-V100",
			route:       "POST /api/v1/workloads/workspaces",
			wantRequest: `{"spec":{"gpuType":"Tesla-V100"}}`,
		},
		{
			name:        "template inheritance",
			command:     "training submit demo --template gpu-template",
			route:       "POST /api/v1/workloads/trainings",
			wantRequest: `{"templateId":"template-id","spec":{}}`,
			noWarning:   true,
		},
		{
			name:        "template override",
			command:     "training standard submit demo --template gpu-template --gpu-type any",
			route:       "POST /api/v1/workloads/trainings",
			wantRequest: `{"templateId":"template-id","spec":{"gpuType":"any"}}`,
			noWarning:   true,
		},
		{
			name:        "inference custom label only",
			command:     "inference standard submit demo -i ubuntu --gpu-devices-request 1 --gpu-type Any --device-label-key rack.example/model",
			route:       "POST /api/v1/workloads/inferences",
			wantRequest: `{"spec":{"gpuType":"Any","accelerator":{"deviceLabelKey":"rack.example/model"}}}`,
		},
		{
			name:        "MPI CPU launcher",
			command:     "training mpi submit demo -i ubuntu --gpu-devices-request 1 --master-cpu-core-request 1" + customFlags,
			route:       "POST /api/v1/workloads/distributed",
			wantRequest: `{"spec":` + custom + `,"masterSpec":{}}`,
		},
		{
			name:        "inference inherited worker",
			command:     "inference distributed submit demo -i ubuntu --workers 1 --gpu-devices-request 1 --worker-gpu-devices-request 2" + customFlags,
			route:       "POST /api/v1/workloads/distributed-inferences",
			wantRequest: `{"spec":{"leader":` + custom + `,"worker":` + custom + `}}`,
		},
		{
			name:         "CPU worker clears template model without a leader model flag",
			command:      "inference distributed submit demo --template gpu-template --worker-as-leader=false --worker-gpu-devices-request 0",
			templateSpec: `{"worker":{"gpuType":"Tesla-T4","compute":{"gpuDevicesRequest":1}}}`,
			route:        "POST /api/v1/workloads/distributed-inferences",
			wantRequest:  `{"templateId":"template-id","spec":{"leader":{},"worker":{"gpuType":"any"}}}`,
			noWarning:    true,
		},
		{
			name:         "zero devices retains fractional template worker model",
			command:      "inference distributed submit demo --template gpu-template --worker-as-leader=false --worker-gpu-devices-request 0",
			templateSpec: `{"worker":{"gpuType":"Tesla-T4","compute":{"gpuDevicesRequest":1,"gpuMemoryPortionRequest":0.5}}}`,
			route:        "POST /api/v1/workloads/distributed-inferences",
			wantRequest:  `{"templateId":"template-id","spec":{"leader":{},"worker":{}}}`,
			noWarning:    true,
		},
		{
			name:        "independent inference worker",
			command:     "inference distributed submit demo -i ubuntu --workers 1 --gpu-devices-request 1 --worker-as-leader=false --worker-image worker --worker-gpu-devices-request 2" + customFlags,
			route:       "POST /api/v1/workloads/distributed-inferences",
			wantRequest: `{"spec":{"leader":` + custom + `,"worker":{}}}`,
		},
		{
			name:        "preserve inference placement",
			command:     "inference update existing --image next",
			route:       "PATCH /api/v1/workloads/inferences/existing-id",
			wantRequest: `{"spec":{}}`,
			noWarning:   true,
		},
		{
			name:        "clear inference placement",
			command:     "inference standard update existing --gpu-type any",
			route:       "PATCH /api/v1/workloads/inferences/existing-id",
			wantRequest: `{"spec":{"gpuType":"any"}}`,
			noWarning:   true,
		},
		{
			name:        "update custom inference placement",
			command:     "inference update existing" + customFlags,
			route:       "PATCH /api/v1/workloads/inferences/existing-id",
			wantRequest: `{"spec":` + custom + `}`,
		},
		{
			name:        "quiet accepted inference",
			command:     "inference submit demo -i ubuntu --gpu-devices-request 1 --gpu-type Missing --quiet",
			route:       "POST /api/v1/workloads/inferences",
			wantRequest: `{"spec":{"gpuType":"Missing"}}`,
			quiet:       true,
		},
		{
			name:        "quiet rejected inference",
			command:     "inference submit demo -i ubuntu --gpu-devices-request 1 --gpu-type Model-X --accelerator vendor.example/device --quiet",
			route:       "POST /api/v1/workloads/inferences",
			wantRequest: `{"spec":{"gpuType":"Model-X","accelerator":{"resourceName":"vendor.example/device"}}}`,
			quiet:       true,
			rejected:    true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			received := make(chan request, 1)
			mux := http.NewServeMux()
			mux.HandleFunc("GET /api/v1/workloads", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"workloads":[{"id":"existing-id","name":"existing","type":"Inference"}]}`)
			})
			mux.HandleFunc("GET /api/v1/workload-templates", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				spec := tc.templateSpec
				if spec == "" {
					spec = "{}"
				}
				fmt.Fprintf(w, `{"entries":[{"meta":{"name":"gpu-template","id":"template-id","scopeType":"project"},"spec":%s}]}`, spec)
			})
			mux.HandleFunc(tc.route, func(w http.ResponseWriter, r *http.Request) {
				var body request
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				select {
				case received <- body:
				default:
					http.Error(w, "duplicate workload request", http.StatusConflict)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				if tc.rejected {
					w.WriteHeader(http.StatusBadRequest)
					fmt.Fprint(w, `{"code":400,"message":"deviceLabelKey is required"}`)
					return
				}
				w.WriteHeader(http.StatusAccepted)
				if tc.noWarning {
					fmt.Fprint(w, `{"name":"returned-name"}`)
					return
				}
				fmt.Fprint(w, `{"name":"returned-name","warnings":[{"code":"GPU_TYPE_NOT_FOUND_IN_PROJECT_POOLS","field":"spec.gpuType","message":"Model unavailable."}]}`)
			})
			server := httptest.NewServer(mux)
			t.Cleanup(server.Close)
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestAcceleratorCLIProcess$")
			cmd.Env = append(os.Environ(), "RUNAI_TEST_ACCELERATOR_ENDPOINT="+server.URL, "RUNAI_TEST_ACCELERATOR_COMMAND="+tc.command+" -p p301", consts.EnvRunaiCliConfigPath+"="+t.TempDir()+"/")
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			err := cmd.Run()
			if tc.rejected {
				g.Expect(err).To(gomega.HaveOccurred())
				g.Expect(stderr.String()).To(gomega.ContainSubstring("deviceLabelKey is required"))
				g.Expect(stdout.String()).To(gomega.BeEmpty())
			} else {
				g.Expect(err).NotTo(gomega.HaveOccurred(), "%s%s", stdout.String(), stderr.String())
				if tc.quiet {
					g.Expect(stdout.String()).To(gomega.BeEmpty())
				} else {
					g.Expect(stdout.String()).To(gomega.ContainSubstring("returned-name"))
					g.Expect(stdout.String()).NotTo(gomega.ContainSubstring("Warning"))
				}
				if tc.quiet || tc.noWarning {
					g.Expect(stderr.String()).To(gomega.BeEmpty())
				} else {
					g.Expect(stderr.String()).To(gomega.Equal(warning))
				}
			}
			select {
			case body := <-received:
				encoded, err := json.Marshal(body)
				g.Expect(err).NotTo(gomega.HaveOccurred())
				g.Expect(encoded).To(gomega.MatchJSON(tc.wantRequest))
			default:
				t.Fatal("command did not send the expected workload request")
			}
		})
	}
}
