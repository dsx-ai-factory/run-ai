/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { HttpErrorResponse } from "@/models/http-response.model";
import { workloadServiceApi } from "@/services/infra/client-apis/workloads-service-api/workloads-service-api";
import { httpService } from "@/services/infra/https.service/http.service";
import { WorkflowRunState, type BatchResponse } from "@/swagger-models/workloads-client";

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

async function cancelWorkflows(workloadIds: string[]): Promise<Omit<BatchResponse, "id">> {
  const responses = await Promise.all(
    workloadIds.map(async (id): Promise<Omit<BatchResponse, "id">> => {
      try {
        await cancelWorkflow(id);
        return { succeeded: [id] };
      } catch (error: unknown) {
        return {
          failed: [
            {
              id,
              code: error instanceof HttpErrorResponse ? error.statusCode : 500,
              message: error instanceof Error ? error.message : "Failed to stop workflow",
            },
          ],
        };
      }
    }),
  );
  return {
    succeeded: responses.flatMap((response) => response.succeeded ?? []),
    failed: responses.flatMap((response) => response.failed ?? []),
  };
}
