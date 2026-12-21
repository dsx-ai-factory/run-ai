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

func TestInferenceThroughputAggregatesHTTPStatusCodes(t *testing.T) {
	newTester(t).Test(inferenceMetricsWithMultipleHTTPStatusCodesTestCase(
		Test{
			Expr:     `sum(runai_inference_throughput_per_pod{pod_uuid="pod-uuid"})`,
			EvalTime: "3m",
			Samples:  []Sample{{Value: 1.5}},
		},
		Test{
			Expr:     `count(runai_inference_throughput_per_pod{pod_uuid="pod-uuid"})`,
			EvalTime: "3m",
			Samples:  []Sample{{Value: 1}},
		},
	))
}

func TestInferenceLatencyIsWeightedAcrossHTTPStatusCodes(t *testing.T) {
	newTester(t).Test(inferenceMetricsWithMultipleHTTPStatusCodesTestCase(
		Test{
			Expr:     `sum(runai_inference_latency_per_pod{pod_uuid="pod-uuid"})`,
			EvalTime: "3m",
			Samples:  []Sample{{Value: 1000}},
		},
	))
}

func TestInferenceMetricsHandleStatusCounterResetBeforeAggregation(t *testing.T) {
	newTester(t).Test(TestCase{
		Interval: "1m",
		Inputs: []Input{
			{
				Series: `target_info{instance="pod-instance",k8s_namespace_name="runai-project",k8s_pod_name="inference-pod",kn_revision_name="inference-revision"}`,
				Values: "1x4",
			},
			{
				Series: `kn_serving_invocation_duration_seconds_count{instance="pod-instance",http_response_status_code="200"}`,
				Values: "0 60 0 60",
			},
			{
				Series: `kn_serving_invocation_duration_seconds_count{instance="pod-instance",http_response_status_code="500"}`,
				Values: "0 30 60 90",
			},
			{
				Series: `kn_serving_invocation_duration_seconds_sum{instance="pod-instance",http_response_status_code="200"}`,
				Values: "0 30 0 30",
			},
			{
				Series: `kn_serving_invocation_duration_seconds_sum{instance="pod-instance",http_response_status_code="500"}`,
				Values: "0 60 120 180",
			},
			{
				Series: `runai_pod_info_enriched_nodepool_unique{pod_namespace="runai-project",pod_name="inference-pod",pod_uuid="pod-uuid",workload_id="workload-id"}`,
				Values: "1x4",
			},
		},
		Tests: []Test{
			{
				Expr:     `sum(runai_inference_throughput_per_pod{pod_uuid="pod-uuid"})`,
				EvalTime: "2m",
				Samples:  []Sample{{Value: 0.5}},
			},
			{
				Expr:     `sum(runai_inference_latency_per_pod{pod_uuid="pod-uuid"})`,
				EvalTime: "2m",
				Samples:  []Sample{{Value: 2000}},
			},
		},
	})
}

func TestInferenceMetricsFallBackToLegacyKnativeSeries(t *testing.T) {
	newTester(t).Test(TestCase{
		Interval: "1m",
		Inputs: []Input{
			{
				Series: `revision_app_request_count{namespace_name="runai-project",pod_name="inference-pod"}`,
				Values: "0 60 120 180",
			},
			{
				Series: `revision_app_request_latencies_count{namespace_name="runai-project",pod_name="inference-pod"}`,
				Values: "0 60 120 180",
			},
			{
				Series: `revision_app_request_latencies_sum{namespace_name="runai-project",pod_name="inference-pod"}`,
				Values: "0 90000 180000 270000",
			},
			{
				Series: `runai_pod_info_enriched_nodepool_unique{pod_namespace="runai-project",pod_name="inference-pod",pod_uuid="pod-uuid",workload_id="workload-id"}`,
				Values: "1x4",
			},
		},
		Tests: []Test{
			{
				Expr:     `sum(runai_inference_throughput_per_pod{pod_uuid="pod-uuid"})`,
				EvalTime: "3m",
				Samples:  []Sample{{Value: 1}},
			},
			{
				Expr:     `sum(runai_inference_latency_per_pod{pod_uuid="pod-uuid"})`,
				EvalTime: "3m",
				Samples:  []Sample{{Value: 1500}},
			},
		},
	})
}

func inferenceMetricsWithMultipleHTTPStatusCodesTestCase(tests ...Test) TestCase {
	return TestCase{
		Interval: "1m",
		Inputs: []Input{
			{
				Series: `target_info{instance="pod-instance",k8s_namespace_name="runai-project",k8s_pod_name="inference-pod",kn_revision_name="inference-revision"}`,
				Values: "1x5",
			},
			{
				Series: `kn_serving_invocation_duration_seconds_count{instance="pod-instance",http_response_status_code="200"}`,
				Values: "0 60 120 180 240",
			},
			{
				Series: `kn_serving_invocation_duration_seconds_count{instance="pod-instance",http_response_status_code="500"}`,
				Values: "0 30 60 90 120",
			},
			{
				Series: `kn_serving_invocation_duration_seconds_sum{instance="pod-instance",http_response_status_code="200"}`,
				Values: "0 30 60 90 120",
			},
			{
				Series: `kn_serving_invocation_duration_seconds_sum{instance="pod-instance",http_response_status_code="500"}`,
				Values: "0 60 120 180 240",
			},
			{
				Series: `runai_pod_info_enriched_nodepool_unique{pod_namespace="runai-project",pod_name="inference-pod",pod_uuid="pod-uuid",workload_id="workload-id"}`,
				Values: "1x5",
			},
		},
		Tests: tests,
	}
}

var knativeLatencyBoundsSeconds = []string{"0.005", "0.01", "0.025", "0.05", "0.075", "0.1", "0.25", "0.5", "0.75", "1", "2.5", "5", "7.5", "10", "+Inf"}
var knativeLatencyBoundsMilliseconds = []string{"5", "10", "25", "50", "75", "100", "250", "500", "750", "1000", "2500", "5000", "7500", "10000", "+Inf"}

func inferenceLatencyBucketPodInfo() Input {
	return Input{
		Series: `runai_pod_info_enriched{pod_namespace="runai-project",pod_name="inference-pod",pod_uuid="pod-uuid",workload_id="workload-id"}`,
		Values: "1x5",
	}
}

func knativeTargetInfo() Input {
	return Input{
		Series: `target_info{instance="pod-instance",k8s_namespace_name="runai-project",k8s_pod_name="inference-pod",kn_revision_name="inference-revision"}`,
		Values: "1x5",
	}
}

func TestInferenceLatencyBucketConvertsKnativeSecondsToMilliseconds(t *testing.T) {
	inputs := []Input{knativeTargetInfo(), inferenceLatencyBucketPodInfo()}
	var tests []Test
	for i, le := range knativeLatencyBoundsSeconds {
		inputs = append(inputs,
			Input{
				Series: fmt.Sprintf(`kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="200",le="%s"}`, le),
				Values: "0 10 20 30 40 50",
			},
			Input{
				Series: fmt.Sprintf(`kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="500",le="%s"}`, le),
				Values: "0 1 2 3 4 5",
			},
		)
		// Status codes are summed into one series per bucket, with le in milliseconds.
		tests = append(tests, Test{
			Expr:     fmt.Sprintf(`runai_inference_latency_bucket_per_pod{pod_uuid="pod-uuid",le="%s"}`, knativeLatencyBoundsMilliseconds[i]),
			EvalTime: "3m",
			Samples: []Sample{{
				Labels: fmt.Sprintf(`runai_inference_latency_bucket_per_pod{le="%s",pod_name="inference-pod",pod_namespace="runai-project",pod_uuid="pod-uuid",workload_id="workload-id"}`, knativeLatencyBoundsMilliseconds[i]),
				Value:  33,
			}},
		})
	}
	tests = append(tests, Test{
		Expr:     `count(runai_inference_latency_bucket_per_pod{pod_uuid="pod-uuid"})`,
		EvalTime: "3m",
		Samples:  []Sample{{Value: float64(len(knativeLatencyBoundsSeconds))}},
	})

	newTester(t).Test(TestCase{Interval: "1m", Inputs: inputs, Tests: tests})
}

func TestInferenceLatencyBucketRewritesUncommonSecondBounds(t *testing.T) {
	inputs := []Input{knativeTargetInfo(), inferenceLatencyBucketPodInfo()}
	var tests []Test
	for _, bound := range []struct{ seconds, milliseconds string }{
		{seconds: "0.0005", milliseconds: "0.5"},
		{seconds: "1.0", milliseconds: "1000"},
		{seconds: "12.25", milliseconds: "12250"},
		{seconds: "0", milliseconds: "0"},
	} {
		inputs = append(inputs, Input{
			Series: fmt.Sprintf(`kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="200",le="%s"}`, bound.seconds),
			Values: "1x5",
		})
		tests = append(tests, Test{
			Expr:     fmt.Sprintf(`count(runai_inference_latency_bucket_per_pod{pod_uuid="pod-uuid",le="%s"})`, bound.milliseconds),
			EvalTime: "1m",
			Samples:  []Sample{{Value: 1}},
		})
	}

	newTester(t).Test(TestCase{Interval: "1m", Inputs: inputs, Tests: tests})
}

func TestInferenceLatencyBucketFallsBackToLegacyKnativeSeries(t *testing.T) {
	inputs := []Input{inferenceLatencyBucketPodInfo()}
	for _, le := range []string{"5", "100", "100000", "+Inf"} {
		inputs = append(inputs,
			Input{
				Series: fmt.Sprintf(`revision_app_request_latencies_bucket{namespace_name="runai-project",pod_name="inference-pod",response_code="200",response_code_class="2xx",le="%s"}`, le),
				Values: "0 10 20 30",
			},
			Input{
				Series: fmt.Sprintf(`revision_app_request_latencies_bucket{namespace_name="runai-project",pod_name="inference-pod",response_code="503",response_code_class="5xx",le="%s"}`, le),
				Values: "0 1 2 3",
			},
		)
	}

	newTester(t).Test(TestCase{
		Interval: "1m",
		Inputs:   inputs,
		Tests: []Test{
			{
				// Legacy buckets are already in milliseconds and keep their le.
				Expr:     `runai_inference_latency_bucket_per_pod{pod_uuid="pod-uuid",le="100"}`,
				EvalTime: "3m",
				Samples: []Sample{{
					Labels: `runai_inference_latency_bucket_per_pod{le="100",pod_name="inference-pod",pod_namespace="runai-project",pod_uuid="pod-uuid",workload_id="workload-id"}`,
					Value:  33,
				}},
			},
			{
				Expr:     `count(runai_inference_latency_bucket_per_pod{pod_uuid="pod-uuid"})`,
				EvalTime: "3m",
				Samples:  []Sample{{Value: 4}},
			},
		},
	})
}

func TestInferenceLatencyBucketPrefersKnativeSecondsOverLegacySeries(t *testing.T) {
	newTester(t).Test(TestCase{
		Interval: "1m",
		Inputs: []Input{
			knativeTargetInfo(),
			inferenceLatencyBucketPodInfo(),
			{
				Series: `kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="200",le="0.1"}`,
				Values: "0 10 20 30",
			},
			{
				Series: `kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="200",le="+Inf"}`,
				Values: "0 10 20 30",
			},
			{
				Series: `revision_app_request_latencies_bucket{namespace_name="runai-project",pod_name="inference-pod",response_code="200",le="5"}`,
				Values: "0 7 14 21",
			},
			{
				Series: `revision_app_request_latencies_bucket{namespace_name="runai-project",pod_name="inference-pod",response_code="200",le="+Inf"}`,
				Values: "0 7 14 21",
			},
		},
		Tests: []Test{
			{
				Expr:     `count(runai_inference_latency_bucket_per_pod{pod_uuid="pod-uuid"})`,
				EvalTime: "3m",
				Samples:  []Sample{{Value: 2}},
			},
			{
				Expr:     `runai_inference_latency_bucket_per_pod{pod_uuid="pod-uuid",le="100"}`,
				EvalTime: "3m",
				Samples: []Sample{{
					Labels: `runai_inference_latency_bucket_per_pod{le="100",pod_name="inference-pod",pod_namespace="runai-project",pod_uuid="pod-uuid",workload_id="workload-id"}`,
					Value:  30,
				}},
			},
		},
	})
}

// The control plane runs histogram_quantile over increase(...[5m]) of the recorded series. Both
// sources describe the same requests here (half at most 100 ms, all at most 250 ms), so they must
// give the same percentiles in milliseconds.
func TestInferenceLatencyBucketPercentilesMatchAcrossSources(t *testing.T) {
	percentiles := func() []Test {
		var tests []Test
		for _, q := range []struct {
			quantile string
			want     float64
		}{{"0.50", 100}, {"0.95", 235}, {"0.99", 247}} {
			tests = append(tests, Test{
				Expr:     fmt.Sprintf(`round(histogram_quantile(%s, sum by (le, workload_id) (increase(runai_inference_latency_bucket_per_pod{workload_id="workload-id"}[5m]))), 0.001)`, q.quantile),
				EvalTime: "5m",
				Samples:  []Sample{{Labels: `{workload_id="workload-id"}`, Value: q.want}},
			})
		}
		return tests
	}

	knative := []Input{knativeTargetInfo(), inferenceLatencyBucketPodInfo()}
	legacy := []Input{inferenceLatencyBucketPodInfo()}
	for _, bucket := range []struct{ seconds, milliseconds, values string }{
		{seconds: "0.1", milliseconds: "100", values: "0+10x5"},
		{seconds: "0.25", milliseconds: "250", values: "0+20x5"},
		{seconds: "+Inf", milliseconds: "+Inf", values: "0+20x5"},
	} {
		knative = append(knative, Input{
			Series: fmt.Sprintf(`kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="200",le="%s"}`, bucket.seconds),
			Values: bucket.values,
		})
		legacy = append(legacy, Input{
			Series: fmt.Sprintf(`revision_app_request_latencies_bucket{namespace_name="runai-project",pod_name="inference-pod",response_code="200",le="%s"}`, bucket.milliseconds),
			Values: bucket.values,
		})
	}

	newTester(t).Test(
		TestCase{Interval: "1m", Inputs: knative, Tests: percentiles()},
		TestCase{Interval: "1m", Inputs: legacy, Tests: percentiles()},
	)
}

func TestInferenceLatencyBucketCountsEveryNodePool(t *testing.T) {
	newTester(t).Test(TestCase{
		Interval: "1m",
		Inputs: []Input{
			// One workload with replicas in two node pools. runai_pod_info_enriched_nodepool_unique
			// keeps one node pool per workload, so the bucket rule must join runai_pod_info_enriched.
			{Series: `revision_app_request_latencies_bucket{namespace_name="project",pod_name="pod-1",response_code="200",le="100"}`, Values: "0 10 20 30"},
			{Series: `revision_app_request_latencies_bucket{namespace_name="project",pod_name="pod-2",response_code="200",le="100"}`, Values: "0 1 2 3"},
			{Series: `runai_pod_info_enriched{pod_name="pod-1",pod_namespace="project",pod_uuid="uuid-1",workload_id="workload",nodepool="pool-a"}`, Values: "1x4"},
			{Series: `runai_pod_info_enriched{pod_name="pod-2",pod_namespace="project",pod_uuid="uuid-2",workload_id="workload",nodepool="pool-b"}`, Values: "1x4"},
		},
		Tests: []Test{
			{Expr: `count(runai_pod_info_enriched_nodepool_unique{workload_id="workload"})`, EvalTime: "3m", Samples: []Sample{{Value: 1}}},
			{Expr: `count(runai_inference_latency_bucket_per_pod{workload_id="workload"})`, EvalTime: "3m", Samples: []Sample{{Value: 2}}},
			{Expr: `sum(runai_inference_latency_bucket_per_pod{workload_id="workload",le="100"})`, EvalTime: "3m", Samples: []Sample{{Value: 33}}},
		},
	})
}
