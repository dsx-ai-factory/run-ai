/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { nimModelNameValidator } from "@/common/form.validators";
import { NIM_IMAGE_PREFIX } from "@/models/inference.model";
import type { IUISuperWorkloadSpec } from "@/models/workload.model";
import type { IDrawerListItem } from "@/models/workload-creation-drawer-model";
import {
  RecommendationAllocationType,
  RecommendationStatus,
  type RecommendationRequest,
  type RecommendationResponseResultsInner,
} from "@/swagger-models/catalog-service-client";
import type { NodepoolGpuTypeDetails } from "@/swagger-models/cluster-service-client";
import { GpuRequestType } from "@/swagger-models/workloads-client";

const MB = 1e6;
const GB = 1e9;
const sizingFormat = new Intl.NumberFormat("en", { maximumFractionDigits: 2 });
export const GPU_RECOMMENDATION_ID_PREFIX = "gpu-recommendation:";

type RecommendationResult = RecommendationResponseResultsInner & { estimated?: boolean };

export interface IGpuRecommendation {
  gpuType: string;
  gpuCount: number;
  gpuMemoryPerDeviceBytes: number;
  gpuMemoryCapacityBytes: number;
  allocationType: RecommendationAllocationType;
  estimated: boolean;
}

export function getNimRecommendationRequest(
  clusterId: string,
  image?: string | null,
): RecommendationRequest | undefined {
  const prefix = NIM_IMAGE_PREFIX + "/";
  if (!clusterId || !image?.startsWith(prefix)) return;
  const reference = image.slice(prefix.length);
  if (!nimModelNameValidator(reference)) return;
  const [model, tag = "latest"] = reference.split(":");
  const segments = model.split("/");
  if (segments.length === 2 && segments.every(Boolean)) return { clusterId, image: prefix + model, tag };
}

export function getGpuRecommendations(
  results: RecommendationResult[],
  projectGpus: NodepoolGpuTypeDetails[],
): IGpuRecommendation[] {
  const byType = new Map<string, IGpuRecommendation>();
  for (const result of results) {
    const { gpuType, status, recommendation, gpuMemoryCapacityBytes } = result;
    if (status !== RecommendationStatus.Recommended || !recommendation || !gpuMemoryCapacityBytes) continue;
    const { allocationType, gpuCount, gpuMemoryPerDeviceBytes } = recommendation;
    if (!gpuMemoryPerDeviceBytes || gpuCount < 1 || gpuMemoryPerDeviceBytes > gpuMemoryCapacityBytes) continue;

    const available = projectGpus.some(
      (gpu) =>
        gpu.type === gpuType &&
        gpu.gpuMemoryBytes === gpuMemoryCapacityBytes &&
        (gpu.maxDevicesPerNode ?? Math.min(gpu.totalDevices, 1)) >= gpuCount,
    );
    if (!available) continue;

    const previous = byType.get(gpuType);
    if (
      !previous ||
      gpuCount < previous.gpuCount ||
      (gpuCount === previous.gpuCount && gpuMemoryPerDeviceBytes < previous.gpuMemoryPerDeviceBytes)
    ) {
      byType.set(gpuType, {
        gpuType,
        gpuCount,
        gpuMemoryPerDeviceBytes,
        gpuMemoryCapacityBytes,
        allocationType,
        estimated: result.estimated === true,
      });
    }
  }
  return [...byType.values()].sort((a, b) => a.gpuType.localeCompare(b.gpuType));
}

function formatGpuMemory(bytes: number): string {
  return bytes < GB ? sizingFormat.format(bytes / MB) + " MB" : sizingFormat.format(bytes / GB) + " GB";
}

function getGpuModelLabel(gpuType: string): string {
  // Use the model token from labels like "NVIDIA-A100-SXM4-40GB" or "H100 NVIDIA Multiprocessor".
  return gpuType.match(/^(?:(?:NVIDIA|Tesla)[ -])?([A-Z]{1,2}\d+[A-Z]*)(?:[ -]|$)/i)?.[1] ?? gpuType;
}

export function gpuRecommendationToDrawerItem(recommendation: IGpuRecommendation): IDrawerListItem {
  const { gpuType, gpuCount, gpuMemoryPerDeviceBytes, gpuMemoryCapacityBytes, estimated } = recommendation;
  const devices = `${gpuCount} ${getGpuModelLabel(gpuType)} ${gpuCount === 1 ? "GPU" : "GPUs"}`;
  const memory = formatGpuMemory(gpuMemoryPerDeviceBytes);
  const percent = sizingFormat.format((100 * gpuMemoryPerDeviceBytes) / gpuMemoryCapacityBytes) + "%";
  return {
    id: GPU_RECOMMENDATION_ID_PREFIX + gpuType,
    name: gpuType + " - Min resources",
    description:
      recommendation.allocationType === RecommendationAllocationType.Memory
        ? `${devices} ${percent} per device, ${formatGpuMemory(gpuMemoryCapacityBytes)}`
        : devices,
    recommendation: { estimated },
    details: [
      { title: "GPU type", content: [gpuType] },
      { title: "GPU devices", content: [String(gpuCount)] },
      { title: "GPU memory per device", content: [memory + " (" + percent + ")"] },
    ],
  };
}

export function getGpuSettings(spec: IUISuperWorkloadSpec) {
  return {
    gpuType: spec.gpuType,
    nodePools: spec.nodePools,
    gpuDevicesRequest: spec.compute?.gpuDevicesRequest,
    gpuComputeMode: spec.compute?.gpuComputeMode,
    gpuRequestType: spec.compute?.gpuRequestType,
    gpuPortionRequest: spec.compute?.gpuPortionRequest,
    gpuPortionLimit: spec.compute?.gpuPortionLimit,
    gpuMemoryRequest: spec.compute?.gpuMemoryRequest,
    gpuMemoryLimit: spec.compute?.gpuMemoryLimit,
  };
}

export function applyGpuSettings(spec: IUISuperWorkloadSpec, settings: ReturnType<typeof getGpuSettings>) {
  const { gpuType, nodePools, ...compute } = settings;
  return { ...spec, gpuType, nodePools, compute: { ...spec.compute, ...compute } };
}

export function applyGpuRecommendation(spec: IUISuperWorkloadSpec, recommendation: IGpuRecommendation) {
  const fractional = recommendation.allocationType === RecommendationAllocationType.Memory;
  const memoryBytes = recommendation.gpuMemoryPerDeviceBytes;
  const memory = memoryBytes % GB === 0 ? memoryBytes / GB + "G" : Math.ceil(memoryBytes / MB) + "M";
  return applyGpuSettings(spec, {
    gpuType: recommendation.gpuType,
    nodePools: spec.nodePools,
    gpuDevicesRequest: recommendation.gpuCount,
    gpuComputeMode: spec.compute?.gpuComputeMode,
    gpuRequestType: fractional ? GpuRequestType.Memory : undefined,
    gpuMemoryRequest: fractional ? memory : undefined,
    gpuMemoryLimit: undefined,
    gpuPortionRequest: undefined,
    gpuPortionLimit: undefined,
  });
}
