/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package internal

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	openapi "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
)

func TestUpdateWorkloadInternalUsesInternalEndpoint(t *testing.T) {
	requestReceived := make(chan *http.Request, 1)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestReceived <- request
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusAccepted)
		_, _ = writer.Write([]byte(`{"metadata":{"updateCount":130}}`))
	}))
	t.Cleanup(server.Close)

	clientConfig := openapi.NewConfiguration()
	clientConfig.Servers = openapi.ServerConfigurations{{URL: server.URL}}
	client := &WorkloadsManagerClient{ApiClient: openapi.NewAPIClient(clientConfig)}

	response, apiErr := client.UpdateWorkloadInternal(context.Background(), "workload-id", openapi.WorkloadV2UpdateRequest{})
	require.Nil(t, apiErr)
	require.NotNil(t, response)
	require.Equal(t, int64(130), response.Metadata.GetUpdateCount())

	request := <-requestReceived
	require.Equal(t, http.MethodPut, request.Method)
	require.Equal(t, "/internal/v2/workloads/workload-id", request.URL.Path)
}

func TestSetWorkloadRunState(t *testing.T) {
	for _, code := range []int{http.StatusAccepted, http.StatusBadRequest, http.StatusConflict, http.StatusServiceUnavailable} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				require.Equal(t, http.MethodPatch, r.Method)
				require.Equal(t, "/api/v2/workloads/workflow-id/runState", r.URL.Path)
				var body openapi.WorkloadRunStateRequest
				require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				require.Equal(t, openapi.RUNSTATE_SUSPEND, body.Value)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(code)
				if code == http.StatusAccepted {
					_, _ = w.Write([]byte(`{"metadata":{"id":"workflow-id"}}`))
				} else {
					_ = json.NewEncoder(w).Encode(openapi.NewError(int32(code), "stop rejected"))
				}
			}))
			defer server.Close()
			conf := openapi.NewConfiguration()
			conf.Servers = openapi.ServerConfigurations{{URL: server.URL}}
			client := &WorkloadsManagerClient{ApiClient: openapi.NewAPIClient(conf)}
			result, err := client.SetWorkloadRunState(context.Background(), "workflow-id", openapi.WorkloadRunStateRequest{Value: openapi.RUNSTATE_SUSPEND})
			if code == http.StatusAccepted {
				require.Nil(t, err)
				require.Equal(t, "workflow-id", result.Metadata.Id)
			} else {
				require.Nil(t, result)
				require.Equal(t, int32(code), err.Code)
				require.Equal(t, "stop rejected", err.Message)
			}
		})
	}
}

func TestSetWorkloadRunStateRejectsMalformedAcceptance(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{`))
	}))
	defer server.Close()
	conf := openapi.NewConfiguration()
	conf.Servers = openapi.ServerConfigurations{{URL: server.URL}}
	client := &WorkloadsManagerClient{ApiClient: openapi.NewAPIClient(conf)}
	response, err := client.SetWorkloadRunState(context.Background(), "workflow-id", openapi.WorkloadRunStateRequest{Value: openapi.RUNSTATE_SUSPEND})
	require.Nil(t, response)
	require.NotNil(t, err)
	require.Equal(t, int32(http.StatusServiceUnavailable), err.Code)
}
