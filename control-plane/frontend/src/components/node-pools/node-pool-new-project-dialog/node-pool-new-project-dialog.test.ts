/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { mount, flushPromises, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia } from "pinia";
import { Quasar, Notify } from "quasar";
import Dialog from "@/components/node-pools/node-pool-new-project-dialog/node-pool-new-project-dialog.vue";
import { SchedulingDepartmentNameFields } from "@/components/node-pools/scheduling-department-name-fields";
import { ProjectNamespaceSection } from "@/components/project/project-edit-form/project-namespace-section";
import { RunaiSelect } from "@/components/common/runai-select/index";
import { SubjectAddableMultiSelect } from "@/components/rbac/common/subject-addable-multi-select/index";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { accessRuleService } from "@/services/control-plane/rbac/access-rule.service/access-rule.service";
const authMocks = vi.hoisted(() => ({
  loadUserOrgUnits: vi.fn(),
  orgUnitList: [
    { id: "t", type: "tenant", name: "runai" },
    { id: "cluster", type: "cluster", name: "Tokyo", parentType: "tenant", parentId: "t" },
    { id: "dep-1", type: "department", name: "research", parentType: "cluster", parentId: "cluster" },
  ],
}));
vi.mock("@/services/control-plane/org-unit.service/org-unit.service", () => ({
  orgUnitService: {
    isProjectNameUnique: vi.fn().mockResolvedValue(true),
    isDepartmentNameUnique: vi.fn().mockResolvedValue(true),
    createProject: vi.fn(),
  },
}));
vi.mock("@/stores/auth.store/index", () => ({ useAuthStore: () => authMocks }));
vi.mock("@/composables/org-unit/use-access-rule-roles.composable", async () => {
  const { ref } = await import("vue");
  return {
    useAccessRuleRoles: () => ({
      roleOptions: ref([{ label: "Project administrator", value: 9 }]),
      canAssignRoles: ref(true),
      loadRoles: vi.fn(),
      validateRole: (role: unknown) => !!role,
      loading: ref(false),
    }),
  };
});
vi.mock("@/services/control-plane/rbac/access-rule.service/access-rule.service", () => ({
  accessRuleService: {
    createAccessRule: vi.fn(),
    createAuthenticatedUsersAccessRule: vi.fn(),
    getSubjects: vi.fn().mockResolvedValue([]),
  },
}));
vi.mock("@/services/control-plane/user.service/user.service", () => ({
  default: { getUsersMinimal: vi.fn().mockResolvedValue([]) },
  userService: { getUsersMinimal: vi.fn().mockResolvedValue([]) },
}));
let wrapper: VueWrapper;
beforeEach(() => {
  vi.mocked(orgUnitService.isProjectNameUnique).mockReset().mockResolvedValue(true);
  vi.mocked(orgUnitService.isDepartmentNameUnique).mockClear();
  vi.mocked(orgUnitService.createProject)
    .mockReset()
    .mockResolvedValue({ id: "new", name: "project-preview", clusterId: "cluster" } as never);
  vi.mocked(accessRuleService.createAccessRule)
    .mockReset()
    .mockResolvedValue({} as never);
  authMocks.loadUserOrgUnits.mockReset().mockResolvedValue([]);
});
afterEach(() => wrapper?.unmount());
async function render(props: Record<string, unknown> = {}) {
  wrapper = mount(Dialog, {
    props: { clusterId: "cluster", clusterName: "Tokyo", departmentId: "dep-1", canCreate: true, ...props },
    global: { plugins: [[Quasar, { plugins: { Notify } }], createPinia()], mocks: { $route: { query: {} } } },
  });
  await flushPromises();
  return wrapper.findComponent(SchedulingDepartmentNameFields).get("input");
}
const create = async () => {
  (document.querySelector('[aid="create-project"]') as HTMLButtonElement).click();
  await flushPromises();
};
describe("new project creation", () => {
  it("shows the current department path in a disabled field", async () => {
    await render();
    const department = document.querySelector<HTMLInputElement>('input[aria-label="Department"]');
    expect(department?.value).toBe("runai/Tokyo/research");
    expect(department?.disabled).toBe(true);
    expect(document.body.textContent).toContain(
      "The project will be created under the following department and can use all of its node pools",
    );
  });

  it("uses the known department name until the scope tree loads", async () => {
    await render({ departmentId: "not-in-tree", departmentName: "vision" });
    expect(document.querySelector<HTMLInputElement>('input[aria-label="Department"]')?.value).toBe("Tokyo/vision");
  });

  it("requires a name before checking uniqueness", async () => {
    await render();
    await create();
    expect(document.body.textContent).toContain("Enter a name");
    expect(document.body.textContent).not.toContain("Enter a name starting");
    expect(orgUnitService.isProjectNameUnique).not.toHaveBeenCalled();
    expect(orgUnitService.createProject).not.toHaveBeenCalled();
  });

  it("checks the name among the cluster's projects", async () => {
    vi.mocked(orgUnitService.isProjectNameUnique).mockResolvedValue(false);
    const name = await render();
    await name.setValue("existing-project");
    await new Promise((resolve) => setTimeout(resolve, 350));
    await create();
    expect(orgUnitService.isProjectNameUnique).toHaveBeenCalledWith("cluster", "existing-project");
    expect(orgUnitService.isDepartmentNameUnique).not.toHaveBeenCalled();
    expect(orgUnitService.createProject).not.toHaveBeenCalled();
    expect(document.body.textContent).toContain("Project’s name and description");
  });
  it("creates the project under the department with a namespace from its name", async () => {
    const name = await render();
    await name.setValue("project-preview");
    await new Promise((resolve) => setTimeout(resolve, 350));
    await create();
    expect(orgUnitService.createProject).toHaveBeenCalledWith({
      name: "project-preview",
      description: "",
      clusterId: "cluster",
      parentId: "dep-1",
      resources: [],
    });
    expect(wrapper.emitted("created")?.[0][0]).toMatchObject({ id: "new" });
    expect(authMocks.loadUserOrgUnits).toHaveBeenCalledOnce();
    expect(wrapper.emitted("close")).toHaveLength(1);
  });
  it("includes the server's reason when the project can't be created", async () => {
    vi.mocked(orgUnitService.createProject).mockRejectedValue({
      response: { data: { message: "namespace project-preview is already taken" } },
    });
    const name = await render();
    await name.setValue("project-preview");
    await new Promise((resolve) => setTimeout(resolve, 350));
    await create();
    expect(document.querySelector(".q-notification__message")?.textContent).toBe(
      "Project project-preview couldn't be created. namespace project-preview is already taken",
    );
    expect(wrapper.emitted("created")).toBeUndefined();
    expect(wrapper.emitted("close")).toBeUndefined();
  });
  it("sends an existing namespace when one is entered", async () => {
    const name = await render();
    await name.setValue("project-preview");
    await new Promise((resolve) => setTimeout(resolve, 350));
    wrapper.findComponent(ProjectNamespaceSection).vm.$emit("update:namespace", "team-ns");
    await create();
    expect(vi.mocked(orgUnitService.createProject).mock.calls[0][0]).toMatchObject({ requestedNamespace: "team-ns" });
  });
  it("doesn't create the project while the chosen existing namespace is empty", async () => {
    const name = await render();
    await name.setValue("project-preview");
    await new Promise((resolve) => setTimeout(resolve, 350));
    wrapper.findComponent(ProjectNamespaceSection).vm.$emit("is-invalid", true);
    await create();
    expect(orgUnitService.createProject).not.toHaveBeenCalled();
  });
  it("assigns project administrators on the new project, and retries only those without creating it again", async () => {
    const name = await render();
    await name.setValue("project-preview");
    await new Promise((resolve) => setTimeout(resolve, 350));
    (document.querySelector('[aid="add-administrator"]') as HTMLButtonElement).click();
    await flushPromises();
    const selects = wrapper.findAllComponents(RunaiSelect);
    expect(selects[1].props("modelValue")).toEqual({ label: "Project administrator", value: 9 });
    selects[0].vm.$emit("update:modelValue", { label: "User", value: "user" });
    await flushPromises();
    wrapper
      .findComponent(SubjectAddableMultiSelect)
      .vm.$emit("update:selected-subjects", [{ label: "a@test.com", value: "a@test.com" }]);
    await flushPromises();
    vi.mocked(accessRuleService.createAccessRule).mockRejectedValueOnce(new Error("Role failed"));
    await create();
    expect(document.querySelector(".department-save-error")?.textContent).toContain("Project created");
    expect(wrapper.emitted("close")).toBeUndefined();
    expect(wrapper.findComponent(SubjectAddableMultiSelect).props("disable")).toBeFalsy();
    wrapper
      .findComponent(SubjectAddableMultiSelect)
      .vm.$emit("update:selected-subjects", [{ label: "b@test.com", value: "b@test.com" }]);
    await flushPromises();

    await create();
    expect(orgUnitService.createProject).toHaveBeenCalledOnce();
    expect(vi.mocked(accessRuleService.createAccessRule).mock.lastCall?.[0]).toMatchObject({
      subjectId: "b@test.com",
      roleId: 9,
      scopeId: "new",
      scopeType: "project",
    });
    expect(wrapper.emitted("close")).toHaveLength(1);
  });
  it("doesn't create a project when the user can't create one under this department", async () => {
    const name = await render({ canCreate: false });
    await name.setValue("project-preview");
    await new Promise((resolve) => setTimeout(resolve, 350));
    expect(document.querySelector('[aid="create-project"]')?.hasAttribute("disabled")).toBe(true);
    await create();
    expect(orgUnitService.createProject).not.toHaveBeenCalled();
  });
});
