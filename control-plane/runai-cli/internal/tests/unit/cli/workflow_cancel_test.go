/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package cli_test

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/auth"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/auth/fake"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/tests/unit/cli"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	"github.com/onsi/gomega"
)

func TestWorkflowCancel(t *testing.T) {
	const (
		contextProject = "context-project"
		workflowName   = "train-v1"
		workloadID     = "workflow-id"
		cancelOutput   = "Canceling workflow 'train-v1'...\n"
	)

	originalArgs := os.Args
	t.Cleanup(func() { os.Args = originalArgs })

	g := gomega.NewWithT(t)
	configDir := t.TempDir()
	env := cli.CreateEnvMap(configDir)
	instance := config.GetInstance()
	g.Expect(instance.Initializing(config.Options{ConfigPath: configDir, ConfigFile: cli.ConfigJson})).To(gomega.Succeed())
	g.Expect(instance.SetCluster(cli.ClusterOneUuid, cli.ClusterOneName, "")).To(gomega.Succeed())
	g.Expect(instance.SetProject(contextProject, 301)).To(gomega.Succeed())
	auth.GetManager().Init(fake.NewValidTokenBackend, nil)

	for _, tc := range []struct {
		name         string
		projectFlag  string
		cancelStatus int
		wantError    string
	}{
		{name: "explicit project", projectFlag: "my-project", cancelStatus: http.StatusAccepted},
		{name: "context project", cancelStatus: http.StatusAccepted},
		{name: "workflow not found", wantError: `workflow "train-v1" not found in project "context-project"`},
		{name: "API rejects cancellation", cancelStatus: http.StatusConflict, wantError: "concurrent cancellation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := cmp.Or(tc.projectFlag, contextProject)
			var lookupSeen, cancelSeen atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.Method + " " + r.URL.Path {
				case "GET /api/v1/cli-exposer/version":
					http.NotFound(w, r)
				case "GET /api/v1/workloads":
					if lookupSeen.Swap(true) {
						t.Error("workflow lookup was repeated")
					}
					query := r.URL.Query()
					filters := strings.Split(query.Get("filterBy"), ",")
					slices.Sort(filters)
					wantFilters := []string{"clusterId==" + cli.ClusterOneUuid, "name==" + workflowName, "projectName==" + project, "type==Workflow"}
					if !slices.Equal(filters, wantFilters) {
						t.Errorf("workflow filters = %v, want %v", filters, wantFilters)
					}
					if query.Get("deleted") != "false" {
						t.Errorf("workflow lookup must exclude deleted records: %v", query)
					}
					if tc.cancelStatus == 0 {
						fmt.Fprint(w, `{"workloads":[]}`)
						return
					}
					fmt.Fprintf(w, `{"workloads":[{"id":%q,"name":%q,"projectName":%q,"clusterId":%q,"type":"Workflow"}]}`,
						workloadID, workflowName, project, cli.ClusterOneUuid)
				case "PATCH /api/v1/workflows/" + workloadID + "/runState":
					if !lookupSeen.Load() || cancelSeen.Swap(true) || tc.cancelStatus == 0 {
						t.Error("unexpected workflow cancellation request")
						http.NotFound(w, r)
						return
					}
					var body map[string]string
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 1 || body["value"] != "cancel" {
						t.Errorf("unexpected cancellation payload %v (decode error %v)", body, err)
					}
					w.WriteHeader(tc.cancelStatus)
					if tc.cancelStatus == http.StatusConflict {
						fmt.Fprint(w, `{"code":409,"message":"concurrent cancellation"}`)
						return
					}
					fmt.Fprint(w, `{"code":202,"message":"Workflow cancellation request accepted."}`)
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
					http.NotFound(w, r)
				}
			}))
			t.Cleanup(server.Close)

			g := gomega.NewWithT(t)
			g.Expect(instance.SetCPURL(server.URL)).To(gomega.Succeed())
			args := []string{"workflow", "cancel", workflowName}
			if tc.projectFlag != "" {
				args = append(args, "-p", tc.projectFlag)
			}
			output, err := cli.RunCommandStringSplit(t.Context(), args, env)
			g.Expect(lookupSeen.Load()).To(gomega.BeTrue(), "%s", output)
			g.Expect(cancelSeen.Load()).To(gomega.Equal(tc.cancelStatus != 0), "%s", output)
			if tc.wantError != "" {
				g.Expect(err).To(gomega.MatchError(gomega.ContainSubstring(tc.wantError)))
				g.Expect(output).To(gomega.ContainSubstring(tc.wantError))
				g.Expect(output).NotTo(gomega.ContainSubstring(cancelOutput))
				return
			}
			g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
			g.Expect(output).To(gomega.Equal(cancelOutput +
				fmt.Sprintf("To track the workflow's status, run 'runai workflow describe train-v1 -p %s'\n", project)))
		})
	}
}
