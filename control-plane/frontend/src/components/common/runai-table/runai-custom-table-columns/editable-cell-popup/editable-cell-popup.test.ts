/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { mount } from "@vue/test-utils";
import { QBtn, QMenu, Quasar } from "quasar";
import { describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";
import EditableCellPopup from "./editable-cell-popup.vue";
import OrgUnitEditableWeightCol from "../org-unit-editable-weight-col.vue";
import OrgUnitGpuEditableQuotaCol from "../org-unit-gpu-editable-quota-col.vue";
import { createTestingPinia } from "@pinia/testing";
import { ECustomCell } from "@/models/table.model";
import { EQuotaEntity } from "@/models/resource.model";

describe("editable cell popup", () => {
  it("preserves the org-unit weight cell's active appearance while invalid input disables Apply", async () => {
    const wrapper = mount(OrgUnitEditableWeightCol, {
      props: {
        row: { id: "a", orgUnitId: "a", weight: 2 },
        column: { name: "weight", label: "Weight", field: "weight" },
      },
      global: { plugins: [Quasar], stubs: { QMenu: { template: "<div><slot /></div>" } } },
    });
    await wrapper.get(".cell-trigger").trigger("click");
    await wrapper.get("input").setValue("-2");
    expect(wrapper.findComponent(EditableCellPopup).props("state")).toBe("error");
    expect(wrapper.classes()).toContain("cell--active");
    expect(wrapper.classes()).not.toContain("cell--error");
    const apply = wrapper.findAllComponents(QBtn).filter((button) => button.props("label") === "APPLY")[0];
    expect(apply.attributes("disabled")).toBeDefined();
    wrapper.unmount();
  });

  it.each([
    { quota: -2, state: "error", applyDisabled: true },
    { quota: 20, state: "warning", applyDisabled: false },
  ])(
    "preserves the org-unit quota cell's active appearance for $state validation",
    async ({ quota, state, applyDisabled }) => {
      const wrapper = mount(OrgUnitGpuEditableQuotaCol, {
        props: {
          row: { id: "a", name: "a", gpuQuota: 5, quotaDistribution: 5, allocatedNonPreemptibleGpu: 0 },
          column: {
            name: "quota",
            label: "GPUs",
            field: "gpuQuota",
            customCellConfig: {
              [ECustomCell.ORG_UNIT_GPU_EDITABLE_QUOTA_COL]: {
                availableQuota: 10,
                totalQuota: 100,
                nodePoolName: "default",
                nodePoolId: "pool",
                entityType: EQuotaEntity.project,
                onSave: vi.fn(),
              },
            },
          },
        },
        global: {
          plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
          stubs: { QMenu: { template: "<div><slot /></div>" } },
        },
      });
      await wrapper.get(".cell-trigger").trigger("click");
      await wrapper.get("input").setValue(String(quota));
      expect(wrapper.findComponent(EditableCellPopup).props("state")).toBe(state);
      expect(wrapper.classes()).toContain("cell--active");
      expect(wrapper.classes()).not.toContain(`cell--${state}`);
      const apply = wrapper.findAllComponents(QBtn).filter((button) => button.props("label") === "APPLY")[0];
      expect(apply.attributes("disabled") !== undefined).toBe(applyDisabled);
      wrapper.unmount();
    },
  );
  it("preserves the existing opened-after-show lifecycle by default", async () => {
    const wrapper = mount(EditableCellPopup, { props: { title: "Weight" }, global: { plugins: [Quasar] } });
    const menu = wrapper.findComponent(QMenu);
    await wrapper.get(".cell-trigger").trigger("click");
    expect(wrapper.emitted("opened")).toBeUndefined();
    menu.vm.$emit("show");
    expect(wrapper.emitted("opened")).toHaveLength(1);
    wrapper.unmount();
  });
  it("re-places the menu as its content grows, so Apply stays on screen", async () => {
    const updatePosition = vi.fn();
    let onResize: (() => void) | undefined;
    const observe = vi.fn();
    const disconnect = vi.fn();
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(callback: () => void) {
          onResize = callback;
        }
        observe = observe;
        disconnect = disconnect;
      },
    );
    const MenuStub = defineComponent({
      emits: ["show", "hide", "before-show", "update:modelValue"],
      setup(_, { expose, slots }) {
        expose({ updatePosition });
        return () => h("div", slots.default?.());
      },
    });
    const wrapper = mount(EditableCellPopup, {
      props: { title: "Guaranteed GPUs" },
      global: { plugins: [Quasar], stubs: { QMenu: MenuStub } },
    });

    wrapper.findComponent(MenuStub).vm.$emit("show");
    expect(observe).toHaveBeenCalledOnce();
    onResize?.();
    expect(updatePosition).toHaveBeenCalledOnce();

    wrapper.findComponent(MenuStub).vm.$emit("hide");
    expect(disconnect).toHaveBeenCalled();
    wrapper.unmount();
    vi.unstubAllGlobals();
  });
  it("exposes before-show separately without changing the opened lifecycle", async () => {
    const wrapper = mount(EditableCellPopup, {
      props: { title: "Weight" },
      global: { plugins: [Quasar] },
    });
    await wrapper.get(".cell-trigger").trigger("click");
    expect(wrapper.emitted("before-show")).toHaveLength(1);
    expect(wrapper.emitted("opened")).toBeUndefined();
    wrapper.findComponent(QMenu).vm.$emit("show");
    expect(wrapper.emitted("opened")).toHaveLength(1);
    wrapper.unmount();
  });
  it("disables Apply during invalid or loading input and enables it when submission becomes valid", async () => {
    const wrapper = mount(EditableCellPopup, {
      props: { title: "Weight", isSubmitDisabled: true },
      global: {
        plugins: [Quasar],
        stubs: { QMenu: { template: "<div><slot /></div>" } },
      },
    });
    const apply = wrapper.findAllComponents(QBtn).filter((button) => button.props("label") === "APPLY")[0];
    expect(apply.attributes("disabled")).toBeDefined();
    await apply.trigger("click");
    expect(wrapper.emitted("apply")).toBeUndefined();

    await wrapper.setProps({ isSubmitDisabled: false });
    expect(apply.attributes("disabled")).toBeUndefined();
    await apply.trigger("click");
    expect(wrapper.emitted("apply")).toHaveLength(1);
    wrapper.unmount();
  });
  describe("keyboard activation", () => {
    const mountCell = (disabled: boolean) =>
      mount(EditableCellPopup, {
        props: { title: "Weight", disabled },
        attachTo: document.body,
        global: { plugins: [Quasar] },
      });
    const isMenuOpen = (wrapper: ReturnType<typeof mountCell>) => wrapper.findComponent(QMenu).props("modelValue");
    const press = async (wrapper: ReturnType<typeof mountCell>, key: string) => {
      const trigger = wrapper.get(".cell-trigger");
      await trigger.trigger("keydown", { key });
      await trigger.trigger("keyup", { key, keyCode: key === "Enter" ? 13 : 32 });
    };

    it.each(["Enter", " "])("keeps a read-only cell closed on %j", async (key) => {
      const wrapper = mountCell(true);
      await press(wrapper, key);

      expect(isMenuOpen(wrapper)).toBe(false);
      wrapper.unmount();
    });

    it("opens an editable cell on Enter and keeps it open", async () => {
      const wrapper = mountCell(false);
      await press(wrapper, "Enter");

      expect(isMenuOpen(wrapper)).toBe(true);
      wrapper.unmount();
    });

    it("closes the editor when the cell becomes read-only", async () => {
      const wrapper = mountCell(false);
      await press(wrapper, "Enter");
      await wrapper.setProps({ disabled: true });

      expect(isMenuOpen(wrapper)).toBe(false);
      wrapper.unmount();
    });
  });
  it("doesn't apply from a read-only cell", async () => {
    const wrapper = mount(EditableCellPopup, {
      props: { title: "Weight", disabled: true },
      global: { plugins: [Quasar], stubs: { QMenu: { template: "<div><slot /></div>" } } },
    });
    const apply = wrapper.findAllComponents(QBtn).filter((button) => button.props("label") === "APPLY")[0];
    await apply.trigger("click");

    expect(wrapper.emitted("apply")).toBeUndefined();
    wrapper.unmount();
  });
  it("focuses the input when it opens and applies on Enter", async () => {
    const MenuStub = defineComponent({
      emits: ["show"],
      setup:
        (_, { slots }) =>
        () =>
          h("div", slots.default?.()),
    });
    const wrapper = mount(EditableCellPopup, {
      props: { title: "Guaranteed GPUs", triggerAriaLabel: "Guaranteed GPUs for research" },
      slots: { input: '<input aria-label="value" />' },
      attachTo: document.body,
      global: {
        plugins: [Quasar],
        stubs: { QMenu: MenuStub },
      },
    });
    expect(wrapper.get(".cell-trigger").attributes("aria-label")).toBe("Guaranteed GPUs for research");

    wrapper.findComponent(MenuStub).vm.$emit("show");
    const input = wrapper.get("input");
    expect(document.activeElement).toBe(input.element);

    await input.trigger("keyup", { key: "Enter" });
    expect(wrapper.emitted("apply")).toHaveLength(1);

    await wrapper.setProps({ isSubmitDisabled: true });
    await input.trigger("keyup", { key: "Enter" });
    expect(wrapper.emitted("apply")).toHaveLength(1);
    wrapper.unmount();
  });
});
