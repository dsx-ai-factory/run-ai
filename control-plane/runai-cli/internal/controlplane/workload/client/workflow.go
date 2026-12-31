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
	apipage "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/page"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
)

const workflowProgressPageSize = 500

type WorkflowSubmission struct {
	Name       string `json:"name"`
	WorkloadID string `json:"workloadId"`
}

func (bsc *BackendWorkloadServiceClient) CreateWorkflow(ctx context.Context, name, projectID, clusterID string, spec json.RawMessage) (*WorkflowSubmission, error) {
	request := openapi.NewWorkflowCreationRequest(name, projectID, clusterID)
	request.SetUseGivenNameAsPrefix(false)
	fields, err := request.ToMap()
	if err != nil {
		return nil, fmt.Errorf("encode workflow request: %w", err)
	}

	fields["spec"] = spec
	body, err := json.Marshal(fields)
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

func (bsc *BackendWorkloadServiceClient) GetWorkflow(ctx context.Context, workloadID string) (*openapi.Workflow, error) {
	request := bsc.apiClient.WorkflowsAPI.GetWorkflow(ctx, workloadID)
	return handleTypedWorkloadResponse(request.Execute())
}

func (bsc *BackendWorkloadServiceClient) DeleteWorkflow(ctx context.Context, workloadID string) error {
	request := bsc.apiClient.WorkflowsAPI.DeleteWorkflow(ctx, workloadID)
	_, err := httputils.HandleResponse(request.Execute())
	return err
}

func (bsc *BackendWorkloadServiceClient) CancelWorkflow(ctx context.Context, workloadID string) error {
	runState := openapi.NewWorkflowRunStateRequest(openapi.WORKFLOWRUNSTATE_CANCEL)
	request := bsc.apiClient.WorkflowsAPI.SetWorkflowRunState(ctx, workloadID).WorkflowRunStateRequest(*runState)
	_, err := httputils.HandleResponse(request.Execute())
	return err
}

func (bsc *BackendWorkloadServiceClient) GetWorkflowProgress(ctx context.Context, workloadID string) ([]openapi.WorkflowProgressEntry, error) {
	var entries []openapi.WorkflowProgressEntry
	var offset int32
	for {
		request := bsc.apiClient.WorkflowsAPI.GetWorkflowProgress(ctx, workloadID).Offset(offset).Limit(workflowProgressPageSize)
		page, err := httputils.HandleResponse(request.Execute())
		if err != nil {
			return nil, err
		}
		if page == nil {
			return nil, apipage.ErrNilPage
		}
		entries = append(entries, page.Entries...)
		if !page.HasNext() {
			return entries, nil
		}

		next := page.GetNext()
		if next <= offset {
			return nil, fmt.Errorf("workflow progress offset did not advance from %d to %d", offset, next)
		}
		offset = next
	}
}
