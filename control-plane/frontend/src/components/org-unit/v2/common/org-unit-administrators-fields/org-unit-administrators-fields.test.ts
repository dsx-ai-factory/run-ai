/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { mount, flushPromises } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia } from "pinia";
import { Quasar } from "quasar";
import { RunaiSelect } from "@/components/common/runai-select";
import { SubjectAddableMultiSelect } from "@/components/rbac/common/subject-addable-multi-select";
import { ScopeType, SubjectTypeExtended } from "@/swagger-models/authorization-client";
import { accessRuleService } from "@/services/control-plane/rbac/access-rule.service/access-rule.service";
import OrgUnitAdministratorsFields from "./org-unit-administrators-fields.vue";
import RunaiBtn from "@/components/common/runai-btn/runai-btn.vue";
import { CardItem } from "@/components/common/card-item";

const { mockRoles, ROLE_OPTIONS } = vi.hoisted(() => {
  const ROLE_OPTIONS = [
    { label: "Viewer", value: 3 },
    { label: "Department administrator", value: 7 },
  ];
  return { ROLE_OPTIONS, mockRoles: { options: ROLE_OPTIONS } };
});

vi.mock("@/composables/org-unit/use-access-rule-roles.composable", async () => {
  const { ref } = await import("vue");
  return {
    useAccessRuleRoles: () => ({
      roleOptions: ref(mockRoles.options),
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
}));

const SCOPE = { scopeId: "dep-1", scopeType: ScopeType.Department, clusterId: "cluster-1" };

const mountFields = () =>
  mount(OrgUnitAdministratorsFields, {
    attachTo: document.body,
    props: { title: "Set the department administrator(s)", tooltip: "Help", defaultRole: "Department administrator" },
    global: { plugins: [Quasar, createPinia()], directives: { permission: {} } },
  });

let wrapper: ReturnType<typeof mountFields>;

const addAdministrator = async () => {
  await wrapper.get('[aid="add-administrator"]').trigger("click");
  await flushPromises();
};

const findSelect = (aid: string) => {
  const select = wrapper.findAllComponents(RunaiSelect).find((candidate) => candidate.vm.$attrs.aid === aid);
  if (!select) throw new Error(`No select with aid ${aid}`);
  return select;
};

const selectSubjects = async (...ids: string[]) => {
  wrapper.findComponent(SubjectAddableMultiSelect).vm.$emit(
    "update:selected-subjects",
    ids.map((id) => ({ label: id, value: id })),
  );
  await flushPromises();
};

describe("OrgUnitAdministratorsFields", () => {
  beforeEach(() => {
    vi.mocked(accessRuleService.createAccessRule)
      .mockReset()
      .mockResolvedValue({} as never);
    vi.mocked(accessRuleService.createAuthenticatedUsersAccessRule)
      .mockReset()
      .mockResolvedValue({} as never);
    wrapper = mountFields();
  });

  afterEach(() => {
    wrapper.unmount();
    mockRoles.options = ROLE_OPTIONS;
  });

  it("starts without an administrator, which is valid and saves nothing", async () => {
    expect(wrapper.find(".administrator-rule").exists()).toBe(false);
    expect(wrapper.vm.validate()).toEqual({ valid: true });
    await wrapper.vm.save(SCOPE);
    expect(accessRuleService.createAccessRule).not.toHaveBeenCalled();
  });

  it("opens a rule for users with the default role selected", async () => {
    await addAdministrator();

    const subject = findSelect("administrator-subject-type");
    const role = findSelect("administrator-role");
    expect(subject.props("modelValue")).toMatchObject({ value: SubjectTypeExtended.User });
    expect(role.props("modelValue")).toMatchObject({ label: "Department administrator", value: 7 });
  });

  it("asks for at least one subject", async () => {
    await addAdministrator();

    expect(wrapper.vm.validate()).toEqual({ valid: false, message: "Select at least one subject." });
  });

  it("reports how many administrators are set", async () => {
    await addAdministrator();
    await selectSubjects("ada@run.ai", "grace@run.ai");

    expect(wrapper.emitted("update:count")?.at(-1)).toEqual([2]);

    await wrapper.get('[aid="remove-administrator"]').trigger("click");
    expect(wrapper.emitted("update:count")?.at(-1)).toEqual([0]);
  });

  it("starts over after the rule is removed, so only the subjects picked after re-adding it are saved", async () => {
    await addAdministrator();
    findSelect("administrator-role").vm.$emit("update:model-value", ROLE_OPTIONS[0]);
    wrapper.findComponent(SubjectAddableMultiSelect).vm.$emit("add-subject", { label: "ada", value: "ada@run.ai" });
    await flushPromises();

    await wrapper.get('[aid="remove-administrator"]').trigger("click");
    await addAdministrator();
    expect(findSelect("administrator-subject-type").props("modelValue")).toMatchObject({
      value: SubjectTypeExtended.User,
    });
    expect(findSelect("administrator-role").props("modelValue")).toMatchObject({ value: 7 });
    wrapper.findComponent(SubjectAddableMultiSelect).vm.$emit("add-subject", { label: "grace", value: "grace@run.ai" });
    await flushPromises();

    expect(wrapper.findComponent(SubjectAddableMultiSelect).props("selectedSubjectsOptions")).toHaveLength(1);
    expect(wrapper.emitted("update:count")?.at(-1)).toEqual([1]);
    await wrapper.vm.save(SCOPE);
    const subjectIds = vi.mocked(accessRuleService.createAccessRule).mock.calls.map(([rule]) => rule.subjectId);
    expect(subjectIds).toEqual(["grace@run.ai"]);
  });

  it("shows why the administrators can't be saved, until they change", async () => {
    await addAdministrator();

    expect(wrapper.vm.validate().valid).toBe(false);
    await flushPromises();
    expect(wrapper.get(".administrators-validation").text()).toBe("Select at least one subject.");

    await selectSubjects("ada@run.ai");
    expect(wrapper.find(".administrators-validation").exists()).toBe(false);
  });

  it("disables adding an administrator when no administrator role can be assigned", async () => {
    mockRoles.options = [];
    wrapper.unmount();
    wrapper = mountFields();
    await flushPromises();

    const add = wrapper.findAllComponents(RunaiBtn).find((button) => button.props("aid") === "add-administrator");
    expect(wrapper.get('[aid="add-administrator"]').attributes("disabled")).toBeDefined();
    expect(add?.props("disabledTooltip")).toBe("You don’t have permission to perform this action");
  });

  it("doesn't count subjects until a role is chosen", async () => {
    await addAdministrator();
    await selectSubjects("ada@run.ai");
    expect(wrapper.emitted("update:count")?.at(-1)).toEqual([1]);

    findSelect("administrator-role").vm.$emit("update:modelValue", null);
    await flushPromises();

    expect(wrapper.emitted("update:count")?.at(-1)).toEqual([0]);
    expect(wrapper.emitted("update:has-unsaved")?.at(-1)).toEqual([true]);
  });

  it("lists the existing administrators as role and subject rows and asks the parent to delete one", async () => {
    const rule = {
      id: 11,
      subjectId: "ml-team",
      subjectType: "group",
      roleName: "Department administrator",
      scopeType: "department",
    };
    await wrapper.setProps({ existingAdministrators: [rule] as never });

    const rows = wrapper.findAllComponents(CardItem);
    expect(rows).toHaveLength(1);
    expect(rows[0].text()).toContain("Role: Department administrator");
    expect(rows[0].text()).toContain("Subject: Group - ml-team");
    expect(rows[0].props("deleteButtonTooltip")).toBe("Delete administrator");

    rows[0].vm.$emit("delete");
    expect(wrapper.emitted("delete-existing")?.[0]).toEqual([rule]);
  });

  it("disables deleting existing administrators while disabled", async () => {
    await wrapper.setProps({ disable: true, existingAdministrators: [{ id: 11, subjectId: "ada" }] as never });

    expect(wrapper.findComponent(CardItem).props("disabledDeleteButton")).toBe(true);
  });

  it("reports nothing left to save once it's removed from the page", async () => {
    const onCount = vi.fn();
    wrapper.unmount();
    wrapper = mount(OrgUnitAdministratorsFields, {
      attachTo: document.body,
      props: { title: "Admins", tooltip: "Help", defaultRole: "Department administrator", "onUpdate:count": onCount },
      global: { plugins: [Quasar, createPinia()], directives: { permission: {} } },
    });
    await addAdministrator();
    await selectSubjects("ada@run.ai");
    expect(onCount).toHaveBeenLastCalledWith(1);

    wrapper.unmount();

    expect(onCount).toHaveBeenLastCalledWith(0);
    wrapper = mountFields();
  });

  it("creates one access rule per subject and skips the saved ones on retry", async () => {
    await addAdministrator();
    await selectSubjects("ada@run.ai", "grace@run.ai");
    vi.mocked(accessRuleService.createAccessRule)
      .mockResolvedValueOnce({} as never)
      .mockRejectedValueOnce(new Error("failed"));

    await expect(wrapper.vm.save(SCOPE)).rejects.toThrow("Couldn't add as administrator: grace@run.ai: failed");
    expect(wrapper.findComponent(SubjectAddableMultiSelect).props("selectedSubjectsOptions")).toEqual([
      { label: "grace@run.ai", value: "grace@run.ai" },
    ]);
    await flushPromises();
    expect(wrapper.emitted("update:count")?.at(-1)).toEqual([1]);

    await wrapper.vm.save(SCOPE);
    await flushPromises();

    const subjectIds = vi.mocked(accessRuleService.createAccessRule).mock.calls.map(([rule]) => rule.subjectId);
    expect(subjectIds).toEqual(["ada@run.ai", "grace@run.ai", "grace@run.ai"]);
    expect(wrapper.find(".administrator-rule").exists()).toBe(false);
    expect(wrapper.emitted("update:count")?.at(-1)).toEqual([0]);
    expect(vi.mocked(accessRuleService.createAccessRule).mock.calls[0][0]).toMatchObject({
      ...SCOPE,
      roleId: 7,
      subjectType: SubjectTypeExtended.User,
    });
  });

  it("doesn't add or count a subject who already holds the selected role here", async () => {
    await wrapper.setProps({
      existingAdministrators: [
        { id: 1, subjectId: "ada@run.ai", subjectType: SubjectTypeExtended.User, roleId: 7 },
      ] as never,
    });
    await addAdministrator();
    await selectSubjects("ada@run.ai", "grace@run.ai");

    expect(wrapper.emitted("update:count")?.at(-1)).toEqual([1]);
    await wrapper.vm.save(SCOPE);
    const subjectIds = vi.mocked(accessRuleService.createAccessRule).mock.calls.map(([rule]) => rule.subjectId);
    expect(subjectIds).toEqual(["grace@run.ai"]);
  });

  it("keeps adding the other subjects when one fails", async () => {
    await addAdministrator();
    await selectSubjects("ada@run.ai", "grace@run.ai", "alan@run.ai");
    vi.mocked(accessRuleService.createAccessRule)
      .mockResolvedValueOnce({} as never)
      .mockRejectedValueOnce(new Error("failed"))
      .mockResolvedValueOnce({} as never);

    await expect(wrapper.vm.save(SCOPE)).rejects.toThrow("grace@run.ai");

    const subjectIds = vi.mocked(accessRuleService.createAccessRule).mock.calls.map(([rule]) => rule.subjectId);
    expect(subjectIds).toEqual(["ada@run.ai", "grace@run.ai", "alan@run.ai"]);
  });

  it("creates a single rule for all authenticated users", async () => {
    await addAdministrator();
    findSelect("administrator-subject-type").vm.$emit("update:modelValue", {
      label: "All",
      value: SubjectTypeExtended.AllAuthenticatedUsers,
    });
    await flushPromises();

    expect(wrapper.findComponent(SubjectAddableMultiSelect).exists()).toBe(false);
    expect(wrapper.emitted("update:count")?.at(-1)).toEqual([1]);
    await wrapper.vm.save(SCOPE);
    await flushPromises();
    expect(accessRuleService.createAuthenticatedUsersAccessRule).toHaveBeenCalledWith({ ...SCOPE, roleId: 7 });
    expect(wrapper.emitted("update:count")?.at(-1)).toEqual([0]);
  });
});
