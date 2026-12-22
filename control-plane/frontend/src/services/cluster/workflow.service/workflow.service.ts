/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { workloadServiceApi } from "@/services/infra/client-apis/workloads-service-api/workloads-service-api";
import { httpService } from "@/services/infra/https.service/http.service";
import { WorkflowRunState, WorkflowBatchAction, type BatchResponse } from "@/swagger-models/workloads-client";

export const workflowService = {
  cancelWorkflow,
  cancelWorkflows,
};

async function cancelWorkflow(workloadId: string): Promise<void> {
  try {
    await workloadServiceApi.workflowsApi.setWorkflowRunState(workloadId, { value: WorkflowRunState.Cancel });
  } catch (err: unknown) {
    throw httpService.handleHttpError(err);
  }
}

async function cancelWorkflows(workloadIds: string[]): Promise<BatchResponse> {
  try {
    const response = await workloadServiceApi.workflowsApi.batchWorkflows({
      ids: workloadIds,
      action: WorkflowBatchAction.Cancel,
    });
    return response.data;
  } catch (err: unknown) {
    throw httpService.handleHttpError(err);
  }
}
