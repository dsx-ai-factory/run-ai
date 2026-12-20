/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package runaimetrics

import (
	"github.com/google/uuid"
)

type RunaiInferenceLatencyBucketPercentilePerWorkloadFilters struct {
	ClusterId  []uuid.UUID `mapstructure:"clusterId,omitempty"`
	WorkloadId []string    `mapstructure:"workload_id,omitempty"`
}

type RunaiInferenceLatencyBucketPercentilePerWorkloadResponseLabels struct {
	WorkloadId    bool `mapstructure:"workload_id,omitempty"`
	QuantileLabel bool `mapstructure:"quantile_label,omitempty"`
}

type RunaiInferenceLatencyBucketPercentilePerWorkloadMetric struct {
	Filters        RunaiInferenceLatencyBucketPercentilePerWorkloadFilters
	ResponseLabels RunaiInferenceLatencyBucketPercentilePerWorkloadResponseLabels
	Quantile       *float32
}

func (m RunaiInferenceLatencyBucketPercentilePerWorkloadMetric) GetName() string {
	return "runai_inference_latency_bucket_percentile_per_workload"
}

func (m RunaiInferenceLatencyBucketPercentilePerWorkloadMetric) GetFilters() interface{} {
	return m.Filters
}

func (m RunaiInferenceLatencyBucketPercentilePerWorkloadMetric) GetResponseLabels() interface{} {
	return m.ResponseLabels
}

func (m RunaiInferenceLatencyBucketPercentilePerWorkloadMetric) GetQuantile() *float32 {
	return m.Quantile
}

func (m RunaiInferenceLatencyBucketPercentilePerWorkloadMetric) IsAggregation() bool {
	return false
}

func (m RunaiInferenceLatencyBucketPercentilePerWorkloadMetric) IsQuantile() bool {
	return false
}
