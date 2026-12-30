/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { EOrgUnitSchedulingEntity, EResourceEditorKind } from "@/models/node-pool-scheduling.model";
import { flushPromises, mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import { QBtn, QInput, QMenu, Quasar } from "quasar";
import Editor from "@/components/node-pools/department-resource-editor/department-resource-editor.vue";
const popup = {
  template: '<td><slot name="input" /></td>',
  props: ["canApply"],
  emits: ["apply", "reset", "before-show"],
};
describe("resource editor opening transition", () => {
  it("waits for project quotas before showing the pool capacity warning", async () => {
    let finishLoading!: () => void;
    const pending = new Promise<void>((resolve) => {
      finishLoading = resolve;
    });
    const wrapper = mount(Editor, {
      props: {
        id: "a",
        kind: EResourceEditorKind.Quota,
        value: 1,
        loadContext: async () => {
          await pending;
          return { childQuotaSum: 0, capacity: 0 };
        },
      },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    try {
      const menu = wrapper.getComponent(popup);
      menu.vm.$emit("before-show");
      await wrapper.vm.$nextTick();
      expect(wrapper.find('[aria-label="Loading project quotas"]').exists()).toBe(true);
      expect(menu.props("canApply")()).toBe(false);
      expect(wrapper.getComponent(QInput).props("error")).toBe(false);
      expect(wrapper.text()).not.toContain("Project quota totals are unavailable.");
      expect(wrapper.find(".text-warning").exists()).toBe(false);

      finishLoading();
      await flushPromises();
      expect(wrapper.find('[aria-label="Loading project quotas"]').exists()).toBe(false);
      expect(wrapper.get("p.text-warning").text()).toContain("exceeds the node pool’s total");
      expect(wrapper.getComponent(QInput).props("error")).toBe(false);
      expect(menu.props("canApply")()).toBe(true);
    } finally {
      wrapper.unmount();
    }
  });

  it("does not overwrite input entered while the popup is opening", async () => {
    const wrapper = mount(Editor, {
      props: { id: "a", kind: EResourceEditorKind.Weight, value: 2 },
      global: { plugins: [Quasar] },
      attachTo: document.body,
    });
    try {
      await wrapper.get(".cell-trigger").trigger("click");
      await flushPromises();
      const input = wrapper.findComponent(QInput).get("input");
      await input.setValue("7");
      wrapper.findComponent(QMenu).vm.$emit("show");
      await wrapper.vm.$nextTick();
      expect((input.element as HTMLInputElement).value).toBe("7");
    } finally {
      wrapper.unmount();
    }
  });
});
describe("department resource editor", () => {
  it("displays an inherited weight outside the manual range until the user changes it", async () => {
    const wrapper = mount(Editor, {
      props: { id: "a", kind: EResourceEditorKind.Weight, value: 20.5, previewWeightPercentage: () => 75 },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    try {
      const menu = wrapper.getComponent(popup);
      menu.vm.$emit("before-show");
      await wrapper.vm.$nextTick();
      expect(wrapper.get("input").element.value).toBe("20.5");
      expect(wrapper.get(".weight-percentage").text()).toBe("(75%)");
      expect(wrapper.getComponent(QInput).props("error")).toBe(false);
      expect(menu.props("canApply")()).toBe(true);
      menu.vm.$emit("apply");
      expect(wrapper.emitted("apply")).toBeUndefined();
      await wrapper.get("input").setValue("20.1");
      expect(wrapper.getComponent(QInput).props("error")).toBe(true);
      await wrapper.get("input").setValue("20");
      expect(menu.props("canApply")()).toBe(true);
    } finally {
      wrapper.unmount();
    }
  });

  it("keeps scheduling cell validation feedback local while blocking invalid Apply", async () => {
    const wrapper = mount(Editor, {
      props: {
        id: "a",
        kind: EResourceEditorKind.Quota,
        value: 6,
        context: { childQuotaSum: 10, enforceChildQuota: false },
      },
      global: { plugins: [Quasar], stubs: { QMenu: { template: "<div><slot /></div>" } } },
    });
    await wrapper.get(".cell-trigger").trigger("click");
    wrapper.findComponent(QMenu).vm.$emit("before-show");
    await wrapper.vm.$nextTick();
    expect(wrapper.classes()).toContain("resource-cell--warning");
    const apply = wrapper.findAllComponents(QBtn).filter((button) => button.props("label") === "APPLY")[0];
    expect(apply.attributes("disabled")).toBeUndefined();
    await wrapper.get("input").setValue("-2");
    expect(wrapper.classes()).toContain("resource-cell--error");
    expect(wrapper.classes()).not.toContain("resource-cell--warning");
    expect(wrapper.text()).toContain("Enter a value equal to or above 0");
    expect(apply.attributes("disabled")).toBeUndefined();
    await apply.trigger("click");
    expect(wrapper.emitted("apply")).toBeUndefined();
    wrapper.unmount();
  });

  it.each([
    { kind: EResourceEditorKind.Weight, invalid: "400", corrected: "4" },
    { kind: EResourceEditorKind.Quota, invalid: "", corrected: "0" },
    { kind: EResourceEditorKind.Quota, invalid: "-2", corrected: "6" },
    { kind: EResourceEditorKind.Limit, invalid: "0", corrected: "134" },
  ])("keeps the wizard open for invalid $kind '$invalid' until corrected", async ({ kind, invalid, corrected }) => {
    const wrapper = mount(Editor, {
      props: {
        nodePoolWizard: true,
        id: "a",
        kind,
        value: 2,
        quota: kind === EResourceEditorKind.Limit ? 134 : undefined,
        context: { childQuotaSum: 0 },
      },
      global: { plugins: [Quasar] },
      attachTo: document.body,
    });
    try {
      await wrapper.get(".cell-trigger").trigger("click");
      await flushPromises();
      const input = wrapper.getComponent(QInput).get("input");
      await input.setValue(invalid);
      const apply = wrapper.findAllComponents(QBtn).find((btn) => btn.props("label") === "APPLY");
      if (!apply) throw new Error("Missing Apply button");
      expect(apply.attributes("disabled")).toBeUndefined();
      await apply.trigger("click");
      expect(wrapper.getComponent(QMenu).props("modelValue")).toBe(true);
      expect(wrapper.getComponent(QInput).props("error")).toBe(true);
      expect(wrapper.emitted("apply")).toBeUndefined();
      await input.setValue(corrected);
      await apply.trigger("click");
      expect(wrapper.emitted("apply")).toEqual([[Number(corrected)]]);
      expect(wrapper.getComponent(QMenu).props("modelValue")).toBe(false);
    } finally {
      wrapper.unmount();
    }
  });

  it("keeps wizard Apply enabled while quota validation is pending without accepting the value", async () => {
    let finish!: () => void;
    const pending = new Promise<void>((resolve) => {
      finish = resolve;
    });
    const wrapper = mount(Editor, {
      props: {
        nodePoolWizard: true,
        kind: EResourceEditorKind.Quota,
        id: "a",
        value: 2,
        loadContext: async () => {
          await pending;
          return { childQuotaSum: 0 };
        },
      },
      global: { plugins: [Quasar] },
      attachTo: document.body,
    });
    try {
      await wrapper.get(".cell-trigger").trigger("click");
      await flushPromises();
      const apply = wrapper.findAllComponents(QBtn).find((btn) => btn.props("label") === "APPLY");
      if (!apply) throw new Error("Missing Apply button");
      expect(apply.attributes("disabled")).toBeUndefined();
      await apply.trigger("click");
      expect(wrapper.getComponent(QMenu).props("modelValue")).toBe(true);
      expect(wrapper.emitted("apply")).toBeUndefined();
      finish();
      await flushPromises();
      await apply.trigger("click");
      expect(wrapper.emitted("apply")).toEqual([[2]]);
    } finally {
      wrapper.unmount();
    }
  });

  it("closes the wizard quota editor without changing an existing Unlimited quota", async () => {
    const wrapper = mount(Editor, {
      props: {
        nodePoolWizard: true,
        id: "default",
        kind: EResourceEditorKind.Quota,
        value: -1,
        context: { childQuotaSum: 0 },
      },
      global: { plugins: [Quasar] },
      attachTo: document.body,
    });
    try {
      expect(wrapper.classes()).toContain("unlimited-allocation");
      await wrapper.get(".cell-trigger").trigger("click");
      await flushPromises();
      expect(wrapper.getComponent(QInput).props("hideBottomSpace")).toBe(true);
      expect(wrapper.getComponent(QInput).get("input").attributes("placeholder")).toBe("Unlimited");
      const apply = wrapper.findAllComponents(QBtn).find((btn) => btn.props("label") === "APPLY");
      if (!apply) throw new Error("Missing Apply button");
      expect(apply.attributes("disabled")).toBeUndefined();
      await apply.trigger("click");
      expect(wrapper.getComponent(QMenu).props("modelValue")).toBe(false);
      expect(wrapper.emitted("apply")).toBeUndefined();
    } finally {
      wrapper.unmount();
    }
  });

  it("applies a numeric zero maximum and reserves Unlimited for an empty input", async () => {
    const wrapper = mount(Editor, {
      props: { id: "a", kind: EResourceEditorKind.Limit, value: -1, quota: 0 },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    await wrapper.get("input").setValue("0");
    wrapper.findComponent(popup).vm.$emit("apply");
    expect(wrapper.emitted("apply")).toEqual([[0]]);
    await wrapper.get("input").setValue("");
    wrapper.findComponent(popup).vm.$emit("apply");
    expect(wrapper.emitted("apply")).toEqual([[0], [-1]]);
    wrapper.unmount();
  });
  it("rejects letters, exponents and decimal entry in the whole-number weight input", () => {
    const wrapper = mount(Editor, {
      props: { id: "a", kind: EResourceEditorKind.Weight, value: 2 },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    const input = wrapper.get("input").element;
    for (const key of ["a", "e", "E", "+", "-", "."]) {
      const event = new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true });
      input.dispatchEvent(event);
      expect(event.defaultPrevented, key).toBe(true);
    }
    const navigation = new KeyboardEvent("keydown", { key: "ArrowLeft", bubbles: true, cancelable: true });
    input.dispatchEvent(navigation);
    expect(navigation.defaultPrevented).toBe(false);
    wrapper.unmount();
  });
  it.each([true, false])("shows Max GPU allocation once with nodePoolWizard=%s", (nodePoolWizard) => {
    const wrapper = mount(Editor, {
      props: { nodePoolWizard, id: "a", kind: EResourceEditorKind.Limit, value: -1 },
      global: { plugins: [Quasar], stubs: { QMenu: { template: "<div><slot /></div>" } } },
    });
    expect(wrapper.get(".resource-editor-title").text()).toBe("Max GPU allocation");
    expect(wrapper.find(".q-field__label").exists()).toBe(false);
    expect(wrapper.get("input").attributes("aria-label")).toBe("Max GPU allocation");
    expect(wrapper.get("input").attributes("placeholder")).toBe("Unlimited");
    wrapper.unmount();
  });
  it("uses a supplied non-preemptible usage floor in quota recommendations", () => {
    const wrapper = mount(Editor, {
      props: {
        value: 12,
        kind: EResourceEditorKind.Quota,
        id: "a",
        context: { childQuotaSum: 3, nonPreemptibleUsage: 10 },
      },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    expect(wrapper.getComponent(QInput).props("hideBottomSpace")).toBe(true);
    expect(wrapper.get(".quota-hint").text()).toContain("from 10");
    wrapper.unmount();
  });
  it("recommends and warns against the capacity remaining after other finite quotas", async () => {
    const wrapper = mount(Editor, {
      props: {
        value: 6,
        kind: EResourceEditorKind.Quota,
        id: "a",
        context: { childQuotaSum: 0, capacity: 144, totalQuota: 30, finiteQuotaSum: 30, unlimitedQuotaCount: 0 },
      },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    expect(wrapper.get(".quota-hint").text()).toContain("to 120");
    await wrapper.get("input").setValue("130");
    expect(wrapper.get("p.text-warning").text()).toContain("up to 120 GPUs");
    wrapper.unmount();
  });
  it.each([
    { value: 0, finiteQuotaSum: 0, unlimitedQuotaCount: 1, available: 144 },
    { value: 6, finiteQuotaSum: 147, unlimitedQuotaCount: 1, available: 3 },
    { value: -1, finiteQuotaSum: 150, unlimitedQuotaCount: 2, available: 0 },
  ])(
    "shows the wizard warning with $available GPUs left alongside Unlimited",
    async ({ value, available, ...totals }) => {
      const wrapper = mount(Editor, {
        props: {
          value,
          kind: EResourceEditorKind.Quota,
          id: "a",
          nodePoolWizard: true,
          context: { childQuotaSum: 0, capacity: 144, totalsComplete: true, ...totals },
        },
        global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
      });
      await wrapper.get("input").setValue("200");
      expect(wrapper.get("p.text-warning").text()).toBe(
        `The department’s quota exceeds the node pool’s total. To remain within the limit, enter a number up to ${available} GPUs.`,
      );
      expect(wrapper.getComponent(popup).props("canApply")()).toBe(true);
      wrapper.unmount();
    },
  );
  it("keeps a general wizard warning when the totals are incomplete", async () => {
    const wrapper = mount(Editor, {
      props: {
        value: 6,
        kind: EResourceEditorKind.Quota,
        id: "a",
        nodePoolWizard: true,
        context: { childQuotaSum: 0, capacity: 144, finiteQuotaSum: 30, unlimitedQuotaCount: 1, totalsComplete: false },
      },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    await wrapper.get("input").setValue("200");
    expect(wrapper.get("p.text-warning").text()).not.toContain("up to");
    wrapper.unmount();
  });
  it("omits a remaining maximum outside the wizard when other quotas are unlimited or aggregates are incomplete", async () => {
    const wrapper = mount(Editor, {
      props: {
        value: 6,
        kind: EResourceEditorKind.Quota,
        id: "a",
        context: { childQuotaSum: 0, capacity: 144, finiteQuotaSum: 30, unlimitedQuotaCount: 1 },
      },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    expect(wrapper.get(".quota-hint").text()).not.toContain(" to ");
    await wrapper.get("input").setValue("200");
    expect(wrapper.get("p.text-warning").text()).not.toContain("up to");
    wrapper.unmount();
    const incomplete = mount(Editor, {
      props: {
        value: 6,
        limit: 8,
        kind: EResourceEditorKind.Quota,
        id: "a",
        context: { childQuotaSum: 0, capacity: 144 },
      },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    expect(incomplete.get(".quota-hint").text()).not.toContain(" to ");
    incomplete.unmount();
  });
  it("reclaims the edited department's own unlimited sentinel without counting it as another unlimited quota", async () => {
    const wrapper = mount(Editor, {
      props: {
        value: -1,
        kind: EResourceEditorKind.Quota,
        id: "default",
        context: { childQuotaSum: 0, capacity: 144, finiteQuotaSum: 24, unlimitedQuotaCount: 1 },
      },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    await wrapper.get("input").setValue("6");
    expect(wrapper.get(".quota-hint").text()).toContain("to 120");
    wrapper.unmount();
  });
  it("lets a project's quota go down while projects are still above the department's quota, but not up", async () => {
    const wrapper = mount(Editor, {
      props: {
        value: 26,
        kind: EResourceEditorKind.Quota,
        id: "p-1",
        entity: EOrgUnitSchedulingEntity.Project,
        context: {
          entity: EOrgUnitSchedulingEntity.Project,
          capacity: 30,
          totalQuota: 34,
          finiteQuotaSum: 34,
          unlimitedQuotaCount: 0,
          enforceQuotaLimit: true,
        },
      },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    const menu = wrapper.findComponent(popup);
    await wrapper.get("input").setValue("28");
    menu.vm.$emit("apply");
    expect(wrapper.emitted("apply")).toBeUndefined();
    await wrapper.get("input").setValue("24");
    expect(wrapper.find(".text-warning").exists()).toBe(true);
    menu.vm.$emit("apply");
    expect(wrapper.emitted("apply")).toEqual([[24]]);
    wrapper.unmount();
  });
  it("shows only blocking errors for an invalid quota, restoring advisories for a valid value", async () => {
    const wrapper = mount(Editor, {
      props: {
        value: 6,
        kind: EResourceEditorKind.Quota,
        id: "a",
        context: { childQuotaSum: 10, enforceChildQuota: false },
      },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    const menu = wrapper.findComponent(popup);
    await wrapper.get("input").setValue("-2");
    expect(wrapper.text()).toContain("Enter a value equal to or above 0");
    expect(wrapper.find(".text-warning").exists()).toBe(false);
    menu.vm.$emit("apply");
    expect(wrapper.emitted("apply")).toBeUndefined();
    await wrapper.get("input").setValue("6");
    expect(wrapper.find(".text-warning").exists()).toBe(true);
    expect(wrapper.findComponent(QInput).props("color")).toBe("warning");
    menu.vm.$emit("apply");
    expect(wrapper.emitted("apply")).toEqual([[6]]);
    wrapper.unmount();
  });
  it("opens a saved unlimited quota without errors and validates a numeric replacement", async () => {
    const wrapper = mount(Editor, {
      props: {
        value: -1,
        kind: EResourceEditorKind.Quota,
        id: "default",
        context: { childQuotaSum: 4, enforceChildQuota: true },
      },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    const menu = wrapper.getComponent(popup);
    menu.vm.$emit("before-show");
    await wrapper.vm.$nextTick();
    const input = wrapper.get("input");
    expect(input.element.value).toBe("");
    expect(input.attributes("placeholder")).toBe("Unlimited");
    expect(wrapper.getComponent(QInput).props("error")).toBe(false);
    expect(wrapper.find(".text-warning").exists()).toBe(false);
    expect(menu.props("canApply")()).toBe(true);
    menu.vm.$emit("apply");
    expect(wrapper.emitted("apply")).toBeUndefined();

    await input.setValue("-1");
    expect(wrapper.text()).toContain("Enter a value equal to or above 0");
    await input.setValue("3");
    expect(wrapper.text()).toContain("equal to or above 4 GPUs");
    expect(menu.props("canApply")()).toBe(false);
    await input.setValue("4");
    expect(menu.props("canApply")()).toBe(true);
    menu.vm.$emit("apply");
    expect(wrapper.emitted("apply")).toEqual([[4]]);
    wrapper.unmount();
  });

  it("renders the saved unlimited quota sentinel as Unlimited", () => {
    const wrapper = mount(Editor, {
      props: { value: -1, kind: EResourceEditorKind.Quota, id: "default" },
      global: { plugins: [Quasar] },
    });
    expect(wrapper.get('[role="button"]').text()).toBe("Unlimited");
    wrapper.unmount();
  });
  it("does not interpret incomplete native numeric input as Unlimited", async () => {
    const wrapper = mount(Editor, {
      props: { id: "a", kind: EResourceEditorKind.Limit, value: 12 },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    const input = wrapper.get("input");
    await input.setValue("");
    Object.defineProperty(input.element, "validity", { configurable: true, value: { badInput: true } });
    await input.trigger("input");
    wrapper.findComponent(popup).vm.$emit("apply");
    expect(wrapper.emitted("apply")).toBeUndefined();
    Object.defineProperty(input.element, "validity", { configurable: true, value: { badInput: false } });
    await input.trigger("input");
    wrapper.findComponent(popup).vm.$emit("apply");
    expect(wrapper.emitted("apply")).toEqual([[-1]]);
    wrapper.unmount();
  });
  it("blocks a maximum below quota and preserves Unlimited without project-quota reads", async () => {
    const wrapper = mount(Editor, {
      props: { value: -1, kind: EResourceEditorKind.Limit, quota: 5, id: "a" },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    const menu = wrapper.findComponent(popup);
    menu.vm.$emit("before-show");
    await wrapper.vm.$nextTick();
    expect((wrapper.get("input").element as HTMLInputElement).value).toBe("");
    menu.vm.$emit("apply");
    expect(wrapper.emitted("apply")).toEqual([[-1]]);
    await wrapper.get("input").setValue("4");
    menu.vm.$emit("apply");
    expect(wrapper.emitted("apply")).toHaveLength(1);
    await wrapper.setProps({ quota: 1 });
    await wrapper.get("input").setValue("0");
    expect(wrapper.text()).toContain("equal to or above 1 GPU.");
    await wrapper.get("input").setValue("5.5");
    menu.vm.$emit("apply");
    expect(wrapper.emitted("apply")?.[1]).toEqual([5.5]);
    wrapper.unmount();
  });
  it("shows up to two decimal places in the wizard weight preview", () => {
    const wrapper = mount(Editor, {
      props: {
        id: "a",
        kind: EResourceEditorKind.Weight,
        value: 1,
        nodePoolWizard: true,
        previewWeightPercentage: () => 0.058789,
      },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    expect(wrapper.get(".weight-percentage").text()).toBe("(0.06%)");
    wrapper.unmount();
  });
  it("enforces the Figma weight range and separates percentage from the input", async () => {
    const wrapper = mount(Editor, {
      props: {
        value: 2,
        kind: EResourceEditorKind.Weight,
        id: "a",
        previewWeightPercentage: (weight: number) => weight * 5,
      },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    expect(wrapper.get(".weight-percentage").text()).toBe("(10%)");
    expect(wrapper.find(".q-field__suffix").exists()).toBe(false);
    for (const value of ["", "-2", "0.5", "21", "2223"]) {
      await wrapper.get("input").setValue(value);
      expect(wrapper.text()).toContain("Enter a whole number from 0 to 20");
      expect(wrapper.find(".weight-percentage").exists()).toBe(false);
      wrapper.findComponent(popup).vm.$emit("apply");
    }
    expect(wrapper.emitted("apply")).toBeUndefined();
    await wrapper.get("input").setValue("20");
    expect(wrapper.get(".weight-percentage").text()).toBe("(100%)");
    wrapper.findComponent(popup).vm.$emit("apply");
    expect(wrapper.emitted("apply")).toEqual([[20]]);
    wrapper.unmount();
  });
  it("only applies valid values, and cancel resets without mutation", async () => {
    const wrapper = mount(Editor, {
      props: { value: 2, kind: EResourceEditorKind.Weight, id: "a" },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    const input = wrapper.get("input");
    await input.setValue("5");
    expect(wrapper.emitted("apply")).toBeUndefined();
    wrapper.findComponent(popup).vm.$emit("reset");
    await wrapper.vm.$nextTick();
    expect((input.element as HTMLInputElement).value).toBe("2");
    await input.setValue("-1");
    wrapper.findComponent(popup).vm.$emit("apply");
    expect(wrapper.emitted("apply")).toBeUndefined();
    await input.setValue("0");
    wrapper.findComponent(popup).vm.$emit("apply");
    expect(wrapper.emitted("apply")?.[0]).toEqual([0]);
  });
  it("tells the user how far to lower a quota that exceeds the maximum allocation", async () => {
    const wrapper = mount(Editor, {
      props: { value: 2, kind: EResourceEditorKind.Quota, id: "a", limit: 4, context: { childQuotaSum: 0 } },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    await wrapper.get("input").setValue("6");
    expect(wrapper.getComponent(QInput).props("errorMessage")).toBe(
      "The department’s quota is above its maximum GPU device allocation. To stay within the maximum, enter a number equal to or below 4 GPUs.",
    );
    wrapper.unmount();
  });
  it.each([
    { kind: EResourceEditorKind.Quota, value: 3, label: "Guaranteed GPUs for Alpha: 3" },
    { kind: EResourceEditorKind.Limit, value: -1, label: "Max GPU allocation for Alpha: Unlimited" },
  ])("names the column, department and shown value for screen readers ($label)", ({ kind, value, label }) => {
    const wrapper = mount(Editor, {
      props: { id: "a", kind, value, departmentName: "Alpha" },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    expect(wrapper.getComponent(popup).attributes("trigger-aria-label")).toBe(label);
    wrapper.unmount();
  });
  it("applies finite quota with saved unlimited maximum allocation", async () => {
    const wrapper = mount(Editor, {
      props: { value: 2, kind: EResourceEditorKind.Quota, id: "a", limit: -1, context: { childQuotaSum: 0 } },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    await wrapper.get("input").setValue("5");
    wrapper.findComponent(popup).vm.$emit("apply");
    expect(wrapper.emitted("apply")?.[0]).toEqual([5]);
    wrapper.unmount();
  });
});

describe("quota over the node pool's total", () => {
  const warningFor = async (context: Record<string, unknown>) => {
    const wrapper = mount(Editor, {
      props: { id: "a", kind: EResourceEditorKind.Quota, value: 1, loadContext: async () => context },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    wrapper.getComponent(popup).vm.$emit("before-show");
    await flushPromises();
    await wrapper.getComponent(QInput).vm.$emit("update:modelValue", "20");
    await flushPromises();
    const text = wrapper.get("p.text-warning").text();
    wrapper.unmount();
    return text;
  };

  it("names the department and the largest quota that fits when the totals are known", async () => {
    expect(
      await warningFor({
        childQuotaSum: 0,
        capacity: 16,
        finiteQuotaSum: 4,
        unlimitedQuotaCount: 0,
        totalsComplete: true,
      }),
    ).toBe(
      "The department’s quota exceeds the node pool’s total. To remain within the limit, enter a number up to 13 GPUs.",
    );
  });

  it("names the department without a number when the totals are unknown", async () => {
    expect(await warningFor({ childQuotaSum: 0, capacity: 16 })).toBe(
      "The department’s quota exceeds the node pool’s total. Reduce the department’s quota to remain within the limit.",
    );
  });
});

describe("quota hint", () => {
  it.each([
    { limit: 6, expected: 6 },
    { limit: 4.5, expected: 4.5 },
    { limit: 0, expected: 0 },
    { limit: 10, expected: 7 },
    { limit: -1, expected: 7 },
    { limit: undefined, expected: 7 },
  ])("recommends up to $expected GPUs with 7 available and a limit of $limit", ({ limit, expected }) => {
    const wrapper = mount(Editor, {
      props: {
        id: "a",
        kind: EResourceEditorKind.Quota,
        value: 0,
        limit,
        context: { childQuotaSum: 0, capacity: 10, finiteQuotaSum: 3, unlimitedQuotaCount: 0 },
      },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    expect(wrapper.get(".quota-hint").text()).toContain(`from 0 to ${expected}.`);
    wrapper.unmount();
  });

  it("preserves the existing recommendation when the limit falls below the minimum", () => {
    const wrapper = mount(Editor, {
      props: {
        id: "a",
        kind: EResourceEditorKind.Quota,
        value: -1,
        limit: 6,
        context: { childQuotaSum: 8, capacity: 16, finiteQuotaSum: 0, unlimitedQuotaCount: 1 },
      },
      global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
    });
    expect(wrapper.get(".quota-hint").text()).toContain("from 8 to 16.");
    wrapper.unmount();
  });

  for (const tc of [
    { name: "a department", entity: EOrgUnitSchedulingEntity.Department, want: "Node pool’s total: 144 GPUs" },
    { name: "a project", entity: EOrgUnitSchedulingEntity.Project, want: "Department’s quota: 144 GPUs" },
  ]) {
    it(`names the ceiling for ${tc.name}`, () => {
      const wrapper = mount(Editor, {
        props: {
          value: 1,
          kind: EResourceEditorKind.Quota,
          id: "a",
          entity: tc.entity,
          context: { childQuotaSum: 0, capacity: 144, nonPreemptibleUsage: 0 },
        },
        global: { plugins: [Quasar], stubs: { EditableCellPopup: popup } },
      });
      expect(wrapper.get(".quota-hint").text().endsWith(tc.want)).toBe(true);
      wrapper.unmount();
    });
  }
});
