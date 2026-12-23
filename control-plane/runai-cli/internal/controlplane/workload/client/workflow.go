/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/httputils"
	clierrors "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/errors"
	runaictx "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx/http"
	tracing "github.com/dsx-ai-factory/run-ai/runai-common-packages/tracing/http"
)

type WorkflowCreationRequest struct {
	Name                 string          `json:"name"`
	ProjectID            string          `json:"projectId"`
	ClusterID            string          `json:"clusterId"`
	UseGivenNameAsPrefix bool            `json:"useGivenNameAsPrefix"`
	Spec                 json.RawMessage `json:"spec"`
}

type WorkflowSubmission struct {
	Name       string `json:"name"`
	WorkloadID string `json:"workloadId"`
}

func (bsc *BackendWorkloadServiceClient) CreateWorkflow(ctx context.Context, request WorkflowCreationRequest) (*WorkflowSubmission, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("encode workflow request: %w", err)
	}

	cfg := bsc.apiClient.GetConfig()
	endpoint := url.URL{Scheme: cfg.Scheme, Host: cfg.Host, Path: "/api/v1/workflows"}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpRequest.Header.Set("Accept", "application/json")
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("User-Agent", cfg.UserAgent)
	runaictx.SetHeaders(ctx, httpRequest)
	tracing.SetHeaders(ctx, httpRequest)
	for name, value := range cfg.DefaultHeader {
		httpRequest.Header.Add(name, value)
	}

	response, err := cfg.HTTPClient.Do(httpRequest)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, fmt.Errorf("read workflow response: %w", err)
	}
	if !httputils.CheckResponseStatusCodeOK(response) {
		return nil, &clierrors.HttpError{Status: response.Status, Message: string(responseBody)}
	}

	var workflow WorkflowSubmission
	if len(responseBody) > 0 {
		if err := json.Unmarshal(responseBody, &workflow); err != nil {
			return nil, fmt.Errorf("decode workflow response: %w", err)
		}
	}
	if workflow.Name == "" || workflow.WorkloadID == "" {
		return nil, errors.New("workflow response is missing the name or ID")
	}
	return &workflow, nil
}
