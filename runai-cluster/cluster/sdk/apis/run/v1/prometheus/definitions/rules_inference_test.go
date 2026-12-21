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

// Bucket bounds of the two Knative request histograms.
var knativeLatencyBoundsSeconds = []string{"0.005", "0.01", "0.025", "0.05", "0.075", "0.1", "0.25", "0.5", "0.75", "1", "2.5", "5", "7.5", "10", "+Inf"}
var legacyLatencyBoundsMilliseconds = []string{"5", "10", "20", "40", "60", "80", "100", "150", "200", "250", "300", "350", "400", "450", "500", "600", "700", "800", "900", "1000", "2000", "5000", "10000", "20000", "50000", "100000", "+Inf"}

// The bounds both histograms share, in milliseconds; the only ones the rule keeps.
var commonLatencyBoundsMilliseconds = []string{"5", "10", "100", "250", "500", "1000", "5000", "10000", "+Inf"}

func inferenceLatencyBucketPodInfo() Input {
	return Input{
		Series: `runai_pod_info_enriched{pod_namespace="runai-project",pod_name="inference-pod",pod_uuid="pod-uuid",workload_id="workload-id"}`,
		Values: "1x6",
	}
}

func knativeTargetInfo() Input {
	return Input{
		Series: `target_info{instance="pod-instance",k8s_namespace_name="runai-project",k8s_pod_name="inference-pod",kn_revision_name="inference-revision"}`,
		Values: "1x6",
	}
}

// workloadLatencyPercentiles runs the control plane's per-workload query (configmap key
// runai_inference_latency_bucket_percentile_per_workload) for p50, p95 and p99.
func workloadLatencyPercentiles(workloadID string, p50, p95, p99 float64) []Test {
	var tests []Test
	for _, q := range []struct {
		quantile string
		want     float64
	}{{"0.50", p50}, {"0.95", p95}, {"0.99", p99}} {
		tests = append(tests, Test{
			Expr:     fmt.Sprintf(`round(histogram_quantile(%s, sum by (le, workload_id) (sum_over_time(runai_inference_latency_bucket_rate_per_pod{workload_id="%s"}[5m]))), 0.001)`, q.quantile, workloadID),
			EvalTime: "5m",
			Samples:  []Sample{{Labels: fmt.Sprintf(`{workload_id="%s"}`, workloadID), Value: q.want}},
		})
	}
	return tests
}

func TestInferenceLatencyBucketConvertsKnativeSecondsToMilliseconds(t *testing.T) {
	inputs := []Input{knativeTargetInfo(), inferenceLatencyBucketPodInfo()}
	for _, le := range knativeLatencyBoundsSeconds {
		inputs = append(inputs,
			Input{
				Series: fmt.Sprintf(`kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="200",le="%s"}`, le),
				Values: "0+60x5",
			},
			Input{
				Series: fmt.Sprintf(`kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="500",le="%s"}`, le),
				Values: "0+30x5",
			},
		)
	}
	var tests []Test
	for _, le := range commonLatencyBoundsMilliseconds {
		// Status codes are rated and summed into one series per bucket, with le in milliseconds:
		// 1 rps (200) + 0.5 rps (500) = 1.5 rps.
		tests = append(tests, Test{
			Expr:     fmt.Sprintf(`runai_inference_latency_bucket_rate_per_pod{pod_uuid="pod-uuid",le="%s"}`, le),
			EvalTime: "3m",
			Samples: []Sample{{
				Labels: fmt.Sprintf(`runai_inference_latency_bucket_rate_per_pod{le="%s",pod_name="inference-pod",pod_namespace="runai-project",pod_uuid="pod-uuid",workload_id="workload-id"}`, le),
				Value:  1.5,
			}},
		})
	}
	tests = append(tests,
		Test{
			Expr:     `count(runai_inference_latency_bucket_rate_per_pod{pod_uuid="pod-uuid"})`,
			EvalTime: "3m",
			Samples:  []Sample{{Value: float64(len(commonLatencyBoundsMilliseconds))}},
		},
		// Bounds that only the Knative 1.19+ histogram has are dropped.
		Test{
			Expr:     `runai_inference_latency_bucket_rate_per_pod{pod_uuid="pod-uuid",le=~"25|50|75|750|2500|7500"}`,
			EvalTime: "3m",
		},
	)

	newTester(t).Test(TestCase{Interval: "1m", Inputs: inputs, Tests: tests})
}

func TestInferenceLatencyBucketMatchesWholeSecondBoundsWrittenWithDecimal(t *testing.T) {
	inputs := []Input{knativeTargetInfo(), inferenceLatencyBucketPodInfo()}
	// Prometheus 3 writes whole-number bounds as "1.0"; those are kept, uncommon bounds are not.
	for _, le := range []string{"1.0", "10.0", "+Inf", "0.0005", "2.5", "12.25"} {
		inputs = append(inputs, Input{
			Series: fmt.Sprintf(`kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="200",le="%s"}`, le),
			Values: "0+60x5",
		})
	}

	newTester(t).Test(TestCase{
		Interval: "1m",
		Inputs:   inputs,
		Tests: []Test{
			{Expr: `count(runai_inference_latency_bucket_rate_per_pod{pod_uuid="pod-uuid",le="1000"})`, EvalTime: "3m", Samples: []Sample{{Value: 1}}},
			{Expr: `count(runai_inference_latency_bucket_rate_per_pod{pod_uuid="pod-uuid",le="10000"})`, EvalTime: "3m", Samples: []Sample{{Value: 1}}},
			{Expr: `count(runai_inference_latency_bucket_rate_per_pod{pod_uuid="pod-uuid"})`, EvalTime: "3m", Samples: []Sample{{Value: 3}}},
		},
	})
}

func TestInferenceLatencyBucketFallsBackToLegacyKnativeSeries(t *testing.T) {
	inputs := []Input{inferenceLatencyBucketPodInfo()}
	for _, le := range []string{"5", "10.0", "100", "150", "100000", "+Inf"} {
		inputs = append(inputs,
			Input{
				Series: fmt.Sprintf(`revision_app_request_latencies_bucket{namespace_name="runai-project",pod_name="inference-pod",response_code="200",response_code_class="2xx",le="%s"}`, le),
				Values: "0+60x5",
			},
			Input{
				Series: fmt.Sprintf(`revision_app_request_latencies_bucket{namespace_name="runai-project",pod_name="inference-pod",response_code="503",response_code_class="5xx",le="%s"}`, le),
				Values: "0+30x5",
			},
		)
	}

	newTester(t).Test(TestCase{
		Interval: "1m",
		Inputs:   inputs,
		Tests: []Test{
			{
				// Legacy buckets are already in milliseconds and keep their le.
				Expr:     `runai_inference_latency_bucket_rate_per_pod{pod_uuid="pod-uuid",le="100"}`,
				EvalTime: "3m",
				Samples: []Sample{{
					Labels: `runai_inference_latency_bucket_rate_per_pod{le="100",pod_name="inference-pod",pod_namespace="runai-project",pod_uuid="pod-uuid",workload_id="workload-id"}`,
					Value:  1.5,
				}},
			},
			{
				// "10.0" is written as "10", like the converted Knative bound.
				Expr:     `count(runai_inference_latency_bucket_rate_per_pod{pod_uuid="pod-uuid",le="10"})`,
				EvalTime: "3m",
				Samples:  []Sample{{Value: 1}},
			},
			{
				// 150 and 100000 are legacy-only bounds and are dropped.
				Expr:     `count(runai_inference_latency_bucket_rate_per_pod{pod_uuid="pod-uuid"})`,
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
				Values: "0+60x5",
			},
			{
				Series: `kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="200",le="+Inf"}`,
				Values: "0+60x5",
			},
			{
				Series: `revision_app_request_latencies_bucket{namespace_name="runai-project",pod_name="inference-pod",response_code="200",le="5"}`,
				Values: "0+30x5",
			},
			{
				Series: `revision_app_request_latencies_bucket{namespace_name="runai-project",pod_name="inference-pod",response_code="200",le="+Inf"}`,
				Values: "0+30x5",
			},
		},
		Tests: []Test{
			{
				Expr:     `count(runai_inference_latency_bucket_rate_per_pod{pod_uuid="pod-uuid"})`,
				EvalTime: "3m",
				Samples:  []Sample{{Value: 2}},
			},
			{
				Expr:     `runai_inference_latency_bucket_rate_per_pod{pod_uuid="pod-uuid",le="100"}`,
				EvalTime: "3m",
				Samples: []Sample{{
					Labels: `runai_inference_latency_bucket_rate_per_pod{le="100",pod_name="inference-pod",pod_namespace="runai-project",pod_uuid="pod-uuid",workload_id="workload-id"}`,
					Value:  1,
				}},
			},
		},
	})
}

// Both sources describe the same requests here (half at most 100 ms, all at most 250 ms), so the
// control plane's query must give the same percentiles in milliseconds.
func TestInferenceLatencyBucketPercentilesMatchAcrossSources(t *testing.T) {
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
		TestCase{Interval: "1m", Inputs: knative, Tests: workloadLatencyPercentiles("workload-id", 100, 235, 247)},
		TestCase{Interval: "1m", Inputs: legacy, Tests: workloadLatencyPercentiles("workload-id", 100, 235, 247)},
	)
}

// latencyPod describes the inputs of one pod in workload "workload" that serves 60 requests a
// minute, each taking 1.1 s, reported by the Knative 1.19+ histogram or the legacy one.
func latencyPod(name string, knative bool) []Input {
	inputs := []Input{{
		Series: fmt.Sprintf(`runai_pod_info_enriched{pod_namespace="project",pod_name="%s",pod_uuid="uuid-%s",workload_id="workload"}`, name, name),
		Values: "1x6",
	}}
	if knative {
		inputs = append(inputs, Input{
			Series: fmt.Sprintf(`target_info{instance="%s-instance",k8s_namespace_name="project",k8s_pod_name="%s"}`, name, name),
			Values: "1x6",
		})
		for _, le := range knativeLatencyBoundsSeconds {
			values := "0x5"
			if le == "+Inf" || le == "2.5" || le == "5" || le == "7.5" || le == "10" {
				values = "0+60x5"
			}
			inputs = append(inputs, Input{
				Series: fmt.Sprintf(`kn_serving_invocation_duration_seconds_bucket{instance="%s-instance",http_response_status_code="200",le="%s"}`, name, le),
				Values: values,
			})
		}
		return inputs
	}
	for _, le := range legacyLatencyBoundsMilliseconds {
		values := "0x5"
		if le == "+Inf" || le == "2000" || le == "5000" || le == "10000" || le == "20000" || le == "50000" || le == "100000" {
			values = "0+60x5"
		}
		inputs = append(inputs, Input{
			Series: fmt.Sprintf(`revision_app_request_latencies_bucket{namespace_name="project",pod_name="%s",response_code="200",le="%s"}`, name, le),
			Values: values,
		})
	}
	return inputs
}

func TestInferenceLatencyBucketPercentilesWithMixedKnativeSources(t *testing.T) {
	// Every request takes 1.1 s and falls in the shared (1000, 5000] ms bucket, so p50 = 3000,
	// p95 = 4800 and p99 = 4960 whichever histogram each pod reports.
	percentiles := workloadLatencyPercentiles("workload", 3000, 4800, 4960)

	// During a Knative upgrade one workload can have pods reporting either histogram. The summed
	// workload histogram must still be cumulative: 0 up to 1000 ms and 120 rps from 5000 ms on.
	mixed := append([]Test{}, percentiles...)
	for _, le := range commonLatencyBoundsMilliseconds {
		want := 2.0
		if le == "5" || le == "10" || le == "100" || le == "250" || le == "500" || le == "1000" {
			want = 0
		}
		mixed = append(mixed, Test{
			Expr:     fmt.Sprintf(`sum by (le) (runai_inference_latency_bucket_rate_per_pod{workload_id="workload",le="%s"})`, le),
			EvalTime: "3m",
			Samples:  []Sample{{Labels: fmt.Sprintf(`{le="%s"}`, le), Value: want}},
		})
	}
	mixed = append(mixed, Test{
		Expr:     `count(count by (le) (runai_inference_latency_bucket_rate_per_pod{workload_id="workload"}))`,
		EvalTime: "3m",
		Samples:  []Sample{{Value: float64(len(commonLatencyBoundsMilliseconds))}},
	})

	newTester(t).Test(
		TestCase{Interval: "1m", Inputs: append(latencyPod("pod-1", true), latencyPod("pod-2", true)...), Tests: percentiles},
		TestCase{Interval: "1m", Inputs: append(latencyPod("pod-1", false), latencyPod("pod-2", false)...), Tests: percentiles},
		TestCase{Interval: "1m", Inputs: append(latencyPod("pod-1", true), latencyPod("pod-2", false)...), Tests: mixed},
	)
}

func TestInferenceLatencyBucketHandlesStatusCounterResetBeforeAggregation(t *testing.T) {
	// Each minute: 60 OK requests within 100 ms and 30 failed requests within (100, 250] ms, so
	// p50 = 75, p95 = 227.5 and p99 = 245.5.
	percentiles := workloadLatencyPercentiles("workload-id", 75, 227.5, 245.5)
	// Every counter starts above zero, so rate() extrapolates all of them alike.
	inputs := func(failedValues string) []Input {
		return []Input{
			knativeTargetInfo(),
			inferenceLatencyBucketPodInfo(),
			{Series: `kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="200",le="0.1"}`, Values: "1200+60x5"},
			{Series: `kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="200",le="0.25"}`, Values: "1200+60x5"},
			{Series: `kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="200",le="+Inf"}`, Values: "1200+60x5"},
			{Series: `kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="500",le="0.1"}`, Values: "0x5"},
			{Series: `kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="500",le="0.25"}`, Values: failedValues},
			{Series: `kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="500",le="+Inf"}`, Values: failedValues},
		}
	}

	newTester(t).Test(
		TestCase{Interval: "1m", Inputs: inputs("600+30x5"), Tests: percentiles},
		// The 500 counters restart between 2m and 3m while the 200 counters keep counting.
		TestCase{Interval: "1m", Inputs: inputs("600 630 660 30 60 90"), Tests: percentiles},
	)
}

func TestInferenceLatencyBucketCountsEveryNodePool(t *testing.T) {
	newTester(t).Test(TestCase{
		Interval: "1m",
		Inputs: []Input{
			// One workload with replicas in two node pools. runai_pod_info_enriched_nodepool_unique
			// keeps one node pool per workload, so the bucket rule must join runai_pod_info_enriched.
			{Series: `revision_app_request_latencies_bucket{namespace_name="project",pod_name="pod-1",response_code="200",le="100"}`, Values: "0+60x3"},
			{Series: `revision_app_request_latencies_bucket{namespace_name="project",pod_name="pod-2",response_code="200",le="100"}`, Values: "0+30x3"},
			{Series: `runai_pod_info_enriched{pod_name="pod-1",pod_namespace="project",pod_uuid="uuid-1",workload_id="workload",nodepool="pool-a"}`, Values: "1x4"},
			{Series: `runai_pod_info_enriched{pod_name="pod-2",pod_namespace="project",pod_uuid="uuid-2",workload_id="workload",nodepool="pool-b"}`, Values: "1x4"},
		},
		Tests: []Test{
			{Expr: `count(runai_pod_info_enriched_nodepool_unique{workload_id="workload"})`, EvalTime: "3m", Samples: []Sample{{Value: 1}}},
			{Expr: `count(runai_inference_latency_bucket_rate_per_pod{workload_id="workload"})`, EvalTime: "3m", Samples: []Sample{{Value: 2}}},
			{Expr: `sum(runai_inference_latency_bucket_rate_per_pod{workload_id="workload",le="100"})`, EvalTime: "3m", Samples: []Sample{{Value: 1.5}}},
		},
	})
}
