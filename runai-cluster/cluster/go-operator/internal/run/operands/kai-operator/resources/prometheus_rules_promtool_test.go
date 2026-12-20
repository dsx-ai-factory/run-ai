//go:build prometheus_rules
// +build prometheus_rules

/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"sigs.k8s.io/yaml"
)

type promtoolInput struct {
	Series string `json:"series"`
	Values string `json:"values"`
}

type promtoolSample struct {
	Value float64 `json:"value"`
}

type promtoolExprTest struct {
	Expr     string           `json:"expr"`
	EvalTime string           `json:"eval_time"`
	Samples  []promtoolSample `json:"exp_samples"`
}

type promtoolCase struct {
	Interval string             `json:"interval"`
	Inputs   []promtoolInput    `json:"input_series"`
	Tests    []promtoolExprTest `json:"promql_expr_test"`
}

// runPromtoolRulesTest evaluates the recording rules of the desired runai-accounting
// PrometheusRule against synthetic series, since the expression is too intricate to
// trust without evaluating it.
func runPromtoolRulesTest(t *testing.T, tc promtoolCase) {
	t.Helper()

	promtool, err := exec.LookPath("promtool")
	if err != nil {
		t.Fatal("promtool not found in PATH")
	}

	type rule struct {
		Record string `json:"record"`
		Expr   string `json:"expr"`
	}
	var rules []rule
	for _, group := range desiredPrometheusRule(defaultRunaiConfig()).Spec.Groups {
		for _, r := range group.Rules {
			rules = append(rules, rule{Record: r.Record, Expr: r.Expr.String()})
		}
	}
	rulesYAML, err := yaml.Marshal(map[string]any{
		"groups": []any{map[string]any{"name": "default", "rules": rules}},
	})
	if err != nil {
		t.Fatalf("marshal rules: %v", err)
	}

	testYAML, err := yaml.Marshal(map[string]any{
		"rule_files":          []string{"rules.yml"},
		"evaluation_interval": "1m",
		"tests":               []promtoolCase{tc},
	})
	if err != nil {
		t.Fatalf("marshal test file: %v", err)
	}

	dir := t.TempDir()
	for name, data := range map[string][]byte{"rules.yml": rulesYAML, "test.yml": testYAML} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if output, err := exec.Command(promtool, "test", "rules", filepath.Join(dir, "test.yml")).CombinedOutput(); err != nil {
		t.Fatalf("promtool test rules failed:\n%s", output)
	}
}

func nodepoolSeries(node string) promtoolInput {
	return promtoolInput{Series: `runai_node_nodepool{node="` + node + `", nodepool="np"}`, Values: "1x3"}
}

func capacitySeries(node, resource, value string) promtoolInput {
	return promtoolInput{
		Series: `kube_node_status_capacity{node="` + node + `", resource="` + resource + `"}`,
		Values: value + "x3",
	}
}

func gpuCountSeries(node, value string) promtoolInput {
	return promtoolInput{
		Series: `runai_gpu_count_per_node{node="` + node + `", nodepool="np", modelName="A100", ready="true", schedulable="true"}`,
		Values: value + "x3",
	}
}

func gpuInPool(samples ...promtoolSample) promtoolExprTest {
	return promtoolExprTest{
		Expr:     `sum(resources_per_nodepool{nodepool="np", resource="nvidia_com_gpu"})`,
		EvalTime: "2m",
		Samples:  samples,
	}
}

func TestResourcesPerNodepoolDRANodeFallsBackToGpuCount(t *testing.T) {
	runPromtoolRulesTest(t, promtoolCase{
		Interval: "1m",
		Inputs: []promtoolInput{
			nodepoolSeries("dra"),
			capacitySeries("dra", "cpu", "8"),
			gpuCountSeries("dra", "2"),
		},
		Tests: []promtoolExprTest{gpuInPool(promtoolSample{Value: 2})},
	})
}

func TestResourcesPerNodepoolDevicePluginNodeIsNotDoubleCounted(t *testing.T) {
	runPromtoolRulesTest(t, promtoolCase{
		Interval: "1m",
		Inputs: []promtoolInput{
			nodepoolSeries("hybrid"),
			capacitySeries("hybrid", "nvidia_com_gpu", "4"),
			gpuCountSeries("hybrid", "4"),
		},
		Tests: []promtoolExprTest{gpuInPool(promtoolSample{Value: 4})},
	})
}

// A pool with both kinds of node yields identical label sets from the capacity and
// the fallback halves, so this guards against the fallback being dropped by "or".
func TestResourcesPerNodepoolMixedPoolSumsBothKinds(t *testing.T) {
	runPromtoolRulesTest(t, promtoolCase{
		Interval: "1m",
		Inputs: []promtoolInput{
			nodepoolSeries("hybrid"),
			capacitySeries("hybrid", "cpu", "8"),
			capacitySeries("hybrid", "nvidia_com_gpu", "4"),
			gpuCountSeries("hybrid", "4"),
			nodepoolSeries("dra"),
			capacitySeries("dra", "cpu", "8"),
			gpuCountSeries("dra", "2"),
		},
		Tests: []promtoolExprTest{
			gpuInPool(promtoolSample{Value: 6}),
			{
				Expr:     `sum(resources_per_nodepool{nodepool="np", resource="cpu"})`,
				EvalTime: "2m",
				Samples:  []promtoolSample{{Value: 16}},
			},
		},
	})
}

func TestResourcesPerNodepoolCPUOnlyNodeHasNoGpuSeries(t *testing.T) {
	runPromtoolRulesTest(t, promtoolCase{
		Interval: "1m",
		Inputs: []promtoolInput{
			nodepoolSeries("cpu"),
			capacitySeries("cpu", "cpu", "8"),
			gpuCountSeries("cpu", "0"),
		},
		Tests: []promtoolExprTest{gpuInPool()},
	})
}
