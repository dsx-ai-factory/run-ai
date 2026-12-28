/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package cli_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/auth"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/auth/fake"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/tests/unit/cli"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	"github.com/onsi/gomega"
)

func TestWorkflowSubmit(t *testing.T) {
	const returnedWorkflowName = "workflow-from-response"

	originalArgs := os.Args
	t.Cleanup(func() { os.Args = originalArgs })

	g := gomega.NewWithT(t)
	configDir := t.TempDir()
	env := cli.CreateEnvMap(configDir)
	instance := config.GetInstance()
	g.Expect(instance.Initializing(config.Options{ConfigPath: configDir, ConfigFile: cli.ConfigJson})).To(gomega.Succeed())
	auth.GetManager().Init(fake.NewValidTokenBackend, nil)

	manifestPath := filepath.Join(configDir, "workflow file.yaml")
	invalidManifestPath := filepath.Join(configDir, "broken.yaml")
	unknownFieldPath := filepath.Join(configDir, "unknown-field.yaml")
	g.Expect(os.WriteFile(manifestPath, []byte("groups: [{name: prepare, tasks: [{image: busybox:1.37}]}]\n"), 0o600)).To(gomega.Succeed())
	g.Expect(os.WriteFile(invalidManifestPath, []byte("groups: ["), 0o600)).To(gomega.Succeed())
	g.Expect(os.WriteFile(unknownFieldPath, []byte("groups: [{name: prepare, tasks: [{retry: {limt: null}}]}]\n"), 0o600)).To(gomega.Succeed())

	for _, tc := range []struct {
		name             string
		args             []string
		projectName      string
		projectID        string
		missingClusterID bool
		responseStatus   int
		responseBody     string
		wantError        string
		wantSpec         string
	}{
		{name: "configured project", args: []string{"train-v1", "-f", manifestPath}, projectName: "context-project", projectID: "301"},
		{name: "explicit project", args: []string{"train-v1", "-f", manifestPath, "-p", "robotics"}, projectName: "robotics", projectID: "302"},
		{
			name: "explicit empty project", args: []string{"train-v1", "-f", manifestPath, "-p", ""},
			wantError: "value is empty",
		},
		{
			name: "project response without an ID", args: []string{"train-v1", "-f", manifestPath},
			projectName: "context-project", wantError: "missing its ID",
		},
		{
			name: "missing cluster ID", args: []string{"train-v1", "-f", manifestPath},
			missingClusterID: true, wantError: "cluster ID is missing",
		},
		{
			name: "unknown nested field reaches the API", args: []string{"train-v1", "-f", unknownFieldPath},
			projectName: "context-project", projectID: "301",
			responseStatus: http.StatusBadRequest, responseBody: `{"code":400,"message":"json: unknown field \"limt\""}`,
			wantError: "unknown field",
			wantSpec:  `{"groups":[{"name":"prepare","tasks":[{"retry":{"limt":null}}]}]}`,
		},
		{
			name: "blank workflow name reaches the API", args: []string{" ", "-f", manifestPath},
			projectName: "context-project", projectID: "301",
			responseStatus: http.StatusBadRequest, responseBody: `{"code":400,"message":"The workload name must consist of lower case alphanumeric characters or '-'"}`,
			wantError: "The workload name must consist of lower case alphanumeric characters",
		},
		{
			name: "accepted response without an ID", args: []string{"train-v1", "-f", manifestPath},
			projectName: "context-project", projectID: "301",
			responseStatus: http.StatusAccepted, responseBody: `{"name":"train-v1"}`,
			wantError: "workflow response is missing the name or ID",
		},
		{name: "malformed YAML", args: []string{"train-v1", "-f", invalidManifestPath}, wantError: "parse workflow spec"},
		{name: "missing file flag", args: []string{"train-v1"}, wantError: `required flag(s) "file" not set`},
		{name: "missing name", args: []string{"-f", manifestPath}, wantError: "accepts 1 arg(s), received 0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			clusterID := cli.ClusterOneUuid
			if tc.missingClusterID {
				clusterID = ""
			}
			g.Expect(instance.SetCluster(clusterID, "cluster-one", "")).To(gomega.Succeed())
			g.Expect(instance.SetProject("context-project", 999)).To(gomega.Succeed())

			requests := make(chan json.RawMessage, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.Method + " " + r.URL.Path {
				case "GET /api/v1/org-unit/projects":
					filters := strings.Split(r.URL.Query().Get("filterBy"), ",")
					if tc.projectName == "" || len(filters) != 2 ||
						!slices.Contains(filters, "clusterId=="+cli.ClusterOneUuid) ||
						!slices.Contains(filters, "name=="+tc.projectName) {
						t.Errorf("unexpected project lookup: %v", filters)
						http.Error(w, "unexpected project lookup", http.StatusBadRequest)
						return
					}
					fmt.Fprintf(w, `{"projects":[{"id":%q,"name":%q}]}`, tc.projectID, tc.projectName)
				case "POST /api/v1/workflows":
					if r.Header.Get("Authorization") != "Bearer "+fake.FakeValidToken || r.Header.Get("Content-Type") != "application/json" {
						t.Error("unexpected workflow request authorization or content type")
					}
					var body json.RawMessage
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Errorf("decode workflow request: %v", err)
						http.Error(w, "invalid request", http.StatusBadRequest)
						return
					}
					select {
					case requests <- body:
					default:
						t.Error("duplicate workflow submission")
						http.Error(w, "duplicate request", http.StatusConflict)
						return
					}
					if tc.responseStatus != 0 {
						w.WriteHeader(tc.responseStatus)
						fmt.Fprint(w, tc.responseBody)
						return
					}
					w.WriteHeader(http.StatusAccepted)
					fmt.Fprintf(w, `{"name":%q,"workloadId":"workflow-id"}`, returnedWorkflowName)
				case "GET /api/v1/cli-exposer/version":
					http.NotFound(w, r)
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			t.Cleanup(server.Close)
			g.Expect(instance.SetCPURL(server.URL)).To(gomega.Succeed())

			args := append([]string{"workflow", "submit"}, tc.args...)
			output, err := cli.RunCommandStringSplit(t.Context(), args, env)
			if tc.wantError != "" {
				g.Expect(err).To(gomega.MatchError(gomega.ContainSubstring(tc.wantError)))
				if tc.responseStatus != 0 {
					g.Expect(output).To(gomega.ContainSubstring(tc.wantError))
				}
			} else {
				g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
				wantOutput := fmt.Sprintf("Creating workflow %[1]s...\nTo track the workflow's status, run 'runai workflow describe %[1]s -p %[2]s'\n", returnedWorkflowName, tc.projectName)
				g.Expect(output).To(gomega.ContainSubstring(wantOutput))
				g.Expect(output).NotTo(gomega.ContainSubstring("ID: workflow-id"))
			}

			if tc.projectID == "" {
				g.Expect(requests).To(gomega.BeEmpty())
				return
			}
			g.Expect(requests).To(gomega.HaveLen(1))
			wantSpec := tc.wantSpec
			if wantSpec == "" {
				wantSpec = `{"groups":[{"name":"prepare","tasks":[{"image":"busybox:1.37"}]}]}`
			}
			g.Expect(<-requests).To(gomega.MatchJSON(fmt.Sprintf(`{
				"name":%q,"projectId":%q,"clusterId":%q,"useGivenNameAsPrefix":false,
				"spec":%s
			}`, tc.args[0], tc.projectID, cli.ClusterOneUuid, wantSpec)))
		})
	}
}
