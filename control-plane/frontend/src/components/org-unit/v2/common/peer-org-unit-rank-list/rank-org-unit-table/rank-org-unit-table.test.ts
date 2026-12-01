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

const rowWeights = (isOverQuotaPriorityEnabled: boolean, orgUnits: DepartmentNodePoolResources[]) =>
  (
    mount(RankOrgUnitTable, {
      props: {
        orgUnits,
        nodePoolId: "np-1",
        totalWeightInRank: 0.02,
        entityType: EQuotaEntity.department,
        isOverQuotaPriorityEnabled,
      },
    })
      .findComponent({ name: "RunaiTable" })
      .props("rows") as { weight: number | null }[]
  ).map((row) => row.weight);

describe("RankOrgUnitTable", () => {
  it("weighs rows by quota when weights aren't adjustable, so zero-quota peers split the rank evenly", () => {
    const weights = rowWeights(false, [
      department("a", { deserved: 0, overQuotaWeight: 0 }),
      department("b", { deserved: 0, overQuotaWeight: 0 }),
      department("c", { deserved: -1, overQuotaWeight: -1 }),
      department("d", { deserved: null, overQuotaWeight: null }),
    ]);

    expect(weights).toEqual([0.01, 0.01, -1, 1]);
  });

  it("keeps the stored weight when weights are adjustable", () => {
    expect(rowWeights(true, [department("a", { deserved: 0, overQuotaWeight: 3 })])).toEqual([3]);
  });
});
