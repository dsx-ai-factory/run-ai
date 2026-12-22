//go:build prometheus_rules
// +build prometheus_rules

/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package definitions

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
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
var knativeLatencyBoundsMilliseconds = []string{"5", "10", "25", "50", "75", "100", "250", "500", "750", "1000", "2500", "5000", "7500", "10000", "+Inf"}
var legacyLatencyBoundsMilliseconds = []string{"5", "10", "20", "40", "60", "80", "100", "150", "200", "250", "300", "350", "400", "450", "500", "600", "700", "800", "900", "1000", "2000", "5000", "10000", "20000", "50000", "100000", "+Inf"}

// The bounds both histograms share, in milliseconds.
var commonLatencyBoundsMilliseconds = []string{"5", "10", "100", "250", "500", "1000", "5000", "10000", "+Inf"}

// metricsServiceConfigMap is the control-plane chart file that holds the percentile queries.
const metricsServiceConfigMap = "../../../../../../../../control-plane/control-plane-chart/templates/metrics-service/configmap.yaml"

// controlPlaneQuery reads the 3.2.0 query of a metrics-service key, so the tests evaluate the exact
// text the control plane runs, with {FILTERS} replaced by filters. It also checks that the key's
// cross_version_query is the same query.
func controlPlaneQuery(t *testing.T, key, filters string) string {
	t.Helper()
	content, err := os.ReadFile(metricsServiceConfigMap)
	if err != nil {
		t.Fatalf("reading %s: %v", metricsServiceConfigMap, err)
	}
	lines := strings.Split(string(content), "\n")
	var crossVersion, query string
	for i, line := range lines {
		if strings.TrimSpace(line) != key+":" {
			continue
		}
		for _, next := range lines[i+1:] {
			trimmed := strings.TrimSpace(next)
			if v, ok := strings.CutPrefix(trimmed, "cross_version_query: "); ok {
				crossVersion = v
			}
			if v, ok := strings.CutPrefix(trimmed, "3.2.0: "); ok {
				query = v
				break
			}
		}
		break
	}
	if query == "" {
		t.Fatalf("no 3.2.0 query for %s in %s", key, metricsServiceConfigMap)
	}
	if crossVersion != query {
		t.Fatalf("%s: cross_version_query differs from the 3.2.0 query", key)
	}
	return strings.ReplaceAll(query, "{FILTERS}", "{"+filters+"}")
}

// workloadLatencyPercentiles evaluates the control plane's per-workload p50, p95 and p99 query.
func workloadLatencyPercentiles(t *testing.T, workloadID string, p50, p95, p99 float64) Test {
	query := controlPlaneQuery(t, "runai_inference_latency_bucket_percentile_per_workload", fmt.Sprintf(`workload_id="%s"`, workloadID))
	var samples []Sample
	for _, q := range []struct {
		label string
		want  float64
	}{{"50", p50}, {"95", p95}, {"99", p99}} {
		samples = append(samples, Sample{Labels: fmt.Sprintf(`{quantile_label="%s",workload_id="%s"}`, q.label, workloadID), Value: q.want})
	}
	return Test{Expr: fmt.Sprintf(`round(%s, 0.001)`, query), EvalTime: "5m", Samples: samples}
}

// podLatencyPercentiles evaluates the control plane's per-pod p50, p95 and p99 query.
func podLatencyPercentiles(t *testing.T, podUUID string, p50, p95, p99 float64) Test {
	query := controlPlaneQuery(t, "runai_inference_latency_bucket_percentile_per_pod", fmt.Sprintf(`pod_uuid="%s"`, podUUID))
	var samples []Sample
	for _, q := range []struct {
		label string
		want  float64
	}{{"50", p50}, {"95", p95}, {"99", p99}} {
		samples = append(samples, Sample{Labels: fmt.Sprintf(`{pod_uuid="%s",quantile_label="%s"}`, podUUID, q.label), Value: q.want})
	}
	return Test{Expr: fmt.Sprintf(`round(%s, 0.001)`, query), EvalTime: "5m", Samples: samples}
}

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
	for _, le := range knativeLatencyBoundsMilliseconds {
		// Each status keeps its cumulative count, with le in milliseconds: 180 (200) and 90 (500) at 3m.
		tests = append(tests, Test{
			Expr:     fmt.Sprintf(`runai_inference_latency_bucket_per_pod{pod_uuid="pod-uuid",le="%s"}`, le),
			EvalTime: "3m",
			Samples: []Sample{
				{
					Labels: fmt.Sprintf(`runai_inference_latency_bucket_per_pod{http_response_status_code="200",le="%s",pod_name="inference-pod",pod_namespace="runai-project",pod_uuid="pod-uuid",workload_id="workload-id"}`, le),
					Value:  180,
				},
				{
					Labels: fmt.Sprintf(`runai_inference_latency_bucket_per_pod{http_response_status_code="500",le="%s",pod_name="inference-pod",pod_namespace="runai-project",pod_uuid="pod-uuid",workload_id="workload-id"}`, le),
					Value:  90,
				},
			},
		})
	}
	tests = append(tests, Test{
		Expr:     `count(runai_inference_latency_bucket_per_pod{pod_uuid="pod-uuid"})`,
		EvalTime: "3m",
		Samples:  []Sample{{Value: float64(2 * len(knativeLatencyBoundsSeconds))}},
	})

	newTester(t).Test(TestCase{Interval: "1m", Inputs: inputs, Tests: tests})
}

func TestInferenceLatencyBucketRewritesUncommonSecondBounds(t *testing.T) {
	inputs := []Input{knativeTargetInfo(), inferenceLatencyBucketPodInfo()}
	var tests []Test
	for _, bound := range []struct{ seconds, milliseconds string }{
		// Prometheus 3 writes whole-number bounds as "1.0".
		{seconds: "1.0", milliseconds: "1000"},
		{seconds: "10.0", milliseconds: "10000"},
		{seconds: "0.0005", milliseconds: "0.5"},
		{seconds: "12.25", milliseconds: "12250"},
		{seconds: "0", milliseconds: "0"},
	} {
		inputs = append(inputs, Input{
			Series: fmt.Sprintf(`kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="200",le="%s"}`, bound.seconds),
			Values: "0+60x5",
		})
		tests = append(tests, Test{
			Expr:     fmt.Sprintf(`count(runai_inference_latency_bucket_per_pod{pod_uuid="pod-uuid",le="%s"})`, bound.milliseconds),
			EvalTime: "3m",
			Samples:  []Sample{{Value: 1}},
		})
	}

	newTester(t).Test(TestCase{Interval: "1m", Inputs: inputs, Tests: tests})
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
				Expr:     `runai_inference_latency_bucket_per_pod{pod_uuid="pod-uuid",le="100"}`,
				EvalTime: "3m",
				Samples: []Sample{
					{
						Labels: `runai_inference_latency_bucket_per_pod{le="100",pod_name="inference-pod",pod_namespace="runai-project",pod_uuid="pod-uuid",response_code="200",workload_id="workload-id"}`,
						Value:  180,
					},
					{
						Labels: `runai_inference_latency_bucket_per_pod{le="100",pod_name="inference-pod",pod_namespace="runai-project",pod_uuid="pod-uuid",response_code="503",workload_id="workload-id"}`,
						Value:  90,
					},
				},
			},
			{
				// "10.0" is written as "10", like the converted Knative bound.
				Expr:     `count(runai_inference_latency_bucket_per_pod{pod_uuid="pod-uuid",le="10"})`,
				EvalTime: "3m",
				Samples:  []Sample{{Value: 2}},
			},
			{
				Expr:     `count(runai_inference_latency_bucket_per_pod{pod_uuid="pod-uuid"})`,
				EvalTime: "3m",
				Samples:  []Sample{{Value: 12}},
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
				Expr:     `count(runai_inference_latency_bucket_per_pod{pod_uuid="pod-uuid"})`,
				EvalTime: "3m",
				Samples:  []Sample{{Value: 2}},
			},
			{
				Expr:     `runai_inference_latency_bucket_per_pod{pod_uuid="pod-uuid",le="100"}`,
				EvalTime: "3m",
				Samples: []Sample{{
					Labels: `runai_inference_latency_bucket_per_pod{http_response_status_code="200",le="100",pod_name="inference-pod",pod_namespace="runai-project",pod_uuid="pod-uuid",workload_id="workload-id"}`,
					Value:  180,
				}},
			},
		},
	})
}

// Both sources describe the same requests here (half at most 100 ms, all at most 250 ms), so the
// control plane's queries must give the same percentiles in milliseconds.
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
	tests := []Test{
		workloadLatencyPercentiles(t, "workload-id", 100, 235, 247),
		podLatencyPercentiles(t, "pod-uuid", 100, 235, 247),
	}

	newTester(t).Test(
		TestCase{Interval: "1m", Inputs: knative, Tests: tests},
		TestCase{Interval: "1m", Inputs: legacy, Tests: tests},
	)
}

// latencyPod describes the inputs of one pod in workload "workload" that serves 60 requests a
// minute, each taking 1.1 s, reported by the Knative 1.19+ histogram or the legacy one. Counters
// start above zero, so increase() extrapolates every window alike.
func latencyPod(name string, knative bool) []Input {
	inputs := []Input{{
		Series: fmt.Sprintf(`runai_pod_info_enriched{pod_namespace="project",pod_name="%s",pod_uuid="uuid-%s",workload_id="workload"}`, name, name),
		Values: "1x6",
	}}
	bounds, slow := legacyLatencyBoundsMilliseconds, map[string]bool{"2000": true, "5000": true, "10000": true, "20000": true, "50000": true, "100000": true, "+Inf": true}
	series := `revision_app_request_latencies_bucket{namespace_name="project",pod_name="%s",response_code="200",le="%s"}`
	if knative {
		inputs = append(inputs, Input{
			Series: fmt.Sprintf(`target_info{instance="%s-instance",k8s_namespace_name="project",k8s_pod_name="%s"}`, name, name),
			Values: "1x6",
		})
		bounds, slow = knativeLatencyBoundsSeconds, map[string]bool{"2.5": true, "5": true, "7.5": true, "10": true, "+Inf": true}
		series = `kn_serving_invocation_duration_seconds_bucket{instance="%s-instance",http_response_status_code="200",le="%s"}`
	}
	for _, le := range bounds {
		values := "0x5"
		if slow[le] {
			values = "600+60x5"
		}
		inputs = append(inputs, Input{Series: fmt.Sprintf(series, name, le), Values: values})
	}
	return inputs
}

func TestInferenceLatencyBucketPercentilesWithMixedKnativeSources(t *testing.T) {
	// Every request takes 1.1 s. With one source, the workload keeps that source's full grid:
	// Knative interpolates in (1000, 2500] ms and legacy in (1000, 2000] ms.
	knativeWorkload := workloadLatencyPercentiles(t, "workload", 1750, 2425, 2485)
	legacyWorkload := workloadLatencyPercentiles(t, "workload", 1500, 1950, 1990)

	// During a Knative upgrade one workload can have pods on either source. Only the bounds both
	// pods report are summed, so the 1.1 s requests fall in (1000, 5000] ms. Each pod keeps its grid.
	mixed := []Test{
		workloadLatencyPercentiles(t, "workload", 3000, 4800, 4960),
		podLatencyPercentiles(t, "uuid-pod-1", 1750, 2425, 2485),
		podLatencyPercentiles(t, "uuid-pod-2", 1500, 1950, 1990),
	}
	// The summed workload histogram (the configmap's histogram_quantile argument) has exactly the shared
	// bounds and is cumulative: 0 up to 1000 ms, then 2 pods x 60 requests a minute x 5 minutes = 600.
	query := controlPlaneQuery(t, "runai_inference_latency_bucket_percentile_per_workload", `workload_id="workload"`)
	histogram := strings.TrimPrefix(strings.SplitN(query, `), "quantile_label", "50"`, 2)[0], "label_replace(histogram_quantile(0.50, ")
	var samples []Sample
	for _, le := range commonLatencyBoundsMilliseconds {
		want := 600.0
		if le == "5" || le == "10" || le == "100" || le == "250" || le == "500" || le == "1000" {
			want = 0
		}
		samples = append(samples, Sample{Labels: fmt.Sprintf(`{le="%s",workload_id="workload"}`, le), Value: want})
	}
	mixed = append(mixed, Test{Expr: histogram, EvalTime: "5m", Samples: samples})

	newTester(t).Test(
		TestCase{Interval: "1m", Inputs: append(latencyPod("pod-1", true), latencyPod("pod-2", true)...), Tests: []Test{knativeWorkload}},
		TestCase{Interval: "1m", Inputs: append(latencyPod("pod-1", false), latencyPod("pod-2", false)...), Tests: []Test{legacyWorkload}},
		TestCase{Interval: "1m", Inputs: append(latencyPod("pod-1", true), latencyPod("pod-2", false)...), Tests: mixed},
	)
}

func TestInferenceLatencyBucketHandlesStatusCounterResetBeforeAggregation(t *testing.T) {
	// Each minute: 60 OK requests within 100 ms and 30 failed requests within (100, 250] ms, so
	// p50 = 75, p95 = 227.5 and p99 = 245.5.
	percentiles := []Test{workloadLatencyPercentiles(t, "workload-id", 75, 227.5, 245.5)}
	// Every counter starts above zero, so increase() extrapolates all of them alike.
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

// latencyCounter returns 41 cumulative counts scraped every 15s, from 0 to 10m: 15 requests per
// scrape, plus extra requests at the scrapes in extraAt.
func latencyCounter(extra int, extraAt ...int) string {
	values := make([]string, 41)
	count := 100
	for i := range values {
		if i > 0 {
			count += 15
		}
		if slices.Contains(extraAt, i) {
			count += extra
		}
		values[i] = strconv.Itoa(count)
	}
	return strings.Join(values, " ")
}

func TestInferenceLatencyBucketPercentilesWeighEveryRequestInFiveMinutesAlike(t *testing.T) {
	// Scraped every 15s: 15 requests within 100 ms per scrape, and one burst of 18 requests between
	// 100 and 250 ms. The percentiles at 10m read the counts recorded in the five minutes before it,
	// so the burst moves them by the same amount wherever it falls in that window, and not at all
	// when it falls before.
	at10m := func(test Test) Test {
		test.EvalTime = "10m"
		return test
	}
	inputs := func(burstAt int) []Input {
		return []Input{
			{Series: `target_info{instance="pod-instance",k8s_namespace_name="runai-project",k8s_pod_name="inference-pod",kn_revision_name="inference-revision"}`, Values: "1x40"},
			{Series: `runai_pod_info_enriched{pod_namespace="runai-project",pod_name="inference-pod",pod_uuid="pod-uuid",workload_id="workload-id"}`, Values: "1x40"},
			{Series: `kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="200",le="0.1"}`, Values: latencyCounter(0)},
			{Series: `kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="200",le="0.25"}`, Values: latencyCounter(18, burstAt)},
			{Series: `kn_serving_invocation_duration_seconds_bucket{instance="pod-instance",http_response_status_code="200",le="+Inf"}`, Values: latencyCounter(18, burstAt)},
		}
	}
	// With the burst: 240 fast and 18 slow requests, so p95 = 100 + 150 x (245.1 - 240) / 18 = 142.5.
	withBurst := []Test{
		at10m(workloadLatencyPercentiles(t, "workload-id", 53.75, 142.5, 228.5)),
		at10m(podLatencyPercentiles(t, "pod-uuid", 53.75, 142.5, 228.5)),
	}
	withoutBurst := []Test{
		at10m(workloadLatencyPercentiles(t, "workload-id", 50, 95, 99)),
		at10m(podLatencyPercentiles(t, "pod-uuid", 50, 95, 99)),
	}

	newTester(t).Test(
		// Burst at 6m15s, 8m and 10m: the beginning, middle and end of the window.
		TestCase{Interval: "15s", Inputs: inputs(25), Tests: withBurst},
		TestCase{Interval: "15s", Inputs: inputs(32), Tests: withBurst},
		TestCase{Interval: "15s", Inputs: inputs(40), Tests: withBurst},
		// Burst at 4m: before the window.
		TestCase{Interval: "15s", Inputs: inputs(16), Tests: withoutBurst},
	)
}

func TestInferenceLatencyBucketPercentilesCountPodsThatScaleDown(t *testing.T) {
	// Scraped every 15s. pod-1 serves 15 requests within 100 ms per scrape for the whole window.
	// pod-2 serves 15 requests between 100 and 250 ms per scrape until it scales down at 8m.
	pod := func(name, le, values string) []Input {
		return []Input{
			{Series: fmt.Sprintf(`target_info{instance="%s-instance",k8s_namespace_name="project",k8s_pod_name="%s"}`, name, name), Values: "1x40"},
			{Series: fmt.Sprintf(`runai_pod_info_enriched{pod_namespace="project",pod_name="%s",pod_uuid="uuid-%s",workload_id="workload"}`, name, name), Values: "1x40"},
			{Series: fmt.Sprintf(`kn_serving_invocation_duration_seconds_bucket{instance="%s-instance",http_response_status_code="200",le="%s"}`, name, le), Values: values},
		}
	}
	scaledDown := strings.Join(strings.Fields(latencyCounter(0))[:32], " ") + " stale"
	var inputs []Input
	inputs = append(inputs, pod("pod-1", "0.1", latencyCounter(0))...)
	inputs = append(inputs, pod("pod-1", "0.25", latencyCounter(0))[2:]...)
	inputs = append(inputs, pod("pod-1", "+Inf", latencyCounter(0))[2:]...)
	inputs = append(inputs, pod("pod-2", "0.1", "100x40")...)
	inputs = append(inputs, pod("pod-2", "0.25", scaledDown)[2:]...)
	inputs = append(inputs, pod("pod-2", "+Inf", scaledDown)[2:]...)
	// increase() extends pod-2's 60 requests recorded between 6m and 7m by one minute back to the window
	// start and half a minute past its last sample: 150, against pod-1's 300. With 2 fast requests for
	// every slow one, p50 = 75 and p95 = 100 + 150 x (427.5 - 300) / 150 = 227.5.
	test := workloadLatencyPercentiles(t, "workload", 75, 227.5, 245.5)
	test.EvalTime = "10m"

	newTester(t).Test(TestCase{Interval: "15s", Inputs: inputs, Tests: []Test{test}})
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
			{Expr: `count(runai_inference_latency_bucket_per_pod{workload_id="workload"})`, EvalTime: "3m", Samples: []Sample{{Value: 2}}},
			{Expr: `sum(runai_inference_latency_bucket_per_pod{workload_id="workload",le="100"})`, EvalTime: "3m", Samples: []Sample{{Value: 270}}},
		},
	})
}
