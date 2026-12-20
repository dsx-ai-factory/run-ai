/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"net/http"
	"time"

	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/services_utils"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
)

// supportedInferenceMetricsVersion gates metric types whose recording rules shipped after
// MinVersionInferenceMetricsThroughputLatency. The workload and pod enums share these values.
var supportedInferenceMetricsVersion = map[string]int{
	string(api.INFERENCEWORKLOADMETRICTYPE_LATENCY_PERCENTILES): checker.MinVersionInferenceLatencyPercentiles,
}

func GetInferenceWorkloadMetrics(
	ctx context.Context,
	workloadsDao *dao.WorkloadsDao,
	workloadId string,
	metricTypes []api.InferenceWorkloadMetricType,
	start time.Time,
	end time.Time,
	numberOfSamples int32,
) (api.ImplResponse, error) {
	apiErr := validateRequestedMetrics(len(metricTypes))
	if apiErr != nil {
		return NewErrorResponse(apiErr), nil
	}

	tenantId, apiErr := services_utils.ParseTenantId(ctx)
	if apiErr != nil {
		return NewErrorResponse(apiErr), nil
	}

	clusterId, dbErr := workloadsDao.DbGetWorkloadClusterId(ctx, tenantId, workloadId)
	if dbErr != nil {
		return NewErrorResponse(dbErr), nil
	}

	apiErr = validateRequestedInferenceWorkloadMetrics(ctx, clusterId)
	if apiErr != nil {
		return NewErrorResponse(apiErr), nil
	}

	apiErr = validateMetricsClusterVersions(ctx, clusterId.String(), metricTypes, supportedInferenceMetricsVersion)
	if apiErr != nil {
		return NewErrorResponse(apiErr), nil
	}

	responseStruct := api.MetricsCompositeResponse{Measurements: []api.MeasurementResponse{}}
	responseCode := http.StatusOK

	for _, metricType := range metricTypes {
		result := queryInferenceWorkloadMetricType(ctx, workloadId, clusterId, start, end, metricType, numberOfSamples)
		buildMetricsComposite(ctx, string(metricType), &responseStruct, &responseCode, result, false)
	}

	accept := runaictx.GetString(ctx, runaictx.CfAccept)
	if accept != nil && *accept == CsvAccept {
		return api.Response(http.StatusOK, buildCsvFile(metricTypes, responseStruct, "workload-metrics.csv")), nil
	}

	return api.Response(responseCode, responseStruct), nil
}

func GetInferenceWorkloadPodMetrics(
	ctx context.Context,
	workloadId string,
	podId string,
	metricTypes []api.InferencePodMetricType,
	start time.Time,
	end time.Time,
	numberOfSamples int32,
) (api.ImplResponse, error) {
	apiErr := validateRequestedMetrics(len(metricTypes))
	if apiErr != nil {
		return NewErrorResponse(apiErr), nil
	}

	tenantId, apiErr := services_utils.ParseTenantId(ctx)
	if apiErr != nil {
		return NewErrorResponse(apiErr), nil
	}

	clusterId, dbErr := dao.DbGetPodClusterId(ctx, tenantId, workloadId, podId)
	if dbErr != nil {
		return NewErrorResponse(dbErr), nil
	}

	apiErr = validateRequestedInferenceWorkloadMetrics(ctx, clusterId)
	if apiErr != nil {
		return NewErrorResponse(apiErr), nil
	}

	apiErr = validateMetricsClusterVersions(ctx, clusterId.String(), metricTypes, supportedInferenceMetricsVersion)
	if apiErr != nil {
		return NewErrorResponse(apiErr), nil
	}

	responseStruct := api.MetricsCompositeResponse{Measurements: []api.MeasurementResponse{}}
	responseCode := http.StatusOK

	for _, metricType := range metricTypes {
		result := queryInferencePodMetricType(ctx, podId, clusterId, start, end, metricType, numberOfSamples)
		buildMetricsComposite(ctx, string(metricType), &responseStruct, &responseCode, result, true)
	}

	accept := runaictx.GetString(ctx, runaictx.CfAccept)
	if accept != nil && *accept == CsvAccept {
		return api.Response(http.StatusOK, buildCsvFile(metricTypes, responseStruct, "pods-metrics.csv")), nil
	}
	return api.Response(responseCode, responseStruct), nil
}
