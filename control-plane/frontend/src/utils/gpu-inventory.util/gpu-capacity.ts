/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { IGpuRequestModel } from "@/models/compute-resource.model";
import type { NodepoolGpuTypeDetails, NodepoolMinimal } from "@/swagger-models/cluster-service-client";

export function matchesGpu(gpu: NodepoolGpuTypeDetails, gpuType: string | null | undefined, devices: number) {
  return (
    (!gpuType || gpuType === "any" || gpu.type === gpuType) && devices <= (gpu.maxDevicesPerNode ?? gpu.totalDevices)
  );
}

export function maxDeviceMemoryBytes(
  pools: NodepoolMinimal[],
  { gpuType, gpuDevicesRequest }: IGpuRequestModel,
  nodePools: string[] = [],
): number | undefined {
  const selected = new Set(nodePools);
  let largest = 0;
  let largestOfType = 0;
  for (const pool of pools) {
    if (selected.size && !selected.has(pool.name)) continue;
    for (const gpu of pool.gpuTypes ?? []) {
      const bytes = gpu.gpuMemoryBytes;
      if (matchesGpu(gpu, gpuType, gpuDevicesRequest)) {
        // A card with unreported memory may fit. Do not reject requests based on other cards alone.
        if (!bytes || bytes < 0 || !Number.isFinite(bytes)) return undefined;
        largest = Math.max(largest, bytes);
      } else if (matchesGpu(gpu, gpuType, 1) && bytes && Number.isFinite(bytes)) {
        largestOfType = Math.max(largestOfType, bytes);
      }
    }
  }
  // An out-of-range device count should not remove the independent per-device cap.
  return largest || largestOfType || undefined;
}
