/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package cli_test

import (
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

func TestWorkflowDelete(t *testing.T) {
	const (
		contextProject = "context-project"
		workflowName   = "train-v1"
		workloadID     = "workflow-id"
		successOutput  = "Deleting workflow 'train-v1'...\n"
		notFound       = `workflow "train-v1" not found in project "context-project"`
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

	record := func(id, project string, native bool) string {
		return fmt.Sprintf("{\"id\":%q,\"name\":%q,\"projectName\":%q,\"clusterId\":%q,\"type\":\"Workflow\",\"additionalFields\":{\"nativeWorkflow\":%t}}",
			id, workflowName, project, cli.ClusterOneUuid, native)
	}
	contextWorkflow := record(workloadID, contextProject, true)

	for _, tc := range []struct {
		name         string
		args         []string
		project      string
		records      []string
		deleteStatus int
		wantOutput   string
		wantError    string
	}{
		{
			name: "delete an Argo workflow in the explicit project",
			args: []string{workflowName, "-p", "my-project"}, project: "my-project",
			records: []string{record(workloadID, "my-project", false)}, deleteStatus: http.StatusAccepted,
		},
		{
			name: "delete a Run:ai workflow in the context project",
			args: []string{workflowName}, project: contextProject,
			records: []string{contextWorkflow}, deleteStatus: http.StatusAccepted,
		},
		{
			name: "missing workflow name", wantError: "accepts 1 arg(s), received 0",
		},
		{
			name: "empty explicit project", args: []string{workflowName, "--project="}, wantError: "value is empty",
		},
		{
			name: "workflow not found", args: []string{workflowName}, project: contextProject,
			wantError: notFound,
		},
		{
			name: "multiple workflows found", args: []string{workflowName}, project: contextProject,
			records:   []string{contextWorkflow, record("duplicate-id", contextProject, false)},
			wantError: `multiple workflows named "train-v1" found in project "context-project"`,
		},
		{
			name: "refuse a result from another project", args: []string{workflowName}, project: contextProject,
			records: []string{record(workloadID, "other-project", true)}, wantError: notFound,
		},
		{
			name: "refuse duplicate results spanning projects", args: []string{workflowName}, project: contextProject,
			records: []string{contextWorkflow, record("other-project-id", "other-project", true)}, wantError: notFound,
		},
		{
			name: "refuse a non-workflow result", args: []string{workflowName}, project: contextProject,
			records: []string{strings.Replace(contextWorkflow, "\"Workflow\"", "\"Training\"", 1)}, wantError: notFound,
		},
		{
			name: "refuse a result from another cluster", args: []string{workflowName}, project: contextProject,
			records: []string{strings.Replace(contextWorkflow, cli.ClusterOneUuid, cli.ClusterTwoUuid, 1)}, wantError: notFound,
		},
		{
			name: "report a rejected deletion", args: []string{workflowName}, project: contextProject,
			records: []string{contextWorkflow}, deleteStatus: http.StatusForbidden,
			wantError: "403 Forbidden", wantOutput: "You have insufficient permissions",
		},
		{
			name: "refuse a redirect that would turn deletion into a read", args: []string{workflowName}, project: contextProject,
			records: []string{contextWorkflow}, deleteStatus: http.StatusFound, wantError: "302 Found",
		},
		{
			name: "refuse a redirect to delete another workflow", args: []string{workflowName}, project: contextProject,
			records: []string{contextWorkflow}, deleteStatus: http.StatusTemporaryRedirect, wantError: "307 Temporary Redirect",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var lookupSeen, deleteSeen atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/v1/cli-exposer/version" {
					http.NotFound(w, r)
					return
				}
				if r.Header.Get("Authorization") != "Bearer "+fake.FakeValidToken {
					t.Error("unexpected workflow request authorization")
				}
				w.Header().Set("Content-Type", "application/json")
				switch r.Method + " " + r.URL.Path {
				case "GET /api/v1/workloads":
					if tc.project == "" || lookupSeen.Swap(true) {
						t.Errorf("unexpected workflow lookup: %s", r.URL)
						http.NotFound(w, r)
						return
					}
					query := r.URL.Query()
					filters := strings.Split(query.Get("filterBy"), ",")
					slices.Sort(filters)
					wantFilters := []string{"clusterId==" + cli.ClusterOneUuid, "name==" + workflowName, "projectName==" + tc.project, "type==Workflow"}
					if !slices.Equal(filters, wantFilters) {
						t.Errorf("workflow filters = %v, want %v", filters, wantFilters)
					}
					if query.Get("deleted") != "false" || query.Get("limit") != "2" || query.Get("offset") != "0" {
						t.Errorf("unexpected workflow lookup parameters: %v", query)
					}
					fmt.Fprintf(w, "{\"workloads\":[%s]}", strings.Join(tc.records, ","))
				case "DELETE /api/v1/workflows/" + workloadID:
					if !lookupSeen.Load() || deleteSeen.Swap(true) || tc.deleteStatus == 0 {
						t.Errorf("unexpected workflow delete request: %s", r.URL)
						http.NotFound(w, r)
						return
					}
					if tc.deleteStatus == http.StatusFound || tc.deleteStatus == http.StatusTemporaryRedirect {
						w.Header().Set("Location", "/api/v1/workflows/other-workflow-id")
					}
					w.WriteHeader(tc.deleteStatus)
					if tc.deleteStatus == http.StatusForbidden {
						fmt.Fprint(w, "{\"code\":403,\"message\":\"workflow deletion is forbidden\"}")
					}
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
					http.NotFound(w, r)
				}
			}))
			t.Cleanup(server.Close)
			g := gomega.NewWithT(t)
			g.Expect(instance.SetCPURL(server.URL)).To(gomega.Succeed())
			output, err := cli.RunCommandStringSplit(t.Context(), append([]string{"workflow", "delete"}, tc.args...), env)
			g.Expect(lookupSeen.Load()).To(gomega.Equal(tc.project != ""), "%s", output)
			g.Expect(deleteSeen.Load()).To(gomega.Equal(tc.deleteStatus != 0), "%s", output)
			if tc.wantError != "" {
				g.Expect(err).To(gomega.MatchError(gomega.ContainSubstring(tc.wantError)))
			} else {
				g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
			}
			if tc.wantOutput != "" {
				g.Expect(output).To(gomega.ContainSubstring(tc.wantOutput))
			}
			if tc.deleteStatus == http.StatusAccepted {
				g.Expect(output).To(gomega.Equal(successOutput))
			} else {
				g.Expect(output).NotTo(gomega.ContainSubstring(successOutput))
			}
		})
	}
}
