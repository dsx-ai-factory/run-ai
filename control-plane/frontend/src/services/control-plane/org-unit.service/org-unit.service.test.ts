/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { beforeEach, describe, expect, it, vi } from "vitest";

const batchDeleteReportsMock = vi.fn();
const simulateMock = vi.fn();
const departmentMock = vi.fn();
const batchPatchProjectsMock = vi.fn();
const batchPatchDepartmentsMock = vi.fn();

vi.mock("@/services/infra/client-apis/org-unit-service-api/org-unit-service-api", () => ({
  orgUnitServiceApi: {
    orgUnitApi: { simulateNodePoolFairShare: (...args: unknown[]) => simulateMock(...args) },
    departmentsApi: {
      getDepartment: (...args: unknown[]) => departmentMock(...args),
      batchPatchDepartmentNodePoolResources: (...args: unknown[]) => batchPatchDepartmentsMock(...args),
    },
    projectsApi: {
      batchPatchProjectNodePoolResources: (...args: unknown[]) => batchPatchProjectsMock(...args),
    },
    reportsApi: {
      batchDeleteReports: (...args: unknown[]) => batchDeleteReportsMock(...args),
    },
  },
}));

import { orgUnitService } from "./org-unit.service";
import { createPinia, setActivePinia } from "pinia";
import { CanceledError } from "axios";

describe("orgUnitService.batchDeleteReports", () => {
  beforeEach(() => {
    batchDeleteReportsMock.mockReset();
    batchDeleteReportsMock.mockResolvedValue({ data: { id: "batch-1", accepted: [], failed: [] } });
  });

  function sentPayload(): { ids: unknown } {
    return batchDeleteReportsMock.mock.calls[0][0] as { ids: unknown };
  }

  // A Set serializes to {} rather than a JSON array, so the payload has to be a
  // real array or the backend receives no ids at all.
  it("sends ids as a JSON array, not a Set", async () => {
    await orgUnitService.batchDeleteReports(["id-1", "id-2"]);

    expect(JSON.parse(JSON.stringify(sentPayload()))).toEqual({ ids: ["id-1", "id-2"] });
  });

  it("drops duplicate ids", async () => {
    await orgUnitService.batchDeleteReports(["id-1", "id-2", "id-1"]);

    expect(JSON.parse(JSON.stringify(sentPayload()))).toEqual({ ids: ["id-1", "id-2"] });
  });

  it("returns the batch response body", async () => {
    batchDeleteReportsMock.mockResolvedValue({
      data: { id: "batch-9", accepted: ["id-1"], failed: [{ id: "id-2", code: 403, message: "nope" }] },
    });

    const response = await orgUnitService.batchDeleteReports(["id-1", "id-2"]);

    expect(response.accepted).toEqual(["id-1"]);
    expect(response.failed).toHaveLength(1);
  });
});

describe("orgUnitService scheduling API boundaries", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    simulateMock.mockReset();
    departmentMock.mockReset();
  });
  it("preserves simulation validation status and server message", async () => {
    simulateMock.mockRejectedValue({ response: { status: 400, data: { message: "Limit below quota" } } });
    await expect(
      orgUnitService.simulateNodePoolFairShare("p", {
        nodePool: {
          capacity: { gpu: 64 },
          schedulingCapabilities: { quota: false, ranks: false, adjustableWeights: true, limits: false },
        },
        orgUnitType: "department",
        orgUnits: [{ id: "a" }],
      }),
    ).rejects.toMatchObject({ statusCode: 400, message: "Limit below quota" });
  });
  it("preserves cancellation instead of normalizing an intentional abort", async () => {
    const aborted = new CanceledError("canceled");
    simulateMock.mockRejectedValue(aborted);
    await expect(
      orgUnitService.simulateNodePoolFairShare("p", {
        nodePool: {
          capacity: { gpu: 64 },
          schedulingCapabilities: { quota: false, ranks: false, adjustableWeights: true, limits: false },
        },
        orgUnitType: "department",
        orgUnits: [{ id: "a" }],
      }),
    ).rejects.toBe(aborted);
  });
  it("resolves child quota by pool identity and keeps missing data distinct from an empty department", async () => {
    departmentMock.mockResolvedValue({
      data: {
        clusterId: "c",
        children: [],
        projectsAggregatedResources: [{ nodePool: { id: "p", name: "pool" }, gpu: { deserved: 7 } }],
      },
    });
    await expect(
      orgUnitService.getDepartmentSubordinateGpuQuota("a", { nodePoolId: "p", clusterId: "c" }),
    ).resolves.toBe(7);
    await expect(orgUnitService.getDepartmentSubordinateGpuQuota("a", { nodePoolName: "pool" })).resolves.toBe(7);
    departmentMock.mockResolvedValue({ data: { clusterId: "c", children: [] } });
    await expect(orgUnitService.getDepartmentSubordinateGpuQuota("a", { nodePoolId: "p" })).resolves.toBeUndefined();
    await expect(
      orgUnitService.getDepartmentSubordinateGpuQuota("a", { nodePoolId: "p", emptyChildrenAsZero: true }),
    ).resolves.toBe(0);
    departmentMock.mockResolvedValue({ data: { clusterId: "other", children: [] } });
    await expect(
      orgUnitService.getDepartmentSubordinateGpuQuota("a", { nodePoolId: "p", clusterId: "c" }),
    ).rejects.toThrow("Department does not belong to this cluster.");
  });
});

describe("orgUnitService batch node pool patches", () => {
  const request = { patchRequests: [{ orgUnitId: "p-1", nodePoolId: "17", resources: { gpu: { deserved: 4 } } }] };
  const allRowsFailed = {
    response: {
      status: 500,
      data: {
        succeeded: [],
        failed: [{ payload: request.patchRequests[0], message: "exceeds the department's quota" }],
      },
    },
  };

  beforeEach(() => {
    setActivePinia(createPinia());
    batchPatchProjectsMock.mockReset().mockRejectedValue(allRowsFailed);
    batchPatchDepartmentsMock.mockReset().mockRejectedValue(allRowsFailed);
  });

  it("returns the row failures when every row failed and the caller reports them", async () => {
    await expect(
      orgUnitService.batchPatchProjectNodePoolResources(request, { resolveRowFailures: true }),
    ).resolves.toEqual(allRowsFailed.response.data);
    await expect(
      orgUnitService.batchPatchDepartmentNodePoolResources(request, { resolveRowFailures: true }),
    ).resolves.toEqual(allRowsFailed.response.data);
  });

  it("still throws for callers that don't report row failures", async () => {
    await expect(orgUnitService.batchPatchProjectNodePoolResources(request)).rejects.toBeDefined();
    await expect(orgUnitService.batchPatchDepartmentNodePoolResources(request)).rejects.toBeDefined();
  });

  it("throws an error that carries no row failures", async () => {
    batchPatchProjectsMock.mockRejectedValue({ response: { status: 500, data: { message: "boom" } } });

    await expect(
      orgUnitService.batchPatchProjectNodePoolResources(request, { resolveRowFailures: true }),
    ).rejects.toBeDefined();
  });
});

describe("orgUnitService node pool resources write order", () => {
  const firstRequest = { patchRequests: [{ orgUnitId: "p1", nodePoolId: "np1" }] };
  const secondRequest = { patchRequests: [{ orgUnitId: "p1", nodePoolId: "np2" }] };

  beforeEach(() => {
    batchPatchProjectsMock.mockReset();
    batchPatchDepartmentsMock.mockReset();
    batchPatchDepartmentsMock.mockResolvedValue({ data: {} });
  });

  it("sends a later write only after the earlier one settled", async () => {
    let finishFirst: (response: { data: object }) => void = () => undefined;
    batchPatchProjectsMock
      .mockReturnValueOnce(new Promise((resolve) => (finishFirst = resolve)))
      .mockResolvedValueOnce({ data: {} });

    const first = orgUnitService.batchPatchProjectNodePoolResources(firstRequest);
    const second = orgUnitService.batchPatchProjectNodePoolResources(secondRequest);
    const department = orgUnitService.batchPatchDepartmentNodePoolResources(secondRequest);
    await Promise.resolve();
    await Promise.resolve();

    expect(batchPatchProjectsMock).toHaveBeenCalledTimes(1);
    expect(batchPatchDepartmentsMock).not.toHaveBeenCalled();

    finishFirst({ data: {} });
    await Promise.all([first, second, department]);

    expect(batchPatchProjectsMock.mock.calls.map(([request]) => request)).toEqual([firstRequest, secondRequest]);
    expect(batchPatchDepartmentsMock).toHaveBeenCalledTimes(1);
  });

  it("sends the next write after an earlier one failed", async () => {
    batchPatchProjectsMock.mockRejectedValueOnce(new Error("boom")).mockResolvedValueOnce({ data: { failed: [] } });

    await expect(orgUnitService.batchPatchProjectNodePoolResources(firstRequest)).rejects.toBeDefined();
    await expect(orgUnitService.batchPatchProjectNodePoolResources(secondRequest)).resolves.toEqual({ failed: [] });
  });
});
