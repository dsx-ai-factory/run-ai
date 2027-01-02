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
	"strconv"
	"strings"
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

func TestWorkflowTaskList(t *testing.T) {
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
	g.Expect(instance.SetProject("robotics", 301)).To(gomega.Succeed())

	now := time.Now().UTC().Truncate(time.Second)
	task := func(id, workflow, group, name string, attempt int, phase openapi.Phase, reason string, age time.Duration) openapi.Workload {
		details := map[string]interface{}{
			"workflow": workflow, "group": group, "task": name, "attempt": attempt,
		}
		workload := openapi.Workload{
			Id: id, Name: workflow + "." + group + "." + name, ProjectName: "robotics",
			Type: "Task", Source: openapi.SOURCE_CLI, Phase: phase,
			CreatedAt:        now.Add(-age),
			AdditionalFields: map[string]interface{}{"workflowTask": details},
		}
		if reason != "" {
			workload.PhaseMessage = &reason
		}
		return workload
	}
	prepare := task("task-1", "train-v1", "prepare", "prepare", 1, openapi.PHASE_COMPLETED, "", 8*time.Minute+30*time.Second)
	trainFailed := task("task-2", "train-v1", "training", "train", 1, openapi.PHASE_FAILED, "Exit code 6", 5*time.Minute+30*time.Second)
	trainRunning := task("task-3", "train-v1", "training", "train", 1, openapi.PHASE_RUNNING, "", 2*time.Minute+30*time.Second)
	// A task retry carries its own attempt number in taskAttempt.
	trainRunning.AdditionalFields["workflowTask"].(map[string]interface{})["taskAttempt"] = 2
	// Same name prefix, another workflow: exact matching must drop it.
	other := task("task-4", "train-v10", "training", "train", 1, openapi.PHASE_RUNNING, "", 9*time.Minute)
	other.Name = "train-v1.training.train"
	deletedTask := task("task-5", "train-v0", "training", "train", 1, openapi.PHASE_COMPLETED, "", 24*time.Hour+time.Hour)

	nodes := map[string]string{
		"task-1": "cpu-02", "task-2": "gpu-04", "task-3": "gpu-07", "task-4": "gpu-09", "task-5": "gpu-04",
	}

	type requestLog struct {
		workloadFilters [][]string
		workloadDeleted []string
		podFilters      [][]string
		podDeleted      []string
		projectLookups  int
	}
	run := func(t *testing.T, workloads []openapi.Workload, args ...string) (string, error, *requestLog) {
		t.Helper()
		log := &requestLog{}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			query := r.URL.Query()
			filters := strings.Split(query.Get("filterBy"), ",")
			switch r.Method + " " + r.URL.Path {
			case "GET /api/v1/cli-exposer/version":
				http.NotFound(w, r)
			case "GET /api/v1/org-unit/projects":
				log.projectLookups++
				fmt.Fprintf(w, `{"projects":[{"id":"301","name":"robotics"}]}`)
			case "GET /api/v1/workloads":
				log.workloadFilters = append(log.workloadFilters, filters)
				log.workloadDeleted = append(log.workloadDeleted, query.Get("deleted"))
				if query.Get("sortBy") != "createdAt" || query.Get("sortOrder") != "asc" {
					t.Errorf("unexpected workload sort: %v", query)
				}
				matched := make([]openapi.Workload, 0, len(workloads))
				for _, workload := range workloads {
					if matchesFilters(workload, filters) {
						matched = append(matched, workload)
					}
				}
				if limit, err := strconv.Atoi(query.Get("limit")); err == nil && limit < len(matched) {
					matched = matched[:limit]
				}
				if err := json.NewEncoder(w).Encode(openapi.GetWorkloads200Response{Workloads: matched}); err != nil {
					t.Errorf("encode workload list response: %v", err)
				}
			case "GET /api/v1/workloads/pods":
				log.podFilters = append(log.podFilters, filters)
				log.podDeleted = append(log.podDeleted, query.Get("deleted"))
				pods := []openapi.Pod{}
				for _, filter := range filters {
					ids, found := strings.CutPrefix(filter, "workloadId==")
					if !found {
						continue
					}
					for _, id := range strings.Split(ids, "||") {
						if node, ok := nodes[id]; ok {
							pod := openapi.Pod{Id: id, WorkloadId: id}
							pod.SetNodeName(node)
							pods = append(pods, pod)
						}
					}
				}
				if err := json.NewEncoder(w).Encode(openapi.ListPods200Response{Pods: pods}); err != nil {
					t.Errorf("encode pod list response: %v", err)
				}
			default:
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				http.NotFound(w, r)
			}
		}))
		t.Cleanup(server.Close)
		gomega.NewWithT(t).Expect(instance.SetCPURL(server.URL)).To(gomega.Succeed())
		output, err := cli.RunCommandStringSplit(t.Context(), append([]string{"workflow", "task", "list"}, args...), env)
		return output, err, log
	}

	all := []openapi.Workload{other, prepare, trainFailed, trainRunning}

	t.Run("help lists only the task list flags", func(t *testing.T) {
		g := gomega.NewWithT(t)
		output, err := cli.RunCommandStringSplit(t.Context(), []string{"workflow", "task", "list", "--help"}, env)
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		g.Expect(output).To(gomega.ContainSubstring("List workflow tasks."))
		g.Expect(output).To(gomega.ContainSubstring("runai workflow task list [flags]"))
		for _, flag := range []string{"--columns", "--deleted", "--json", "--max-items", "--next-token", "--project", "--status", "--workflow", "--yaml"} {
			g.Expect(output).To(gomega.ContainSubstring(flag))
		}
		g.Expect(output).NotTo(gomega.ContainSubstring("--raw"))
		g.Expect(output).NotTo(gomega.ContainSubstring("--all"))
	})

	t.Run("table for one workflow in the context project", func(t *testing.T) {
		g := gomega.NewWithT(t)
		output, err, log := run(t, all, "--workflow", "train-v1")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		g.Expect(output).To(gomega.MatchRegexp(`WORKFLOW\s+GROUP\s+TASK\s+ATTEMPT\s+STATUS\s+REASON\s+NODE\s+AGE`))
		g.Expect(output).To(gomega.MatchRegexp(`train-v1\s+prepare\s+prepare\s+1\s+Completed\s+—\s+cpu-02\s+8m`))
		g.Expect(output).To(gomega.MatchRegexp(`train-v1\s+training\s+train\s+1\s+Failed\s+Exit code 6\s+gpu-04\s+5m`))
		g.Expect(output).To(gomega.MatchRegexp(`train-v1\s+training\s+train\s+2\s+Running\s+—\s+gpu-07\s+2m`))
		g.Expect(output).NotTo(gomega.ContainSubstring("train-v10"))
		g.Expect(log.workloadFilters).To(gomega.HaveLen(1))
		g.Expect(log.workloadFilters[0]).To(gomega.ConsistOf(
			"clusterId=="+cli.ClusterOneUuid, "type==Task", "projectName==robotics", "name=^train-v1.",
		))
		g.Expect(log.workloadDeleted).To(gomega.Equal([]string{"false"}))
	})

	t.Run("JSON rows", func(t *testing.T) {
		g := gomega.NewWithT(t)
		output, err, _ := run(t, all, "--workflow", "train-v1", "-p", "robotics", "--json")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		var result struct {
			Workloads []map[string]interface{} `json:"workloads"`
			NextToken string                   `json:"nextToken"`
		}
		g.Expect(json.Unmarshal([]byte(output), &result)).To(gomega.Succeed())
		g.Expect(result.NextToken).To(gomega.BeEmpty())
		g.Expect(result.Workloads).To(gomega.Equal([]map[string]interface{}{
			{"workflow": "train-v1", "group": "prepare", "task": "prepare", "attempt": float64(1),
				"status": "Completed", "reason": nil, "nodeName": "cpu-02", "age": "8m"},
			{"workflow": "train-v1", "group": "training", "task": "train", "attempt": float64(1),
				"status": "Failed", "reason": "Exit code 6", "nodeName": "gpu-04", "age": "5m"},
			{"workflow": "train-v1", "group": "training", "task": "train", "attempt": float64(2),
				"status": "Running", "reason": nil, "nodeName": "gpu-07", "age": "2m"},
		}))
	})

	t.Run("YAML rows with a status filter", func(t *testing.T) {
		g := gomega.NewWithT(t)
		output, err, log := run(t, all, "--status", "Failed", "--yaml")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		var result struct {
			Workloads []map[string]interface{} `yaml:"workloads"`
		}
		g.Expect(yaml.Unmarshal([]byte(output), &result)).To(gomega.Succeed())
		g.Expect(result.Workloads).To(gomega.HaveLen(1))
		g.Expect(result.Workloads[0]).To(gomega.HaveKeyWithValue("status", "Failed"))
		g.Expect(result.Workloads[0]).To(gomega.HaveKeyWithValue("reason", "Exit code 6"))
		g.Expect(log.workloadFilters[0]).To(gomega.ContainElement("phase==Failed"))
	})

	t.Run("deleted table omits status", func(t *testing.T) {
		g := gomega.NewWithT(t)
		output, err, log := run(t, []openapi.Workload{deletedTask}, "--workflow", "train-v0", "--deleted")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		g.Expect(output).To(gomega.MatchRegexp(`WORKFLOW\s+GROUP\s+TASK\s+ATTEMPT\s+REASON\s+NODE\s+AGE`))
		g.Expect(output).To(gomega.MatchRegexp(`train-v0\s+training\s+train\s+1\s+—\s+gpu-04\s+1d`))
		g.Expect(output).NotTo(gomega.ContainSubstring("STATUS"))
		g.Expect(log.workloadDeleted).To(gomega.Equal([]string{"true"}))
		g.Expect(log.podDeleted).To(gomega.Equal([]string{"true"}))
	})

	t.Run("columns select and order table columns", func(t *testing.T) {
		g := gomega.NewWithT(t)
		output, err, _ := run(t, all, "--workflow", "train-v1", "--columns", "task,attempt,node")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		g.Expect(output).To(gomega.MatchRegexp(`TASK\s+ATTEMPT\s+NODE`))
		g.Expect(output).To(gomega.MatchRegexp(`prepare\s+1\s+cpu-02`))
		g.Expect(output).NotTo(gomega.ContainSubstring("WORKFLOW"))
	})

	t.Run("max items applies after exact workflow matching", func(t *testing.T) {
		g := gomega.NewWithT(t)
		output, err, _ := run(t, all, "--workflow", "train-v1", "--max-items", "2", "--json")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		var firstPage struct {
			Workloads []map[string]interface{} `json:"workloads"`
			NextToken string                   `json:"nextToken"`
		}
		g.Expect(json.Unmarshal([]byte(output), &firstPage)).To(gomega.Succeed())
		g.Expect(firstPage.Workloads).To(gomega.HaveLen(2))
		g.Expect(firstPage.Workloads[0]).To(gomega.HaveKeyWithValue("task", "prepare"))
		g.Expect(firstPage.NextToken).NotTo(gomega.BeEmpty())

		output, err, log := run(t, all, "--workflow", "train-v1", "--next-token", firstPage.NextToken, "--json")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		var secondPage struct {
			Workloads []map[string]interface{} `json:"workloads"`
			NextToken string                   `json:"nextToken"`
		}
		g.Expect(json.Unmarshal([]byte(output), &secondPage)).To(gomega.Succeed())
		g.Expect(secondPage.Workloads).To(gomega.HaveLen(1))
		g.Expect(secondPage.Workloads[0]).To(gomega.HaveKeyWithValue("attempt", float64(2)))
		g.Expect(secondPage.NextToken).To(gomega.BeEmpty())
		g.Expect(log.workloadFilters[0]).To(gomega.ContainElement(
			"createdAt>=" + trainRunning.CreatedAt.Format(time.RFC3339Nano),
		))
	})

	t.Run("max items past a full page does not repeat the boundary task", func(t *testing.T) {
		g := gomega.NewWithT(t)
		many := make([]openapi.Workload, 0, 102)
		for i := range 102 {
			name := fmt.Sprintf("task-%03d", i)
			many = append(many, task(name, "train-v1", "training", name, 1,
				openapi.PHASE_RUNNING, "", time.Duration(102-i)*time.Minute))
		}

		output, err, _ := run(t, many, "--max-items", "101", "--json")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		var firstPage struct {
			Workloads []map[string]interface{} `json:"workloads"`
			NextToken string                   `json:"nextToken"`
		}
		g.Expect(json.Unmarshal([]byte(output), &firstPage)).To(gomega.Succeed())
		g.Expect(firstPage.Workloads).To(gomega.HaveLen(101))
		g.Expect(firstPage.Workloads[100]).To(gomega.HaveKeyWithValue("task", "task-100"))
		g.Expect(firstPage.NextToken).NotTo(gomega.BeEmpty())

		output, err, _ = run(t, many, "--next-token", firstPage.NextToken, "--json")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		var secondPage struct {
			Workloads []map[string]interface{} `json:"workloads"`
			NextToken string                   `json:"nextToken"`
		}
		g.Expect(json.Unmarshal([]byte(output), &secondPage)).To(gomega.Succeed())
		g.Expect(secondPage.Workloads).To(gomega.HaveLen(1))
		g.Expect(secondPage.Workloads[0]).To(gomega.HaveKeyWithValue("task", "task-101"))
		g.Expect(secondPage.NextToken).To(gomega.BeEmpty())
	})

	t.Run("empty list is an array and skips the pods lookup", func(t *testing.T) {
		g := gomega.NewWithT(t)
		output, err, log := run(t, []openapi.Workload{}, "--json")
		g.Expect(err).NotTo(gomega.HaveOccurred(), "%s", output)
		g.Expect(output).To(gomega.MatchJSON(`{"workloads":[]}`))
		g.Expect(log.podFilters).To(gomega.BeEmpty())
	})

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"JSON and YAML", []string{"--json", "--yaml"}, "none of the others"},
		{"invalid token", []string{"--next-token", "invalid!"}, "next-token"},
		{"negative maximum", []string{"--max-items", "-1"}, "max-items"},
		{"unknown column", []string{"--columns", "unknown"}, "invalid column names"},
		{"explicit empty project", []string{"-p", ""}, "empty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err, _ := run(t, nil, tc.args...)
			gomega.NewWithT(t).Expect(err).To(gomega.MatchError(gomega.ContainSubstring(tc.want)))
		})
	}
}

// matchesFilters applies the subset of the workloads filter language that the
// task list sends, so the fake control plane answers like the real one.
func matchesFilters(workload openapi.Workload, filters []string) bool {
	for _, filter := range filters {
		switch {
		case strings.HasPrefix(filter, "type=="):
			if workload.Type != strings.TrimPrefix(filter, "type==") {
				return false
			}
		case strings.HasPrefix(filter, "projectName=="):
			if workload.ProjectName != strings.TrimPrefix(filter, "projectName==") {
				return false
			}
		case strings.HasPrefix(filter, "phase=="):
			if string(workload.Phase) != strings.TrimPrefix(filter, "phase==") {
				return false
			}
		case strings.HasPrefix(filter, "name=^"):
			if !strings.HasPrefix(workload.Name, strings.TrimPrefix(filter, "name=^")) {
				return false
			}
		case strings.HasPrefix(filter, "createdAt>="):
			since, err := time.Parse(time.RFC3339Nano, strings.TrimPrefix(filter, "createdAt>="))
			if err != nil || workload.CreatedAt.Before(since) {
				return false
			}
		case strings.HasPrefix(filter, "clusterId=="):
		default:
			return false
		}
	}
	return true
}
