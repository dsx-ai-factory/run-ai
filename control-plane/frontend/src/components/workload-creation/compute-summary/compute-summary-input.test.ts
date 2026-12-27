/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, expect, it } from "vitest";
import { computed, reactive } from "vue";
import type { IUISuperWorkloadSpec } from "@/models/workload.model";
import { DistributedFramework, GpuRequestType, Preemptibility } from "@/swagger-models/workloads-client";
import { computeSummaryInput } from "./compute-summary-input";

describe("computeSummaryInput", () => {
  it("treats a compute resource as a single pod and compares requests and limits in the same units", () => {
    const { groups, nodePools } = computeSummaryInput({
      compute: {
        gpuDevicesRequest: 2,
        gpuRequestType: GpuRequestType.Memory,
        gpuMemoryRequest: "1.25G",
        gpuMemoryLimit: "1500M",
        cpuCoreRequest: 0.25,
        cpuMemoryRequest: "500M",
        cpuMemoryLimit: "0.5G",
      },
    });

    expect(nodePools).toEqual([]);
    expect(groups).toMatchObject([
      {
        devices: 2,
        memory: { type: "memory", bytes: 1_250_000_000 },
        cpuCores: 0.25,
        cpuMemoryBytes: 500_000_000,
        higherGpuLimit: true,
        higherCpuLimit: false,
        count: 1,
        min: 1,
        max: 1,
      },
    ]);
  });

  it("preserves binary quantities and the GPU type on saved compute assets", () => {
    const compute = { gpuDevicesRequest: 1, gpuType: "H100", cpuMemoryRequest: "1.5Gi", cpuMemoryLimit: "1536Mi" };
    expect(computeSummaryInput({ compute }).groups[0]).toMatchObject({
      gpuType: "H100",
      cpuMemoryBytes: 1.5 * 1024 ** 3,
      higherCpuLimit: false,
    });
    expect(computeSummaryInput({ gpuType: "any", compute }).groups[0].gpuType).toBeUndefined();
  });

  it("follows form edits and preset replacements without using inactive fractional fields", () => {
    const spec = reactive<IUISuperWorkloadSpec>({
      nodePools: ["b", "a"],
      preemptibility: Preemptibility.NonPreemptible,
      gpuType: "any",
      compute: {
        gpuDevicesRequest: 2,
        gpuRequestType: GpuRequestType.Portion,
        gpuPortionRequest: 0.3,
        gpuPortionLimit: 0.5,
        gpuMemoryRequest: "10G",
      },
    });
    const input = computed(() => computeSummaryInput(spec));
    expect(input.value).toMatchObject({
      nodePools: ["b", "a"],
      preemptibility: Preemptibility.NonPreemptible,
      groups: [{ memory: { type: "portion", fraction: 0.3 }, higherGpuLimit: true }],
    });
    expect(input.value.groups[0].gpuType).toBeUndefined();

    spec.nodePools = ["a"];
    spec.gpuType = "NVIDIA-H100";
    spec.compute = { gpuDevicesRequest: 1, cpuCoreRequest: 1, cpuCoreLimit: 2 };
    expect(input.value).toMatchObject({
      nodePools: ["a"],
      groups: [
        {
          devices: 1,
          gpuType: "NVIDIA-H100",
          memory: { type: "whole" },
          higherGpuLimit: false,
          higherCpuLimit: false,
        },
      ],
    });
  });

  it("accepts the new memory portion fields while preserving the edited form value", () => {
    const compute = {
      gpuDevicesRequest: 1,
      gpuRequestType: GpuRequestType.Portion,
      gpuMemoryPortionRequest: 0.5,
      gpuMemoryPortionLimit: 0.75,
    };

    expect(computeSummaryInput({ compute }).groups[0]).toMatchObject({
      memory: { type: "portion", fraction: 0.5 },
      higherGpuLimit: true,
    });
    expect(computeSummaryInput({ compute: { ...compute, gpuPortionRequest: 0.8 } }).groups[0]).toMatchObject({
      memory: { type: "portion", fraction: 0.8 },
      higherGpuLimit: false,
    });
  });

  it("reads legacy whole-device presets without treating a portion as a multiplier or overriding cleared devices", () => {
    const compute = { gpuRequestType: GpuRequestType.Portion, gpuPortionRequest: 4 };
    expect(computeSummaryInput({ compute }).groups[0]).toMatchObject({ devices: 4, memory: { type: "whole" } });
    expect(computeSummaryInput({ compute: { ...compute, gpuDevicesRequest: 0 } }).groups[0].devices).toBe(0);
  });

  it("uses zero for incomplete quantities and ignores a cleared GPU request", () => {
    expect(
      computeSummaryInput({
        compute: {
          gpuDevicesRequest: 0,
          gpuRequestType: GpuRequestType.Memory,
          gpuMemoryLimit: "1G",
          cpuMemoryRequest: "NaNG",
        },
      }).groups[0],
    ).toMatchObject({ devices: 0, higherGpuLimit: false, cpuMemoryBytes: 0 });
  });

  it.each([
    [{}, 1, 1],
    [{ minReplicas: 0 }, 0, 1],
    [{ minReplicas: 3 }, 3, 3],
    [{ minReplicas: 0, maxReplicas: 5 }, 0, 5],
    [{ minReplicas: 2, maxReplicas: 6 }, 2, 6],
  ] as const)("applies inference scaling defaults for %j", (autoscaling, min, max) => {
    expect(computeSummaryInput({ autoscaling }).groups).toMatchObject([{ count: min, min, max, unit: "replica" }]);
  });

  it("counts only the concurrent training pods", () => {
    expect(computeSummaryInput({ completions: 10, parallelism: 3 }).groups).toMatchObject([
      { count: 3, min: 3, max: 3, unit: "pod" },
    ]);
  });

  it.each([
    [undefined, undefined, 4, 4, false],
    [2, undefined, 2, 4, true],
    [undefined, 6, 4, 6, true],
    [2, 6, 2, 6, true],
  ] as const)("applies worker elasticity with min %s and max %s", (minReplicas, maxReplicas, min, max, elastic) => {
    const { groups } = computeSummaryInput({
      distributedFramework: DistributedFramework.PyTorch,
      numWorkers: 4,
      minReplicas,
      maxReplicas,
      compute: { gpuDevicesRequest: 2 },
    });
    expect(groups).toMatchObject([{ role: "worker", unit: "worker", devices: 2, count: 4, min, max, elastic }]);
  });

  it("uses project defaults for both roles when no worker pools were supplied", () => {
    const input = computeSummaryInput({ numWorkers: 2 }, { nodePools: ["master-only"] });
    expect(input.nodePools).toEqual([]);
    expect(input.groups.map((group) => group.nodePools)).toEqual([[], []]);
  });

  it("inherits the worker pools when the master has no explicit selection", () => {
    const input = computeSummaryInput({ numWorkers: 2, nodePools: ["large"] }, { nodePools: [] });
    expect(input.groups[1].nodePools).toEqual(["large"]);
  });

  it("keeps a single master separate from workers and counts shared pools only once", () => {
    const { groups, nodePools } = computeSummaryInput(
      { distributedFramework: DistributedFramework.Tf, numWorkers: 2, minReplicas: 1, nodePools: ["a", "b"] },
      { compute: { gpuDevicesRequest: 1 }, nodePools: ["b", "c"] },
    );
    expect(groups).toMatchObject([
      { role: "worker", count: 2, min: 2, max: 2, nodePools: ["a", "b"] },
      { role: "master", count: 1, devices: 1, nodePools: ["b", "c"] },
    ]);
    expect(nodePools).toEqual(["a", "b", "c"]);
  });

  it("counts only CPU resources for the MPI launcher even if its compute preset includes GPUs", () => {
    const { groups } = computeSummaryInput(
      { distributedFramework: DistributedFramework.Mpi, numWorkers: 4, nodePools: ["a"] },
      { compute: { gpuDevicesRequest: 2, cpuCoreRequest: 1, cpuMemoryRequest: "2G", cpuMemoryLimit: "3G" } },
    );
    expect(groups[1]).toMatchObject({
      role: "master",
      devices: 0,
      cpuCores: 1,
      higherCpuLimit: true,
      nodePools: ["a"],
    });
  });

  it("multiplies both distributed inference roles by replicas and preserves role-specific models", () => {
    const { groups } = computeSummaryInput({
      replicas: 3,
      workers: 4,
      leader: { gpuType: "A100", compute: { gpuDevicesRequest: 1 } },
      worker: { gpuType: "H100", compute: { gpuDevicesRequest: 2 } },
      nodePools: ["a"],
    });
    expect(groups).toMatchObject([
      { role: "leader", count: 3, min: 3, max: 3, devices: 1, gpuType: "A100", nodePools: ["a"] },
      {
        role: "worker",
        count: 12,
        min: 12,
        max: 12,
        devices: 2,
        gpuType: "H100",
        workersPerReplica: 4,
        nodePools: ["a"],
      },
    ]);
  });

  it("handles leader-only inference and partially configured distributed steps", () => {
    expect(
      computeSummaryInput({ leader: {}, workers: 0, worker: { compute: { gpuDevicesRequest: 2 } } }).groups,
    ).toMatchObject([{ role: "leader", count: 1, devices: 0 }]);
    expect(computeSummaryInput({ numWorkers: 3 }, {}).groups).toMatchObject([
      { role: "worker", count: 3 },
      { role: "master", count: 1, devices: 0 },
    ]);
  });
});
