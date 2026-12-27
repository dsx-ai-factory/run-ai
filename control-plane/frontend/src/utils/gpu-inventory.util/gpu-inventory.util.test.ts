/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { afterEach, describe, expect, it, vi } from "vitest";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { projectsMock } from "@/components/project/project-modal/project-modal.mock";
import { maxDeviceMemoryBytes } from "./gpu-capacity.util";
import { gpuTypesForPools, loadGpuPools } from "./gpu-inventory.util";

describe("GPU inventory", () => {
  afterEach(() => vi.restoreAllMocks());

  it("paginates before filtering by pool ID, retaining all capacities but deduplicating selector options", async () => {
    const gpu = (type: string, gb: number) => ({ type, gpuMemoryBytes: gb * 1e9, totalDevices: 2 });
    const pool = {
      id: "3",
      clusterId: "cluster",
      name: "gpu",
      gpuTypes: [gpu("H100", 40), gpu("H100", 80), gpu("A100", 80)],
    };
    const inventory = vi
      .spyOn(clusterService, "getNodepoolsMinimal")
      .mockResolvedValueOnce(Array(500).fill({ ...pool, id: "outside" }))
      .mockResolvedValueOnce([pool]);
    const pools = await loadGpuPools("cluster", projectsMock[0].resources);
    expect(inventory.mock.calls.map((call) => call[3])).toEqual([0, 500]);
    expect(pools).toEqual([pool]);
    expect(gpuTypesForPools(pools)).toEqual(["A100", "H100"]);
  });

  it("checks a single device on a node that can fit the request, even for different sizes of one model", () => {
    const pool = {
      id: "1",
      clusterId: "cluster",
      name: "mixed",
      gpuTypes: [
        { type: "A100", gpuMemoryBytes: 40e9, totalDevices: 16, maxDevicesPerNode: 4 },
        { type: "A100", gpuMemoryBytes: 80e9, totalDevices: 8, maxDevicesPerNode: 2 },
        { type: "H100", gpuMemoryBytes: 96e9, totalDevices: 4, maxDevicesPerNode: 4 },
      ],
    };
    const max = (gpuDevicesRequest: number, gpuType?: string) =>
      maxDeviceMemoryBytes([pool], { gpuType, gpuDevicesRequest });
    expect(max(2, "A100")).toBe(80e9);
    expect(max(4, "A100")).toBe(40e9);
    expect(max(5, "A100")).toBe(80e9);
    expect(max(2, "any")).toBe(96e9);
    expect(max(2, "V100")).toBeUndefined();
  });

  it("does not let an aggregate count override a confirmed per-node fit", () => {
    const pool = {
      id: "1",
      clusterId: "cluster",
      name: "mixed",
      gpuTypes: [
        { type: "A100", gpuMemoryBytes: 40e9, totalDevices: 8, maxDevicesPerNode: 4 },
        { type: "H100", gpuMemoryBytes: 80e9, totalDevices: 4 },
      ],
    };
    expect(maxDeviceMemoryBytes([pool], { gpuDevicesRequest: 4 })).toBe(40e9);
    expect(maxDeviceMemoryBytes([pool], { gpuDevicesRequest: 1 })).toBe(80e9);
  });

  it("falls back only when matching devices have unknown capacity", () => {
    const pool = {
      id: "1",
      clusterId: "cluster",
      name: "mixed",
      gpuTypes: [
        { type: "A100", gpuMemoryBytes: 40e9, totalDevices: 4 },
        { type: "H100", totalDevices: 4 },
      ],
    };
    expect(maxDeviceMemoryBytes([pool], { gpuDevicesRequest: 1 })).toBeUndefined();
    expect(maxDeviceMemoryBytes([pool], { gpuType: "A100", gpuDevicesRequest: 1 })).toBe(40e9);
  });

  it("keeps empty pools separate from incomplete inventory when checking Any", () => {
    const known = {
      id: "1",
      clusterId: "cluster",
      name: "known",
      gpuTypes: [{ type: "A100", gpuMemoryBytes: 40e9, totalDevices: 2 }],
    };
    const missing = { id: "2", clusterId: "cluster", name: "missing" };
    const request = { gpuDevicesRequest: 1 };
    expect(maxDeviceMemoryBytes([known, missing], request)).toBeUndefined();
    expect(maxDeviceMemoryBytes([known, { ...missing, gpuTypes: [] }], request)).toBe(40e9);
    expect(maxDeviceMemoryBytes([known, { ...missing, phase: "Empty" }], request)).toBe(40e9);
    expect(maxDeviceMemoryBytes([known, missing], request, ["known"])).toBe(40e9);
  });

  it("distinguishes an empty project from unrestricted tenant inventory", async () => {
    const pool = { id: "cpu", clusterId: "cluster", name: "cpu" };
    const inventory = vi.spyOn(clusterService, "getNodepoolsMinimal").mockResolvedValue([pool]);
    expect(await loadGpuPools("cluster", [])).toEqual([]);
    expect(inventory).not.toHaveBeenCalled();
    expect(await loadGpuPools(undefined)).toEqual([pool]);
    expect(inventory.mock.calls[0][0]).toBeUndefined();
  });
});
