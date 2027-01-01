/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package testing

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"

	cluster_service "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/mocks"
	metrics_client "github.com/dsx-ai-factory/run-ai/control-plane/metrics-service/pkg/client"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/metrics-service/pkg/client/generated"
	metrics_mocks "github.com/dsx-ai-factory/run-ai/control-plane/metrics-service/pkg/client/mocks"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/services"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/services/departments"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/services/projects"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaihttp"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
	"k8s.io/utils/ptr"
)

var _ = Describe("Project and department vLLM token usage metrics API", Ordered, func() {
	const departmentName = "vllm-tokens-dep"

	var (
		clusterId            = uuid.New().String()
		ctx                  = SetContext(TestTenant, TestUser)
		projectId            string
		projectName          string
		departmentId         string
		projectApiService    api.ProjectsAPIServicer
		departmentApiService api.DepartmentsAPIServicer

		end   = time.Now().Truncate(time.Second)
		start = end.Add(-time.Hour)

		// The value metrics-service returns for each query key, where "" means no series; every other key gets a series.
		totals = map[string]string{
			"runai_vllm_prompt_tokens_total_per_project":        "800",
			"runai_vllm_generation_tokens_total_per_project":    "50",
			"runai_vllm_prompt_tokens_total_per_department":     "5800",
			"runai_vllm_generation_tokens_total_per_department": "70",
		}
		requestsLock sync.Mutex
		requests     map[string]openapi.MetricInformation
	)

	request := func(name string) openapi.MetricInformation {
		requestsLock.Lock()
		defer requestsLock.Unlock()
		Expect(requests).To(HaveKey(name))
		return requests[name]
	}

	BeforeAll(func() {
		metricsClient := &metrics_mocks.MetricsClientContract{}
		metricsClient.On("GetMetrics", mock.Anything, mock.Anything, mock.Anything).Return(
			func(_ context.Context, metricInfo *openapi.MetricInformation, _ int32) (*openapi.GetMetrics200Response, int, error) {
				requestsLock.Lock()
				requests[metricInfo.Name] = *metricInfo
				requestsLock.Unlock()

				if total, ok := totals[metricInfo.Name]; ok {
					response := &openapi.GetMetrics200Response{Status: "success", Data: []openapi.Result{}}
					if total != "" {
						response.Data = []openapi.Result{{Measurements: []openapi.Measurement{{Timestamp: end, Value: total}}}}
					}
					return response, http.StatusOK, nil
				}
				series := GetTimerangeFloatMetricsMock(1, float64(start.UnixMilli()), 3, metricInfo.Name)
				return &series, http.StatusOK, nil
			})
		originalClientInstance := metrics_client.GetClientInstance
		metrics_client.SetMock(metricsClient)
		DeferCleanup(func() { metrics_client.GetClientInstance = originalClientInstance })

		clusterServiceClient := mocks.IClusterClient{}
		clusterServiceClient.On("GetClusterMinimalDataById", mock.Anything, mock.Anything).Return(&cluster_service.ClustersMinimalData{
			Uuid:    clusterId,
			Version: *cluster_service.NewNullableString(ptr.To(services.VLLMTokenUsagePerOrgUnitClusterMinVersion)),
		}, nil)
		clusterServiceClient.On("GetNodePoolsMinimalByCluster", mock.Anything, mock.Anything).Return(&cluster_service.GetNodepoolsMinimal200Response{
			Nodepools: []cluster_service.NodepoolMinimal{{Name: "default", Id: "1", SchedulingCapabilities: NpSchedCapabilitiesDefault(true, false)}},
		}, nil)

		departmentApiService = departments.NewDepartmentApiService(&clusterServiceClient, nil)
		departmentResponse, err := departmentApiService.CreateDepartment(ctx, getFullDepartmentCreateRequest(departmentName, clusterId))
		Expect(err).ToNot(HaveOccurred())
		Expect(departmentResponse.Code).To(Equal(http.StatusCreated))
		departmentId = departmentResponse.Body.(api.Department).Id

		projectApiService = projects.NewProjectApiService(services.ProjectDeletionService{}, &clusterServiceClient, nil)
		projectName = createProjectName()
		projectResponse, err := projectApiService.CreateProject(ctx, getProjectCreateRequest(projectName, "", departmentId, clusterId))
		Expect(err).ToNot(HaveOccurred())
		Expect(projectResponse.Code).To(Equal(http.StatusCreated))
		projectId = projectResponse.Body.(api.Project).Id
	})

	BeforeEach(func() {
		requestsLock.Lock()
		requests = map[string]openapi.MetricInformation{}
		requestsLock.Unlock()
	})

	AfterAll(func() {
		_, err := projectApiService.DeleteProject(ctx, projectId, "", false)
		Expect(err).ToNot(HaveOccurred())
		_, err = departmentApiService.DeleteDepartment(ctx, departmentId)
		Expect(err).ToNot(HaveOccurred())
	})

	expectTotal := func(measurement api.MeasurementResponse, metricType api.OrgUnitMetricType, value string) {
		Expect(measurement.Type).To(BeEquivalentTo(metricType))
		Expect(measurement.Values).ToNot(BeNil())
		Expect(*measurement.Values).To(HaveLen(1))
		Expect((*measurement.Values)[0].Value).To(Equal(value))
	}

	expectPeriodAggregation := func(metricInfo openapi.MetricInformation) {
		Expect(metricInfo.Range.IsSet()).To(BeTrue())
		Expect(metricInfo.Range.Get().Aggregation).To(Equal(ptr.To(true)))
		Expect(metricInfo.Range.Get().Start).To(BeTemporally("==", start))
		Expect(metricInfo.Range.Get().End).To(BeTemporally("==", end))
	}

	It("returns the project's token totals for the period", func() {
		result, err := projectApiService.GetProjectMetrics(ctx, projectId, []api.OrgUnitMetricType{
			api.ORGUNITMETRICTYPE_VLLM_PROMPT_TOKENS_TOTAL,
			api.ORGUNITMETRICTYPE_VLLM_GENERATION_TOKENS_TOTAL,
		}, start, end, 10, "default", "")
		Expect(err).ToNot(HaveOccurred())
		Expect(result.Code).To(Equal(http.StatusOK))

		metrics := result.Body.(api.MetricsResponse)
		Expect(metrics.Measurements).To(HaveLen(2))
		expectTotal(metrics.Measurements[0], api.ORGUNITMETRICTYPE_VLLM_PROMPT_TOKENS_TOTAL, "800")
		expectTotal(metrics.Measurements[1], api.ORGUNITMETRICTYPE_VLLM_GENERATION_TOKENS_TOTAL, "50")

		for _, name := range []string{"runai_vllm_prompt_tokens_total_per_project", "runai_vllm_generation_tokens_total_per_project"} {
			metricInfo := request(name)
			expectPeriodAggregation(metricInfo)
			// The node pool does not apply to token totals.
			Expect(metricInfo.GetFilters()).To(Equal(map[string][]string{
				"clusterId":  {clusterId},
				"department": {departmentName},
				"project":    {projectName},
			}))
		}
	})

	It("returns the department's token totals for the period", func() {
		result, err := departmentApiService.GetDepartmentMetrics(ctx, departmentId, []api.OrgUnitMetricType{
			api.ORGUNITMETRICTYPE_VLLM_PROMPT_TOKENS_TOTAL,
			api.ORGUNITMETRICTYPE_VLLM_GENERATION_TOKENS_TOTAL,
		}, start, end, 10, "", "")
		Expect(err).ToNot(HaveOccurred())
		Expect(result.Code).To(Equal(http.StatusOK))

		metrics := result.Body.(api.MetricsResponse)
		Expect(metrics.Measurements).To(HaveLen(2))
		expectTotal(metrics.Measurements[0], api.ORGUNITMETRICTYPE_VLLM_PROMPT_TOKENS_TOTAL, "5800")
		expectTotal(metrics.Measurements[1], api.ORGUNITMETRICTYPE_VLLM_GENERATION_TOKENS_TOTAL, "70")

		metricInfo := request("runai_vllm_prompt_tokens_total_per_department")
		expectPeriodAggregation(metricInfo)
		Expect(metricInfo.GetFilters()).To(Equal(map[string][]string{
			"clusterId":  {clusterId},
			"department": {departmentName},
		}))
	})

	It("returns no value when the project ran no vLLM workloads in the period", func() {
		totals["runai_vllm_prompt_tokens_total_per_project"] = ""
		DeferCleanup(func() { totals["runai_vllm_prompt_tokens_total_per_project"] = "800" })

		result, err := projectApiService.GetProjectMetrics(ctx, projectId, []api.OrgUnitMetricType{
			api.ORGUNITMETRICTYPE_VLLM_PROMPT_TOKENS_TOTAL,
		}, start, end, 10, "", "")
		Expect(err).ToNot(HaveOccurred())
		Expect(result.Code).To(Equal(http.StatusOK))

		metrics := result.Body.(api.MetricsResponse)
		Expect(metrics.Measurements).To(HaveLen(1))
		Expect(metrics.Measurements[0].Type).To(BeEquivalentTo(api.ORGUNITMETRICTYPE_VLLM_PROMPT_TOKENS_TOTAL))
		Expect(metrics.Measurements[0].Values).ToNot(BeNil())
		Expect(*metrics.Measurements[0].Values).To(BeEmpty())
	})

	It("returns token totals next to the existing time series", func() {
		result, err := projectApiService.GetProjectMetrics(ctx, projectId, []api.OrgUnitMetricType{
			api.ORGUNITMETRICTYPE_GPU_ALLOCATION,
			api.ORGUNITMETRICTYPE_VLLM_PROMPT_TOKENS_TOTAL,
		}, start, end, 3, "", "")
		Expect(err).ToNot(HaveOccurred())
		Expect(result.Code).To(Equal(http.StatusOK))

		metrics := result.Body.(api.MetricsResponse)
		Expect(metrics.Measurements).To(HaveLen(2))
		Expect(metrics.Measurements[0].Type).To(BeEquivalentTo(api.ORGUNITMETRICTYPE_GPU_ALLOCATION))
		Expect(*metrics.Measurements[0].Values).To(HaveLen(3))
		expectTotal(metrics.Measurements[1], api.ORGUNITMETRICTYPE_VLLM_PROMPT_TOKENS_TOTAL, "800")
	})

	It("exports a token total as one CSV row at the end of the period", func() {
		csvCtx := context.WithValue(ctx, runaictx.CfAccept, services.CsvAccept)

		result, err := projectApiService.GetProjectMetrics(csvCtx, projectId, []api.OrgUnitMetricType{
			api.ORGUNITMETRICTYPE_GPU_ALLOCATION,
			api.ORGUNITMETRICTYPE_VLLM_PROMPT_TOKENS_TOTAL,
		}, start, end, 3, "", "")
		Expect(err).ToNot(HaveOccurred())
		Expect(result.Code).To(Equal(http.StatusOK))
		rows := result.Body.(runaihttp.CsvFile).Data
		Expect(rows).To(HaveLen(5))
		Expect(rows[0]).To(Equal([]string{"Timestamp", "GPU_ALLOCATION", "VLLM_PROMPT_TOKENS_TOTAL"}))
		for _, row := range rows[1:4] {
			Expect(row[1]).ToNot(BeEmpty())
			Expect(row[2]).To(BeEmpty())
		}
		Expect(rows[4][1:]).To(Equal([]string{"", "800"}))

		result, err = departmentApiService.GetDepartmentMetrics(csvCtx, departmentId, []api.OrgUnitMetricType{
			api.ORGUNITMETRICTYPE_VLLM_GENERATION_TOKENS_TOTAL,
		}, start, end, 10, "", "")
		Expect(err).ToNot(HaveOccurred())
		Expect(result.Code).To(Equal(http.StatusOK))
		rows = result.Body.(runaihttp.CsvFile).Data
		Expect(rows).To(HaveLen(2))
		Expect(rows[0]).To(Equal([]string{"Timestamp", "VLLM_GENERATION_TOKENS_TOTAL"}))
		Expect(rows[1][1]).To(Equal("70"))
	})

	serveOverHTTP := func(handler http.HandlerFunc, idParam string, id string, url string) *httptest.ResponseRecorder {
		routeContext := chi.NewRouteContext()
		routeContext.URLParams.Add(idParam, id)
		httpRequest := httptest.NewRequest(http.MethodGet, url, nil).WithContext(context.WithValue(ctx, chi.RouteCtxKey, routeContext))
		recorder := httptest.NewRecorder()
		handler(recorder, httpRequest)
		return recorder
	}

	It("answers the department request from the API guide over HTTP", func() {
		response := serveOverHTTP(api.NewDepartmentsAPIController(departmentApiService).GetDepartmentMetrics, "departmentId", departmentId,
			"/api/v1/org-unit/departments/"+departmentId+"/metrics"+
				"?metricType=VLLM_PROMPT_TOKENS_TOTAL,VLLM_GENERATION_TOKENS_TOTAL&start=2026-11-01T00:00:00Z&end=2026-12-01T00:00:00Z")
		Expect(response.Code).To(Equal(http.StatusOK), response.Body.String())

		var metrics api.MetricsResponse
		Expect(json.Unmarshal(response.Body.Bytes(), &metrics)).To(Succeed())
		Expect(metrics.Measurements).To(HaveLen(2))
		expectTotal(metrics.Measurements[0], api.ORGUNITMETRICTYPE_VLLM_PROMPT_TOKENS_TOTAL, "5800")
		expectTotal(metrics.Measurements[1], api.ORGUNITMETRICTYPE_VLLM_GENERATION_TOKENS_TOTAL, "70")

		period := request("runai_vllm_generation_tokens_total_per_department").Range.Get()
		Expect(period.Aggregation).To(Equal(ptr.To(true)))
		Expect(period.Start).To(BeTemporally("==", time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)))
		Expect(period.End).To(BeTemporally("==", time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)))
	})

	It("returns an empty values list over HTTP when the project ran no vLLM workloads", func() {
		totals["runai_vllm_prompt_tokens_total_per_project"] = ""
		DeferCleanup(func() { totals["runai_vllm_prompt_tokens_total_per_project"] = "800" })

		response := serveOverHTTP(api.NewProjectsAPIController(projectApiService).GetProjectMetrics, "projectId", projectId,
			"/api/v1/org-unit/projects/"+projectId+"/metrics?metricType=VLLM_PROMPT_TOKENS_TOTAL&start=2026-11-01T00:00:00Z&end=2026-12-01T00:00:00Z")
		Expect(response.Code).To(Equal(http.StatusOK), response.Body.String())
		Expect(response.Body.String()).To(ContainSubstring(`"values":[]`))
	})

	DescribeTable("rejects a period the token totals cannot be computed for",
		func(periodStart, periodEnd time.Time) {
			for _, get := range []func() (api.ImplResponse, error){
				func() (api.ImplResponse, error) {
					return projectApiService.GetProjectMetrics(ctx, projectId,
						[]api.OrgUnitMetricType{api.ORGUNITMETRICTYPE_VLLM_PROMPT_TOKENS_TOTAL}, periodStart, periodEnd, 10, "", "")
				},
				func() (api.ImplResponse, error) {
					return departmentApiService.GetDepartmentMetrics(ctx, departmentId,
						[]api.OrgUnitMetricType{api.ORGUNITMETRICTYPE_VLLM_GENERATION_TOKENS_TOTAL}, periodStart, periodEnd, 10, "", "")
				},
			} {
				result, err := get()
				Expect(err).ToNot(HaveOccurred())
				Expect(result.Code).To(Equal(http.StatusBadRequest), fmt.Sprintf("%+v", result.Body))
				Expect(result.Body.(api.Error).Message).To(Equal("invalid time range for vLLM token usage metrics"))
				Expect(result.Body.(api.Error).Details).To(ContainSubstring("at least one second"))
			}
		},
		Entry("shorter than one second", end.Add(-500*time.Millisecond), end),
		Entry("end before start", end, end.Add(-time.Hour)),
	)
})
