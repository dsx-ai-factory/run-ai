/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { flushPromises, shallowMount } from "@vue/test-utils";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createTestingPinia } from "@pinia/testing";
import { Quasar } from "quasar";
import GuidedStepsMenu from "./guided-steps-menu.vue";
import { usePermissionStore } from "@/stores/permissions.store";
import { useAuthStore } from "@/stores/auth.store";
import { permissionService } from "@/services/authorization/permission.service/permission.service";
import { Action, ResourceType, ScopeType } from "@/swagger-models/authorization-client";
import { DEPARTMENT_ROUTE_NAMES } from "@/router/department.routes/department.routes.names";
import { EStepNames } from "@/models/org-unit-forms.model";
import type { OrgUnit } from "@/swagger-models/org-unit-service-client";

vi.mock("@/services/authorization/permission.service/permission.service", () => ({
  permissionService: { getPermittedScopesForAction: vi.fn() },
}));

const ADMINISTRATOR: [ResourceType, Action][] = [
  [ResourceType.Department, Action.Update],
  [ResourceType.Project, Action.Read],
];

const mountMenu = (granted: [ResourceType, Action][], route: Record<string, unknown> = { name: "overview" }) => {
  const pinia = createTestingPinia({ createSpy: vi.fn });
  vi.mocked(usePermissionStore(pinia).hasPermission).mockImplementation((resource, action) =>
    granted.some(([r, a]) => r === resource && a === action),
  );
  const push = vi.fn();
  const wrapper = shallowMount(GuidedStepsMenu, {
    global: { plugins: [Quasar, pinia], mocks: { $route: route, $router: { push } } },
  });
  return { wrapper, push, authStore: useAuthStore(pinia) };
};

const optionIds = (wrapper: ReturnType<typeof mountMenu>["wrapper"]) =>
  (wrapper.vm.visibleTourOptions as { id: string }[]).map(({ id }) => id);

describe("guided steps menu", () => {
  beforeEach(() => vi.clearAllMocks());

  it("offers department administrators the projects tour in place of department creation", () => {
    expect(optionIds(mountMenu(ADMINISTRATOR).wrapper)).toContain("department-projects");
    expect(optionIds(mountMenu(ADMINISTRATOR).wrapper)).not.toContain("department-creation");

    const creator = mountMenu([...ADMINISTRATOR, [ResourceType.Department, Action.Create]]).wrapper;
    expect(optionIds(creator)).toContain("department-creation");
    expect(optionIds(creator)).not.toContain("department-projects");
  });

  it("opens the Projects step of the first department the administrator can edit", async () => {
    vi.mocked(permissionService.getPermittedScopesForAction).mockResolvedValue({
      [Action.Update]: { departments: ["dep-2"] },
    } as never);
    const { wrapper, push, authStore } = mountMenu(ADMINISTRATOR);
    authStore.orgUnits = [
      { id: "dep-1", type: ScopeType.Department, parentId: "cluster-1" },
      { id: "dep-2", type: ScopeType.Department, parentId: "cluster-1" },
    ] as unknown as OrgUnit[];

    await wrapper.vm.openDepartmentProjectsTour();
    await flushPromises();

    expect(push).toHaveBeenCalledWith({
      name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
      params: { id: "dep-2" },
      query: { startTour: "true", stepName: EStepNames.Projects, t: expect.any(String) },
    });
  });

  it("restarts the tour on the department already open for editing", async () => {
    const { wrapper, push } = mountMenu(ADMINISTRATOR, {
      name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
      params: { id: "dep-7" },
    });

    await wrapper.vm.openDepartmentProjectsTour();

    expect(permissionService.getPermittedScopesForAction).not.toHaveBeenCalled();
    expect(push).toHaveBeenCalledWith(expect.objectContaining({ params: { id: "dep-7" } }));
  });

  it("falls back to the departments list when no department can be edited", async () => {
    vi.mocked(permissionService.getPermittedScopesForAction).mockRejectedValue(new Error("down"));
    const { wrapper, push } = mountMenu(ADMINISTRATOR);

    await wrapper.vm.openDepartmentProjectsTour();

    expect(push).toHaveBeenCalledWith({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_INDEX });
  });
});
