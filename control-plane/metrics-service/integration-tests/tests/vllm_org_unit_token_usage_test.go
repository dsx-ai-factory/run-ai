//go:build integration
// +build integration

/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"context"
	"testing"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/metrics-service/integration-tests/prometheus-with-agent/client"
	metrics_client "github.com/dsx-ai-factory/run-ai/control-plane/metrics-service/pkg/client"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/metrics-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

const (
	vllmOrgDepartmentA     = "vllm-org-dep-a"
	vllmOrgDepartmentB     = "vllm-org-dep-b"
	vllmOrgDepartmentRound = "vllm-org-dep-round"
	vllmOrgProjectA1       = "vllm-org-proj-a1"
	vllmOrgProjectA2       = "vllm-org-proj-a2"
	vllmOrgProjectB1       = "vllm-org-proj-b1"
	vllmOrgProjectRound1   = "vllm-org-proj-round1"
	vllmOrgProjectRound2   = "vllm-org-proj-round2"
	vllmOrgProjectNoVLLM   = "vllm-org-proj-none"
	vllmOrgFullWindow      = 6 * time.Minute // the samples cover minutes 0 to 6
	// vllmOrgCluster runs 3.1 for the whole period, and vllmOrgOtherCluster has a department and
	// project with the same names (see the clusters client mocks).
	vllmOrgCluster      = "cluster_4"
	vllmOrgOtherCluster = "cluster_3"
)

var vllmOrgUnitTokenUsageSeries = []string{
	"runai_vllm_prompt_tokens_total_per_pod",
	"runai_vllm_generation_tokens_total_per_pod",
}

// VLLMOrgUnitTokenUsageTestSuite runs the real per-project and per-department vLLM token usage
// query keys against seeded per-pod recording-rule series. Samples are one minute apart and,
// unless a test says otherwise, the queries end exactly on the last sample and start before the
// first one, so increase() needs no extrapolation and the expected values are exact.
type VLLMOrgUnitTokenUsageTestSuite struct {
	suite.Suite
	end time.Time
}

func TestVLLMOrgUnitTokenUsageTestSuite(t *testing.T) {
	t.Setenv("PUBSUB_TYPE", getEnvOrDefault("PUBSUB_TYPE", "redis"))
	t.Setenv("PUBSUB_URL", getEnvOrDefault("PUBSUB_URL", "localhost:6379"))
	t.Setenv("SERVICE_NAME", getEnvOrDefault("SERVICE_NAME", "metrics-service"))
	t.Setenv("DB_HOST", getEnvOrDefault("DB_HOST", "localhost"))
	t.Setenv("DB_PORT", getEnvOrDefault("DB_PORT", "5432"))
	t.Setenv("DB_NAME", getEnvOrDefault("DB_NAME", "runai"))
	t.Setenv("SECRETS_MOUNT_PATH", getEnvOrDefault("SECRETS_MOUNT_PATH", "../secrets/"))
	t.Setenv("METRICS_SERVER_HOST", getEnvOrDefault("METRICS_SERVER_HOST", "localhost:8080"))

	suite.Run(t, new(VLLMOrgUnitTokenUsageTestSuite))
}

func (s *VLLMOrgUnitTokenUsageTestSuite) SetupSuite() {
	s.end = time.Now().Truncate(time.Minute).Add(-time.Minute)
	metrics := client.NewMetricCollection()
	// addSeries writes one sample per minute; the first sample is firstMinute minutes before s.end.
	addSeries := func(name string, labels [][2]string, firstMinute int, values ...float64) {
		for i, value := range values {
			metric := client.NewGaugeMetric(name, value).
				WithTime(s.end.Add(time.Duration(i-firstMinute) * time.Minute))
			for _, label := range labels {
				metric.AddLabel(label[0], label[1])
			}
			metrics.AddMetric(metric)
		}
	}
	pod := func(cluster, department, project, workloadId, podName, engine string) [][2]string {
		return [][2]string{
			{"clusterId", cluster}, {"department", department}, {"project", project},
			{"workload_id", workloadId}, {"pod", podName}, {"engine", engine},
		}
	}

	// Project a1: pod-1 restarts after 2 minutes (200 + 200), pod-2 runs two engines (250 + 50).
	addSeries("runai_vllm_prompt_tokens_total_per_pod", pod(vllmOrgCluster, vllmOrgDepartmentA, vllmOrgProjectA1, "a1-w1", "a1-w1-pod-1", "0"), 5, 0, 100, 200, 0, 100, 200)
	addSeries("runai_vllm_prompt_tokens_total_per_pod", pod(vllmOrgCluster, vllmOrgDepartmentA, vllmOrgProjectA1, "a1-w1", "a1-w1-pod-2", "0"), 5, 0, 50, 100, 150, 200, 250)
	addSeries("runai_vllm_prompt_tokens_total_per_pod", pod(vllmOrgCluster, vllmOrgDepartmentA, vllmOrgProjectA1, "a1-w1", "a1-w1-pod-2", "1"), 5, 0, 10, 20, 30, 40, 50)
	// A workload deleted 3 minutes before the end of the period still counts: 80 tokens, plus 20
	// from the increase() extrapolation of half a scrape interval past its last sample.
	addSeries("runai_vllm_prompt_tokens_total_per_pod", pod(vllmOrgCluster, vllmOrgDepartmentA, vllmOrgProjectA1, "a1-deleted", "a1-deleted-pod-1", "0"), 5, 0, 40, 80)
	addSeries("runai_vllm_generation_tokens_total_per_pod", pod(vllmOrgCluster, vllmOrgDepartmentA, vllmOrgProjectA1, "a1-w1", "a1-w1-pod-1", "0"), 5, 0, 10, 20, 30, 40, 50)

	addSeries("runai_vllm_prompt_tokens_total_per_pod", pod(vllmOrgCluster, vllmOrgDepartmentA, vllmOrgProjectA2, "a2-w1", "a2-w1-pod-1", "0"), 5, 0, 1000, 2000, 3000, 4000, 5000)
	addSeries("runai_vllm_prompt_tokens_total_per_pod", pod(vllmOrgCluster, vllmOrgDepartmentB, vllmOrgProjectB1, "b1-w1", "b1-w1-pod-1", "0"), 5, 0, 7, 14, 21, 28, 35)

	// Each rounding project uses 4.4 tokens in a 5.5-minute period: an increase of 4 over 5
	// minutes, extrapolated by half a minute to the start of the period.
	addSeries("runai_vllm_prompt_tokens_total_per_pod", pod(vllmOrgCluster, vllmOrgDepartmentRound, vllmOrgProjectRound1, "round1-w1", "round1-w1-pod-1", "0"), 5, 1, 2, 2, 3, 4, 5)
	addSeries("runai_vllm_prompt_tokens_total_per_pod", pod(vllmOrgCluster, vllmOrgDepartmentRound, vllmOrgProjectRound2, "round2-w1", "round2-w1-pod-1", "0"), 5, 1, 2, 2, 3, 4, 5)

	// The same department and project names in another cluster.
	addSeries("runai_vllm_prompt_tokens_total_per_pod", pod(vllmOrgOtherCluster, vllmOrgDepartmentA, vllmOrgProjectA1, "other-a1-w1", "other-a1-w1-pod-1", "0"), 5, 0, 10, 20, 30, 40, 70)

	require.NoError(s.T(), client.PostMetrics(metrics.ToOpenMetrics()))
	require.NoError(s.T(), client.WaitForMetrics(vllmOrgUnitTokenUsageSeries, 5, 120))
}

func (s *VLLMOrgUnitTokenUsageTestSuite) TearDownSuite() {
	client.ClearMetrics(vllmOrgUnitTokenUsageSeries)
}

// query filters by cluster, as org-unit-service does, using vllmOrgCluster unless the filters name one.
func (s *VLLMOrgUnitTokenUsageTestSuite) query(queryKey string, window time.Duration, filters VLLMTokenUsageFilters) *openapi.GetMetrics200Response {
	if len(filters.ClusterId) == 0 {
		filters.ClusterId = []string{vllmOrgCluster}
	}
	metric := &VLLMTokenUsageMetric{
		Name:           queryKey,
		Filters:        filters,
		ResponseLabels: VLLMTokenUsageResponseLabels{Project: true, Department: true},
	}
	metricQuery, err := metrics_client.NewMetricQuery(metric)
	require.NoError(s.T(), err)
	metricQuery.SetRange(s.end.Add(-window), s.end)

	ctx := context.WithValue(context.Background(), runaictx.CfTenantId, "1")
	result, err := metricQuery.Query(ctx)
	require.NoError(s.T(), err)
	return result
}

func (s *VLLMOrgUnitTokenUsageTestSuite) projectTotal(queryKey, department, project string, window time.Duration) string {
	result := s.query(queryKey, window, VLLMTokenUsageFilters{Department: []string{department}, Project: []string{project}})
	require.Len(s.T(), result.Data, 1, "%s %s", queryKey, project)
	assert.Equal(s.T(), project, result.Data[0].MetricLabels["project"])
	require.Len(s.T(), result.Data[0].Measurements, 1)
	return result.Data[0].Measurements[0].Value
}

func (s *VLLMOrgUnitTokenUsageTestSuite) departmentTotal(queryKey, department string, window time.Duration) string {
	result := s.query(queryKey, window, VLLMTokenUsageFilters{Department: []string{department}})
	require.Len(s.T(), result.Data, 1, "%s %s", queryKey, department)
	assert.Equal(s.T(), department, result.Data[0].MetricLabels["department"])
	require.Len(s.T(), result.Data[0].Measurements, 1)
	return result.Data[0].Measurements[0].Value
}

func (s *VLLMOrgUnitTokenUsageTestSuite) TestProjectTotals_CountEveryWorkloadPodAndEngine() {
	// 400 (pod-1 across its restart) + 250 + 50 (pod-2 engines) + 100 (deleted workload).
	assert.Equal(s.T(), "800", s.projectTotal("runai_vllm_prompt_tokens_total_per_project", vllmOrgDepartmentA, vllmOrgProjectA1, vllmOrgFullWindow))
	assert.Equal(s.T(), "5000", s.projectTotal("runai_vllm_prompt_tokens_total_per_project", vllmOrgDepartmentA, vllmOrgProjectA2, vllmOrgFullWindow))
	assert.Equal(s.T(), "50", s.projectTotal("runai_vllm_generation_tokens_total_per_project", vllmOrgDepartmentA, vllmOrgProjectA1, vllmOrgFullWindow))
}

func (s *VLLMOrgUnitTokenUsageTestSuite) TestDepartmentTotals_SumTheirProjectsOnly() {
	// Projects a1 and a2; project b1 belongs to another department.
	assert.Equal(s.T(), "5800", s.departmentTotal("runai_vllm_prompt_tokens_total_per_department", vllmOrgDepartmentA, vllmOrgFullWindow))
	assert.Equal(s.T(), "35", s.departmentTotal("runai_vllm_prompt_tokens_total_per_department", vllmOrgDepartmentB, vllmOrgFullWindow))
	assert.Equal(s.T(), "50", s.departmentTotal("runai_vllm_generation_tokens_total_per_department", vllmOrgDepartmentA, vllmOrgFullWindow))
}

func (s *VLLMOrgUnitTokenUsageTestSuite) TestDepartmentTotals_EqualTheSumOfRoundedProjectTotals() {
	const window = 330 * time.Second
	project1 := s.projectTotal("runai_vllm_prompt_tokens_total_per_project", vllmOrgDepartmentRound, vllmOrgProjectRound1, window)
	project2 := s.projectTotal("runai_vllm_prompt_tokens_total_per_project", vllmOrgDepartmentRound, vllmOrgProjectRound2, window)
	assert.Equal(s.T(), "4", project1)
	assert.Equal(s.T(), "4", project2)

	// 4 + 4, not 9 from rounding the unrounded department total of 8.8.
	assert.Equal(s.T(), "8", s.departmentTotal("runai_vllm_prompt_tokens_total_per_department", vllmOrgDepartmentRound, window))
}

func (s *VLLMOrgUnitTokenUsageTestSuite) TestTotals_CountOnlyTheRequestedCluster() {
	// The other cluster's project a1 adds 70 tokens. The vllmOrgCluster totals in the other tests
	// would include them if the cluster filter did not apply.
	for _, query := range []struct {
		key     string
		filters VLLMTokenUsageFilters
	}{
		{"runai_vllm_prompt_tokens_total_per_project", VLLMTokenUsageFilters{Department: []string{vllmOrgDepartmentA}, Project: []string{vllmOrgProjectA1}}},
		{"runai_vllm_prompt_tokens_total_per_department", VLLMTokenUsageFilters{Department: []string{vllmOrgDepartmentA}}},
	} {
		query.filters.ClusterId = []string{vllmOrgOtherCluster}
		result := s.query(query.key, vllmOrgFullWindow, query.filters)
		assert.Contains(s.T(), result.Query, "clusterId=~'"+vllmOrgOtherCluster+"'", query.key)
		require.Len(s.T(), result.Data, 1, query.key)
		require.Len(s.T(), result.Data[0].Measurements, 1, query.key)
		assert.Equal(s.T(), "70", result.Data[0].Measurements[0].Value, query.key)
	}
}

func (s *VLLMOrgUnitTokenUsageTestSuite) TestProjectWithoutVLLMWorkloads_NoValue() {
	result := s.query("runai_vllm_prompt_tokens_total_per_project", vllmOrgFullWindow,
		VLLMTokenUsageFilters{Department: []string{vllmOrgDepartmentA}, Project: []string{vllmOrgProjectNoVLLM}})
	assert.Empty(s.T(), result.Data)
}
