/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { ESchedulingMode } from "@/models/scheduling-mode.model";
import { describe, it, expect, vi } from "vitest";
import { buildSchedulingSave } from "@/utils/node-pool-scheduling.util/node-pool-scheduling-save.util";
import type { Nodepool } from "@/swagger-models/cluster-service-client/index";
import type { SchedulingDraft } from "@/models/node-pool-scheduling.model";
import {
  switchingToCustomWeights,
  useNodePoolSchedulingSave,
} from "@/composables/node-pool/use-node-pool-scheduling-save.composable";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
function createSchedulingSaver(
  transport: {
    patchPool: typeof clusterService.patchNodepool;
    patchDepartments: typeof orgUnitService.batchPatchDepartmentNodePoolResources;
  },
  initialPool = pool,
) {
  vi.spyOn(clusterService, "patchNodepool").mockImplementation(transport.patchPool);
  vi.spyOn(orgUnitService, "batchPatchDepartmentNodePoolResources").mockImplementation(transport.patchDepartments);
  return useNodePoolSchedulingSave(() => initialPool);
}
const pool = {
  id: "17",
  schedulingCapabilities: { quota: false, ranks: false, adjustableWeights: true, cpuQuota: false, limits: false },
  schedulingConfiguration: { gpuPodsPlacementStrategy: { node: "spread" } },
} as Nodepool;
const draft = (): SchedulingDraft => ({
  mode: ESchedulingMode.Proportional,
  automaticWeights: false,
  cpuQuota: false,
  departments: { a: { id: "a", weight: 3, quota: 8, limit: 9, rank: "High" } },
});
const success = (ids: string[]) => ({
  id: "batch",
  succeeded: ids.map((orgUnitId) => ({
    id: orgUnitId,
    orgUnitId,
    orgUnitName: orgUnitId,
    clusterId: "cluster",
    nodePoolId: "17",
    nodePoolName: "pool",
    rank: "High",
    resources: {},
  })),
  totalRequested: ids.length,
  totalSuccessful: ids.length,
  totalFailed: 0,
});
describe("scheduling persistence", () => {
  it("leaves the weight reset to the server when switching to Custom weights, then applies explicit edits", async () => {
    const automatic = {
      ...pool,
      clusterId: "cluster",
      schedulingCapabilities: { ranks: true, limits: false, cpuQuota: false, quota: true, adjustableWeights: false },
    };
    const input = { ...draft(), mode: ESchedulingMode.Guaranteed, departments: { a: { id: "a", weight: 6 } } };
    const patchPool = vi.fn(async (_id, update) => ({ ...automatic, ...update }));
    const patchProjects = vi.spyOn(orgUnitService, "batchPatchProjectNodePoolResources");
    const patchDepartments = vi.fn(async () => success(["a"]));
    try {
      const saver = createSchedulingSaver({ patchPool, patchDepartments }, automatic);
      const saved = await saver.save(input);

      expect(saved.schedulingCapabilities?.adjustableWeights).toBe(true);
      expect(patchPool).toHaveBeenCalledTimes(1);
      expect(patchDepartments).toHaveBeenCalledExactlyOnceWith(
        { patchRequests: [{ orgUnitId: "a", nodePoolId: "17", resources: { gpu: { overQuotaWeight: 6 } } }] },
        { resolveRowFailures: true },
      );
      expect(patchProjects).not.toHaveBeenCalled();
    } finally {
      patchProjects.mockRestore();
    }
  });
  it.each([
    { name: "Automatic to Custom with quota", saved: { quota: true, adjustableWeights: false }, want: true },
    {
      name: "no quota and no weights to Custom with quota",
      saved: { quota: false, adjustableWeights: false },
      want: true,
    },
    {
      name: "weights without quota to Custom with quota",
      saved: { quota: false, adjustableWeights: true },
      want: false,
    },
    { name: "Custom with quota kept", saved: { quota: true, adjustableWeights: true }, want: false },
  ])("treats $name as a weight reset the server runs", ({ saved, want }) => {
    expect(switchingToCustomWeights(saved, { quota: true, adjustableWeights: true })).toBe(want);
  });
  it.each(["saved-topology", null, undefined])(
    "omits topology from a scheduling-only PATCH even when the form loaded %s",
    (networkTopologyId) => {
      expect(buildSchedulingSave({ ...pool, networkTopologyId }, draft()).pool).not.toHaveProperty("networkTopologyId");
    },
  );
  it.each([ESchedulingMode.Unknown, ESchedulingMode.Custom])("does not save unsupported mode %s", (mode) => {
    expect(() => buildSchedulingSave(pool, { ...draft(), mode })).toThrow(/supported scheduling mode/);
  });
  it("maps only active resource fields and preserves unrelated pool settings", () => {
    const result = buildSchedulingSave(pool, draft());
    expect(result.departments).toEqual([
      { orgUnitId: "a", nodePoolId: "17", resources: { gpu: { overQuotaWeight: 3 } } },
    ]);
    expect(result.pool.schedulingConfiguration).not.toHaveProperty("gpuPodsPlacementStrategy");
    expect(result.pool).not.toHaveProperty("labelKey");
  });
  it.each([ESchedulingMode.Proportional, ESchedulingMode.Ranked])(
    "saves active limits independently of quota in %s",
    (mode) => {
      const input = {
        ...draft(),
        mode,
        cpuQuota: true,
        maxAllocation: true,
        departments: { a: { id: "a", quota: 8, limit: 2 }, b: { id: "b", limit: null } },
      };
      const active = buildSchedulingSave(pool, input);
      expect(active.pool.schedulingCapabilities).toMatchObject({ limits: true, quota: false, cpuQuota: false });
      expect(active.departments.map((department) => department.resources?.gpu)).toEqual([{ limit: 2 }, { limit: -1 }]);
      const inactive = buildSchedulingSave(pool, { ...input, maxAllocation: false });
      expect(inactive.pool.schedulingCapabilities?.limits).toBe(false);
      expect(inactive.departments).toEqual([]);
    },
  );
  it("rejects downgrade or invalid durations before any writes", () => {
    expect(() =>
      buildSchedulingSave(
        {
          ...pool,
          schedulingCapabilities: { adjustableWeights: true, ranks: false, quota: true, cpuQuota: false, limits: false },
        },
        draft(),
      ),
    ).toThrow(/downgrade/);
    expect(() => buildSchedulingSave(pool, { ...draft(), minimumRuntime: { Days: -1 } })).toThrow(/duration/);
  });
  it("omits stale fairshare fields when disabled and rejects negative fractional limits", () => {
    const saved = {
      ...pool,
      schedulingConfiguration: { timeBasedFairShare: { enabled: true, historicalUsageWeight: 2, windowDuration: "7d" } },
    };
    expect(
      buildSchedulingSave(saved, { ...draft(), timeFairshare: false, historicalWeight: 2 }).pool.schedulingConfiguration
        ?.timeBasedFairShare,
    ).toEqual({ enabled: false });
    expect(() =>
      buildSchedulingSave(pool, {
        ...draft(),
        mode: ESchedulingMode.Guaranteed,
        maxAllocation: true,
        departments: { a: { id: "a", limit: -0.5 } },
      }),
    ).toThrow(/Maximum allocation/);
  });
  it("saves pool first and retries only unsuccessful department patches, preserving draft", async () => {
    const update = vi.fn().mockImplementation(async (_id, payload) => ({ ...pool, ...payload }));
    const batch = vi
      .fn()
      .mockResolvedValueOnce({
        ...success(["a"]),
        totalRequested: 2,
        totalFailed: 1,
        failed: [{ payload: { orgUnitId: "b", nodePoolId: "17" }, message: "quota conflict" }],
      })
      .mockResolvedValueOnce(success(["b"]));
    const saver = createSchedulingSaver({ patchPool: update, patchDepartments: batch });
    const value = draft();
    value.departments.b = { id: "b", weight: 4 };
    const before = JSON.stringify(value);
    await expect(saver.save(value)).rejects.toThrow(/quota conflict/);
    await saver.save(value);
    expect(update).toHaveBeenCalledTimes(1);
    expect(batch.mock.calls[1][0].patchRequests.map((row: { orgUnitId: string }) => row.orgUnitId)).toEqual(["b"]);
    expect(update.mock.invocationCallOrder[0]).toBeLessThan(batch.mock.invocationCallOrder[0]);
    expect(JSON.stringify(value)).toBe(before);
  });
  it("chunks department patches at 100 and does not write them when pool update fails", async () => {
    const value = draft();
    value.departments = Object.fromEntries(
      Array.from({ length: 201 }, (_, i) => [String(i), { id: String(i), weight: 2 }]),
    );
    const update = vi
      .fn()
      .mockRejectedValueOnce(new Error("permission denied"))
      .mockImplementation(async (_id, payload) => ({ ...pool, ...payload }));
    const batch = vi
      .fn()
      .mockImplementation(async (request) =>
        success(request.patchRequests.map((r: { orgUnitId: string }) => r.orgUnitId)),
      );
    const saver = createSchedulingSaver({ patchPool: update, patchDepartments: batch });
    await expect(saver.save(value)).rejects.toThrow(/permission denied/);
    expect(batch).not.toHaveBeenCalled();
    await saver.save(value);
    expect(batch.mock.calls.map((c) => c[0].patchRequests.length)).toEqual([100, 100, 1]);
  });
  it("rejects a server that ignores capabilities and suppresses duplicate submissions", async () => {
    let finish!: (value: Nodepool) => void;
    const update = vi.fn(() => new Promise<Nodepool>((resolve) => (finish = resolve)));
    const batch = vi.fn();
    const saver = createSchedulingSaver({ patchPool: update, patchDepartments: batch });
    const value = { ...draft(), mode: ESchedulingMode.Ranked as const };
    const pending = saver.save(value);
    await expect(saver.save(value)).rejects.toThrow(/already/);
    finish(pool);
    await expect(pending).rejects.toThrow(/capabilities/);
    expect(batch).not.toHaveBeenCalled();
  });

  it.each([
    [{ Days: 7, Hours: 0, Minutes: 0 }, "7d"],
    [{ Days: 0, Hours: 2, Minutes: 30 }, "2h30m"],
    [{ Days: 0, Hours: 0, Minutes: 0 }, "0"],
  ])("saves historical windows using the API-supported minute/hour/day units: %j", (historicalWindow, expected) => {
    const actual = buildSchedulingSave(pool, {
      ...draft(),
      timeFairshare: true,
      historicalWeight: 1,
      historicalWindow,
    }).pool.schedulingConfiguration?.timeBasedFairShare?.windowDuration;
    expect(actual).toBe(expected);
  });
  it("does not silently discard nonzero seconds in a historical window", () => {
    expect(() =>
      buildSchedulingSave(pool, {
        ...draft(),
        timeFairshare: true,
        historicalWindow: { Minutes: 1, Seconds: 30 },
      }),
    ).toThrow(/historical usage window/i);
  });
  it("persists a fractional runtime change from saved whole seconds", () => {
    const saved = { ...pool, schedulingConfiguration: { minGuaranteedRuntime: "5s" } };
    const actual = buildSchedulingSave(saved, { ...draft(), minimumRuntime: { Seconds: 0.5 } });
    expect(actual.pool.schedulingConfiguration?.minGuaranteedRuntime).toBe("0.5s");
  });
  it.each([
    ["0.5h", { Minutes: 30 }],
    ["2w", { Days: 14 }],
    ["500ms", { Seconds: 0.5 }],
  ])("keeps a semantically unchanged saved runtime %s untouched", (minGuaranteedRuntime, minimumRuntime) => {
    const saved = { ...pool, schedulingConfiguration: { minGuaranteedRuntime } };
    expect(buildSchedulingSave(saved, { ...draft(), minimumRuntime }).pool.schedulingConfiguration).not.toHaveProperty(
      "minGuaranteedRuntime",
    );
  });
  it("persists changing a saved runtime to zero", () => {
    const saved = { ...pool, schedulingConfiguration: { minGuaranteedRuntime: "1h" } };
    expect(
      buildSchedulingSave(saved, { ...draft(), minimumRuntime: { Hours: 0 } }).pool.schedulingConfiguration,
    ).toHaveProperty("minGuaranteedRuntime", "0");
  });

  it("preserves an equivalent saved historical window without rewriting its units", () => {
    const saved = {
      ...pool,
      schedulingConfiguration: { timeBasedFairShare: { enabled: true, windowDuration: "0.5h" } },
    };
    const actual = buildSchedulingSave(saved, {
      ...draft(),
      timeFairshare: true,
      historicalWindow: { Minutes: 30 },
    });
    expect(actual.pool.schedulingConfiguration?.timeBasedFairShare?.windowDuration).toBe("0.5h");
  });
  it("retains fractional minutes in the historical window instead of truncating them", () => {
    const actual = buildSchedulingSave(pool, {
      ...draft(),
      timeFairshare: true,
      historicalWindow: { Minutes: 0.5 },
    });
    expect(actual.pool.schedulingConfiguration?.timeBasedFairShare?.windowDuration).toBe("0.5m");
  });
});
