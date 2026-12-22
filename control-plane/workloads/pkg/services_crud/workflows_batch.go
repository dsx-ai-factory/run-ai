/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"context"
	"net/http"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/batch"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	workloadsMgrClient "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/clients/workloads_mgr"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models_crud"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/services_utils"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/datastructs"
	workloadMgrApi "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
	"github.com/google/uuid"
)

func batchWorkflows(ctx context.Context, request api.WorkflowBatch) (api.ImplResponse, error) {
	if len(request.Ids) == 0 || len(request.Ids) > 100 {
		return api.Response(http.StatusBadRequest, api.NewValidationError("ids must contain between 1 and 100 workflows")), nil
	}
	if request.Action != api.WORKFLOWBATCHACTION_CANCEL {
		return api.Response(http.StatusBadRequest, api.NewValidationError("only cancel is supported for workflows")), nil
	}

	result := cancelWorkflows(ctx, request.Ids)
	if len(request.Ids) == 1 && len(result.Failed) > 0 {
		failure := result.Failed[0]
		return api.Response(int(failure.Code), api.NewError(int(failure.Code), failure.Message, nil)), nil
	}
	return api.Response(http.StatusAccepted, result), nil
}

func cancelWorkflows(ctx context.Context, workloadIds []string) workloadsApi.BatchResponse {
	result := workloadsApi.BatchResponse{
		Id: uuid.NewString(), Succeeded: []string{}, Failed: []workloadsApi.BatchResponseFailureItem{},
	}
	snapshots := make(map[string]*models_crud.WorkflowSnapshot, len(workloadIds))
	eligibleIds := make([]string, 0, len(workloadIds))
	seen := datastructs.NewSet[string]()
	for _, id := range workloadIds {
		if seen.Has(id) {
			continue
		}
		seen.Add(id)
		snapshot, getErr := getWorkflowSnapshot(ctx, id)
		if getErr != nil {
			result.Failed = append(result.Failed, batch.NewBatchResponseFailure(id, getErr.Message, getErr.Code))
			continue
		}
		if ownershipErr := services_utils.CheckWorkloadOwnershipProtection(ctx, snapshot.ClusterId, snapshot.DepartmentId, snapshot.CreatedBy); ownershipErr != nil {
			result.Failed = append(result.Failed, batch.NewBatchResponseFailure(id, ownershipErr.Message, ownershipErr.Code))
			continue
		}
		snapshots[id] = snapshot
		eligibleIds = append(eligibleIds, id)
	}
	if len(eligibleIds) == 0 {
		return result
	}

	managerResult, cancelErr := workloadsMgrClient.Get().BatchWorkloads(ctx, workloadMgrApi.WorkloadsV2Batch{
		Ids: eligibleIds, Action: workloadMgrApi.WORKLOADSV2BATCHACTION_SUSPEND,
	})
	if cancelErr != nil {
		for _, id := range eligibleIds {
			result.Failed = append(result.Failed, batch.NewBatchResponseFailure(id, cancelErr.Message, cancelErr.Code))
		}
		return result
	}
	if managerResult == nil {
		for _, id := range eligibleIds {
			result.Failed = append(result.Failed, batch.NewBatchResponseFailure(id, "missing workflow cancellation result", http.StatusServiceUnavailable))
		}
		return result
	}

	succeeded := datastructs.NewSet(managerResult.Succeeded...)
	failures := make(map[string]workloadMgrApi.BatchResponseFailureItem, len(managerResult.Failed))
	for _, failure := range managerResult.Failed {
		failures[failure.Id] = failure
	}
	for _, id := range eligibleIds {
		if failure, failed := failures[id]; failed {
			result.Failed = append(result.Failed, batch.NewBatchResponseFailure(id, failure.Message, failure.Code))
			continue
		}
		if !succeeded.Has(id) {
			result.Failed = append(result.Failed, batch.NewBatchResponseFailure(id, "workflow cancellation was not acknowledged", http.StatusServiceUnavailable))
			continue
		}
		snapshot := snapshots[id]
		// The shared workload history renders suspend as Stop, matching the existing UI action.
		recordWorkloadResponseAction(ctx, workloadsApi.SupersetWorkload{
			WorkloadId: id, ClusterId: snapshot.ClusterId, ProjectId: snapshot.ProjectId,
			DepartmentId: &snapshot.DepartmentId, Name: snapshot.Name,
		}, api.WORKLOADACTIONTYPE_SUSPEND, time.Now())
		result.Succeeded = append(result.Succeeded, id)
	}
	return result
}
