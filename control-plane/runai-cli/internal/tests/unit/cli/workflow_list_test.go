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
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/auth"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/auth/fake"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/tests/unit/cli"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/settings"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/onsi/gomega"
	"gopkg.in/yaml.v3"
)

func TestWorkflowList(t *testing.T) {
	originalArgs := os.Args
	t.Cleanup(func() { os.Args = originalArgs })

	g := gomega.NewWithT(t)
	configDir := t.TempDir()
	env := cli.CreateEnvMap(configDir)
	instance := config.GetInstance()
	g.Expect(instance.Initializing(config.Options{ConfigPath: configDir, ConfigFile: cli.ConfigJson})).To(gomega.Succeed())
	g.Expect(settings.GetInstance().Initializing(configDir)).To(gomega.Succeed())
	auth.GetManager().Init(fake.NewValidTokenBackend, nil)
	g.Expect(instance.SetCluster(cli.ClusterOneUuid, cli.ClusterOneName, "")).To(gomega.Succeed())
	g.Expect(instance.SetProject("context-project", 301)).To(gomega.Succeed())

	type listRequest struct {
		project   string
		deleted   bool
		status    string
		createdAt string
		apiLimit  string
		workflows []openapi.Workload
	}
	run := func(t *testing.T, expected *listRequest, args ...string) (string, error) {
		t.Helper()
		g := gomega.NewWithT(t)
		var projectSeen, workloadsSeen atomic.Bool
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			query := r.URL.Query()
			filters := strings.Split(query.Get("filterBy"), ",")
			slices.Sort(filters)

			switch r.Method + " " + r.URL.Path {
			case "GET /api/v1/cli-exposer/version":
				http.NotFound(w, r)
			case "GET /api/v1/org-unit/projects":
				if expected == nil || expected.project == "" || projectSeen.Swap(true) {
					t.Errorf("unexpected project lookup: %v", filters)
					http.NotFound(w, r)
					return
				}
				want := []string{"clusterId==" + cli.ClusterOneUuid, "name==" + expected.project}
				if !slices.Equal(filters, want) {
					t.Errorf("project filters = %v, want %v", filters, want)
				}
				fmt.Fprintf(w, `{"projects":[{"id":"301","name":%q}]}`, expected.project)
			case "GET /api/v1/workloads":
				if expected == nil || workloadsSeen.Swap(true) {
					t.Errorf("unexpected workload list request: %s", r.URL.RawQuery)
					http.NotFound(w, r)
					return
				}
				want := []string{"clusterId==" + cli.ClusterOneUuid, "type==Workflow"}
				if expected.project != "" {
					want = append(want, "projectName=="+expected.project)
				}
				if expected.status != "" {
					want = append(want, "phase=="+expected.status)
				}
				if expected.createdAt != "" {
					want = append(want, "createdAt>="+expected.createdAt)
				}
				slices.Sort(want)
				if !slices.Equal(filters, want) {
					t.Errorf("workload filters = %v, want %v", filters, want)
				}
				if query.Get("sortBy") != "createdAt" || query.Get("sortOrder") != "asc" ||
					query.Get("deleted") != fmt.Sprint(expected.deleted) {
					t.Errorf("unexpected workload list parameters: %v", query)
				}
				if expected.apiLimit != "" && query.Get("limit") != expected.apiLimit {
					t.Errorf("workload limit = %q, want %q", query.Get("limit"), expected.apiLimit)
				}
				if r.Header.Get("Authorization") != "Bearer "+fake.FakeValidToken {
					t.Error("unexpected workload request authorization")
				}
				if err := json.NewEncoder(w).Encode(openapi.GetWorkloads200Response{Workloads: expected.workflows}); err != nil {
					t.Errorf("encode workload list response: %v", err)
				}
			default:
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				http.NotFound(w, r)
			}
		}))
		t.Cleanup(server.Close)
		g.Expect(instance.SetCPURL(server.URL)).To(gomega.Succeed())

		output, err := cli.RunCommandStringSplit(t.Context(), append([]string{"workflow", "list"}, args...), env)
		g.Expect(projectSeen.Load()).To(gomega.Equal(expected != nil && expected.project != ""))
		g.Expect(workloadsSeen.Load()).To(gomega.Equal(expected != nil))
		return output, err
	}

	createdAt := time.Now().UTC().Truncate(time.Second)
	first := openapi.Workload{
		Id: "workflow-1", Name: "train-baseline", ProjectName: "context-project",
		Type: "Workflow", Source: openapi.SOURCE_CLI, Phase: openapi.PHASE_COMPLETED,
		CreatedAt:   createdAt.Add(-2*time.Hour - 30*time.Minute),
		SubmittedBy: openapi.PtrString("researcher@example.com"),
	}
	first.SetCompletedAt(first.CreatedAt.Add(17 * time.Minute))
	first.SetPriority(100)
	second := first
	second.Id = "workflow-2"
	second.Name = "train-v1"
	second.CreatedAt = createdAt.Add(-8*time.Minute - 30*time.Second)
	second.CompletedAt.Set(nil)
	second.Priority.Set(nil)
	second.SubmittedBy = nil

	type structuredOutput struct {
		Workloads []map[string]string `json:"workloads" yaml:"workloads"`
		NextToken string              `json:"nextToken" yaml:"nextToken"`
	}
	expectRow := func(t *testing.T, row map[string]string, name, project, age string) {
		t.Helper()
		g := gomega.NewWithT(t)
		g.Expect(row).To(gomega.Equal(map[string]string{
			"name": name, "project": project, "status": "Completed", "age": age,
		}))
	}

	t.Run("ls alias", func(t *testing.T) {
		g := gomega.NewWithT(t)
		output, err := cli.RunCommandStringSplit(t.Context(), []string{"workflow", "ls", "--help"}, env)
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		g.Expect(output).To(gomega.ContainSubstring("runai workflow list [flags]"))
	})

	t.Run("configured project and status with explicit table format", func(t *testing.T) {
		g := gomega.NewWithT(t)
		output, err := run(t, &listRequest{project: first.ProjectName, status: "Completed", workflows: []openapi.Workload{first}}, "--status", "Completed", "--table")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		g.Expect(output).To(gomega.MatchRegexp(`Name\s+Project\s+Status\s+Age`))
		g.Expect(output).To(gomega.MatchRegexp(`train-baseline\s+context-project\s+Completed\s+2h\b`))
	})

	t.Run("optional columns use workload submission data", func(t *testing.T) {
		g := gomega.NewWithT(t)
		running := second
		running.Id = "workflow-3"
		running.Name = "train-running"
		running.Phase = openapi.PHASE_RUNNING
		running.SetPriority(0)
		expected := &listRequest{project: first.ProjectName, workflows: []openapi.Workload{first, second, running}}
		const columns = "name,submittedby,createdat,duration,priority"

		output, err := run(t, expected, "--columns", columns)
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		g.Expect(output).To(gomega.MatchRegexp(`Name\s+Created By\s+Creation Time\s+Duration\s+Priority`))
		g.Expect(output).To(gomega.MatchRegexp(fmt.Sprintf(`train-baseline\s+researcher@example\.com\s+%s\s+17m\s+100\b`, first.CreatedAt.Format(time.RFC3339))))
		g.Expect(output).To(gomega.MatchRegexp(fmt.Sprintf(`train-v1\s+-\s+%s\s+-\s+-`, second.CreatedAt.Format(time.RFC3339))))
		g.Expect(output).To(gomega.MatchRegexp(fmt.Sprintf(`train-running\s+-\s+%s\s+8m\s+0\b`, running.CreatedAt.Format(time.RFC3339))))

		prefs := settings.GetInstance()
		previousFormat := prefs.GetListFormatAlign()
		t.Cleanup(func() {
			if err := prefs.SetListFormatAlign(previousFormat); err != nil {
				t.Errorf("restore list format alignment: %v", err)
			}
		})
		g.Expect(prefs.SetListFormatAlign(true)).To(gomega.Succeed())
		output, err = run(t, expected, "--columns", columns, "--json")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		var result structuredOutput
		g.Expect(json.Unmarshal([]byte(output), &result)).To(gomega.Succeed())
		g.Expect(result.Workloads).To(gomega.HaveLen(len(expected.workflows)))
		g.Expect(result.Workloads[0]).To(gomega.Equal(map[string]string{
			"name": first.Name, "submittedby": "researcher@example.com",
			"createdat": first.CreatedAt.Format(time.RFC3339), "duration": "17m", "priority": "100",
		}))
	})

	t.Run("optional columns are available in shell completion", func(t *testing.T) {
		g := gomega.NewWithT(t)
		output, err := cli.RunCommandStringSplit(t.Context(), []string{"__complete", "workflow", "list", "--columns", "name,"}, env)
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		g.Expect(strings.Fields(output)).To(gomega.ContainElements("name,submittedby", "name,createdat", "name,duration", "name,priority"))
	})

	t.Run("table without headers", func(t *testing.T) {
		g := gomega.NewWithT(t)
		output, err := run(t, &listRequest{project: first.ProjectName, workflows: []openapi.Workload{first}}, "--no-headers")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		g.Expect(strings.Fields(output)).To(gomega.Equal([]string{first.Name, first.ProjectName, "Completed", "2h"}))
	})

	t.Run("explicit project in JSON", func(t *testing.T) {
		g := gomega.NewWithT(t)
		override := second
		override.ProjectName = "explicit-project"
		output, err := run(t, &listRequest{project: override.ProjectName, workflows: []openapi.Workload{override}}, "-p", override.ProjectName, "--json")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		var result structuredOutput
		g.Expect(json.Unmarshal([]byte(output), &result)).To(gomega.Succeed())
		g.Expect(result.Workloads).To(gomega.HaveLen(1))
		expectRow(t, result.Workloads[0], override.Name, override.ProjectName, "8m")
	})

	t.Run("all projects in YAML", func(t *testing.T) {
		g := gomega.NewWithT(t)
		override := second
		override.ProjectName = "explicit-project"
		output, err := run(t, &listRequest{workflows: []openapi.Workload{first, override}}, "-A", "--yaml")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		var result structuredOutput
		g.Expect(yaml.Unmarshal([]byte(output), &result)).To(gomega.Succeed())
		g.Expect(result.Workloads).To(gomega.HaveLen(2))
		expectRow(t, result.Workloads[0], first.Name, first.ProjectName, "2h")
		expectRow(t, result.Workloads[1], override.Name, override.ProjectName, "8m")
	})

	t.Run("deleted table omits status", func(t *testing.T) {
		g := gomega.NewWithT(t)
		output, err := run(t, &listRequest{project: first.ProjectName, deleted: true, workflows: []openapi.Workload{first}}, "--deleted")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		g.Expect(output).To(gomega.MatchRegexp(`Name\s+Project\s+Age`))
		g.Expect(output).To(gomega.MatchRegexp(`train-baseline\s+context-project\s+2h\b`))
		g.Expect(output).NotTo(gomega.ContainSubstring("Completed"))
	})

	t.Run("workflow columns can be saved and reset", func(t *testing.T) {
		g := gomega.NewWithT(t)
		t.Cleanup(func() {
			if err := settings.GetInstance().SetWorkflowColumns([]string{}); err != nil {
				t.Errorf("reset workflow columns: %v", err)
			}
		})
		expected := &listRequest{project: first.ProjectName, workflows: []openapi.Workload{first}}
		output, err := run(t, expected, "--columns", "Age,Name", "--set-default-columns")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		g.Expect(output).To(gomega.ContainSubstring("Default workflow columns set to: [age name]"))

		_, err = run(t, nil, "-A", "--page-size", "0", "--columns", "project", "--set-default-columns")
		g.Expect(err).To(gomega.MatchError(gomega.ContainSubstring("page size must be a positive")))

		output, err = run(t, expected)
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		g.Expect(output).To(gomega.MatchRegexp(`Age\s+Name`))
		g.Expect(output).To(gomega.MatchRegexp(`2h\s+train-baseline`))
		g.Expect(output).NotTo(gomega.ContainSubstring("Project"))

		output, err = run(t, expected, "--set-default-columns")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		g.Expect(output).To(gomega.MatchRegexp(`Name\s+Project\s+Status\s+Age`))
	})

	for _, limitFlag := range []string{"--page-size", "--max-items"} {
		t.Run("one API page with raw JSON and "+limitFlag, func(t *testing.T) {
			g := gomega.NewWithT(t)
			expected := &listRequest{project: first.ProjectName, apiLimit: "2", workflows: []openapi.Workload{first, second}}
			output, err := run(t, expected, "--no-pagination", limitFlag, "1", "--json", "--raw")
			g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)

			var result struct {
				Workloads []openapi.Workload `json:"workloads"`
				NextToken string             `json:"nextToken"`
			}
			g.Expect(json.Unmarshal([]byte(output), &result)).To(gomega.Succeed())
			g.Expect(result.Workloads).To(gomega.HaveLen(1))
			g.Expect(result.Workloads[0].Id).To(gomega.Equal(first.Id))
			g.Expect(result.Workloads[0].Phase).To(gomega.Equal(first.Phase))
			g.Expect(result.NextToken).NotTo(gomega.BeEmpty())
		})
	}

	t.Run("raw YAML keeps API field names without using saved columns", func(t *testing.T) {
		g := gomega.NewWithT(t)
		prefs := settings.GetInstance()
		previousColumns := prefs.GetWorkflowColumns()
		t.Cleanup(func() {
			if err := prefs.SetWorkflowColumns(previousColumns); err != nil {
				t.Errorf("restore workflow columns: %v", err)
			}
		})
		g.Expect(prefs.SetWorkflowColumns([]string{"obsolete-column"})).To(gomega.Succeed())

		output, err := run(t, &listRequest{project: first.ProjectName, workflows: []openapi.Workload{first}}, "--raw", "--yaml")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		var raw struct {
			Workloads []map[string]any `yaml:"workloads"`
		}
		g.Expect(yaml.Unmarshal([]byte(output), &raw)).To(gomega.Succeed())
		g.Expect(raw.Workloads).To(gomega.HaveLen(1))
		g.Expect(raw.Workloads[0]).To(gomega.HaveKeyWithValue("projectName", first.ProjectName))
		g.Expect(raw.Workloads[0]).To(gomega.HaveKeyWithValue("id", first.Id))
	})

	t.Run("empty list is an array", func(t *testing.T) {
		g := gomega.NewWithT(t)
		output, err := run(t, &listRequest{project: first.ProjectName, workflows: []openapi.Workload{}}, "--json")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		g.Expect(output).To(gomega.MatchJSON(`{"workloads":[]}`))
	})

	t.Run("resume after capping a short API page", func(t *testing.T) {
		g := gomega.NewWithT(t)
		expected := listRequest{project: first.ProjectName, status: "Completed", apiLimit: "101", workflows: []openapi.Workload{first, second}}
		filters := []string{"-p", expected.project, "--status", expected.status}
		output, err := run(t, &expected, append([]string{"--max-items", "1"}, filters...)...)
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		g.Expect(output).To(gomega.ContainSubstring(first.Name))
		g.Expect(output).NotTo(gomega.ContainSubstring(second.Name))
		_, token, found := strings.Cut(output, "next token:")
		token = strings.TrimSpace(token)
		g.Expect(found).To(gomega.BeTrue(), "%s", output)
		g.Expect(token).NotTo(gomega.BeEmpty())

		output, err = run(t, &expected, append([]string{"--max-items", "1", "--json"}, filters...)...)
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		var firstPage structuredOutput
		g.Expect(json.Unmarshal([]byte(output), &firstPage)).To(gomega.Succeed())
		g.Expect(firstPage.NextToken).To(gomega.Equal(token))
		g.Expect(firstPage.Workloads).To(gomega.HaveLen(1))
		g.Expect(firstPage.Workloads[0]).To(gomega.HaveKeyWithValue("name", first.Name))

		expected.createdAt = second.CreatedAt.Format(time.RFC3339Nano)
		expected.workflows = []openapi.Workload{second}
		output, err = run(t, &expected, append([]string{"--next-token", token, "--json"}, filters...)...)
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		var result structuredOutput
		g.Expect(json.Unmarshal([]byte(output), &result)).To(gomega.Succeed())
		g.Expect(result.NextToken).To(gomega.BeEmpty())
		g.Expect(result.Workloads).To(gomega.HaveLen(1))
		g.Expect(result.Workloads[0]).To(gomega.HaveKeyWithValue("name", second.Name))
	})

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"all and project", []string{"-A", "-p", "explicit-project"}, "none of the others"},
		{"JSON and YAML", []string{"--json", "--yaml"}, "none of the others"},
		{"invalid token", []string{"--next-token", "invalid!"}, "next-token"},
		{"negative maximum", []string{"--max-items", "-1"}, "max-items"},
		{"raw with table", []string{"--raw", "--table"}, "raw flag must be combined"},
		{"unknown column", []string{"--columns", "unknown"}, "invalid column names"},
		{"page size and maximum", []string{"--page-size", "2", "--max-items", "1"}, "none of the others"},
		{"page size over API limit", []string{"-A", "--page-size", "501"}, "page size must not exceed 500"},
		{"explicit empty project", []string{"-p", ""}, "empty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := run(t, nil, tc.args...)
			gomega.NewWithT(t).Expect(err).To(gomega.MatchError(gomega.ContainSubstring(tc.want)))
		})
	}

	t.Run("missing cluster ID", func(t *testing.T) {
		g := gomega.NewWithT(t)
		g.Expect(instance.SetCluster("", cli.ClusterOneName, "")).To(gomega.Succeed())
		_, err := run(t, nil, "-A")
		g.Expect(err).To(gomega.MatchError(gomega.ContainSubstring("cluster ID")))
	})
}
