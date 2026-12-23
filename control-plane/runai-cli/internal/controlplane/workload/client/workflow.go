/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/httputils"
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

	created, response, err := bsc.apiClient.WorkflowsAPI.CreateWorkflow(ctx).RawRequestBody(body).Execute() //nolint:bodyclose // handled below
	workflow, err := httputils.HandleResponse(created, response, err)
	if err != nil {
		return nil, err
	}
	if workflow == nil || workflow.Name == "" || workflow.WorkloadId == "" {
		return nil, errors.New("workflow response is missing the name or ID")
	}
	return &WorkflowSubmission{Name: workflow.Name, WorkloadID: workflow.WorkloadId}, nil
}
