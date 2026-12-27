/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, expect, it } from "vitest";
import { ScopeType } from "@/swagger-models/authorization-client";
import { scopeUtil } from "./scope.util";

describe("GPU inventory project", () => {
  const model = { projectId: "old-project", scopeId: "new-project", scopeType: ScopeType.Project };

  it("uses the selected template project on creation and after a scope change", () => {
    expect(scopeUtil.getGpuInventoryProject({ ...model, projectId: "" }, true)).toBe("new-project");
    expect(scopeUtil.getGpuInventoryProject(model, true)).toBe("new-project");
    expect(scopeUtil.getGpuInventoryProject({ ...model, scopeType: ScopeType.Department }, true)).toBeUndefined();
    expect(scopeUtil.getGpuInventoryProject({ ...model, scopeId: "" }, true)).toBeUndefined();
  });

  it("uses the workload project when launching from a template and handles older metadata", () => {
    expect(scopeUtil.getGpuInventoryProject(model, false)).toBe("old-project");
    expect(scopeUtil.getGpuInventoryProject({ projectId: "saved" }, true)).toBe("saved");
    expect(scopeUtil.getGpuInventoryProject({ projectId: "" }, false)).toBeUndefined();
  });
});
