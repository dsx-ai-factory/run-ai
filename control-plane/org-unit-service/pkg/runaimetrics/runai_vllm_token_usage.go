/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package runaimetrics

// VLLMTokenUsageMetricName is the counter part of a runai_vllm_<name>_per_project or
// runai_vllm_<name>_per_department query key. These metrics return a single value for the
// requested period, so they are queried as aggregations: metrics-service injects the period as RANGE.
type VLLMTokenUsageMetricName string

const (
	VLLMPromptTokensTotal     VLLMTokenUsageMetricName = "prompt_tokens_total"
	VLLMGenerationTokensTotal VLLMTokenUsageMetricName = "generation_tokens_total"
)

type RunaiVLLMTokenUsagePerProjectFilters struct {
	ClusterId  []string `mapstructure:"clusterId,omitempty"`
	Department []string `mapstructure:"department,omitempty"`
	Project    []string `mapstructure:"project,omitempty"`
}

type RunaiVLLMTokenUsagePerProjectMetric struct {
	Name    VLLMTokenUsageMetricName
	Filters RunaiVLLMTokenUsagePerProjectFilters
}

func (m RunaiVLLMTokenUsagePerProjectMetric) GetName() string {
	return "runai_vllm_" + string(m.Name) + "_per_project"
}

func (m RunaiVLLMTokenUsagePerProjectMetric) GetFilters() interface{} {
	return m.Filters
}

func (m RunaiVLLMTokenUsagePerProjectMetric) GetResponseLabels() interface{} {
	return nil
}

func (m RunaiVLLMTokenUsagePerProjectMetric) GetQuantile() *float32 {
	return nil
}

func (m RunaiVLLMTokenUsagePerProjectMetric) IsAggregation() bool {
	return true
}

func (m RunaiVLLMTokenUsagePerProjectMetric) IsQuantile() bool {
	return false
}

type RunaiVLLMTokenUsagePerDepartmentFilters struct {
	ClusterId  []string `mapstructure:"clusterId,omitempty"`
	Department []string `mapstructure:"department,omitempty"`
}

type RunaiVLLMTokenUsagePerDepartmentMetric struct {
	Name    VLLMTokenUsageMetricName
	Filters RunaiVLLMTokenUsagePerDepartmentFilters
}

func (m RunaiVLLMTokenUsagePerDepartmentMetric) GetName() string {
	return "runai_vllm_" + string(m.Name) + "_per_department"
}

func (m RunaiVLLMTokenUsagePerDepartmentMetric) GetFilters() interface{} {
	return m.Filters
}

func (m RunaiVLLMTokenUsagePerDepartmentMetric) GetResponseLabels() interface{} {
	return nil
}

func (m RunaiVLLMTokenUsagePerDepartmentMetric) GetQuantile() *float32 {
	return nil
}

func (m RunaiVLLMTokenUsagePerDepartmentMetric) IsAggregation() bool {
	return true
}

func (m RunaiVLLMTokenUsagePerDepartmentMetric) IsQuantile() bool {
	return false
}
