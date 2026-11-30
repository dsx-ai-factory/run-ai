/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, it, expect, vi, beforeEach } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import {
  isDepartmentInScopes,
  useDepartmentEditAccess,
} from "@/composables/org-unit/use-department-edit-access.composable";
import { permissionService } from "@/services/authorization/permission.service/permission.service";
import { useAuthStore } from "@/stores/auth.store";
import { usePermissionStore } from "@/stores/permissions.store";
import { Action, type PermittedScopes } from "@/swagger-models/authorization-client/index";

vi.mock("@/services/authorization/permission.service/permission.service", () => ({
  permissionService: { getPermittedScopesForAction: vi.fn() },
}));

const DEPARTMENT = { id: "4", clusterId: "cluster-a" };
const TENANT_ID = 1001;

describe("isDepartmentInScopes", () => {
  for (const tc of [
    { name: "no scopes", scopes: undefined, want: false },
    { name: "system scope", scopes: { system: true }, want: true },
    { name: "the user's tenant", scopes: { tenants: [String(TENANT_ID)] }, want: true },
    { name: "another tenant", scopes: { tenants: ["2002"] }, want: false },
    { name: "the department's cluster", scopes: { clusters: ["cluster-a"] }, want: true },
    { name: "another cluster", scopes: { clusters: ["cluster-b"] }, want: false },
    { name: "the department itself", scopes: { departments: ["4"] }, want: true },
    { name: "another department", scopes: { departments: ["5"] }, want: false },
    { name: "a project only", scopes: { projects: ["4"] }, want: false },
  ] as { name: string; scopes?: PermittedScopes; want: boolean }[]) {
    it(`returns ${tc.want} for ${tc.name}`, () => {
      expect(isDepartmentInScopes(tc.scopes, DEPARTMENT, TENANT_ID)).toBe(tc.want);
    });
  }
});

describe("useDepartmentEditAccess", () => {
  let canUpdate: boolean;

  beforeEach(() => {
    setActivePinia(createPinia());
    canUpdate = true;
    vi.spyOn(usePermissionStore(), "hasPermission").mockImplementation(() => canUpdate);
    useAuthStore().currentUser.tenantId = TENANT_ID;
    vi.mocked(permissionService.getPermittedScopesForAction)
      .mockReset()
      .mockResolvedValue({ [Action.Update]: { departments: ["4"] } } as never);
  });

  it("allows only the departments in the update scopes", async () => {
    const { loadEditAccess, canEditDepartment } = useDepartmentEditAccess();
    await loadEditAccess();

    expect(canEditDepartment(DEPARTMENT)).toBe(true);
    expect(canEditDepartment({ id: "5", clusterId: "cluster-a" })).toBe(false);
  });

  it("reports loading and keeps the global permission until the scopes arrive", async () => {
    const { loadingEditAccess, loadEditAccess, canEditDepartment } = useDepartmentEditAccess();

    expect(loadingEditAccess.value).toBe(true);
    expect(canEditDepartment({ id: "5", clusterId: "cluster-a" })).toBe(true);

    await loadEditAccess();

    expect(loadingEditAccess.value).toBe(false);
    expect(canEditDepartment({ id: "5", clusterId: "cluster-a" })).toBe(false);
  });

  it("denies every department and skips the scopes request without Department update", async () => {
    canUpdate = false;
    const { loadEditAccess, canEditDepartment } = useDepartmentEditAccess();
    await loadEditAccess();

    expect(permissionService.getPermittedScopesForAction).not.toHaveBeenCalled();
    expect(canEditDepartment(DEPARTMENT)).toBe(false);
  });

  it("falls back to the global permission when the scopes can't be loaded", async () => {
    vi.mocked(permissionService.getPermittedScopesForAction).mockRejectedValue(new Error("boom"));
    const { loadEditAccess, canEditDepartment } = useDepartmentEditAccess();
    await loadEditAccess();

    expect(canEditDepartment({ id: "5", clusterId: "cluster-b" })).toBe(true);
  });
});
