/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { SchedulingCapabilitiesNullable } from "@/swagger-models/cluster-service-client";

export const PROPORTIONAL_CAPABILITIES = Object.freeze({
  limits: false,
  adjustableWeights: true,
  quota: false,
  ranks: false,
  cpuQuota: false,
} satisfies SchedulingCapabilitiesNullable);

export function isProportional(capabilities?: SchedulingCapabilitiesNullable): boolean {
  return (
    capabilities?.adjustableWeights === true &&
    capabilities.quota === false &&
    capabilities.ranks === false &&
    capabilities.cpuQuota === false
  );
}

export enum ESchedulingMode {
  Unknown = "Unknown",
  Guaranteed = "Guaranteed quota",
  Ranked = "Ranked",
  Proportional = "Proportional",
  Custom = "Custom",
}

export function isSupportedSchedulingMode(mode: ESchedulingMode | undefined) {
  return mode === ESchedulingMode.Proportional || mode === ESchedulingMode.Ranked || mode === ESchedulingMode.Guaranteed;
}

export function getSchedulingMode(capabilities?: SchedulingCapabilitiesNullable): ESchedulingMode {
  if (!capabilities) return ESchedulingMode.Unknown;
  if (capabilities.quota) return ESchedulingMode.Guaranteed;
  if (capabilities.quota === false && capabilities.ranks) return ESchedulingMode.Ranked;
  if (isProportional(capabilities)) return ESchedulingMode.Proportional;
  return ESchedulingMode.Custom;
}

export const SCHEDULING_MODE_DESCRIPTIONS: Partial<Record<ESchedulingMode, string>> = {
  Ranked:
    "Higher-ranked departments and projects receive GPU resources first. Remaining capacity goes to lower-ranked ones, in rank order.",
  "Guaranteed quota":
    "Each department has a guaranteed GPU quota. Any unused quota is redistributed by rank and weight.",
  Proportional: "GPU resources are distributed proportionally according to each department's and project's weight.",
};

export interface IGpuSchedulingFields {
  guaranteedGpus: boolean;
  rank: boolean;
  weight: boolean;
  automaticWeight: boolean;
  maxGpuAllocation: boolean;
  cpuQuota: boolean;
}

// A capability the backend didn't send falls back to the guaranteed quota defaults, as pools had before modes existed.
export function getGpuSchedulingFields(capabilities?: SchedulingCapabilitiesNullable): IGpuSchedulingFields {
  const quota = capabilities?.quota ?? true;
  const adjustableWeights = capabilities?.adjustableWeights ?? false;
  return {
    guaranteedGpus: quota,
    rank: capabilities?.ranks ?? true,
    weight: adjustableWeights || quota,
    automaticWeight: quota && !adjustableWeights,
    maxGpuAllocation: capabilities?.limits ?? false,
    cpuQuota: capabilities?.cpuQuota ?? false,
  };
}
