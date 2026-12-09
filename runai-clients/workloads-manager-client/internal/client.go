/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package internal

import (
	"context"
	"encoding/json"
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

func (wc *WorkloadsManagerClient) ReportWorkloadV2UpdateResults(ctx context.Context, clusterId string, batch openapi.WorkloadUpdateReportBatch) ([]string, *openapi.Error) {
	response, err := wc.ApiClient.WorkloadsV2API.ReportWorkloadV2UpdateResults(ctx).
		ClusterId(clusterId).WorkloadUpdateReportBatch(batch).Execute()
	if response == nil {
		return nil, openapi.NewError(http.StatusServiceUnavailable, fmt.Sprintf("sending the workload update results failed: %v", err))
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusNoContent:
		if err == nil {
			return nil, nil
		}
	case http.StatusMultiStatus:
		var partial openapi.WorkloadUpdateReportBatchResponse
		if err == nil && json.NewDecoder(response.Body).Decode(&partial) == nil && len(partial.FailedWorkloads) > 0 {
			// An unrecognized ID cannot identify which submitted report to retry.
			sent := make(map[string]bool, len(batch.Reports))
			for _, entry := range batch.Reports {
				sent[entry.WorkloadId] = true
			}
			for _, id := range partial.FailedWorkloads {
				if !sent[id] {
					return nil, openapi.NewError(http.StatusBadGateway, "unexpected workload ID in workload update results response")
				}
				delete(sent, id)
			}
			return partial.FailedWorkloads, nil
		}
	}
	status := response.StatusCode
	if status < http.StatusBadRequest {
		status = http.StatusBadGateway
	}
	return nil, openapi.NewError(int32(status), fmt.Sprintf("sending the workload update results returned HTTP %d", response.StatusCode))
}
