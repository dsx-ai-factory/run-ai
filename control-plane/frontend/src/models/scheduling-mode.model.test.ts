/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, expect, it } from "vitest";
import type { SchedulingCapabilitiesNullable } from "@/swagger-models/cluster-service-client";
import {
  ESchedulingMode,
  getGpuSchedulingFields,
  getSchedulingMode,
  PROPORTIONAL_CAPABILITIES,
  type IGpuSchedulingFields,
} from "@/models/scheduling-mode.model";

const fields = (overrides: Partial<IGpuSchedulingFields>): IGpuSchedulingFields => ({
  guaranteedGpus: false,
  rank: false,
  weight: false,
  automaticWeight: false,
  maxGpuAllocation: false,
  cpuQuota: false,
  ...overrides,
});

describe("getGpuSchedulingFields", () => {
  for (const tc of [
    {
      name: "Guaranteed quota with automatic weights",
      capabilities: { quota: true, ranks: true, adjustableWeights: false, limits: true, cpuQuota: true },
      mode: ESchedulingMode.Guaranteed,
      want: fields({
        guaranteedGpus: true,
        rank: true,
        weight: true,
        automaticWeight: true,
        maxGpuAllocation: true,
        cpuQuota: true,
      }),
    },
    {
      name: "Guaranteed quota with custom weights",
      capabilities: { quota: true, ranks: true, adjustableWeights: true, limits: false, cpuQuota: false },
      mode: ESchedulingMode.Guaranteed,
      want: fields({ guaranteedGpus: true, rank: true, weight: true }),
    },
    {
      name: "Ranked",
      capabilities: { quota: false, ranks: true, adjustableWeights: true, limits: true, cpuQuota: false },
      mode: ESchedulingMode.Ranked,
      want: fields({ rank: true, weight: true, maxGpuAllocation: true }),
    },
    {
      name: "Proportional",
      capabilities: PROPORTIONAL_CAPABILITIES,
      mode: ESchedulingMode.Proportional,
      want: fields({ weight: true }),
    },
    {
      name: "Unknown, with no capabilities, as guaranteed quota",
      capabilities: undefined,
      mode: ESchedulingMode.Unknown,
      want: fields({ guaranteedGpus: true, rank: true, weight: true, automaticWeight: true }),
    },
    {
      name: "Custom, with missing capabilities filled as guaranteed quota",
      capabilities: { ranks: false, limits: true },
      mode: ESchedulingMode.Custom,
      want: fields({ guaranteedGpus: true, weight: true, automaticWeight: true, maxGpuAllocation: true }),
    },
    {
      name: "Custom, without quota or weights",
      capabilities: { quota: false, ranks: false, adjustableWeights: false, limits: true, cpuQuota: false },
      mode: ESchedulingMode.Custom,
      want: fields({ maxGpuAllocation: true }),
    },
  ] as {
    name: string;
    capabilities?: SchedulingCapabilitiesNullable;
    mode: ESchedulingMode;
    want: IGpuSchedulingFields;
  }[]) {
    it(tc.name, () => {
      expect(getSchedulingMode(tc.capabilities)).toBe(tc.mode);
      expect(getGpuSchedulingFields(tc.capabilities)).toEqual(tc.want);
    });
  }
});
