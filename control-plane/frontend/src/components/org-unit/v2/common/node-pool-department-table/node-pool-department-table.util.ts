/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import type { IGpuSchedulingFields } from "@/models/scheduling-mode.model";
import type { QTableColumn } from "quasar";
import { entityPriorityMap } from "@/models/org-unit.model";
import { weightPercentage, type IDepartmentSchedulingEdit } from "@/models/node-pool-scheduling.model";
import { completePeerSchedulingTotals } from "@/utils/node-pool-scheduling.util/node-pool-scheduling-totals.util";

export function departmentTableColumns(fields: IGpuSchedulingFields, nameLabel = "Department"): QTableColumn[] {
  return [
    { name: "selection", label: "", field: "id", align: "left" },
    ...(fields.guaranteedGpus
      ? [{ name: "quota", label: "Guaranteed GPUs", field: "quota", align: "left" as const }]
      : []),
    { name: "department", label: fields.rank ? "Rank" : nameLabel, field: "name", align: "left" },
    ...(fields.weight
      ? [
          {
            name: "weight",
            label: fields.rank ? "Weight within rank" : "Weight",
            field: "weight",
            align: "left" as const,
          },
        ]
      : []),
    ...(fields.maxGpuAllocation
      ? [{ name: "limit", label: "Max GPU allocation", field: "limit", align: "left" as const }]
      : []),
    { name: "result", label: "Result", field: "id", align: "left" },
  ];
}
export function schedulingColumnOrder(name: string, fields: IGpuSchedulingFields) {
  const order = [
    ...(fields.guaranteedGpus ? ["quota"] : []),
    ...(fields.rank ? ["department"] : []),
    ...(fields.weight ? ["weight"] : []),
    "limit",
  ];
  const index = order.indexOf(name);
  return index >= 0 ? `#${index + 1}` : "";
}
export function rankedDepartmentRows<T extends IDepartmentSchedulingEdit>(
  effectiveRows: T[],
  options: {
    ranks: string[];
    expanded: Set<string>;
    rankCounts?: Record<string, number>;
    filtered: boolean;
    rankFilter?: string;
    baseline: Record<string, IDepartmentSchedulingEdit>;
    edits: Record<string, IDepartmentSchedulingEdit>;
  },
) {
  const { ranks, expanded, rankCounts, filtered, rankFilter, baseline, edits } = options;
  const knownRanks = [
    ...new Set([...ranks, ...effectiveRows.map((row) => row.rank).filter((rank): rank is string => !!rank)]),
  ];
  type Group = { key: string; group: true; rank: string; name: string; count: number };
  return knownRanks.flatMap<T | Group>((rank) => {
    if (rankFilter && rankFilter !== rank) return [];
    const rows = effectiveRows.filter((row) => row.rank === rank);
    let count = filtered ? rows.length : (rankCounts?.[rank] ?? rows.length);
    if (!filtered && rankCounts?.[rank] !== undefined)
      for (const [id, edit] of Object.entries(edits)) {
        const original = baseline[id];
        if (edit.rank && original?.rank && edit.rank !== original.rank)
          count += (edit.rank === rank ? 1 : 0) - (original.rank === rank ? 1 : 0);
      }
    if (!count && !rows.length) return [];
    return [
      {
        key: `rank-${rank}`,
        group: true,
        rank,
        name: rankDisplayName(rank),
        count: Math.max(count, rows.length),
      },
      ...(expanded.has(rank) ? rows : []),
    ];
  });
}
export interface IDepartmentPoolValues {
  quota?: number;
  rank?: string;
  weight?: number;
  limit?: number | null;
}
// The summary lists only what the pool's scheduling mode lets the department set.
export function departmentPoolSummary(fields: IGpuSchedulingFields, values: IDepartmentPoolValues): string[] {
  const details: string[] = [];
  if (fields.guaranteedGpus && values.quota != null)
    details.push(`Guaranteed GPUs ${values.quota === -1 ? "Unlimited" : values.quota}`);
  if (fields.rank && values.rank) details.push(`Rank ${rankDisplayName(values.rank)}`);
  if (fields.weight && !fields.automaticWeight && values.weight != null) details.push(`Weight ${values.weight}`);
  if (fields.maxGpuAllocation)
    details.push(`Max GPU allocation ${values.limit == null || values.limit === -1 ? "Unlimited" : values.limit}`);
  return details;
}
export function rankDisplayName(rank: string): string {
  const label = entityPriorityMap[rank] ?? rank;
  return label.charAt(0) + label.slice(1).toLowerCase();
}
export function previewDepartmentWeightPercentage(
  row: IDepartmentSchedulingEdit,
  weight: number,
  total: number | undefined,
  completePeers: IDepartmentSchedulingEdit[] | undefined,
  ranked: boolean,
) {
  if (total != null && Number.isFinite(total) && row.weight != null && row.weight >= 0 && total >= row.weight)
    return weightPercentage(weight, total - row.weight + weight);
  if (!completePeers) return undefined;
  const key = ranked ? (row.rank ?? "") : "all";
  const otherWeights = completePeerSchedulingTotals(completePeers, { excludeId: row.id })[key]?.rawWeightsSum;
  return otherWeights == null ? undefined : weightPercentage(weight, otherWeights + weight);
}
