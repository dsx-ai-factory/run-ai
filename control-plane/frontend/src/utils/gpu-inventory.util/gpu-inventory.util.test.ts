/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { afterEach, describe, expect, it, vi } from "vitest";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { projectsMock } from "@/components/project/project-modal/project-modal.mock";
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

  it("distinguishes an empty project from unrestricted tenant inventory", async () => {
    const pool = { id: "cpu", clusterId: "cluster", name: "cpu" };
    const inventory = vi.spyOn(clusterService, "getNodepoolsMinimal").mockResolvedValue([pool]);
    expect(await loadGpuPools("cluster", [])).toEqual([]);
    expect(inventory).not.toHaveBeenCalled();
    expect(await loadGpuPools(undefined)).toEqual([pool]);
    expect(inventory.mock.calls[0][0]).toBeUndefined();
  });
});
