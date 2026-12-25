/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, expect, it } from "vitest";
import type { IResourcesSectionModel } from "@/models/compute-resource.model";
import { computeResourceUtil } from "./compute-resource.util";

function summary(resources: Partial<IResourcesSectionModel>) {
  return computeResourceUtil.computeResourceUISummary({
    gpuDevicesRequest: 1,
    cpuCore: { request: 2 },
    cpuMemory: { request: "4G" },
    ...resources,
  });
}

describe("compute resource UI summary GPU memory", () => {
  it.each([
    { portion: 0.005, expected: "0.5%" },
    { portion: 0.29, expected: "29%" },
    { portion: 0.501, expected: "50.1%" },
  ])("formats a portion of $portion without truncation or float artifacts", ({ portion, expected }) => {
    expect(summary({ gpuPortionRequest: portion })).toBe(
      `GPU Devices: 1 / GPU Memory: ${expected} / CPU Compute: 2 Cores / CPU Memory: 4G`,
    );
  });

  it.each([
    { name: "zero portion", resources: { gpuPortionRequest: 0 }, expected: "0%" },
    { name: "missing portion", resources: {}, expected: "None" },
    {
      name: "memory with a null portion",
      resources: { gpuPortionRequest: null, gpuMemoryRequest: "4G" },
      expected: "4GB",
    },
  ])("preserves the summary for $name", ({ resources, expected }) => {
    expect(summary(resources)).toBe(`GPU Devices: 1 / GPU Memory: ${expected} / CPU Compute: 2 Cores / CPU Memory: 4G`);
  });

  it("keeps a present portion ahead of memory, including a zero portion", () => {
    expect(summary({ gpuPortionRequest: 0, gpuMemoryRequest: "4G" })).toBe(
      "GPU Devices: 1 / GPU Memory: 0% / CPU Compute: 2 Cores / CPU Memory: 4G",
    );
  });
});
