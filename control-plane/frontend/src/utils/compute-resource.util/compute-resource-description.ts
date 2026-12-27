/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { k8sUnitMultiplier } from "@/models/resource.model";
import { type ComputeAssetSpec, GpuRequestType } from "@/swagger-models/assets-service-client";
import { resourceUtil } from "@/utils/resource.util";

const sizingFormat = new Intl.NumberFormat("en", { maximumFractionDigits: 2 });

export function formatComputeMemory(bytes: number): string {
  return bytes < k8sUnitMultiplier.G
    ? sizingFormat.format(bytes / k8sUnitMultiplier.M) + " MB"
    : sizingFormat.format(bytes / k8sUnitMultiplier.G) + " GB";
}

export function formatGpuPercent(percent: number): string {
  return sizingFormat.format(percent) + "%";
}

export function formatGpuDevices(count: number, gpuType?: string | null): string {
  // Use the model token from labels like "NVIDIA-A100-SXM4-40GB" or "H100 NVIDIA Multiprocessor".
  const model = gpuType?.match(/^(?:(?:NVIDIA|Tesla)[ -])?([A-Z]{1,2}\d+[A-Z]*)(?:[ -]|$)/i)?.[1] ?? gpuType;
  return [count, model, count === 1 ? "GPU" : "GPUs"].filter(Boolean).join(" ");
}

function formatRequestedMemory(request?: string | null): string {
  if (!request) return "";
  try {
    const bytes = resourceUtil.parseK8sResourceSizeToBytes(request);
    return bytes > 0 ? formatComputeMemory(bytes) : "";
  } catch {
    // A malformed quantity on one saved asset must not prevent opening the drawer.
    return "";
  }
}

export function computeAssetDescription(spec: ComputeAssetSpec): string {
  const { gpuDevicesRequest, gpuRequestType, cpuCoreRequest, cpuMemoryRequest } = spec;
  const gpuType = spec.gpuType?.toLowerCase() === "any" ? undefined : spec.gpuType;
  const parts: string[] = [];
  if (gpuDevicesRequest && gpuDevicesRequest > 0) {
    const devices = formatGpuDevices(gpuDevicesRequest, gpuType);
    const portion = spec.gpuPortionRequest ?? spec.gpuMemoryPortionRequest;
    let perDevice = "";
    if (gpuRequestType === GpuRequestType.Memory) {
      perDevice = formatRequestedMemory(spec.gpuMemoryRequest);
    } else if (portion && portion > 0 && portion < 1) {
      perDevice = formatGpuPercent(100 * portion);
    }
    parts.push(perDevice ? `${devices} ${perDevice} per device` : devices);
  } else if (gpuType) {
    // Older assets may specify a GPU type without requesting devices.
    parts.push(gpuType);
  }
  if (cpuCoreRequest && cpuCoreRequest > 0) {
    parts.push(`${cpuCoreRequest} ${cpuCoreRequest === 1 ? "core" : "cores"}`);
  }
  const memory = formatRequestedMemory(cpuMemoryRequest);
  if (memory) parts.push(memory);
  return parts.join(", ");
}
