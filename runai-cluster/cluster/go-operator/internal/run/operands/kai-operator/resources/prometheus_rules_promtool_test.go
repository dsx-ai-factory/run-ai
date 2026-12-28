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

// dcgmGpuSeries is one NVIDIA GPU as DCGM exporter reports it.
func dcgmGpuSeries(node, uuid string) promtoolInput {
	return promtoolInput{
		Series: `runai_dcgm_gpu_total_mebibytes{node="` + node + `", nodepool="np", UUID="` + uuid + `"}`,
		Values: "40000x3",
	}
}

func amdGpuSeries(node, uuid string) promtoolInput {
	return promtoolInput{
		Series: `runai_amd_gpu_memory_total_mebibytes{node="` + node + `", nodepool="np", UUID="` + uuid + `"}`,
		Values: "65536x3",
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
			dcgmGpuSeries("dra", "GPU-a"),
			dcgmGpuSeries("dra", "GPU-b"),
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
			dcgmGpuSeries("hybrid", "GPU-a"),
			dcgmGpuSeries("hybrid", "GPU-b"),
			dcgmGpuSeries("hybrid", "GPU-c"),
			dcgmGpuSeries("hybrid", "GPU-d"),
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
			dcgmGpuSeries("hybrid", "GPU-a"),
			dcgmGpuSeries("hybrid", "GPU-b"),
			dcgmGpuSeries("hybrid", "GPU-c"),
			dcgmGpuSeries("hybrid", "GPU-d"),
			nodepoolSeries("dra"),
			capacitySeries("dra", "cpu", "8"),
			dcgmGpuSeries("dra", "GPU-e"),
			dcgmGpuSeries("dra", "GPU-f"),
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
		},
		Tests: []promtoolExprTest{gpuInPool()},
	})
}

// AMD nodes advertise amd.com/gpu, so they never have the nvidia_com_gpu capacity
// series; the fallback must not relabel their GPUs as NVIDIA.
func TestResourcesPerNodepoolAMDNodeHasNoNvidiaSeries(t *testing.T) {
	runPromtoolRulesTest(t, promtoolCase{
		Interval: "1m",
		Inputs: []promtoolInput{
			nodepoolSeries("amd"),
			capacitySeries("amd", "amd_com_gpu", "2"),
			amdGpuSeries("amd", "GPU-x"),
			amdGpuSeries("amd", "GPU-y"),
		},
		Tests: []promtoolExprTest{gpuInPool()},
	})
}
