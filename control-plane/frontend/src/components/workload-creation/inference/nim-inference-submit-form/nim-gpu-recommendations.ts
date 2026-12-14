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
  hasMultipleCapacities?: boolean;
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

export function getGpuRecommendationId({ gpuType, gpuMemoryCapacityBytes }: IGpuRecommendation): string {
  return GPU_RECOMMENDATION_ID_PREFIX + gpuType + ":" + gpuMemoryCapacityBytes;
}

export function getGpuRecommendationLabel({
  gpuType,
  gpuMemoryCapacityBytes,
  hasMultipleCapacities,
}: IGpuRecommendation): string {
  return hasMultipleCapacities ? gpuType + " (" + formatGpuMemory(gpuMemoryCapacityBytes) + ")" : gpuType;
}

// The form submits memory in whole decimal MB, so validate that same quantity.
function roundedMemoryBytes(bytes: number) {
  return Math.ceil(bytes / MB) * MB;
}

export function getGpuRecommendations(
  results: RecommendationResult[],
  projectGpus: NodepoolGpuTypeDetails[],
  isAllowed: (recommendation: IGpuRecommendation) => boolean = () => true,
): IGpuRecommendation[] {
  const byVariant = new Map<string, IGpuRecommendation>();
  for (const result of results) {
    const { gpuType, status, recommendation, gpuMemoryCapacityBytes } = result;
    if (status !== RecommendationStatus.Recommended || !recommendation || !gpuMemoryCapacityBytes) continue;
    const { allocationType, gpuCount, gpuMemoryPerDeviceBytes } = recommendation;
    if (!gpuMemoryPerDeviceBytes || gpuCount < 1) continue;
    const requestBytes =
      allocationType === RecommendationAllocationType.Memory
        ? roundedMemoryBytes(gpuMemoryPerDeviceBytes)
        : gpuMemoryPerDeviceBytes;
    if (requestBytes > gpuMemoryCapacityBytes) continue;

    const available = projectGpus.some(
      (gpu) =>
        gpu.type === gpuType &&
        gpu.gpuMemoryBytes === gpuMemoryCapacityBytes &&
        (gpu.maxDevicesPerNode ?? Math.min(gpu.totalDevices, 1)) >= gpuCount,
    );
    if (!available) continue;

    const candidate = {
      gpuType,
      gpuCount,
      gpuMemoryPerDeviceBytes,
      gpuMemoryCapacityBytes,
      allocationType,
      estimated: result.estimated === true,
      // Placement must distinguish capacities even if only one has a viable model profile.
      hasMultipleCapacities: projectGpus.some(
        (gpu) => gpu.type === gpuType && gpu.gpuMemoryBytes !== gpuMemoryCapacityBytes,
      ),
    };
    if (!isAllowed(candidate)) continue;
    const id = getGpuRecommendationId(candidate);
    const previous = byVariant.get(id);
    if (
      !previous ||
      gpuCount < previous.gpuCount ||
      (gpuCount === previous.gpuCount && gpuMemoryPerDeviceBytes < previous.gpuMemoryPerDeviceBytes)
    ) {
      byVariant.set(id, candidate);
    }
  }
  return [...byVariant.values()].sort(
    (a, b) => a.gpuType.localeCompare(b.gpuType) || a.gpuMemoryCapacityBytes - b.gpuMemoryCapacityBytes,
  );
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
    id: getGpuRecommendationId(recommendation),
    name: getGpuRecommendationLabel(recommendation) + " - Min resources",
    description:
      recommendation.allocationType === RecommendationAllocationType.Memory
        ? `${devices} ${percent} per device, ${formatGpuMemory(gpuMemoryCapacityBytes)}`
        : devices,
    recommendation: { estimated },
    details: [
      { title: "GPU type", content: [gpuType] },
      ...(recommendation.hasMultipleCapacities
        ? [{ title: "GPU capacity", content: [formatGpuMemory(gpuMemoryCapacityBytes)] }]
        : []),
      { title: "GPU devices", content: [String(gpuCount)] },
      { title: "GPU memory per device", content: [memory + " (" + percent + ")"] },
    ],
  };
}

export function getGpuSettings(spec: IUISuperWorkloadSpec) {
  return {
    gpuType: spec.gpuType,
    recommendedGpuCapacityBytes: spec.recommendedGpuCapacityBytes,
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
  const { gpuType, nodePools, recommendedGpuCapacityBytes, ...compute } = settings;
  return { ...spec, gpuType, nodePools, recommendedGpuCapacityBytes, compute: { ...spec.compute, ...compute } };
}

export function applyGpuRecommendation(spec: IUISuperWorkloadSpec, recommendation: IGpuRecommendation) {
  const fractional = recommendation.allocationType === RecommendationAllocationType.Memory;
  const memoryBytes = roundedMemoryBytes(recommendation.gpuMemoryPerDeviceBytes);
  const memory = memoryBytes % GB === 0 ? memoryBytes / GB + "G" : memoryBytes / MB + "M";
  return applyGpuSettings(spec, {
    gpuType: recommendation.gpuType,
    recommendedGpuCapacityBytes: recommendation.hasMultipleCapacities
      ? recommendation.gpuMemoryCapacityBytes
      : undefined,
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
