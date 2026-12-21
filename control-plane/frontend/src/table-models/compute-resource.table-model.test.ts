/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, expect, it } from "vitest";
import { AssetKind, Scope, type ComputeAsset, type ComputeAssetSpec } from "@/swagger-models/assets-service-client";
import { getFieldContent } from "@/utils/table-format.util";
import { allComputeResourceColumnsMap } from "./compute-resource.table-model";

function gpuMemoryCells(spec: ComputeAssetSpec) {
  const row: ComputeAsset = {
    meta: {
      id: "compute-1",
      name: "Compute resource",
      kind: AssetKind.Compute,
      scope: Scope.Project,
      createdBy: "test-user",
      createdAt: "2026-12-21T00:00:00Z",
      updatedBy: "test-user",
      updatedAt: "2026-12-21T00:00:00Z",
    },
    spec,
  };
  return {
    request: getFieldContent(allComputeResourceColumnsMap.gpuMemoryRequest, row),
    limit: getFieldContent(allComputeResourceColumnsMap.gpuMemoryLimit, row),
  };
}

describe("compute resource table GPU memory cells", () => {
  it.each([
    { request: 0.005, limit: 0.29, expected: { request: "0.5%", limit: "29%" } },
    { request: 0.501, limit: 0.502, expected: { request: "50.1%", limit: "50.2%" } },
  ])("formats fractional request $request and limit $limit", ({ request, limit, expected }) => {
    expect(gpuMemoryCells({ gpuPortionRequest: request, gpuPortionLimit: limit })).toEqual(expected);
  });

  it.each([
    { name: "zero", spec: { gpuPortionRequest: 0, gpuPortionLimit: 0 } },
    { name: "missing", spec: { gpuPortionRequest: null } },
  ])("keeps the placeholder for $name portions", ({ spec }) => {
    expect(gpuMemoryCells(spec)).toEqual({ request: "-", limit: "-" });
  });

  it("prefers explicit memory requests and limits over portion values", () => {
    expect(
      gpuMemoryCells({
        gpuPortionRequest: 0.501,
        gpuPortionLimit: 0.502,
        gpuMemoryRequest: "4G",
        gpuMemoryLimit: "8G",
      }),
    ).toEqual({ request: "4 GB", limit: "8 GB" });
  });
});
