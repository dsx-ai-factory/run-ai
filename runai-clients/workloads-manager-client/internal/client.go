/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package internal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"

	openapi "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
)

type WorkloadsManagerExternalClient struct {
	WorkloadsManagerClient
}

type WorkloadsManagerClient struct {
	ApiClient *openapi.APIClient
}

func (wc *WorkloadsManagerClient) BatchWorkloads(ctx context.Context, batch openapi.WorkloadsV2Batch) (*openapi.BatchResponse, *openapi.Error) {
	response, httpResponse, err := wc.ApiClient.
		WorkloadsV2API.BatchWorkloads(ctx).
		WorkloadsV2Batch(batch).Execute()

	if httpResponse != nil {
		defer httpResponse.Body.Close()

		if httpResponse.StatusCode == http.StatusOK {
			return response, nil
		}

		// we need the error as Json, not as []byte
		data, _ := io.ReadAll(httpResponse.Body)

		formattedErr := fmt.Sprintf("failed to execute batch: [%d] %s", httpResponse.StatusCode, data)

		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("%s", formattedErr)
		return nil, openapi.NewError(int32(httpResponse.StatusCode), formattedErr)
	}

	formattedErr := fmt.Sprintf("failed to request workloads manager service to execute batch: %v", err)

	logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("%s", formattedErr)
	return nil, openapi.NewError(http.StatusServiceUnavailable, formattedErr)
}

func (wc *WorkloadsManagerClient) CreateWorkloadV2(ctx context.Context, req openapi.WorkloadV2CreateRequest) (*openapi.WorkloadV2, *openapi.Error) {
	response, httpResponse, err := wc.ApiClient.
		WorkloadsV2API.CreateWorkloadInternal(ctx).
		WorkloadV2CreateRequest(req).Execute()

	if httpResponse != nil {
		defer httpResponse.Body.Close()

		if httpResponse.StatusCode == http.StatusAccepted || httpResponse.StatusCode == http.StatusOK {
			return response, nil
		}

		// we need the error as Json, not as []byte
		data, _ := io.ReadAll(httpResponse.Body)

		formattedErr := fmt.Sprintf("failed to create workload: [%d] %s", httpResponse.StatusCode, data)

		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("%s", formattedErr)
		return nil, openapi.NewError(int32(httpResponse.StatusCode), formattedErr)
	}

	formattedErr := fmt.Sprintf("failed to request workloads manager service to create workload: %v", err)

	logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("%s", formattedErr)
	return nil, openapi.NewError(http.StatusServiceUnavailable, formattedErr)
}

func (wc *WorkloadsManagerClient) GetWorkloadV2ById(ctx context.Context, workloadId string) (*openapi.WorkloadV2GetResponse, *openapi.Error) {
	response, httpResponse, err := wc.ApiClient.
		WorkloadsV2API.GetWorkloadV2ById(ctx, workloadId).Execute()

	if httpResponse != nil {
		defer httpResponse.Body.Close()

		if httpResponse.StatusCode == http.StatusOK {
			return response, nil
		}

		// we need the error as Json, not as []byte
		data, _ := io.ReadAll(httpResponse.Body)

		formattedErr := fmt.Sprintf("failed to get workload: [%d] %s", httpResponse.StatusCode, data)

		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("%s", formattedErr)
		return nil, openapi.NewError(int32(httpResponse.StatusCode), formattedErr)
	}

	formattedErr := fmt.Sprintf("failed to request workloads manager service to get workload: %v", err)

	logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("%s", formattedErr)
	return nil, openapi.NewError(http.StatusServiceUnavailable, formattedErr)
}

func (wc *WorkloadsManagerClient) UpdateWorkloadV2(ctx context.Context, workloadId string, req openapi.WorkloadV2UpdateRequest) (*openapi.WorkloadV2, *openapi.Error) {
	response, httpResponse, err := wc.ApiClient.
		WorkloadsV2API.UpdateWorkloadV2(ctx, workloadId).
		WorkloadV2UpdateRequest(req).Execute()

	if httpResponse != nil {
		defer httpResponse.Body.Close()

		if httpResponse.StatusCode == http.StatusAccepted || httpResponse.StatusCode == http.StatusOK {
			return response, nil
		}

		// we need the error as Json, not as []byte
		data, _ := io.ReadAll(httpResponse.Body)

		formattedErr := fmt.Sprintf("failed to update workload: [%d] %s", httpResponse.StatusCode, data)

		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("%s", formattedErr)
		return nil, openapi.NewError(int32(httpResponse.StatusCode), formattedErr)
	}

	formattedErr := fmt.Sprintf("failed to request workloads manager service to update workload: %v", err)

	logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("%s", formattedErr)
	return nil, openapi.NewError(http.StatusServiceUnavailable, formattedErr)
}

func (wc *WorkloadsManagerClient) UpdateWorkloadInternal(ctx context.Context, workloadId string, req openapi.WorkloadV2UpdateRequest) (*openapi.WorkloadV2, *openapi.Error) {
	response, httpResponse, err := wc.ApiClient.
		WorkloadsV2API.UpdateWorkloadInternal(ctx, workloadId).
		WorkloadV2UpdateRequest(req).Execute()

	if httpResponse != nil {
		defer httpResponse.Body.Close()

		if httpResponse.StatusCode == http.StatusAccepted || httpResponse.StatusCode == http.StatusOK {
			return response, nil
		}

		data, _ := io.ReadAll(httpResponse.Body)

		formattedErr := fmt.Sprintf("failed to update internal workload: [%d] %s", httpResponse.StatusCode, data)

		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("%s", formattedErr)
		return nil, openapi.NewError(int32(httpResponse.StatusCode), formattedErr)
	}

	formattedErr := fmt.Sprintf("failed to request workloads manager service to update internal workload: %v", err)

	logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("%s", formattedErr)
	return nil, openapi.NewError(http.StatusServiceUnavailable, formattedErr)
}

func (wc *WorkloadsManagerClient) ReportWorkloadV2UpdateResults(ctx context.Context, clusterId string, reports []openapi.WorkloadUpdateReportEntry) *openapi.Error {
	response, err := wc.ApiClient.WorkloadsV2API.ReportWorkloadV2UpdateResults(ctx).
		ClusterId(clusterId).WorkloadUpdateReportEntry(reports).Execute()
	if response == nil {
		return openapi.NewError(http.StatusServiceUnavailable, fmt.Sprintf("sending the workload update results failed: %v", err))
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNoContent && err == nil {
		return nil
	}
	status := response.StatusCode
	if status < http.StatusBadRequest {
		status = http.StatusBadGateway
	}
	return openapi.NewError(int32(status), fmt.Sprintf("sending the workload update results returned HTTP %d", response.StatusCode))
}

func (wc *WorkloadsManagerClient) SetWorkloadRunState(ctx context.Context, workloadId string, req openapi.WorkloadRunStateRequest) (*openapi.WorkloadV2, *openapi.Error) {
	response, httpResponse, err := wc.ApiClient.WorkloadsV2API.SetWorkloadRunState(ctx, workloadId).WorkloadRunStateRequest(req).Execute()
	if httpResponse != nil {
		defer httpResponse.Body.Close()
		if err == nil && httpResponse.StatusCode == http.StatusAccepted {
			return response, nil
		}
		var apiErr *openapi.GenericOpenAPIError
		if errors.As(err, &apiErr) {
			if model, ok := apiErr.Model().(openapi.Error); ok {
				return nil, &model
			}
		}
		status := httpResponse.StatusCode
		if status >= http.StatusOK && status < http.StatusMultipleChoices {
			status = http.StatusServiceUnavailable
		}
		return nil, openapi.NewError(int32(status), fmt.Sprintf("failed to change workload run state: %v", err))
	}
	return nil, openapi.NewError(http.StatusServiceUnavailable, fmt.Sprintf("failed to request workload run state change: %v", err))
}
