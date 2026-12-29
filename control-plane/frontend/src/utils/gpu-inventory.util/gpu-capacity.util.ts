/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { IGpuRequestModel } from "@/models/compute-resource.model";
import { NodepoolPhase, type NodepoolMinimal } from "@/swagger-models/cluster-service-client";

type GpuPool = Pick<NodepoolMinimal, "name" | "gpuTypes" | "phase">;

export function poolGpuTypes(pool: GpuPool) {
  // The cluster service omits gpuTypes for CPU-only pools. In a partial response
  // without a settled pool phase, that omission cannot confirm the absence of GPUs.
  if (pool.gpuTypes) return pool.gpuTypes;
  if (pool.phase === NodepoolPhase.Empty || pool.phase === NodepoolPhase.Ready) return [];
  return undefined;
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
  const candidates = selected.size ? pools.filter((pool) => selected.has(pool.name)) : pools;
  const matchesType = (type: string) => !gpuType || gpuType === "any" || type === gpuType;
  // Only fall back to legacy pool totals if no matching model reports per-node counts.
  const requirePerNodeCount =
    devices > 1 &&
    candidates.some((pool) => pool.gpuTypes?.some((gpu) => matchesType(gpu.type) && gpu.maxDevicesPerNode != null));
  const matchingPools: T[] = [];
  let gpuTypeMissing =
    !!gpuType && gpuType !== "any" && candidates.length > 0 && (!selected.size || candidates.length === selected.size);
  let smallest = Infinity;
  let largest = 0;
  let largestOfType = 0;
  let largestUndersized = 0;
  let unknownCapacity = false;

  for (const pool of candidates) {
    const gpuTypes = poolGpuTypes(pool);
    if (!gpuTypes) {
      gpuTypeMissing = false;
      matchingPools.push(pool);
      unknownCapacity = true;
      continue;
    }

    let matches = false;
    for (const gpu of gpuTypes) {
      if (!matchesType(gpu.type)) continue;
      // A model can be present even if no node can satisfy the count or memory request.
      gpuTypeMissing = false;
      if (requirePerNodeCount && gpu.maxDevicesPerNode == null) continue;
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
  return { matchingPools, capacity, exceededCapacity, maximum, gpuTypeMissing };
}

export function maxDeviceMemoryBytes(
  pools: NodepoolMinimal[],
  { gpuType, gpuDevicesRequest }: IGpuRequestModel,
  nodePools: string[] = [],
): number | undefined {
  return scanGpuCapacity(pools, { gpuType, devices: gpuDevicesRequest, nodePools }).maximum;
}
