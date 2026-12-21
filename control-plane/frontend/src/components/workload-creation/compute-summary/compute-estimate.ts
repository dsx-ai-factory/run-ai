/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { ESchedulingMode } from "@/models/scheduling-mode.model";
import type { NodepoolGpuTypeDetails } from "@/swagger-models/cluster-service-client";
import { matchesGpu } from "@/utils/gpu-inventory.util/gpu-capacity";
import type { IComputeSummaryGroup, IComputeSummaryInput } from "./compute-summary-input";

export interface ISubmissionQuotaPool {
  name: string;
  mode: ESchedulingMode;
  gpuTypes?: NodepoolGpuTypeDetails[];
  guaranteed?: number;
  allocated?: number;
  limit?: number;
}

// Fractional requests can sum to slightly more than an exact guarantee or limit.
export const GPU_TOLERANCE = 1e-9;

export function exceedsGpu(amount: number, bound: number) {
  return amount - bound > GPU_TOLERANCE;
}

export interface IGpuRange {
  low: number;
  high: number;
}

export interface IQuotaEstimate {
  guaranteed: number;
  inUse?: number;
  knownAllocated: number;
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

function matchPools({ devices, gpuType, memory, nodePools }: IComputeSummaryGroup, pools: ISubmissionQuotaPool[]) {
  const selected = new Set(nodePools);
  const matchingPools: ISubmissionQuotaPool[] = [];
  let smallest = Infinity;
  let largest = 0;
  let largestUndersized = 0;
  let unknownCapacity = false;

  for (const pool of pools) {
    if (selected.size && !selected.has(pool.name)) continue;
    if (!pool.gpuTypes) {
      matchingPools.push(pool);
      unknownCapacity = true;
      continue;
    }

    let matches = false;
    for (const gpu of pool.gpuTypes) {
      if (!matchesGpu(gpu, gpuType, devices)) continue;
      const bytes = gpu.gpuMemoryBytes;
      if (memory.type === "memory" && bytes && bytes < memory.bytes) {
        largestUndersized = Math.max(largestUndersized, bytes);
        continue;
      }
      matches = true;
      if (!bytes) {
        unknownCapacity = true;
        continue;
      }
      smallest = Math.min(smallest, bytes);
      largest = Math.max(largest, bytes);
    }
    if (matches || !devices) matchingPools.push(pool);
  }

  // Missing capacity is unknown, never a zero-cost request.
  const capacity = !unknownCapacity && largest ? { low: smallest, high: largest } : undefined;
  // An unknown capacity is also a potential match. Only show a confirmed shortfall.
  const exceededCapacity = !matchingPools.length && largestUndersized > 0 ? largestUndersized : undefined;
  return { matchingPools, capacity, exceededCapacity };
}

function estimateGroup(group: IComputeSummaryGroup, pools: ISubmissionQuotaPool[]) {
  const { devices, gpuType, memory } = group;
  const { matchingPools, capacity, exceededCapacity } = matchPools(group, pools);
  // An absolute request can consume different fractions on different cards.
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
  return { ...group, fraction, bytes, exceededCapacity, perPod: multiply(fraction, devices), eligible, limit };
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

function allocatedGpus(pools: ISubmissionQuotaPool[]) {
  let total = 0;
  for (const pool of pools) {
    if (pool.allocated == null) return;
    total += pool.allocated;
  }
  return total;
}

function projectQuota(pools: ISubmissionQuotaPool[]): IQuotaEstimate | undefined {
  if (!pools.length || pools.some((pool) => pool.guaranteed == null)) return;
  // Only Guaranteed pools spend the guarantee. Every eligible pool counts toward the hard limit.
  const guaranteedPools = pools.filter((pool) => pool.mode === ESchedulingMode.Guaranteed);
  const guaranteed = guaranteedPools.reduce((sum, pool) => sum + (pool.guaranteed ?? 0), 0);
  const limit = gpuLimit(pools);
  return {
    guaranteed,
    inUse: allocatedGpus(guaranteedPools),
    // Partial data still gives a lower bound on the usage across all scheduling modes.
    knownAllocated: pools.reduce((sum, pool) => sum + (pool.allocated ?? 0), 0),
    limit,
    overQuotaAllowed: exceedsGpu(limit, guaranteed),
  };
}

export function estimateCompute(input: IComputeSummaryInput, pools: ISubmissionQuotaPool[]) {
  const groups = input.groups.map((group) => estimateGroup(group, pools));
  const gpuGroups = groups.filter((group) => group.devices > 0);
  // A pool may serve multiple roles. Count its quota only once.
  const eligibleNames = new Set(gpuGroups.flatMap((group) => group.eligible));
  // When no hardware matches, the selected pools still define the project's quota.
  // Keep eligibility and the GPU cost independent of that display fallback.
  const quotaNames = eligibleNames.size ? eligibleNames : new Set(input.nodePools);
  const quotaPools = quotaNames.size ? pools.filter((pool) => quotaNames.has(pool.name)) : pools;
  const first = groups[0];
  const replicas = first.unit === "replica" && !first.role && (first.min !== first.max || first.max > 1);
  return {
    groups,
    preemptibility: input.preemptibility,
    quota: projectQuota(quotaPools),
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
  if (projected == null || guaranteed == null || Math.abs(projected - guaranteed) <= GPU_TOLERANCE) return 3;
  if (formatGpu(projected) !== formatGpu(guaranteed)) return 3;
  return formatGpu(projected, 6) === formatGpu(guaranteed, 6) ? 9 : 6;
}

export function formatRange(value: IGpuRange | undefined, factor = 1, precision = 3): string {
  if (!value) return "—";
  const low = formatGpu(value.low * factor, precision);
  const high = formatGpu(value.high * factor, precision);
  return low === high ? low : `${low}–${high}`;
}

export function formatMemory(bytes: IGpuRange, precision = 3): string {
  return bytes.low >= 1e9 ? `${formatRange(bytes, 1e-9, precision)} GB` : `${formatRange(bytes, 1e-6, precision)} MB`;
}
