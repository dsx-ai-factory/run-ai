/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { afterEach, describe, expect, it, vi } from "vitest";
import { ForbiddenError } from "@/models/http-response.model";
import { workloadServiceApi } from "@/services/infra/client-apis/workloads-service-api/workloads-service-api";
import { httpService } from "@/services/infra/https.service/http.service";
import { WorkflowRunState } from "@/swagger-models/workloads-client";
import { workflowService } from "./workflow.service";

describe("workflow.service", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("cancels through the dedicated workflow run-state API", async () => {
    const cancel = vi.spyOn(workloadServiceApi.workflowsApi, "setWorkflowRunState").mockResolvedValue({} as never);

    await workflowService.cancelWorkflow("workflow-id");

    expect(cancel).toHaveBeenCalledExactlyOnceWith("workflow-id", { value: WorkflowRunState.Cancel });
  });

  it("uses the shared HTTP error handler for rejected cancellation requests", async () => {
    const response = { response: { status: 403 } };
    const error = new ForbiddenError();
    vi.spyOn(workloadServiceApi.workflowsApi, "setWorkflowRunState").mockRejectedValue(response);
    const handleError = vi.spyOn(httpService, "handleHttpError").mockImplementation(() => {
      throw error;
    });

    await expect(workflowService.cancelWorkflow("workflow-id")).rejects.toBe(error);
    expect(handleError).toHaveBeenCalledExactlyOnceWith(response);
  });

  it("retains successful cancellations and the error for each failed workflow", async () => {
    const cancel = vi
      .spyOn(workloadServiceApi.workflowsApi, "setWorkflowRunState")
      .mockResolvedValueOnce({} as never)
      .mockRejectedValueOnce({ response: { status: 403 } })
      .mockResolvedValueOnce({} as never);
    vi.spyOn(httpService, "handleHttpError").mockImplementation(() => {
      throw new ForbiddenError("Workflow update permission is required");
    });

    expect(await workflowService.cancelWorkflows(["first", "denied", "last"])).toEqual({
      succeeded: ["first", "last"],
      failed: [{ id: "denied", code: 403, message: "Workflow update permission is required" }],
    });
    expect(cancel).toHaveBeenCalledTimes(3);
    for (const id of ["first", "denied", "last"]) {
      expect(cancel).toHaveBeenCalledWith(id, { value: WorkflowRunState.Cancel });
    }
  });

  it("does not send requests for an empty cancellation selection", async () => {
    const cancel = vi.spyOn(workloadServiceApi.workflowsApi, "setWorkflowRunState");

    expect(await workflowService.cancelWorkflows([])).toEqual({ succeeded: [], failed: [] });
    expect(cancel).not.toHaveBeenCalled();
  });
});
