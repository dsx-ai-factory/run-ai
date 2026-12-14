/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, expect, it } from "vitest";
import type { UnifiedPolicyInfoPerReplicaTypeRules } from "@/swagger-models/workloads-client";
import { isRecommendationAllowed } from "./nim-gpu-recommendation-policy";
import type { IGpuRecommendation } from "./nim-gpu-recommendations";

const whole: IGpuRecommendation = {
  gpuType: "H100",
  gpuMemoryCapacityBytes: 40e9,
  gpuCount: 2,
  gpuMemoryPerDeviceBytes: 40e9,
  estimated: false,
  allocationType: "gpu_count",
};
const fraction: IGpuRecommendation = { ...whole, allocationType: "gpu_memory", gpuMemoryPerDeviceBytes: 10_000_000_001 };
function allowed(
  recommendation: IGpuRecommendation,
  rules: UnifiedPolicyInfoPerReplicaTypeRules,
  supportMultiFractionGpu = true,
) {
  return isRecommendationAllowed(recommendation, {
    spec: { gpuType: "L4", compute: { gpuDevicesRequest: 1, gpuPortionRequest: 0.5 } },
    policy: { rules },
    supportMultiFractionGpu,
  });
}

describe("NIM recommendation eligibility", () => {
  it("requires multi-fraction support only for multiple fractional devices", () => {
    expect(allowed(fraction, {}, false)).toBe(false);
    expect(allowed(fraction, {})).toBe(true);
    expect(allowed({ ...fraction, gpuCount: 1 }, {}, false)).toBe(true);
    expect(allowed(whole, {}, false)).toBe(true);
  });
  it.each([
    { gpuType: { canEdit: false } },
    { gpuType: { blocked: true } },
    { gpuType: { options: [{ value: "L4" }] } },
    { compute: { gpuDevicesRequest: { canEdit: false } } },
    { compute: { gpuDevicesRequest: { min: 3 } } },
    { compute: { gpuDevicesRequest: { max: 1 } } },
    { compute: { gpuDevicesRequest: { min: 1, step: 2 } } },
    { compute: { gpuPortionRequest: { canEdit: false } } },
    { compute: { gpuMemoryRequest: { required: true } } },
  ])("prevents a whole-device selection from bypassing %j", (rules) => {
    expect(allowed(whole, rules)).toBe(false);
  });
  it("allows locked values that do not need to change", () => {
    expect(
      allowed(
        { ...whole, gpuType: "L4", gpuCount: 1 },
        { gpuType: { canEdit: false }, compute: { gpuDevicesRequest: { canEdit: false } } },
      ),
    ).toBe(true);
  });
  it("checks the requested memory after rounding and compares Kubernetes units", () => {
    expect(allowed(fraction, { compute: { gpuMemoryRequest: { max: "10000.5M" } } })).toBe(false);
    expect(allowed(fraction, { compute: { gpuMemoryRequest: { min: "10Gi" } } })).toBe(false);
    expect(allowed(fraction, { compute: { gpuMemoryRequest: { min: "10G", max: "10001M" } } })).toBe(true);
    expect(allowed(fraction, { compute: { gpuMemoryRequest: { canEdit: false } } })).toBe(false);
    expect(allowed(fraction, { compute: { gpuRequestType: { options: [{ value: "portion" }] } } })).toBe(false);
  });
  it("does not add placement constraints when node affinity is locked", () => {
    const rules = { nodeAffinityRequired: { canEdit: false } };
    expect(allowed({ ...whole, hasMultipleCapacities: true }, rules)).toBe(false);
    expect(allowed(whole, rules)).toBe(true);
  });
});
