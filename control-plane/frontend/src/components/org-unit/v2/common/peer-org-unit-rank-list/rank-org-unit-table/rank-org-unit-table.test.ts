/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { describe, expect, it, vi } from "vitest";
import { mount } from "@vue/test-utils";

const TableStub = vi.hoisted(() => ({ component: undefined as unknown }));
vi.mock("@/components/common/runai-table", async () => {
  const { defineComponent: define, h: render } = await import("vue");
  TableStub.component = define({
    name: "RunaiTable",
    props: { rows: { type: Array, default: () => [] } },
    setup: () => () => render("div"),
  });
  return { RunaiTable: TableStub.component };
});
vi.mock("@/components/common/runai-table/runai-table-no-data", () => ({ RunaiTableNoData: { render: () => null } }));

import RankOrgUnitTable from "./rank-org-unit-table.vue";
import type { DepartmentNodePoolResources } from "@/swagger-models/org-unit-service-client";
import { EQuotaEntity } from "@/models/resource.model";

const department = (id: string, gpu: { deserved?: number | null; overQuotaWeight?: number | null }) =>
  ({
    id,
    orgUnitId: id,
    orgUnitName: id,
    nodePoolId: "np-1",
    nodePoolName: "default",
    clusterId: "c",
    rank: "Medium",
    resources: { gpu },
  }) as DepartmentNodePoolResources;

interface IRow {
  weight: number | null;
  chartWeight: number | null;
}

const tableOf = (
  props: { isOverQuotaPriorityEnabled: boolean; adjustableWeights?: boolean },
  orgUnits: DepartmentNodePoolResources[],
) =>
  mount(RankOrgUnitTable, {
    props: { orgUnits, nodePoolId: "np-1", totalWeightInRank: 0.02, entityType: EQuotaEntity.department, ...props },
  }).findComponent({ name: "RunaiTable" });

const rowsOf = (...args: Parameters<typeof tableOf>) => tableOf(...args).props("rows") as IRow[];

describe("RankOrgUnitTable", () => {
  it("charts rows by quota when weights aren't adjustable, so zero-quota peers split the rank evenly", () => {
    const rows = rowsOf({ isOverQuotaPriorityEnabled: false }, [
      department("a", { deserved: 0, overQuotaWeight: 0 }),
      department("b", { deserved: 0, overQuotaWeight: 0 }),
      department("c", { deserved: -1, overQuotaWeight: -1 }),
      department("d", { deserved: null, overQuotaWeight: null }),
      department("e", { deserved: -5, overQuotaWeight: -5 }),
    ]);

    expect(rows.map((row) => row.chartWeight)).toEqual([0.01, 0.01, -1, 1, 0]);
  });

  it("charts the weight the scheduler uses and keeps the stored weight for edits when weights are adjustable", () => {
    const rows = rowsOf({ isOverQuotaPriorityEnabled: true }, [
      department("a", { deserved: 0, overQuotaWeight: null }),
      department("b", { deserved: 0, overQuotaWeight: 2 }),
      department("c", { deserved: 0, overQuotaWeight: 0 }),
      department("d", { deserved: -1, overQuotaWeight: -1 }),
    ]);

    expect(rows.map((row) => row.chartWeight)).toEqual([1, 2, 0, -1]);
    expect(rows.map((row) => row.weight)).toEqual([null, 2, 0, -1]);
  });

  it("follows the node pool's adjustable weights over the tenant's setting", () => {
    const zeroQuotaPeers = [
      department("a", { deserved: 0, overQuotaWeight: 0 }),
      department("b", { deserved: 0, overQuotaWeight: 0 }),
    ];

    const fixedPool = rowsOf({ isOverQuotaPriorityEnabled: true, adjustableWeights: false }, zeroQuotaPeers);
    expect(fixedPool.map((row) => row.chartWeight)).toEqual([0.01, 0.01]);

    const adjustablePool = rowsOf({ isOverQuotaPriorityEnabled: false, adjustableWeights: true }, [
      department("a", { deserved: 4, overQuotaWeight: null }),
    ]);
    expect(adjustablePool.map((row) => row.chartWeight)).toEqual([1]);
  });

  it("charts a pending weight", () => {
    const table = mount(RankOrgUnitTable, {
      props: {
        orgUnits: [department("a", { deserved: 0, overQuotaWeight: null })],
        nodePoolId: "np-1",
        totalWeightInRank: 5,
        entityType: EQuotaEntity.department,
        isOverQuotaPriorityEnabled: true,
        pendingWeightChanges: new Map([["a", { newWeight: 5, originalWeight: null }]]),
      },
    }).findComponent({ name: "RunaiTable" });

    expect(table.props("rows")).toMatchObject([{ weight: 5, chartWeight: 5 }]);
  });
});
