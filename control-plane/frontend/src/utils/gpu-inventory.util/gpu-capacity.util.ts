/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { IGpuRequestModel } from "@/models/compute-resource.model";
import { NodepoolPhase, type NodepoolMinimal } from "@/swagger-models/cluster-service-client";

type GpuPool = Pick<NodepoolMinimal, "name" | "gpuTypes" | "phase">;

export function poolGpuTypes(pool: GpuPool) {
  // An explicitly empty pool cannot add a larger device. Unreported inventory might.
  return pool.gpuTypes ?? (pool.phase === NodepoolPhase.Empty ? [] : undefined);
}

interface GpuSelection {
  gpuType?: string | null;
  devices: number;
  nodePools: string[];
  requestedBytes?: number;
}

export function scanGpuCapacity<T extends GpuPool>(
  pools: T[],
  { gpuType, devices, nodePools, requestedBytes = 0 }: GpuSelection,
) {
  const selected = new Set(nodePools);
  const matchingPools: T[] = [];
  let smallest = Infinity;
  let largest = 0;
  let largestOfType = 0;
  let largestUndersized = 0;
  let unknownCapacity = false;

  for (const pool of pools) {
    if (selected.size && !selected.has(pool.name)) continue;
    const gpuTypes = poolGpuTypes(pool);
    if (!gpuTypes) {
      matchingPools.push(pool);
      unknownCapacity = true;
      continue;
    }

    let matches = false;
    for (const gpu of gpuTypes) {
      if (gpuType && gpuType !== "any" && gpu.type !== gpuType) continue;
      const count = gpu.maxDevicesPerNode ?? gpu.totalDevices;
      const bytes = gpu.gpuMemoryBytes;
      if (count < devices) {
        if (count > 0 && bytes && Number.isFinite(bytes)) largestOfType = Math.max(largestOfType, bytes);
        continue;
      }
      if (!bytes || bytes < 0 || !Number.isFinite(bytes)) {
        matches = true;
        unknownCapacity = true;
        continue;
      }
      if (bytes < requestedBytes) {
        largestUndersized = Math.max(largestUndersized, bytes);
        continue;
      }
      matches = true;
      smallest = Math.min(smallest, bytes);
      largest = Math.max(largest, bytes);
    }
    if (matches || !devices) matchingPools.push(pool);
  }

  const capacity = !unknownCapacity && largest ? { low: smallest, high: largest } : undefined;
  const exceededCapacity = !matchingPools.length && largestUndersized > 0 ? largestUndersized : undefined;
  // An invalid device count should not remove the independent per-device cap.
  const maximum = unknownCapacity ? undefined : largest || largestUndersized || largestOfType || undefined;
  return { matchingPools, capacity, exceededCapacity, maximum };
}

export function maxDeviceMemoryBytes(
  pools: NodepoolMinimal[],
  { gpuType, gpuDevicesRequest }: IGpuRequestModel,
  nodePools: string[] = [],
): number | undefined {
  return scanGpuCapacity(pools, { gpuType, devices: gpuDevicesRequest, nodePools }).maximum;
}
