/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"context"
	"net/http"

	workloadApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	clients "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/clients/backend"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/jsonutils/gojsonq"
	runai_config "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	config "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/dao"
)

type WorkflowsService struct {
	WorkloadsDao         *dao.WorkloadsDao
	TenantSettingsClient clients.TenantSettingsClient
}

func NewWorkflowsService(tenantSettingClient clients.TenantSettingsClient) api.WorkflowsAPIServicer {
	return &WorkflowsService{
		WorkloadsDao:         dao.NewWorkloadsDao(runai_config.Get[*config.ServerConfig]()),
		TenantSettingsClient: tenantSettingClient,
	}
}

func (ws *WorkflowsService) CreateWorkflow(ctx context.Context, request api.WorkflowCreationRequest) (api.ImplResponse, error) {
	spec, jsonErr := gojsonq.LoadJson(request.Spec)
	if jsonErr != nil {
		return api.Response(http.StatusBadRequest, jsonErr), nil
	}

	workflowSpec, specErr := loadWorkflowSpec(spec)
	if specErr != nil {
		return api.Response(int(specErr.Code), specErr), nil
	}

	createWorkloadParams := createWorkloadParams{
		WorkloadType:         Workflow,
		UseGivenNameAsPrefix: request.UseGivenNameAsPrefix,

		Spec: spec,

		TemplateId: nil, // template is not yet supported for workflow submission

		AssetIds: nil, // asset ids are not yet supported for workflow submission

		Response: workloadApi.SupersetWorkload{
			RequestedName: request.Name,
			ClusterId:     request.ClusterId,
			ProjectId:     request.ProjectId,
		},
	}

	if createErr := createWorkflow(ctx, &createWorkloadParams, workflowSpec, ws.TenantSettingsClient); createErr != nil {
		return api.Response(int(createErr.Code), createErr), nil
	}

	recordWorkloadCreate(ctx, &createWorkloadParams)
	return api.Response(http.StatusAccepted, newWorkflowResponse(&createWorkloadParams.Response, workflowSpec)), nil
}

func (ws *WorkflowsService) GetWorkflow(ctx context.Context, workloadId string) (api.ImplResponse, error) {
	return getWorkflow(ctx, workloadId)
}

func (ws *WorkflowsService) DeleteWorkflow(ctx context.Context, workloadId string) (api.ImplResponse, error) {
	return deleteWorkflow(ctx, workloadId)
}

func (ws *WorkflowsService) BatchWorkflows(ctx context.Context, request api.WorkflowBatch) (api.ImplResponse, error) {
	return batchWorkflows(ctx, request)
}

func (ws *WorkflowsService) SetWorkflowRunState(ctx context.Context, workloadId string, request api.WorkflowRunStateRequest) (api.ImplResponse, error) {
	return setWorkflowRunState(ctx, workloadId, request)
}

func (ws *WorkflowsService) GetWorkflowProgress(ctx context.Context, workloadId string, offset int32, limit int32) (api.ImplResponse, error) {
	return getWorkflowProgress(ctx, ws.WorkloadsDao, workloadId, offset, limit)
}

func (ws *WorkflowsService) UpdateWorkflowProgress(ctx context.Context, workloadId string, request api.WorkflowProgressUpdateRequest) (api.ImplResponse, error) {
	return updateWorkflowProgress(ctx, workloadId, request)
}

func (ws *WorkflowsService) SyncWorkflowProgress(ctx context.Context, requests []api.WorkflowProgressSyncRequest) (api.ImplResponse, error) {
	return syncWorkflowProgress(ctx, requests)
}
