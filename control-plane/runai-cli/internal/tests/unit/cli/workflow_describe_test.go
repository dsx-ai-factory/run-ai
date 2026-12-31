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
	"net/url"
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
	"gopkg.in/yaml.v3"
)

const (
	describeWorkflowID   = "workflow-id"
	describeWorkflowPath = "/api/v1/workflows/" + describeWorkflowID
	describeWorkflow     = `{
		"name":"train-v1","workloadId":"workflow-id","actualPhase":"Running","desiredPhase":"",
		"createdAt":"2026-12-28T11:59:00Z","createdBy":"researcher@example.com",
		"spec":{"priorityClass":"normal","groups":[
			{"name":"prepare","tasks":[{"name":"setup"}]},
			{"name":"training","leader":"worker","tasks":[{"name":"sim"},{"name":"worker"}]},
			{"name":"evaluate","tasks":[{"name":"evaluate"},{"name":"report"}]}
		]}
	}`
	describeProgressFirstPage = `{"next":7,"entries":[
		{"path":"evaluate","type":"group","name":"evaluate","dependsOn":["training"],"status":"NotStarted"},
		{"path":"evaluate.evaluate","type":"task","name":"evaluate","parentPath":"evaluate","status":"NotStarted"},
		{"path":"evaluate.report","type":"task","name":"report","parentPath":"evaluate","status":"NotStarted"},
		{"path":"prepare","type":"group","name":"prepare","status":"Completed","startedAt":"2026-12-28T12:00:00Z","finishedAt":"2026-12-28T12:04:00Z"},
		{"path":"prepare(1)","type":"attempt","name":"prepare","parentPath":"prepare","attempt":1,"status":"Completed"},
		{"path":"prepare(1).setup","type":"task","name":"setup","parentPath":"prepare(1)","status":"Completed"},
		{"path":"training","type":"group","name":"training","dependsOn":["prepare"],"status":"Running"}
	]}`
	describeProgressSecondPage = `{"entries":[
		{"path":"training(1)","type":"attempt","name":"training","parentPath":"training","attempt":1,"status":"Failed","message":"Task failed.\r\nFailed task:  worker.","startedAt":"2026-12-28T12:04:00Z","finishedAt":"2026-12-28T12:16:00Z"},
		{"path":"training(1).sim","type":"task","name":"sim","parentPath":"training(1)","status":"Completed","message":"Stopped when the leader ended."},
		{"path":"training(1).worker","type":"task","name":"worker","parentPath":"training(1)","status":"Failed","action":"RESCHEDULE","message":"Rescheduled: the command exited with code 6."},
		{"path":"training(2)","type":"attempt","name":"training","parentPath":"training","attempt":2,"status":"Running"},
		{"path":"training(2).sim","type":"task","name":"sim","parentPath":"training(2)","status":"Running"},
		{"path":"training(2).worker","type":"task","name":"worker","parentPath":"training(2)","status":"Running"}
	]}`
	describeExpectedProgress = `{
		"name":"train-v1","id":"workflow-id","phase":"Running","project":"context-project",
		"createdAt":"2026-12-28T11:59:00Z","submittedBy":"researcher@example.com","priorityClass":"normal",
		"groups":[
			{"name":"prepare","dependsOn":[],"status":"Completed","durationSeconds":240,
			 "attempts":[{"attempt":1,"status":"Completed","tasks":[{"name":"setup","status":"Completed"}]}]},
			{"name":"training","dependsOn":["prepare"],"leader":"worker","status":"Running","attempts":[
				{"attempt":1,"status":"Failed","durationSeconds":720,"message":"Task failed.\r\nFailed task:  worker.","tasks":[
					{"name":"sim","status":"Completed","message":"Stopped when the leader ended."},{"name":"worker","status":"Failed","message":"Rescheduled: the command exited with code 6."}
				]},
				{"attempt":2,"status":"Running","tasks":[{"name":"sim","status":"Running"},{"name":"worker","status":"Running"}]}
			]},
			{"name":"evaluate","dependsOn":["training"],"status":"NotStarted","attempts":[],
			 "tasks":[{"name":"evaluate","status":"NotStarted"},{"name":"report","status":"NotStarted"}]}
		]
	}`
)

func TestWorkflowDescribe(t *testing.T) {
	const contextProject = "context-project"

	originalArgs := os.Args
	t.Cleanup(func() { os.Args = originalArgs })

	g := gomega.NewWithT(t)
	configDir := t.TempDir()
	env := cli.CreateEnvMap(configDir)
	instance := config.GetInstance()
	g.Expect(instance.Initializing(config.Options{ConfigPath: configDir, ConfigFile: cli.ConfigJson})).To(gomega.Succeed())
	g.Expect(instance.SetCluster(cli.ClusterOneUuid, "cluster-one", "")).To(gomega.Succeed())
	g.Expect(instance.SetProject(contextProject, 999)).To(gomega.Succeed())
	auth.GetManager().Init(fake.NewValidTokenBackend, nil)

	type exchange struct {
		path   string
		query  url.Values
		body   string
		status int
	}
	lookup := func(project, workloads string) exchange {
		filters := []string{"clusterId==" + cli.ClusterOneUuid, "name==train-v1", "projectName==" + project, "type==Workflow"}
		return exchange{
			path:  "/api/v1/workloads/slim",
			query: url.Values{"filterBy": {strings.Join(filters, ",")}, "limit": {"2"}, "offset": {"0"}},
			body:  `{"workloads":` + workloads + `}`,
		}
	}
	progressPage := func(offset, body string) exchange {
		return exchange{
			path:  describeWorkflowPath + "/progress",
			query: url.Values{"limit": {"500"}, "offset": {offset}},
			body:  body,
		}
	}
	success := func(project string) []exchange {
		return []exchange{
			lookup(project, `[{"id":"workflow-id","name":"train-v1","projectName":"`+project+`"}]`),
			{path: describeWorkflowPath, body: describeWorkflow},
			progressPage("0", describeProgressFirstPage),
			progressPage("7", describeProgressSecondPage),
		}
	}
	run := func(t *testing.T, args []string, exchanges []exchange) (string, error) {
		t.Helper()
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v1/cli-exposer/version" {
				http.NotFound(w, r)
				return
			}
			index := int(calls.Add(1)) - 1
			if index >= len(exchanges) {
				t.Errorf("unexpected extra request: %s %s", r.Method, r.URL)
				http.NotFound(w, r)
				return
			}
			expected := exchanges[index]
			query := r.URL.Query()
			if query.Has("filterBy") {
				filters := strings.Split(query.Get("filterBy"), ",")
				slices.Sort(filters)
				query.Set("filterBy", strings.Join(filters, ","))
			}
			if r.Method != http.MethodGet || r.URL.Path != expected.path || query.Encode() != expected.query.Encode() {
				t.Errorf("request %d = %s %s?%s, want GET %s?%s", index+1, r.Method, r.URL.Path, query.Encode(), expected.path, expected.query.Encode())
				http.Error(w, "unexpected request", http.StatusBadRequest)
				return
			}
			if r.Header.Get("Authorization") != "Bearer "+fake.FakeValidToken {
				t.Error("unexpected workflow request authorization")
			}
			w.Header().Set("Content-Type", "application/json")
			if expected.status != 0 {
				w.WriteHeader(expected.status)
			}
			fmt.Fprint(w, expected.body)
		}))
		t.Cleanup(server.Close)
		g := gomega.NewWithT(t)
		g.Expect(instance.SetCPURL(server.URL)).To(gomega.Succeed())
		output, err := cli.RunCommandStringSplit(t.Context(), append([]string{"workflow", "describe"}, args...), env)
		g.Expect(int(calls.Load())).To(gomega.Equal(len(exchanges)), "%s", output)
		return output, err
	}

	t.Run("default table in the explicit project", func(t *testing.T) {
		g := gomega.NewWithT(t)
		output, err := run(t, []string{"train-v1", "-p", "my-project"}, success("my-project"))
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		g.Expect(output).To(gomega.MatchRegexp(`Name:\s+train-v1
ID:\s+workflow-id
Phase:\s+Running
Created At:\s+2026-12-28T11:59:00Z
Project:\s+my-project
Submitted By:\s+researcher@example.com
Priority Class:\s+normal`))
		g.Expect(output).To(gomega.MatchRegexp(`Name\s+Depends On\s+Status\s+Duration\s+Message`))
		g.Expect(output).To(gomega.MatchRegexp(`prepare \(setup\)\s+Completed\s+4m`))
		g.Expect(output).To(gomega.MatchRegexp(`├─ attempt 1\s+Failed\s+12m\s+Task failed\. Failed task:  worker\.`))
		g.Expect(output).To(gomega.ContainSubstring("└─ attempt 2"))
		g.Expect(output).To(gomega.MatchRegexp(`worker \[leader\]\s+Failed\s+Rescheduled: the command exited with code 6\.`))
		g.Expect(output).To(gomega.MatchRegexp(`evaluate\s+training\s+Not started`))
		g.Expect(output).NotTo(gomega.MatchRegexp(`[├└]─ (evaluate|report)\b`))
	})

	t.Run("timestamp columns", func(t *testing.T) {
		g := gomega.NewWithT(t)
		output, err := run(t, []string{"train-v1", "--columns", "name,startedAt,finishedAt"}, success(contextProject))
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		g.Expect(output).To(gomega.MatchRegexp(`Name\s+Started At\s+Finished At`))
		g.Expect(output).To(gomega.MatchRegexp(`prepare \(setup\)\s+2026-12-28T12:00:00Z\s+2026-12-28T12:04:00Z`))
	})

	for _, format := range []string{"json", "yaml"} {
		t.Run(format, func(t *testing.T) {
			g := gomega.NewWithT(t)
			output, err := run(t, []string{"train-v1", "-o", format}, success(contextProject))
			g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
			if format == "json" {
				g.Expect(output).To(gomega.MatchJSON(describeExpectedProgress))
				return
			}
			var progress map[string]any
			g.Expect(yaml.Unmarshal([]byte(output), &progress)).To(gomega.Succeed())
			encoded, err := json.Marshal(progress)
			g.Expect(err).NotTo(gomega.HaveOccurred())
			g.Expect(encoded).To(gomega.MatchJSON(describeExpectedProgress))
		})
	}

	unavailableProgress := progressPage("0", `{"code":503,"message":"workflow progress is temporarily unavailable"}`)
	unavailableProgress.status = http.StatusServiceUnavailable
	matchedWorkflow := lookup(contextProject, `[{"id":"workflow-id","name":"train-v1","projectName":"context-project"}]`)
	missingWorkflowDetails := []exchange{
		matchedWorkflow,
		{path: describeWorkflowPath, status: http.StatusNotFound, body: `{"code":404,"message":"V2 workload snapshot workflow-id not found"}`},
	}
	workloadDetailsPath := "/api/v1/workloads/" + describeWorkflowID
	for _, tc := range []struct {
		name       string
		args       []string
		exchanges  []exchange
		wantError  string
		wantOutput string
	}{
		{name: "missing name", wantError: "accepts 1 arg(s), received 0"},
		{name: "invalid output format", args: []string{"train-v1", "-o", "wide"}, wantError: "unsupported output format"},
		{name: "invalid column", args: []string{"train-v1", "--columns", "unknown"}, wantError: "invalid column names"},
		{
			name: "workflow not found", args: []string{"train-v1"},
			exchanges: []exchange{lookup(contextProject, "[]")},
			wantError: `workflow "train-v1" not found in project "context-project"`,
		},
		{
			name: "lookup ID missing", args: []string{"train-v1"},
			exchanges: []exchange{lookup(contextProject, `[{"name":"train-v1"}]`)},
			wantError: `workflow "train-v1" not found in project "context-project"`,
		},
		{
			name: "lookup name mismatch", args: []string{"train-v1"},
			exchanges: []exchange{lookup(contextProject, `[{"id":"workflow-id","name":"train-v2"}]`)},
			wantError: `workflow "train-v1" not found`,
		},
		{
			name: "workflow ID mismatch", args: []string{"train-v1"},
			exchanges: []exchange{
				lookup(contextProject, `[{"id":"workflow-id","name":"train-v1"}]`),
				{path: describeWorkflowPath, body: strings.ReplaceAll(describeWorkflow, describeWorkflowID, "other-id")},
			},
			wantError: "response does not match workload ID",
		},
		{
			name: "Argo manifest shows the workload describe command", args: []string{"train-v1"},
			exchanges: append(missingWorkflowDetails, exchange{
				path: workloadDetailsPath,
				body: `{"sourceApi":"WorkloadsV2","additionalFields":{"nativeWorkflow":false}}`,
			}),
			wantError:  `workflow "train-v1" has no saved Run:ai workflow spec`,
			wantOutput: "For workload details, run 'runai workload describe train-v1 -p context-project'",
		},
		{
			name: "external Argo workflow reports the missing spec", args: []string{"train-v1"},
			exchanges: append(missingWorkflowDetails, exchange{
				path: workloadDetailsPath,
				body: `{"additionalFields":{"nativeWorkflow":false}}`,
			}),
			wantError:  `workflow "train-v1" has no saved Run:ai workflow spec`,
			wantOutput: "Error: Failed to describe workflow. workflow \"train-v1\" has no saved Run:ai workflow spec. Create a Run:ai workflow with 'runai workflow submit'\n",
		},
		{
			name: "unconfirmed workflow origin preserves not found", args: []string{"train-v1"},
			exchanges: append(missingWorkflowDetails, exchange{
				path: workloadDetailsPath,
				body: `{"sourceApi":"WorkloadsV2"}`,
			}),
			wantError:  "404 Not Found",
			wantOutput: "V2 workload snapshot workflow-id not found",
		},
		{
			name: "workflow access denied skips origin lookup", args: []string{"train-v1"},
			exchanges: []exchange{
				matchedWorkflow,
				{path: describeWorkflowPath, status: http.StatusForbidden, body: `{"code":403,"message":"forbidden"}`},
			},
			wantError: "403 Forbidden",
		},
		{
			name: "progress API failure", args: []string{"train-v1"},
			exchanges:  append(success(contextProject)[:2], unavailableProgress),
			wantError:  "503 Service Unavailable",
			wantOutput: "workflow progress is temporarily unavailable",
		},
		{
			name: "progress API returned no body", args: []string{"train-v1"},
			exchanges: append(success(contextProject)[:2], progressPage("0", "")),
			wantError: "page is nil",
		},
		{
			name: "repeated continuation offset", args: []string{"train-v1"},
			exchanges: append(success(contextProject)[:3], progressPage("7", `{"entries":[],"next":7}`)),
			wantError: "offset did not advance from 7 to 7",
		},
		{
			name: "multiple matches", args: []string{"train-v1"},
			exchanges: []exchange{lookup(contextProject, `[{"id":"workflow-id","name":"train-v1"},{"id":"duplicate-id","name":"train-v1"}]`)},
			wantError: `multiple workflows named "train-v1" found in project "context-project"`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			output, err := run(t, tc.args, tc.exchanges)
			g.Expect(err).To(gomega.MatchError(gomega.ContainSubstring(tc.wantError)))
			if tc.wantOutput != "" {
				g.Expect(output).To(gomega.ContainSubstring(tc.wantOutput))
			}
		})
	}
}
