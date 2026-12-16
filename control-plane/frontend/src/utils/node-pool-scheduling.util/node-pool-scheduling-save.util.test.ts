/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, expect, it } from "vitest";
import type { Nodepool } from "@/swagger-models/cluster-service-client";
import type { SchedulingDraft } from "@/models/node-pool-scheduling.model";
import { ESchedulingMode } from "@/models/scheduling-mode.model";
import {
  buildDepartmentSchedulingPatches,
  buildSchedulingSave,
} from "@/utils/node-pool-scheduling.util/node-pool-scheduling-save.util";
import { savedSchedulingDraft } from "@/utils/node-pool-scheduling.util/saved-scheduling-draft.util";

const pool = {
  id: "pool-1",
  clusterId: "cluster-1",
  schedulingCapabilities: { quota: true, ranks: true, adjustableWeights: false, limits: true, cpuQuota: false },
} as Nodepool;

const draft = (departments: SchedulingDraft["departments"], mode?: ESchedulingMode): SchedulingDraft => ({
  mode,
  automaticWeights: true,
  cpuQuota: false,
  maxAllocation: true,
  capabilities: pool.schedulingCapabilities,
  departments,
});

it("reopens a migrated pool with automatic weights and accepts its first department quota", () => {
  const reopened = savedSchedulingDraft(pool.schedulingCapabilities);
  expect(reopened.mode).toBe(ESchedulingMode.Guaranteed);
  expect(reopened.automaticWeights).toBe(true);

  reopened.departments = { a: { id: "a", quota: 2 } };
  const saved = buildSchedulingSave(pool, reopened);
  expect(saved.pool.schedulingCapabilities).toEqual(pool.schedulingCapabilities);
  expect(saved.departments).toEqual([{ orgUnitId: "a", nodePoolId: "pool-1", resources: { gpu: { deserved: 2 } } }]);
});

describe("buildDepartmentSchedulingPatches", () => {
  it("follows the capabilities it's given over the ones the draft's mode implies", () => {
    const ranksOnly = { ranks: true, quota: false, adjustableWeights: false, limits: false };
    const edits = draft({ a: { id: "a", weight: 5, rank: "High" } }, ESchedulingMode.Ranked);

    expect(buildDepartmentSchedulingPatches(pool, edits)[0]?.resources?.gpu).toEqual({ overQuotaWeight: 5 });
    expect(buildDepartmentSchedulingPatches(pool, edits, ranksOnly)).toEqual([
      { orgUnitId: "a", nodePoolId: "pool-1", rank: "High", resources: { gpu: {} } },
    ]);
  });

  it("patches only the fields the pool supports", () => {
    const patches = buildDepartmentSchedulingPatches(
      pool,
      draft({ a: { id: "a", quota: 3, weight: 9, limit: null, rank: "VeryHigh" } }, ESchedulingMode.Guaranteed),
    );

    expect(patches).toEqual([
      {
        orgUnitId: "a",
        nodePoolId: "pool-1",
        rank: "VeryHigh",
        resources: { gpu: { deserved: 3, limit: -1 } },
      },
    ]);
  });

  it("works without a chosen mode, using the pool's saved capabilities", () => {
    expect(buildDepartmentSchedulingPatches(pool, draft({ a: { id: "a", quota: 2 } }))).toEqual([
      { orgUnitId: "a", nodePoolId: "pool-1", resources: { gpu: { deserved: 2 } } },
    ]);
  });

  it("rejects invalid values", () => {
    expect(() =>
      buildDepartmentSchedulingPatches(pool, draft({ a: { id: "a", quota: -2 } }, ESchedulingMode.Guaranteed)),
    ).toThrow();
  });

  it("is the department part of the node pool save", () => {
    const edits = draft({ a: { id: "a", quota: 3 } }, ESchedulingMode.Guaranteed);

    expect(buildSchedulingSave(pool, edits).departments).toEqual(buildDepartmentSchedulingPatches(pool, edits));
  });
});
