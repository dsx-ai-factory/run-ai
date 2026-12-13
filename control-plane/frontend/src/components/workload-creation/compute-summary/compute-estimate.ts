/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { IComputeSummaryGroup, IComputeSummaryInput } from "./compute-summary-input";
import type { ISubmissionQuotaPool } from "./use-submission-quota-pools.composable";

export interface IGpuRange {
  low: number;
  high: number;
}

export interface IQuotaEstimate {
  guaranteed: number;
  inUse?: number;
  overQuotaAllowed: boolean;
  limit: number;
}

export function multiply(value: IGpuRange | undefined, count: number): IGpuRange | undefined {
  if (!count) return { low: 0, high: 0 };
  if (value) return { low: value.low * count, high: value.high * count };
}

function gpuLimit(pools: ISubmissionQuotaPool[]) {
  return pools.reduce((sum, pool) => sum + (pool.limit ?? Infinity), 0);
}

function estimateGroup(group: IComputeSummaryGroup, pools: ISubmissionQuotaPool[]) {
  const { devices, gpuType, memory, nodePools } = group;
  const incompatible: string[] = [];
  const matchingPools: ISubmissionQuotaPool[] = [];
  const capacities: number[] = [];
  let unknownCapacity = false;

  for (const pool of pools) {
    if (nodePools.length && !nodePools.includes(pool.name)) continue;
    if (!pool.gpuTypes) {
      matchingPools.push(pool);
      unknownCapacity = true;
      continue;
    }
    const matches = pool.gpuTypes.filter((gpu) => {
      if (gpuType && gpu.type !== gpuType) return false;
      if (devices > (gpu.maxDevicesPerNode ?? gpu.totalDevices)) return false;
      return memory.type !== "memory" || !gpu.gpuMemoryBytes || gpu.gpuMemoryBytes >= memory.bytes;
    });
    if (!matches.length && devices > 0) incompatible.push(pool.name);
    else matchingPools.push(pool);
    for (const gpu of matches) {
      if (gpu.gpuMemoryBytes) capacities.push(gpu.gpuMemoryBytes);
      else unknownCapacity = true;
    }
  }

  // An absolute request can consume different fractions on different cards.
  // Missing capacity is unknown, never a zero-cost request.
  const capacity =
    !unknownCapacity && capacities.length ? { low: Math.min(...capacities), high: Math.max(...capacities) } : undefined;
  let fraction: IGpuRange | undefined;
  let bytes: IGpuRange | undefined;
  if (memory.type === "memory") {
    bytes = { low: memory.bytes, high: memory.bytes };
    if (capacity) fraction = { low: memory.bytes / capacity.high, high: memory.bytes / capacity.low };
  } else {
    const portion = memory.type === "portion" ? memory.fraction : 1;
    fraction = { low: portion, high: portion };
    if (gpuType) bytes = multiply(capacity, portion);
  }
  const eligible = matchingPools.map((pool) => pool.name);
  const limit = group.role && eligible.length ? gpuLimit(matchingPools) : undefined;
  return { ...group, fraction, bytes, perPod: multiply(fraction, devices), eligible, incompatible, limit };
}

export type TGroupEstimate = ReturnType<typeof estimateGroup>;

function total(groups: TGroupEstimate[], getCount: (group: TGroupEstimate) => number) {
  let low = 0;
  let high = 0;
  for (const group of groups) {
    const request = multiply(group.perPod, getCount(group));
    if (!request) return;
    low += request.low;
    high += request.high;
  }
  return { low, high };
}

function projectQuota(pools: ISubmissionQuotaPool[]): IQuotaEstimate | undefined {
  if (!pools.length) return;
  let guaranteed = 0;
  let inUse: number | undefined = 0;
  const limit = gpuLimit(pools);
  for (const pool of pools) {
    if (pool.guaranteed == null) return;
    guaranteed += pool.guaranteed;
    // Missing usage must not hide a known guarantee or imply that the full quota is free.
    inUse = inUse != null && pool.allocated != null ? inUse + pool.allocated : undefined;
  }
  return { guaranteed, inUse, limit, overQuotaAllowed: limit > guaranteed };
}

export function estimateCompute(input: IComputeSummaryInput, pools: ISubmissionQuotaPool[]) {
  const groups = input.groups.map((group) => estimateGroup(group, pools));
  const gpuGroups = groups.filter((group) => group.devices > 0);
  // A leader and its workers can run on different models. Each pool only needs
  // to serve one role, but each role needs at least one eligible pool.
  const eligibleNames = new Set(gpuGroups.flatMap((group) => group.eligible));
  const rejectedNames = new Set(gpuGroups.flatMap((group) => group.incompatible));
  const eligible = gpuGroups.length ? pools.filter((pool) => eligibleNames.has(pool.name)) : pools;
  const incompatible = [...rejectedNames].filter((name) => !eligibleNames.has(name));
  const unmatchedRoles = gpuGroups.flatMap((group) =>
    group.role && group.incompatible.length && !group.eligible.length ? [group.role] : [],
  );
  const first = groups[0];
  const replicas = first.unit === "replica" && !first.role && (first.min !== first.max || first.max > 1);
  return {
    groups,
    incompatible,
    unmatchedRoles: eligible.length ? unmatchedRoles : [],
    preemptibility: input.preemptibility,
    quota: projectQuota(eligible),
    requested: total(groups, (group) => group.count),
    min: total(groups, (group) => group.min),
    max: total(groups, (group) => group.max),
    scaling: replicas ? ("replicas" as const) : first.elastic ? ("workers" as const) : undefined,
  };
}

export type TComputeEstimate = ReturnType<typeof estimateCompute>;

export function formatGpu(value: number, precision = 3): string {
  if (precision === 3 && value > 0 && value < 0.001) return "<0.001";
  // Normalize multiplication noise before rounding a decimal tie, e.g. 3 × 51.25% vs 2 × 76.875%.
  const scale = 10 ** precision;
  const scaled = Number((value * scale).toPrecision(15));
  return (Math.round(scaled) / scale).toFixed(precision).replace(/\.?0+$/, "");
}

// Show the difference when a rounded projection would look exactly equal to the guarantee.
export function quotaPrecision(projected?: number, guaranteed?: number): number {
  if (projected == null || guaranteed == null || Math.abs(projected - guaranteed) <= 1e-9) return 3;
  if (formatGpu(projected) !== formatGpu(guaranteed)) return 3;
  return formatGpu(projected, 6) === formatGpu(guaranteed, 6) ? 9 : 6;
}

export function formatRange(value: IGpuRange | undefined, factor = 1, precision = 3): string {
  if (!value) return "—";
  const low = formatGpu(value.low * factor, precision);
  const high = formatGpu(value.high * factor, precision);
  return low === high ? low : `${low}–${high}`;
}

export function formatMemory(bytes: IGpuRange): string {
  return bytes.low >= 1e9 ? `${formatRange(bytes, 1e-9)} GB` : `${formatRange(bytes, 1e-6)} MB`;
}
