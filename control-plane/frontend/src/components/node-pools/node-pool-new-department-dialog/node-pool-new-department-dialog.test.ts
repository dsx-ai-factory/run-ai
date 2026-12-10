/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { mount, flushPromises, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, onTestFinished, vi } from "vitest";
import { createPinia } from "pinia";
import { Quasar, Notify, QSelect } from "quasar";
import Dialog from "@/components/node-pools/node-pool-new-department-dialog/node-pool-new-department-dialog.vue";
import { SchedulingDepartmentNameFields } from "@/components/node-pools/scheduling-department-name-fields";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { InternalServerError } from "@/models/http-response.model";
vi.mock("@/services/control-plane/org-unit.service/org-unit.service", () => ({
  orgUnitService: {
    isDepartmentNameUnique: vi.fn().mockResolvedValue(true),
    createDepartment: vi.fn(),
  },
}));
vi.mock("@/stores/permissions.store/index", () => ({ usePermissionStore: () => ({ hasPermission: () => true }) }));
const loadRoles = vi.hoisted(() => vi.fn());
vi.mock("@/composables/node-pool/use-access-rule-roles.composable", async () => {
  const { ref } = await import("vue");
  return {
    useAccessRuleRoles: () => ({
      roleOptions: ref([{ label: "Department administrator", value: 7 }]),
      canAssignRoles: ref(true),
      loadRoles,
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
import { accessRuleService } from "@/services/control-plane/rbac/access-rule.service/access-rule.service";
import { RunaiSelect } from "@/components/common/runai-select/index";
import { SubjectAddableMultiSelect } from "@/components/rbac/common/subject-addable-multi-select/index";
vi.mock("@/services/control-plane/user.service/user.service", () => ({
  default: { getUsersMinimal: vi.fn().mockResolvedValue([]) },
  userService: { getUsersMinimal: vi.fn().mockResolvedValue([]) },
}));
let wrapper: VueWrapper;
beforeEach(() => {
  loadRoles.mockReset().mockResolvedValue(undefined);
  vi.mocked(orgUnitService.isDepartmentNameUnique).mockReset().mockResolvedValue(true);
  vi.mocked(orgUnitService.createDepartment)
    .mockReset()
    .mockResolvedValue({ id: "new", name: "department-preview", clusterId: "cluster" } as never);
  vi.mocked(accessRuleService.createAccessRule)
    .mockReset()
    .mockResolvedValue({} as never);
});
afterEach(() => wrapper?.unmount());
async function render() {
  wrapper = mount(Dialog, {
    props: { clusterId: "cluster", clusterName: "Tokyo" },
    global: { plugins: [[Quasar, { plugins: { Notify } }], createPinia()], mocks: { $route: { query: {} } } },
  });
  await flushPromises();
  return wrapper.findComponent(SchedulingDepartmentNameFields).get("input");
}
describe("new department creation", () => {
  it("rejects an invalid department name before creation", async () => {
    const name = await render();
    await name.setValue("invalid department name");
    await new Promise((resolve) => setTimeout(resolve, 350));
    (document.querySelector('[aid="create-department"]') as HTMLButtonElement).click();
    await flushPromises();
    expect(orgUnitService.createDepartment).not.toHaveBeenCalled();
    expect(wrapper.emitted("close")).toBeUndefined();
  });
  it("rejects an existing department name before creation", async () => {
    vi.mocked(orgUnitService.isDepartmentNameUnique).mockResolvedValue(false);
    const name = await render();
    await name.setValue("existing-department");
    await new Promise((resolve) => setTimeout(resolve, 350));
    (document.querySelector('[aid="create-department"]') as HTMLButtonElement).click();
    await flushPromises();
    expect(orgUnitService.isDepartmentNameUnique).toHaveBeenCalledWith("cluster", "existing-department");
    expect(orgUnitService.createDepartment).not.toHaveBeenCalled();
    expect(wrapper.emitted("close")).toBeUndefined();
  });
  it("uses safe copy when department name validation fails", async () => {
    vi.mocked(orgUnitService.isDepartmentNameUnique).mockRejectedValue(
      new InternalServerError("Database lookup failed"),
    );
    const name = await render();
    const notify = vi.spyOn(wrapper.vm.$q, "notify").mockImplementation(() => () => {});
    const log = vi.spyOn(console, "error").mockImplementation(() => {});
    onTestFinished(() => {
      notify.mockRestore();
      log.mockRestore();
    });
    await name.setValue("department-preview");
    await vi.waitFor(() => expect(notify).toHaveBeenCalled());
    expect(notify).toHaveBeenCalledWith(
      expect.objectContaining({ type: "negative", message: "Failed to validate department name" }),
    );
    expect(orgUnitService.createDepartment).not.toHaveBeenCalled();
  });
  it("defaults the administrator row to the eligible API-backed department administrator role", async () => {
    await render();
    (document.querySelector('[aid="add-department-administrator"]') as HTMLButtonElement).click();
    await flushPromises();
    const role = wrapper.findAllComponents(RunaiSelect).find((select) => select.props("label") === "Role");
    expect(role?.props("modelValue")).toEqual({ label: "Department administrator", value: 7 });
  });
  it("lets the administrator section reopen after a role load failure with a dismiss-only notification", async () => {
    loadRoles.mockRejectedValueOnce(new Error("Role service unavailable"));
    await render();
    const notify = vi.spyOn(wrapper.vm.$q, "notify").mockImplementation(() => () => {});
    onTestFinished(() => notify.mockRestore());
    (document.querySelector('[aid="add-department-administrator"]') as HTMLButtonElement).click();
    await flushPromises();

    const role = wrapper.findAllComponents(RunaiSelect).find((select) => select.props("label") === "Role");
    expect(role?.props("disable")).toBe(true);
    expect(document.querySelector(".new-department-form")?.textContent).not.toContain("Failed to load roles");
    expect(notify).toHaveBeenCalledWith(
      expect.objectContaining({
        type: "negative",
        message: "Failed to load roles",
        actions: [expect.objectContaining({ icon: "ph-bold ph-x" })],
      }),
    );
    const createButton = document.querySelector<HTMLButtonElement>('[aid="create-department"]');
    expect(createButton?.textContent).toContain("Create department");
    expect(createButton?.disabled).toBe(true);
    createButton?.click();
    expect(orgUnitService.createDepartment).not.toHaveBeenCalled();
    document.querySelector<HTMLButtonElement>('[aid="remove-department-administrator"]')?.click();
    await flushPromises();
    document.querySelector<HTMLButtonElement>('[aid="add-department-administrator"]')?.click();
    await flushPromises();

    expect(loadRoles).toHaveBeenCalledTimes(2);
    const reopenedRole = wrapper.findAllComponents(RunaiSelect).find((select) => select.props("label") === "Role");
    expect(reopenedRole?.props("disable")).toBe(false);
    expect(createButton?.disabled).toBe(false);
  });
  it("creates a real department and emits it for table refresh", async () => {
    const name = await render();
    await name.setValue("department-preview");
    await new Promise((resolve) => setTimeout(resolve, 350));
    (document.querySelector('[aid="create-department"]') as HTMLButtonElement).click();
    await flushPromises();
    expect(orgUnitService.createDepartment).toHaveBeenCalledWith({
      name: "department-preview",
      description: "",
      clusterId: "cluster",
      resources: [],
    });
    expect(wrapper.emitted("created")?.[0][0]).toMatchObject({ id: "new" });
    expect(wrapper.emitted("close")).toHaveLength(1);
  });
  it("shows a named failure toast and keeps the form available to retry", async () => {
    vi.mocked(orgUnitService.createDepartment).mockRejectedValueOnce(new Error("Creation failed"));
    const name = await render();
    const notify = vi.spyOn(wrapper.vm.$q, "notify").mockImplementation(() => () => {});
    onTestFinished(() => notify.mockRestore());
    await name.setValue("department-preview");
    await new Promise((resolve) => setTimeout(resolve, 350));
    (document.querySelector('[aid="create-department"]') as HTMLButtonElement).click();
    await flushPromises();
    expect(wrapper.emitted("close")).toBeUndefined();
    expect((name.element as HTMLInputElement).value).toBe("department-preview");
    expect(document.querySelector(".department-save-error")).toBeNull();
    expect(notify).toHaveBeenCalledTimes(1);
    expect(notify).toHaveBeenCalledWith(
      expect.objectContaining({ type: "negative", message: "Department department-preview couldn't be created" }),
    );
    (document.querySelector('[aid="create-department"]') as HTMLButtonElement).click();
    await flushPromises();
    expect(wrapper.emitted("created")).toHaveLength(1);
    expect(wrapper.emitted("close")).toHaveLength(1);
  });
  it("retries only incomplete role assignments without creating another department", async () => {
    let finishCreation!: () => void;
    vi.mocked(orgUnitService.createDepartment).mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finishCreation = () => resolve({ id: "new", name: "department-preview", clusterId: "cluster" } as never);
        }),
    );
    const name = await render();
    const notify = vi.spyOn(wrapper.vm.$q, "notify").mockImplementation(() => () => {});
    onTestFinished(() => notify.mockRestore());
    await name.setValue("department-preview");
    await new Promise((resolve) => setTimeout(resolve, 350));
    (document.querySelector('[aid="add-department-administrator"]') as HTMLButtonElement).click();
    await flushPromises();
    const selects = wrapper.findAllComponents(RunaiSelect);
    selects[0].vm.$emit("update:modelValue", { label: "User", value: "user" });
    await flushPromises();
    wrapper.findComponent(SubjectAddableMultiSelect).vm.$emit("update:selected-subjects", [
      { label: "a@test.com", value: "a@test.com" },
      { label: "b@test.com", value: "b@test.com" },
    ]);
    selects[1].vm.$emit("update:modelValue", { label: "Department administrator", value: 7 });
    vi.mocked(accessRuleService.createAccessRule)
      .mockResolvedValueOnce({} as never)
      .mockRejectedValueOnce(new Error("Role failed"));
    await flushPromises();
    const assignmentControls = wrapper.findAllComponents(QSelect);
    expect(assignmentControls).toHaveLength(3);
    expect(assignmentControls.every((select) => !select.props("disable"))).toBe(true);
    (document.querySelector('[aid="create-department"]') as HTMLButtonElement).click();
    await flushPromises();
    expect(orgUnitService.createDepartment).toHaveBeenCalledOnce();
    expect(assignmentControls.every((select) => select.props("disable"))).toBe(true);
    finishCreation();
    await flushPromises();
    expect(wrapper.emitted("close")).toBeUndefined();
    const submit = document.querySelector<HTMLButtonElement>('[aid="create-department"]');
    expect(submit?.textContent).toContain("Retry role assignments");
    expect(document.querySelector(".department-save-error")).toBeNull();
    expect(notify).toHaveBeenCalledWith(
      expect.objectContaining({
        type: "negative",
        message: "Access rules couldn't be created",
        actions: [expect.objectContaining({ icon: "ph-bold ph-x" })],
      }),
    );
    expect(assignmentControls.every((select) => select.props("disable"))).toBe(true);
    submit?.click();
    await flushPromises();
    expect(orgUnitService.createDepartment).toHaveBeenCalledTimes(1);
    expect(accessRuleService.createAccessRule).toHaveBeenCalledTimes(3);
    expect(vi.mocked(accessRuleService.createAccessRule).mock.calls[2][0]).toMatchObject({
      subjectId: "b@test.com",
      roleId: 7,
      scopeId: "new",
      scopeType: "department",
    });
    expect(wrapper.emitted("close")).toHaveLength(1);
  });
  it("does not revalidate the name while editing description", async () => {
    const name = await render();
    await name.setValue("department-preview");
    await new Promise((resolve) => setTimeout(resolve, 400));
    await flushPromises();
    vi.mocked(orgUnitService.isDepartmentNameUnique).mockClear();
    wrapper.findComponent(SchedulingDepartmentNameFields).vm.$emit("update:description", "Description draft");
    await flushPromises();
    await new Promise((resolve) => setTimeout(resolve, 400));
    expect(orgUnitService.isDepartmentNameUnique).not.toHaveBeenCalled();
  });
  it("focuses the editable Name input when the dialog opens", async () => {
    const name = await render();
    await new Promise((resolve) => setTimeout(resolve, 350));
    expect(document.activeElement).toBe(name.element);
  });
});
