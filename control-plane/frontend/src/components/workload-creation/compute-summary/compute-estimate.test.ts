/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, expect, it } from "vitest";
import { ESchedulingMode as Mode } from "@/models/scheduling-mode.model";
import { DistributedFramework, GpuRequestType } from "@/swagger-models/workloads-client";
import { computeSummaryInput } from "./compute-summary-input";
import {
  estimateCompute,
  formatGpu,
  formatMemory,
  formatRange,
  quotaPrecision,
  type ISubmissionQuotaPool,
} from "./compute-estimate";

const mixed: ISubmissionQuotaPool = {
  name: "mixed",
  mode: Mode.Guaranteed,
  guaranteed: 3,
  allocated: 0.25,
  limit: 3,
  gpuTypes: [
    { type: "A100", gpuMemoryBytes: 40e9, totalDevices: 8, maxDevicesPerNode: 4 },
    { type: "A100", gpuMemoryBytes: 80e9, totalDevices: 4, maxDevicesPerNode: 2 },
    { type: "H100", gpuMemoryBytes: 96e9, totalDevices: 1 },
  ],
};
const memory = {
  gpuRequestType: GpuRequestType.Memory,
  gpuDevicesRequest: 2,
  gpuMemoryRequest: "20G",
  gpuMemoryLimit: "80G",
};
const fractional = {
  gpuRequestType: GpuRequestType.Portion,
  gpuDevicesRequest: 2,
  gpuPortionRequest: 0.25,
  gpuPortionLimit: 0.75,
};
const whole = { gpuDevicesRequest: 1 };

describe("compute estimate", () => {
  it("only falls back to quota from selected pools when no node fits", () => {
    const input = computeSummaryInput({ compute: { gpuDevicesRequest: 17 }, nodePools: ["mixed"] });
    const result = estimateCompute(input, [mixed, { ...mixed, name: "other", guaranteed: 20 }]);
    expect(result.groups[0].eligible).toEqual([]);
    expect(result.quota).toMatchObject({ guaranteed: 3, inUse: 0.25 });
  });

  it("charges whole devices and translates only a selected model into per-device memory", () => {
    const any = estimateCompute(computeSummaryInput({ compute: whole }), [mixed]);
    expect(any.requested).toEqual({ low: 1, high: 1 });
    expect(any.groups[0].bytes).toBeUndefined();
    const named = estimateCompute(computeSummaryInput({ compute: whole, gpuType: "H100" }), [mixed]);
    expect(named.groups[0].bytes).toEqual({ low: 96e9, high: 96e9 });
  });

  it("uses the memory portion per device, then multiplies by devices and concurrent pods", () => {
    const input = computeSummaryInput({ compute: fractional, gpuType: "A100", parallelism: 3 });
    const result = estimateCompute(input, [mixed]);
    expect(result.groups[0]).toMatchObject({
      bytes: { low: 10e9, high: 20e9 },
      perPod: { low: 0.5, high: 0.5 },
      higherGpuLimit: true,
    });
    expect(result.requested).toEqual({ low: 1.5, high: 1.5 });
  });

  it("uses the largest and smallest fitting cards for the low and high estimates, independent of the limit", () => {
    const input = computeSummaryInput({ compute: memory, autoscaling: { minReplicas: 2, maxReplicas: 5 } });
    const result = estimateCompute(input, [mixed]);
    expect(result.groups[0]).toMatchObject({
      bytes: { low: 20e9, high: 20e9 },
      fraction: { low: 0.25, high: 0.5 },
      perPod: { low: 0.5, high: 1 },
    });
    expect(result.scaling).toBe("replicas");
    expect(result.requested).toEqual({ low: 1, high: 2 });
    expect(result.min).toEqual(result.requested);
    expect(result.max).toEqual({ low: 2.5, high: 5 });
  });

  it("uses confirmed per-node counts before aggregate totals for multi-device estimates", () => {
    const input = computeSummaryInput({ compute: memory });
    const aggregate = { ...mixed, name: "legacy", gpuTypes: [{ type: "H100", totalDevices: 8, gpuMemoryBytes: 100e9 }] };
    const group = estimateCompute(input, [mixed, aggregate]).groups[0];
    expect(group.eligible).toEqual(["mixed"]);
    expect(group.fraction).toEqual({ low: 0.25, high: 0.5 });
    expect(estimateCompute(input, [aggregate]).groups[0].fraction).toEqual({ low: 0.2, high: 0.2 });
  });

  it("computes extrema without spreading the inventory into function arguments", () => {
    const input = computeSummaryInput({ compute: memory, nodePools: ["large"] });
    const gpuTypes = Array<{ type: string; gpuMemoryBytes: number; totalDevices: number }>(150_000).fill({
      type: "A100",
      gpuMemoryBytes: 40e9,
      totalDevices: 8,
    });
    gpuTypes.push({ type: "A100", gpuMemoryBytes: 80e9, totalDevices: 8 });
    const estimate = estimateCompute(input, [mixed, { ...mixed, name: "large", gpuTypes }]);
    expect(estimate.max).toEqual({ low: 0.5, high: 1 });
    expect(estimate.groups[0].eligible).toEqual(["large"]);
  });

  it("shows the largest per-device capacity only when all otherwise matching cards are too small", () => {
    const compute = { ...memory, gpuDevicesRequest: 1, gpuMemoryRequest: "90G" };
    const input = computeSummaryInput({ gpuType: "A100", compute });
    expect(estimateCompute(input, [mixed]).groups[0].exceededCapacity).toBe(80e9);
    const unknown = { ...mixed, name: "unknown", gpuTypes: [{ type: "A100", totalDevices: 1 }] };
    expect(estimateCompute(input, [mixed, unknown]).groups[0].exceededCapacity).toBeUndefined();
    const anyModel = computeSummaryInput({ compute });
    expect(estimateCompute(anyModel, [mixed]).groups[0].exceededCapacity).toBeUndefined();
  });

  it("excludes undersized cards, accepting exact memory and per-node device boundaries", () => {
    const input = computeSummaryInput({ gpuType: "A100", compute: { ...memory, gpuMemoryRequest: "80G" } });
    expect(estimateCompute(input, [mixed]).requested).toEqual({ low: 2, high: 2 });
  });

  it.each([
    { gpuType: "V100", compute: whole },
    { gpuType: "A100", compute: { ...memory, gpuMemoryRequest: "81G" } },
    { gpuType: "A100", compute: { gpuDevicesRequest: 5 } },
    { gpuType: "H100", compute: { gpuDevicesRequest: 2 } },
  ])("excludes pools that cannot meet the model, memory or per-node count for %j", (spec) => {
    const result = estimateCompute(computeSummaryInput(spec), [mixed, { ...mixed, name: "cpu", gpuTypes: [] }]);
    expect(result.groups[0].eligible).toEqual([]);
    expect(result.quota?.guaranteed).toBe(6);
  });

  it("keeps a zero replica minimum and marks unknown memory costs unavailable", () => {
    const input = computeSummaryInput({ compute: memory, autoscaling: { minReplicas: 0, maxReplicas: 3 } });
    const result = estimateCompute(input, [
      mixed,
      { ...mixed, name: "unreported", gpuTypes: [{ type: "A100", totalDevices: 8, maxDevicesPerNode: 4 }] },
      { name: "unknown", mode: Mode.Unknown },
    ]);
    expect(result.min).toEqual({ low: 0, high: 0 });
    expect(result.max).toBeUndefined();
    expect(result.quota).toBeUndefined();
    expect(result.groups[0].eligible).toEqual(["mixed", "unreported", "unknown"]);
  });

  it("keeps known guarantees when only a ranked allocation is unavailable", () => {
    const input = computeSummaryInput({ compute: fractional });
    const missing = estimateCompute(input, []);
    expect(missing.requested).toEqual({ low: 0.5, high: 0.5 });
    expect(missing.quota).toBeUndefined();
    const ranked = { ...mixed, name: "ranked", mode: Mode.Ranked, guaranteed: 0, allocated: undefined };
    const partial = estimateCompute(input, [mixed, ranked]);
    expect(partial.quota).toMatchObject({ guaranteed: 3, inUse: 0.25, knownAllocated: 0.25 });
  });

  it("counts eligible guarantees and allocation once across a mixed scheduling-mode selection", () => {
    const input = computeSummaryInput({ compute: whole, nodePools: ["mixed", "ranked", "proportional"] });
    const pools = [
      mixed,
      { ...mixed, mode: Mode.Ranked, name: "ranked", guaranteed: 0, allocated: 0.5 },
      { ...mixed, mode: Mode.Proportional, name: "proportional", guaranteed: 0, allocated: 1 },
      { ...mixed, name: "unselected" },
    ];
    expect(estimateCompute(input, pools).quota).toMatchObject({
      guaranteed: 3,
      inUse: 0.25,
      knownAllocated: 1.75,
      overQuotaAllowed: true,
    });
    expect(estimateCompute(input, [mixed]).quota?.overQuotaAllowed).toBe(false);
  });

  it("adds an elastic PyTorch worker range to the fixed master without doubling shared pool quota", () => {
    const input = computeSummaryInput(
      {
        distributedFramework: DistributedFramework.PyTorch,
        numWorkers: 3,
        minReplicas: 2,
        maxReplicas: 7,
        compute: fractional,
      },
      { compute: whole },
    );
    const result = estimateCompute(input, [mixed]);
    expect(result.scaling).toBe("workers");
    expect(result.requested).toEqual({ low: 2.5, high: 2.5 });
    expect(result.min).toEqual({ low: 2, high: 2 });
    expect(result.max).toEqual({ low: 4.5, high: 4.5 });
    expect(result.quota?.guaranteed).toBe(3);
  });

  it("excludes the MPI launcher's inherited GPU request and its separate CPU-only pool", () => {
    const input = computeSummaryInput(
      {
        distributedFramework: DistributedFramework.Mpi,
        numWorkers: 2,
        compute: whole,
        nodePools: ["mixed"],
      },
      { compute: whole, nodePools: ["launcher"] },
    );
    const result = estimateCompute(input, [mixed, { ...mixed, name: "launcher", gpuTypes: [] }]);
    expect(result.requested).toEqual({ low: 2, high: 2 });
    expect(result.quota?.guaranteed).toBe(3);
  });

  it("counts every distributed inference replica's leader and workers without double-counting quota", () => {
    const input = computeSummaryInput({
      replicas: 3,
      workers: 2,
      leader: { compute: whole, gpuType: "H100" },
      worker: { compute: memory, gpuType: "A100" },
    });
    const result = estimateCompute(input, [mixed, { ...mixed, name: "cpu", gpuTypes: [] }]);
    expect(result.groups.map((group) => group.eligible)).toEqual([["mixed"], ["mixed"]]);
    expect(result.requested).toEqual({ low: 6, high: 9 });
    expect(result.scaling).toBeUndefined();
    expect(result.quota?.guaranteed).toBe(3);
  });
});

describe("compute estimate formatting", () => {
  it.each([
    [3 * 0.5125, "1.538"],
    [2 * 0.76875, "1.538"],
    [3 * 0.5125 + 0.25, "1.788"],
    [2 * 0.33325, "0.667"],
    [2 * 0.33375, "0.668"],
    [1.53749999, "1.537"],
    [1.53750001, "1.538"],
  ] as const)("rounds the decimal demand %s consistently across device counts", (value, expected) => {
    expect(formatGpu(value)).toBe(expected);
  });

  it("retains extra precision when a decimal midpoint would round up to quota", () => {
    expect(quotaPrecision(3 * 0.6665, 2)).toBe(6);
    expect(formatGpu(3 * 0.6665, 6)).toBe("1.9995");
    expect(quotaPrecision(0.4999995, 0.5)).toBe(9);
    expect(formatGpu(0.4999995, 9)).toBe("0.4999995");
  });

  it("keeps small positive quantities visible and collapses ranges with identical rounded ends", () => {
    expect(formatGpu(0)).toBe("0");
    expect(formatGpu(0.0001)).toBe("<0.001");
    expect(formatRange({ low: 0.125, high: 0.12501 })).toBe("0.125");
    expect(formatRange(undefined)).toBe("—");
  });

  it("adds precision only for indistinguishable projections and keeps leading and trailing integer zeros", () => {
    expect(quotaPrecision(undefined, 0.5)).toBe(3);
    expect(quotaPrecision(0.2 + 0.1, 0.3)).toBe(3);
    expect(quotaPrecision(0.500011, 0.5)).toBe(6);
    expect(quotaPrecision(0.50000023, 0.5)).toBe(9);
    expect(formatGpu(0.50000023, 9)).toBe("0.50000023");
    expect(formatGpu(0.000012, 6)).toBe("0.000012");
    expect(formatGpu(100, 6)).toBe("100");
  });

  it("labels decimal MB and GB ranges using the same unit at both ends", () => {
    expect(formatMemory({ low: 125e6, high: 500e6 })).toBe("125–500 MB");
    expect(formatMemory({ low: 1e9, high: 2.5e9 })).toBe("1–2.5 GB");
  });
});
