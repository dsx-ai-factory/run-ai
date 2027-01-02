/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package runaimetrics

import (
	"github.com/google/uuid"
)

type RunaiInferenceLatencyBucketPercentilePerPodFilters struct {
	ClusterId []uuid.UUID `mapstructure:"clusterId,omitempty"`
	PodId     []string    `mapstructure:"pod_uuid,omitempty"`
}

type RunaiInferenceLatencyBucketPercentilePerPodResponseLabels struct {
	PodId         bool `mapstructure:"pod_uuid,omitempty"`
	QuantileLabel bool `mapstructure:"quantile_label,omitempty"`
}

type RunaiInferenceLatencyBucketPercentilePerPodMetric struct {
	Filters        RunaiInferenceLatencyBucketPercentilePerPodFilters
	ResponseLabels RunaiInferenceLatencyBucketPercentilePerPodResponseLabels
	Quantile       *float32
}

func (m RunaiInferenceLatencyBucketPercentilePerPodMetric) GetName() string {
	return "runai_inference_latency_bucket_percentile_per_pod"
}

func (m RunaiInferenceLatencyBucketPercentilePerPodMetric) GetFilters() interface{} {
	return m.Filters
}

func (m RunaiInferenceLatencyBucketPercentilePerPodMetric) GetResponseLabels() interface{} {
	return m.ResponseLabels
}

func (m RunaiInferenceLatencyBucketPercentilePerPodMetric) GetQuantile() *float32 {
	return m.Quantile
}

func (m RunaiInferenceLatencyBucketPercentilePerPodMetric) IsAggregation() bool {
	return false
}

func (m RunaiInferenceLatencyBucketPercentilePerPodMetric) IsQuantile() bool {
	return false
}
