/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, it, expect, vi, beforeEach } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import {
  EDIT_ACCESS_ERROR,
  isDepartmentInScopes,
  useDepartmentEditAccess,
} from "@/composables/org-unit/use-department-edit-access.composable";
import { permissionService } from "@/services/authorization/permission.service/permission.service";
import { useAuthStore } from "@/stores/auth.store";
import { usePermissionStore } from "@/stores/permissions.store";
import { Action, type PermittedScopes } from "@/swagger-models/authorization-client/index";

const notify = vi.hoisted(() => vi.fn());
vi.mock("quasar", async (importOriginal) => {
  const original: Record<string, unknown> = await importOriginal();
  return { ...original, useQuasar: () => ({ notify }) };
});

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

  describe("when the scopes can't be loaded", () => {
    type IRetryAction = { label?: string; handler?: () => Promise<void> };
    const retryAction = () =>
      (notify.mock.calls.at(-1)?.[0].actions as IRetryAction[]).find((action) => action.label === "Retry");

    beforeEach(() => {
      notify.mockClear();
      vi.mocked(permissionService.getPermittedScopesForAction).mockRejectedValueOnce(new Error("boom"));
    });

    it("keeps every department in review and offers a retry", async () => {
      const { loadEditAccess, canEditDepartment } = useDepartmentEditAccess();

      expect(await loadEditAccess()).toBe(false);
      expect(canEditDepartment(DEPARTMENT)).toBe(false);
      expect(notify).toHaveBeenCalledWith(expect.objectContaining({ message: EDIT_ACCESS_ERROR }));
      expect(retryAction()).toBeDefined();
    });

    it("restores edit access and tells the caller when the retry succeeds", async () => {
      const onRetried = vi.fn();
      const { loadEditAccess, canEditDepartment } = useDepartmentEditAccess({ onRetried });
      await loadEditAccess();

      await retryAction()?.handler?.();

      expect(canEditDepartment(DEPARTMENT)).toBe(true);
      expect(onRetried).toHaveBeenCalledOnce();
    });
  });
});
