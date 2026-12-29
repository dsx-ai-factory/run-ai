/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, expect, it } from "vitest";
import type { Nodepool } from "@/swagger-models/cluster-service-client";
import type { SchedulingDraft } from "@/models/node-pool-scheduling.model";
import { ESchedulingMode } from "@/models/scheduling-mode.model";
import { Units, type ProjectNodePoolResources } from "@/swagger-models/org-unit-service-client";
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

  describe("project rows", () => {
    const projectPool = (capabilities: Partial<Nodepool["schedulingCapabilities"]>) =>
      ({
        ...pool,
        schedulingCapabilities: { quota: true, ranks: true, adjustableWeights: true, limits: true, ...capabilities },
      }) as Nodepool;
    const projectRow = (resources: ProjectNodePoolResources["resources"]) =>
      [{ orgUnitId: "a", resources }] as ProjectNodePoolResources[];
    const projectPatches = (
      capabilities: Partial<Nodepool["schedulingCapabilities"]>,
      edit: Omit<SchedulingDraft["departments"][string], "id">,
      resources: ProjectNodePoolResources["resources"],
    ) => {
      const saved = projectPool(capabilities);
      return buildDepartmentSchedulingPatches(
        saved,
        { ...draft({ a: { id: "a", ...edit } }), capabilities: saved.schedulingCapabilities },
        saved.schedulingCapabilities,
        projectRow(resources),
      );
    };

    it("sends a project's saved GPU fields with the edited one", () => {
      const saved = { gpu: { deserved: 4, limit: 8, overQuotaWeight: 3 } };

      expect(projectPatches({}, { quota: 5 }, saved)[0]?.resources?.gpu).toEqual({
        deserved: 5,
        limit: 8,
        overQuotaWeight: 3,
      });
      expect(projectPatches({}, { limit: 6 }, saved)[0]?.resources?.gpu).toEqual({
        deserved: 4,
        limit: 6,
        overQuotaWeight: 3,
      });
      expect(projectPatches({}, { weight: 7 }, saved)[0]?.resources?.gpu).toEqual({
        deserved: 4,
        limit: 8,
        overQuotaWeight: 7,
      });
    });

    it("sends a project's saved GPU fields with a rank change", () => {
      expect(projectPatches({}, { rank: "High" }, { gpu: { deserved: 4, limit: 8, overQuotaWeight: 3 } })).toEqual([
        {
          orgUnitId: "a",
          nodePoolId: "pool-1",
          rank: "High",
          resources: { gpu: { deserved: 4, limit: 8, overQuotaWeight: 3 } },
        },
      ]);
    });

    it("sends an unset saved limit as unlimited", () => {
      expect(projectPatches({}, { quota: 5 }, { gpu: { deserved: 4, overQuotaWeight: 3 } })[0]?.resources?.gpu).toEqual({
        deserved: 5,
        limit: -1,
        overQuotaWeight: 3,
      });
    });

    it("leaves out the saved fields of capabilities that are off", () => {
      const saved = { gpu: { deserved: 4, limit: 8, overQuotaWeight: 3 } };

      expect(
        projectPatches({ limits: false, adjustableWeights: false }, { quota: 5 }, saved)[0]?.resources?.gpu,
      ).toEqual({ deserved: 5 });
    });

    it("keeps a saved limit on a pool that reports no limits capability", () => {
      const saved = { gpu: { deserved: 4, limit: 8, overQuotaWeight: 3 } };

      expect(projectPatches({ limits: undefined }, { quota: 5 }, saved)[0]?.resources?.gpu).toEqual({
        deserved: 5,
        limit: 8,
        overQuotaWeight: 3,
      });
    });

    it("sends nothing for an edit the pool doesn't support", () => {
      expect(
        projectPatches({ limits: false }, { limit: 6 }, { gpu: { deserved: 4, limit: 8, overQuotaWeight: 3 } }),
      ).toEqual([]);
    });

    it("keeps department patches to the edited fields", () => {
      const saved = projectPool({});

      expect(
        buildDepartmentSchedulingPatches(
          saved,
          { ...draft({ a: { id: "a", quota: 5 } }), capabilities: saved.schedulingCapabilities },
          saved.schedulingCapabilities,
        ),
      ).toEqual([{ orgUnitId: "a", nodePoolId: "pool-1", resources: { gpu: { deserved: 5 } } }]);
    });

    describe("CPU and memory limits", () => {
      const saved = {
        gpu: { deserved: 4, limit: -1, overQuotaWeight: 3 },
        cpu: { deserved: 2000, limit: null, overQuotaWeight: 2 },
        memory: { deserved: 512, limit: null, overQuotaWeight: 2, units: Units.Gb },
      };

      it("caps them at their quota when the new GPU limit ends over-quota", () => {
        expect(projectPatches({ cpuQuota: true }, { limit: 4 }, saved)[0]?.resources).toEqual({
          gpu: { deserved: 4, limit: 4, overQuotaWeight: 3 },
          cpu: { deserved: 2000, limit: 2000, overQuotaWeight: 2 },
          memory: { deserved: 512, limit: 512, overQuotaWeight: 2, units: Units.Gb },
        });
      });

      it("lifts them when the new GPU values allow over-quota", () => {
        const capped = {
          gpu: { deserved: 4, limit: 4, overQuotaWeight: 3 },
          cpu: { ...saved.cpu, limit: 2000 },
          memory: { ...saved.memory, limit: 512 },
        };

        expect(projectPatches({ cpuQuota: true }, { limit: null }, capped)[0]?.resources).toMatchObject({
          cpu: { deserved: 2000, limit: -1 },
          memory: { deserved: 512, limit: -1 },
        });
        expect(projectPatches({ cpuQuota: true }, { quota: 2 }, capped)[0]?.resources).toMatchObject({
          cpu: { deserved: 2000, limit: -1 },
          memory: { deserved: 512, limit: -1 },
        });
      });

      it("leaves out the weights when the pool sets them automatically", () => {
        expect(projectPatches({ cpuQuota: true, adjustableWeights: false }, { limit: 4 }, saved)[0]?.resources).toEqual({
          gpu: { deserved: 4, limit: 4 },
          cpu: { deserved: 2000, limit: 2000 },
          memory: { deserved: 512, limit: 512, units: Units.Gb },
        });
      });

      it("skips a resource the row has no quota for", () => {
        const withoutMemory = { gpu: saved.gpu, cpu: saved.cpu, memory: null };

        expect(projectPatches({ cpuQuota: true }, { limit: 4 }, withoutMemory)[0]?.resources).toEqual({
          gpu: { deserved: 4, limit: 4, overQuotaWeight: 3 },
          cpu: { deserved: 2000, limit: 2000, overQuotaWeight: 2 },
        });
      });

      it("stays out of pools without CPU quota", () => {
        expect(projectPatches({ cpuQuota: false }, { limit: 4 }, saved)[0]?.resources).toEqual({
          gpu: { deserved: 4, limit: 4, overQuotaWeight: 3 },
        });
      });
    });
  });
});
