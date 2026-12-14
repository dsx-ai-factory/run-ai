/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, expect, it } from "vitest";
import type { RecommendationResponseResultsInner } from "@/swagger-models/catalog-service-client";
import {
  getNimRecommendationRequest,
  getGpuRecommendations,
  applyGpuRecommendation,
  applyGpuSettings,
  getGpuSettings,
  gpuRecommendationToDrawerItem,
} from "./nim-gpu-recommendations";

const recommendation = (
  overrides: Partial<RecommendationResponseResultsInner> = {},
): RecommendationResponseResultsInner => ({
  gpuType: "H100",
  gpuMemoryCapacityBytes: 80e9,
  status: "recommended",
  recommendation: { allocationType: "gpu_memory", gpuCount: 1, gpuMemoryPerDeviceBytes: 39_000_000_001 },
  ...overrides,
});

describe("NIM GPU recommendations", () => {
  it("uses the exact model tag, defaults untagged images to latest, and skips other image sources", () => {
    expect(getNimRecommendationRequest("cluster", "nvcr.io/nim/meta/llama:1.2-rc_1")).toEqual({
      clusterId: "cluster",
      image: "nvcr.io/nim/meta/llama",
      tag: "1.2-rc_1",
    });
    expect(getNimRecommendationRequest("cluster", "nvcr.io/nim/meta/llama")?.tag).toBe("latest");
    expect(getNimRecommendationRequest("cluster", "nvcr.io/nim/meta/llama:")).toBeUndefined();
    expect(getNimRecommendationRequest("cluster", "nvcr.io/nim/meta")).toBeUndefined();
    expect(getNimRecommendationRequest("cluster", "docker.io/meta/llama:1")).toBeUndefined();
  });

  it("keeps one smallest available allocation per type and capacity and matches memory and devices within one project node", () => {
    const wholeGpu = { allocationType: "gpu_count", gpuCount: 1, gpuMemoryPerDeviceBytes: 40e9 } as const;
    const results = [
      recommendation({ gpuMemoryCapacityBytes: 40e9, recommendation: wholeGpu }),
      recommendation({ gpuType: "A100" }),
      recommendation({ recommendation: wholeGpu }),
      recommendation(),
      recommendation({ gpuType: "L4", status: "no_recommendation", recommendation: undefined }),
      recommendation({ gpuType: "A40", gpuMemoryCapacityBytes: 80e9, recommendation: { ...wholeGpu, gpuCount: 2 } }),
    ];
    const projectGpus = [
      { type: "H100", gpuMemoryBytes: 40e9, totalDevices: 1, maxDevicesPerNode: 1 },
      { type: "H100", gpuMemoryBytes: 80e9, totalDevices: 1, maxDevicesPerNode: 1 },
      { type: "L4", gpuMemoryBytes: 80e9, totalDevices: 1, maxDevicesPerNode: 1 },
      { type: "A40", gpuMemoryBytes: 80e9, totalDevices: 8, maxDevicesPerNode: 1 },
    ];
    const selected = getGpuRecommendations(results, projectGpus);
    expect(selected.map(({ gpuType, gpuMemoryPerDeviceBytes }) => [gpuType, gpuMemoryPerDeviceBytes])).toEqual([
      ["H100", 40e9],
      ["H100", 39_000_000_001],
    ]);
  });

  it("checks fractional requests against capacity after rounding up to MB", () => {
    const capacity = 80 * 1024 ** 3;
    const inventory = [{ type: "H100", gpuMemoryBytes: capacity, totalDevices: 1 }];
    const candidate = (bytes: number) =>
      recommendation({
        gpuMemoryCapacityBytes: capacity,
        recommendation: { allocationType: "gpu_memory", gpuCount: 1, gpuMemoryPerDeviceBytes: bytes },
      });
    expect(getGpuRecommendations([candidate(85_899_000_001)], inventory)).toHaveLength(0);
    const [valid] = getGpuRecommendations([candidate(85_898_999_999)], inventory);
    expect(applyGpuRecommendation({}, valid).compute.gpuMemoryRequest).toBe("85899M");
    const whole = recommendation({
      gpuMemoryCapacityBytes: capacity,
      recommendation: { allocationType: "gpu_count", gpuCount: 1, gpuMemoryPerDeviceBytes: capacity },
    });
    expect(getGpuRecommendations([whole], inventory)).toHaveLength(1);
  });

  it.each([
    { capacity: 100e6, gpuCount: 2, description: "2 H100 GPUs 50% per device, 100 MB", memory: "50 MB" },
    { capacity: 1e9, gpuCount: 1, description: "1 H100 GPU 50% per device, 1 GB", memory: "500 MB" },
    { capacity: 2e9, gpuCount: 1, description: "1 H100 GPU 50% per device, 2 GB", memory: "1 GB" },
  ])("describes fractional recommendations as $description", ({ capacity, gpuCount, description, memory }) => {
    const gpuType = "H100 NVIDIA Multiprocessor";
    const item = gpuRecommendationToDrawerItem({
      gpuType,
      gpuCount,
      gpuMemoryCapacityBytes: capacity,
      gpuMemoryPerDeviceBytes: capacity / 2,
      allocationType: "gpu_memory",
      estimated: false,
    });
    expect(item.name).toBe(gpuType + " - Min resources");
    expect(item.description).toBe(description);
    expect(item.details).toContainEqual({ title: "GPU type", content: [gpuType] });
    expect(item.details).toContainEqual({ title: "GPU memory per device", content: [`${memory} (50%)`] });
  });

  it.each([
    ["NVIDIA-A100-SXM4-40GB", 2, "2 A100 GPUs"],
    ["Tesla-T4", 1, "1 T4 GPU"],
    ["NVIDIA L40S", 1, "1 L40S GPU"],
    ["Custom Accelerator", 2, "2 Custom Accelerator GPUs"],
  ] as const)("shows the count and model for whole %s devices", (gpuType, gpuCount, description) => {
    const item = gpuRecommendationToDrawerItem({
      gpuType,
      gpuCount,
      gpuMemoryCapacityBytes: 40e9,
      gpuMemoryPerDeviceBytes: 40e9,
      allocationType: "gpu_count",
      estimated: false,
    });
    expect(item.description).toBe(description);
    expect(item.details).toContainEqual({ title: "GPU memory per device", content: ["40 GB (100%)"] });
  });

  it("applies GPU memory as a sufficient decimal quantity and preserves non-GPU fields", () => {
    const [selected] = getGpuRecommendations(
      [recommendation()],
      [{ type: "H100", gpuMemoryBytes: 80e9, totalDevices: 1 }],
    );
    expect(
      applyGpuRecommendation(
        {
          gpuType: "A100",
          compute: { gpuPortionRequest: 0.5, gpuPortionLimit: 0.75, cpuCoreRequest: 4, cpuMemoryRequest: "16G" },
        },
        selected,
      ),
    ).toEqual({
      gpuType: "H100",
      compute: {
        gpuDevicesRequest: 1,
        gpuRequestType: "memory",
        gpuMemoryRequest: "39001M",
        cpuCoreRequest: 4,
        cpuMemoryRequest: "16G",
      },
    });
  });

  it("restores the original node pool priorities when clearing a recommendation and keeps CPU edits", () => {
    const original = { gpuType: "A100", nodePools: ["west", "east"], compute: { gpuDevicesRequest: 1 } };
    const edited = { gpuType: "H100", nodePools: ["north"], compute: { gpuDevicesRequest: 2, cpuCoreRequest: 4 } };
    expect(applyGpuSettings(edited, getGpuSettings(original))).toEqual({
      ...original,
      compute: { gpuDevicesRequest: 1, cpuCoreRequest: 4 },
    });
  });

  it("clears GPU fractioning and memory limits for a whole-device recommendation", () => {
    const [selected] = getGpuRecommendations(
      [recommendation({ recommendation: { allocationType: "gpu_count", gpuCount: 2, gpuMemoryPerDeviceBytes: 80e9 } })],
      [{ type: "H100", gpuMemoryBytes: 80e9, totalDevices: 2, maxDevicesPerNode: 2 }],
    );
    expect(
      applyGpuRecommendation(
        {
          compute: { gpuRequestType: "memory", gpuMemoryRequest: "40G", gpuMemoryLimit: "80G", largeShmRequest: true },
        },
        selected,
      ),
    ).toEqual({ gpuType: "H100", compute: { gpuDevicesRequest: 2, largeShmRequest: true } });
  });
});
