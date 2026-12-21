//go:build prometheus_rules
// +build prometheus_rules

/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package definitions

import (
	"fmt"
	"testing"
)

func TestNIMMetricsSupportLegacyAndVLLMNames(t *testing.T) {
	for _, tc := range []struct {
		name   string
		legacy bool
		vllm   bool
	}{
		{name: "legacy", legacy: true},
		{name: "vllm", vllm: true},
		{name: "both prefer legacy despite different backend labels", legacy: true, vllm: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inputs := []Input{
				{Series: `runai_pod_info_enriched_nodepool_unique{pod_name="pod-1",pod_namespace="project",pod_uuid="uuid-1",workload_id="workload"}`, Values: "1x3"},
			}
			metrics := []struct {
				name  string
				value float64
			}{
				{name: "num_requests_running", value: 2},
				{name: "num_requests_waiting", value: 3},
				{name: "request_success_total", value: 22},
				{name: "request_failure_total", value: 4},
				{name: "gpu_cache_usage_perc", value: 0.25},
				{name: "time_to_first_token_seconds_bucket", value: 10},
				{name: "time_to_first_token_seconds_sum", value: 5},
				{name: "time_to_first_token_seconds_count", value: 10},
				{name: "e2e_request_latency_seconds_bucket", value: 10},
				{name: "e2e_request_latency_seconds_sum", value: 20},
				{name: "e2e_request_latency_seconds_count", value: 10},
			}
			var tests []Test
			for _, metric := range metrics {
				labels := `pod="pod-1",namespace="project"`
				if metric.name == "time_to_first_token_seconds_bucket" || metric.name == "e2e_request_latency_seconds_bucket" {
					labels += `,le="+Inf"`
				}
				if tc.legacy {
					inputs = append(inputs, Input{Series: fmt.Sprintf(`%s{%s}`, metric.name, labels), Values: fmt.Sprintf("%gx3", metric.value)})
				}
				if tc.vllm {
					name := metric.name
					if name == "gpu_cache_usage_perc" {
						name = "kv_cache_usage_perc"
					}
					if name == "request_success_total" {
						labels += `,finished_reason="stop"`
					}
					if name == "request_failure_total" {
						name = "request_success_total"
						labels += `,finished_reason="error"`
					}
					inputs = append(inputs, Input{Series: fmt.Sprintf(`vllm:%s{%s,engine="0",model_name="nim"}`, name, labels), Values: fmt.Sprintf("%gx3", metric.value)})
				}
				tests = append(tests, Test{Expr: fmt.Sprintf(`sum(runai_nim_%s_per_pod{pod_uuid="uuid-1"})`, metric.name), EvalTime: "2m", Samples: []Sample{{Value: metric.value}}})
			}
			tests = append(tests, Test{Expr: `sum(runai_nim_num_requests_running_per_workload{workload_id="workload"})`, EvalTime: "2m", Samples: []Sample{{Value: 2}}})
			newTester(t).Test(TestCase{Interval: "1m", Inputs: inputs, Tests: tests})
		})
	}
}

func TestNIMMetricsAggregateMixedBackendsAndEngines(t *testing.T) {
	newTester(t).Test(TestCase{
		Interval: "1m",
		Inputs: []Input{
			{Series: `num_requests_running{pod="legacy",namespace="project"}`, Values: "2x3"},
			{Series: `num_request_max{pod="legacy",namespace="project"}`, Values: "16x3"},
			{Series: `vllm:num_requests_running{pod="vllm",namespace="project",engine="0"}`, Values: "3x3"},
			{Series: `vllm:num_requests_running{pod="vllm",namespace="project",engine="1"}`, Values: "4x3"},
			{Series: `vllm:kv_cache_usage_perc{pod="vllm",namespace="project",engine="0"}`, Values: "0.25x3"},
			{Series: `vllm:kv_cache_usage_perc{pod="vllm",namespace="project",engine="1"}`, Values: "0.75x3"},
			{Series: `vllm:request_success_total{pod="vllm",namespace="project",finished_reason="stop"}`, Values: "22x3"},
			{Series: `vllm:request_success_total{pod="vllm",namespace="project",finished_reason="length"}`, Values: "8x3"},
			{Series: `vllm:request_success_total{pod="vllm",namespace="project",finished_reason="error"}`, Values: "4x3"},
			{Series: `vllm:request_success_total{pod="vllm",namespace="project",finished_reason="abort"}`, Values: "1x3"},
			{Series: `num_requests_running{pod="vllm",namespace="other-project"}`, Values: "100x3"},
			{Series: `runai_pod_info_enriched_nodepool_unique{pod_name="legacy",pod_namespace="project",pod_uuid="uuid-legacy",workload_id="workload"}`, Values: "1x3"},
			{Series: `runai_pod_info_enriched_nodepool_unique{pod_name="vllm",pod_namespace="project",pod_uuid="uuid-vllm",workload_id="workload"}`, Values: "1x3"},
		},
		Tests: []Test{
			{Expr: `sum(runai_nim_num_requests_running_per_workload{workload_id="workload"})`, EvalTime: "2m", Samples: []Sample{{Value: 9}}},
			{Expr: `sum(runai_nim_gpu_cache_usage_perc_per_pod{pod_uuid="uuid-vllm"})`, EvalTime: "2m", Samples: []Sample{{Value: 0.5}}},
			{Expr: `sum(runai_nim_request_success_total_per_workload{workload_id="workload"})`, EvalTime: "2m", Samples: []Sample{{Value: 30}}},
			{Expr: `sum(runai_nim_request_failure_total_per_workload{workload_id="workload"})`, EvalTime: "2m", Samples: []Sample{{Value: 5}}},
			{Expr: `sum(runai_nim_num_request_max_per_pod{pod_uuid="uuid-legacy"})`, EvalTime: "2m", Samples: []Sample{{Value: 16}}},
			{Expr: `runai_nim_num_request_max_per_pod{pod_uuid="uuid-vllm"}`, EvalTime: "2m"},
		},
	})
}

func TestNIMHistogramsPreferLegacyBucketsPerPod(t *testing.T) {
	for _, metric := range []string{"time_to_first_token_seconds", "e2e_request_latency_seconds"} {
		t.Run(metric, func(t *testing.T) {
			newTester(t).Test(TestCase{
				Interval: "1m",
				Inputs: []Input{
					{Series: fmt.Sprintf(`%s_bucket{pod="legacy",namespace="project",le="1"}`, metric), Values: "5x3"},
					{Series: fmt.Sprintf(`%s_bucket{pod="legacy",namespace="project",le="+Inf"}`, metric), Values: "10x3"},
					{Series: fmt.Sprintf(`vllm:%s_bucket{pod="legacy",namespace="project",le="0.5"}`, metric), Values: "20x3"},
					{Series: fmt.Sprintf(`vllm:%s_bucket{pod="legacy",namespace="project",le="+Inf"}`, metric), Values: "30x3"},
					{Series: fmt.Sprintf(`vllm:%s_bucket{pod="vllm",namespace="project",le="0.5"}`, metric), Values: "7x3"},
					{Series: fmt.Sprintf(`vllm:%s_bucket{pod="vllm",namespace="project",le="+Inf"}`, metric), Values: "8x3"},
					{Series: `runai_pod_info_enriched_nodepool_unique{pod_name="legacy",pod_namespace="project",pod_uuid="uuid-legacy"}`, Values: "1x3"},
					{Series: `runai_pod_info_enriched_nodepool_unique{pod_name="vllm",pod_namespace="project",pod_uuid="uuid-vllm"}`, Values: "1x3"},
				},
				Tests: []Test{
					{Expr: fmt.Sprintf(`count(runai_nim_%s_bucket_per_pod{pod_uuid="uuid-legacy"})`, metric), EvalTime: "2m", Samples: []Sample{{Value: 2}}},
					{Expr: fmt.Sprintf(`sum(runai_nim_%s_bucket_per_pod{pod_uuid="uuid-legacy",le="1"})`, metric), EvalTime: "2m", Samples: []Sample{{Value: 5}}},
					{Expr: fmt.Sprintf(`sum(runai_nim_%s_bucket_per_pod{pod_uuid="uuid-legacy",le="+Inf"})`, metric), EvalTime: "2m", Samples: []Sample{{Value: 10}}},
					{Expr: fmt.Sprintf(`sum(runai_nim_%s_bucket_per_pod{pod_uuid="uuid-legacy",le="0.5"})`, metric), EvalTime: "2m"},
					{Expr: fmt.Sprintf(`sum(runai_nim_%s_bucket_per_pod{pod_uuid="uuid-vllm",le="0.5"})`, metric), EvalTime: "2m", Samples: []Sample{{Value: 7}}},
					{Expr: fmt.Sprintf(`sum(runai_nim_%s_bucket_per_pod{pod_uuid="uuid-vllm",le="+Inf"})`, metric), EvalTime: "2m", Samples: []Sample{{Value: 8}}},
				},
			})
		})
	}
}
