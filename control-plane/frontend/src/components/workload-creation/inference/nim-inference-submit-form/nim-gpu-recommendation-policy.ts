/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { IUISuperWorkloadSpec } from "@/models/workload.model";
import type { UnifiedPolicyInfoPerReplicaType } from "@/swagger-models/workloads-client";
import { resourceUtil } from "@/utils/resource.util/resource.util";
import { applyGpuRecommendation, type IGpuRecommendation } from "./nim-gpu-recommendations";

export interface IRecommendationContext {
  spec: IUISuperWorkloadSpec;
  policy?: UnifiedPolicyInfoPerReplicaType | null;
  supportMultiFractionGpu: boolean;
}

type FieldRule = { canEdit?: boolean | null; required?: boolean | null; blocked?: boolean | null };

function permitsChange(rule: FieldRule | null | undefined, current: unknown, next: unknown) {
  if (rule?.canEdit === false && (current ?? null) !== (next ?? null)) return false;
  return next == null ? !rule?.required : !rule?.blocked;
}

function memoryBytes(value?: string | null) {
  if (value == null) return;
  return resourceUtil.parseK8sResourceSizeToBytes(value);
}

export function isRecommendationAllowed(
  recommendation: IGpuRecommendation,
  { spec, policy, supportMultiFractionGpu }: IRecommendationContext,
) {
  const { gpuType, gpuCount, hasMultipleCapacities } = recommendation;
  const { compute: next } = applyGpuRecommendation(spec, recommendation);
  if (gpuCount > 1 && next.gpuMemoryRequest && !supportMultiFractionGpu) return false;
  const rules = policy?.rules;
  if (!rules) return true;
  if (hasMultipleCapacities && rules.nodeAffinityRequired?.canEdit === false) return false;
  if (!permitsChange(rules.gpuType, spec.gpuType ?? policy?.defaults?.gpuType, gpuType)) return false;
  if (rules.gpuType?.options && !rules.gpuType.options.some((o) => o.value === gpuType)) return false;

  const compute = rules.compute;
  if (!compute) return true;
  const current = spec.compute;
  const defaults = policy?.defaults?.compute;
  const count = compute.gpuDevicesRequest;
  if (!permitsChange(count, current?.gpuDevicesRequest ?? defaults?.gpuDevicesRequest, gpuCount)) return false;
  if ((count?.min != null && gpuCount < count.min) || (count?.max != null && gpuCount > count.max)) return false;
  if (count?.step && (gpuCount - (count.min ?? 0)) % count.step !== 0) return false;

  const type = compute.gpuRequestType;
  if (!permitsChange(type, current?.gpuRequestType ?? defaults?.gpuRequestType, next.gpuRequestType)) return false;
  if (next.gpuRequestType && type?.options && !type.options.some((o) => o.value === next.gpuRequestType)) return false;
  // Applying a recommendation also clears limits and portion settings.
  if (
    !permitsChange(compute.gpuMemoryLimit, current?.gpuMemoryLimit ?? defaults?.gpuMemoryLimit, undefined) ||
    !permitsChange(
      compute.gpuPortionRequest ?? compute.gpuMemoryPortionRequest,
      current?.gpuPortionRequest ?? defaults?.gpuPortionRequest,
      undefined,
    ) ||
    !permitsChange(
      compute.gpuPortionLimit ?? compute.gpuMemoryPortionLimit,
      current?.gpuPortionLimit ?? defaults?.gpuPortionLimit,
      undefined,
    )
  )
    return false;

  const memory = compute.gpuMemoryRequest;
  if (!memory) return true;
  try {
    // Check the rounded Kubernetes quantity that will actually be submitted.
    const bytes = memoryBytes(next.gpuMemoryRequest);
    if (!permitsChange(memory, memoryBytes(current?.gpuMemoryRequest ?? defaults?.gpuMemoryRequest), bytes))
      return false;
    if (bytes == null) return true;
    return bytes >= (memoryBytes(memory.min) ?? 0) && bytes <= (memoryBytes(memory.max) ?? Infinity);
  } catch {
    // A malformed policy quantity must not break the rest of the form.
    return false;
  }
}
