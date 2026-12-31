/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { ESchedulingMode } from "@/models/scheduling-mode.model";
import { createTestingPinia } from "@pinia/testing";
import { usePermissionStore } from "@/stores/permissions.store";
import { mount, flushPromises } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import { Notify, QInput, Quasar } from "quasar";
import { RunaiToggle } from "@/components/common/runai-toggle/index";
import { RunaiBaseDialog } from "@/components/common/runai-base-dialog/index";
import Settings from "@/components/node-pools/node-pool-scheduling-settings/node-pool-scheduling-settings.vue";
import type { SchedulingDraft } from "@/models/node-pool-scheduling.model";
const draft: SchedulingDraft = {
  mode: ESchedulingMode.Guaranteed,
  automaticWeights: true,
  cpuQuota: false,
  maxAllocation: true,
  departments: {},
};
describe("scheduling settings draft interactions", () => {
  it.each([
    [true, "To modify this, go to the node pool’s form"],
    [false, "This was set by your administrator and can't be modified"],
  ] as const)("explains inherited settings when node pool edit permission is %s", async (canEdit, help) => {
    const pinia = createTestingPinia({ createSpy: vi.fn });
    vi.mocked(usePermissionStore(pinia).hasPermission).mockReturnValue(canEdit);
    const wrapper = mount(Settings, {
      props: { draft, readonly: true, inherited: true },
      global: { plugins: [pinia, Quasar] },
    });
    expect(wrapper.getComponent(RunaiToggle).props("tooltip")).toBe(help);
    await wrapper.setProps({ inherited: false });
    expect(wrapper.getComponent(RunaiToggle).props("tooltip")).toBeUndefined();
    wrapper.unmount();
  });

  it.each([false, true])("checks saved limits before disabling (has limits: %s)", async (hasLimits) => {
    let resolveCheck!: (value: boolean) => void;
    const loadHasGpuLimits = vi.fn(
      () =>
        new Promise<boolean>((resolve) => {
          resolveCheck = resolve;
        }),
    );
    const wrapper = mount(Settings, {
      props: { draft, savedMaxAllocation: true, canResetResources: true, loadHasGpuLimits },
      global: { plugins: [Quasar] },
    });
    const toggle = wrapper.findAllComponents(RunaiToggle).find((item) => item.props("aid") === "max-allocation-toggle");
    if (!toggle) throw new Error("Maximum allocation toggle is missing");
    toggle.vm.$emit("update:model-value", false);
    await flushPromises();
    expect(loadHasGpuLimits).toHaveBeenCalledOnce();
    expect(toggle.props("disable")).toBe(true);
    expect(wrapper.emitted("patch")).toBeUndefined();
    expect(wrapper.findComponent(RunaiBaseDialog).exists()).toBe(false);
    resolveCheck(hasLimits);
    await flushPromises();
    expect(wrapper.findComponent(RunaiBaseDialog).exists()).toBe(hasLimits);
    if (hasLimits) {
      expect(wrapper.emitted("patch")).toBeUndefined();
      expect(document.body.textContent).toContain("Disabling this will reset the max GPU allocation");
      (document.querySelector('[aid="keep-setting-enabled"]') as HTMLButtonElement).click();
      await flushPromises();
      expect(wrapper.emitted("patch")).toBeUndefined();
      toggle.vm.$emit("update:model-value", false);
      await flushPromises();
      resolveCheck(true);
      await flushPromises();
      (document.querySelector('[aid="confirm-disable-setting"]') as HTMLButtonElement).click();
      await flushPromises();
    }
    expect(wrapper.emitted("patch")).toEqual([
      [hasLimits ? { maxAllocation: false, departments: {} } : { maxAllocation: false }],
    ]);
    wrapper.unmount();
  });
  it("keeps each resource reset in control until its confirmation closes", async () => {
    let resolveCheck!: (value: boolean) => void;
    const loadHasGpuLimits = vi.fn(() => new Promise<boolean>((resolve) => (resolveCheck = resolve)));
    const wrapper = mount(Settings, {
      props: {
        draft: { ...draft, cpuQuota: true },
        savedCpuQuota: true,
        savedMaxAllocation: true,
        canResetResources: true,
        loadHasGpuLimits,
      },
      global: { plugins: [Quasar] },
    });
    try {
      const toggles = wrapper.findAllComponents(RunaiToggle);
      const gpu = toggles.find((toggle) => toggle.props("aid") === "max-allocation-toggle");
      const cpu = toggles.find((toggle) => toggle.props("aid") === "cpu-quota-toggle");
      if (!gpu || !cpu) throw new Error("Missing a resource toggle");
      gpu.vm.$emit("update:model-value", false);
      cpu.vm.$emit("update:model-value", false);
      await flushPromises();
      expect(wrapper.findComponent(RunaiBaseDialog).exists()).toBe(false);
      expect(cpu.props("disable")).toBe(true);
      resolveCheck(true);
      await flushPromises();
      cpu.vm.$emit("update:model-value", false);
      await flushPromises();
      expect(document.body.textContent).toContain("Disable Max GPU Allocation?");
      (document.querySelector('[aid="keep-setting-enabled"]') as HTMLButtonElement).click();
      await flushPromises();
      expect(cpu.props("disable")).toBe(false);

      cpu.vm.$emit("update:model-value", false);
      gpu.vm.$emit("update:model-value", false);
      await flushPromises();
      expect(loadHasGpuLimits).toHaveBeenCalledOnce();
      expect(gpu.props("disable")).toBe(true);
      expect(document.body.textContent).toContain("Disable CPU Quota?");
      (document.querySelector('[aid="confirm-disable-setting"]') as HTMLButtonElement).click();
      await flushPromises();
      expect(wrapper.emitted("patch")).toEqual([[{ cpuQuota: false }]]);
      expect(gpu.props("disable")).toBe(false);
    } finally {
      wrapper.unmount();
    }
  });
  it("keeps allocation enabled after a failed check and lets the user use the toggle again", async () => {
    const loadHasGpuLimits = vi.fn().mockRejectedValueOnce(new Error("Unavailable")).mockResolvedValueOnce(false);
    const wrapper = mount(Settings, {
      props: { draft, savedMaxAllocation: true, canResetResources: true, loadHasGpuLimits },
      global: { plugins: [[Quasar, { plugins: { Notify } }]] },
    });
    const dismiss = vi.fn();
    const notify = vi.spyOn(wrapper.vm.$q, "notify").mockReturnValue(dismiss);
    try {
      const toggle = wrapper
        .findAllComponents(RunaiToggle)
        .find((item) => item.props("aid") === "max-allocation-toggle");
      if (!toggle) throw new Error("Maximum allocation toggle is missing");
      toggle.vm.$emit("update:model-value", false);
      await flushPromises();
      expect(wrapper.emitted("patch")).toBeUndefined();
      expect(wrapper.findComponent(RunaiBaseDialog).exists()).toBe(false);
      expect(wrapper.find('[role="alert"]').exists()).toBe(false);
      expect(toggle.props("disable")).toBe(false);
      expect(notify).toHaveBeenCalledWith(
        expect.objectContaining({
          type: "negative",
          message: "Failed to validate GPU allocation limits",
          actions: [expect.objectContaining({ icon: "ph-bold ph-x" })],
        }),
      );
      toggle.vm.$emit("update:model-value", false);
      await flushPromises();
      expect(loadHasGpuLimits).toHaveBeenCalledTimes(2);
      expect(wrapper.emitted("patch")).toEqual([[{ maxAllocation: false }]]);
    } finally {
      wrapper.unmount();
      notify.mockRestore();
    }
  });

  it("notifies independently on consecutive attempts when the GPU limit check is unavailable", async () => {
    const wrapper = mount(Settings, {
      props: { draft, savedMaxAllocation: true, canResetResources: true },
      global: { plugins: [[Quasar, { plugins: { Notify } }]] },
    });
    const dismiss = vi.fn();
    const notify = vi.spyOn(wrapper.vm.$q, "notify").mockReturnValue(dismiss);
    try {
      const toggle = wrapper
        .findAllComponents(RunaiToggle)
        .find((item) => item.props("aid") === "max-allocation-toggle");
      if (!toggle) throw new Error("Maximum allocation toggle is missing");
      toggle.vm.$emit("update:model-value", false);
      toggle.vm.$emit("update:model-value", false);
      await flushPromises();
      expect(notify).toHaveBeenCalledTimes(2);
      expect(notify).toHaveBeenLastCalledWith(
        expect.objectContaining({ message: "Failed to validate GPU allocation limits", group: false }),
      );
      expect(dismiss).toHaveBeenCalledOnce();
      expect(wrapper.emitted("patch")).toBeUndefined();
    } finally {
      wrapper.unmount();
      notify.mockRestore();
    }
  });

  it("ignores an old limit check after the user switches modes", async () => {
    let resolveCheck!: (value: boolean) => void;
    const loadHasGpuLimits = vi.fn(
      () =>
        new Promise<boolean>((resolve) => {
          resolveCheck = resolve;
        }),
    );
    const wrapper = mount(Settings, {
      props: { draft, savedMaxAllocation: true, canResetResources: true, loadHasGpuLimits },
      global: { plugins: [Quasar] },
    });
    const toggle = wrapper.findAllComponents(RunaiToggle).find((item) => item.props("aid") === "max-allocation-toggle");
    if (!toggle) throw new Error("Maximum allocation toggle is missing");
    toggle.vm.$emit("update:model-value", false);
    await flushPromises();
    await wrapper.setProps({ draft: { ...draft, mode: ESchedulingMode.Ranked } });
    resolveCheck(true);
    await flushPromises();
    expect(wrapper.findComponent(RunaiBaseDialog).exists()).toBe(false);
    expect(wrapper.emitted("patch")).toBeUndefined();
    wrapper.unmount();
  });
  it("uses question marks for settings and weight options, including expanded fairshare", () => {
    const wrapper = mount(Settings, {
      props: { draft: { ...draft, timeFairshare: true } },
      global: { plugins: [Quasar] },
    });
    try {
      expect(wrapper.findAll(".settings-body .ph-question")).toHaveLength(9);
      expect(wrapper.find(".settings-body .ph-info").exists()).toBe(false);
    } finally {
      wrapper.unmount();
    }
  });
  it("keeps weight help available when the radio buttons are read-only", async () => {
    const wrapper = mount(Settings, {
      props: { draft },
      global: { plugins: [Quasar] },
    });
    const options = wrapper.get('[role="radiogroup"][aria-label="Weight within rank"]');
    const [automatic, custom] = options.findAll('[role="radio"]');
    expect(automatic.attributes("aria-checked")).toBe("true");
    await custom.trigger("click");
    expect(wrapper.emitted("patch")).toEqual([[{ automaticWeights: false }]]);
    await wrapper.setProps({ readonly: true });
    expect(automatic.attributes("aria-disabled")).toBe("true");
    expect(custom.attributes("aria-disabled")).toBe("true");
    const help = options.findAll("button");
    expect(help).toHaveLength(2);
    for (const button of help) {
      expect(button.element.closest('[aria-disabled="true"]')).toBeNull();
      await button.trigger("click");
    }
    await custom.trigger("click");
    expect(wrapper.emitted("patch")).toHaveLength(1);
    wrapper.unmount();
  });
  it.each([ESchedulingMode.Proportional, ESchedulingMode.Ranked] as const)(
    "exposes maximum allocation and keeps CPU quota hidden in %s",
    (mode) => {
      const wrapper = mount(Settings, {
        props: { draft: { ...draft, mode, maxAllocation: false, cpuQuota: true } },
        global: { plugins: [Quasar] },
      });
      const toggle = wrapper
        .findAllComponents(RunaiToggle)
        .find((item) => item.props("aid") === "max-allocation-toggle");
      expect(toggle?.props("modelValue")).toBe(false);
      toggle?.vm.$emit("update:model-value", true);
      expect(wrapper.emitted("patch")).toEqual([[{ maxAllocation: true }]]);
      expect(wrapper.find('[aid="cpu-quota-toggle"]').exists()).toBe(false);
      expect(wrapper.text()).toContain("Max GPU allocation");
      expect(wrapper.text()).not.toContain("Preview only");
      expect(wrapper.find('[aid="time-fairshare-toggle"]').exists()).toBe(true);
      expect(wrapper.find(".runtime-section").exists()).toBe(true);
      wrapper.unmount();
    },
  );
  it("reveals historical usage settings when fairshare is enabled and validates negative values", async () => {
    const wrapper = mount(Settings, {
      props: {
        draft,
        savedMaxAllocation: true,
        savedCpuQuota: false,
        canResetResources: true,
        loadHasGpuLimits: vi.fn().mockResolvedValue(true),
      },
      global: { plugins: [Quasar] },
    });
    expect(wrapper.find(".historical-fields").exists()).toBe(false);
    await wrapper.setProps({
      draft: {
        ...draft,
        timeFairshare: true,
        historicalWeight: -1,
        historicalWindow: { Days: 7, Hours: 0, Minutes: -1 },
      },
    });
    const weight = wrapper.findAllComponents(QInput).find((input) => input.props("label") === "Historical usage weight");
    expect(weight?.props("error")).toBe(true);
    expect(weight?.props("errorMessage")).toBe("Enter a value equal to or above 0.0");
    const minutes = wrapper.findAllComponents(QInput).find((input) => input.props("label") === "Minutes");
    expect(minutes?.props("error")).toBe(true);
    expect(minutes?.props("errorMessage")).toBe("Enter a timeframe of at least 0 minutes");
    await wrapper.setProps({
      draft: { ...draft, timeFairshare: true, historicalWeight: 0, historicalWindow: { Days: 7, Hours: 0, Minutes: 0 } },
    });
    expect(wrapper.find(".historical-fields .q-field--error").exists()).toBe(false);
    wrapper.unmount();
  });
  it("does not convert incomplete numeric input to an empty or default value", async () => {
    const wrapper = mount(Settings, {
      props: { draft: { ...draft, timeFairshare: true, historicalWeight: 1 } },
      global: { plugins: [Quasar] },
    });
    const input = wrapper.find(".historical-weight-input input");
    Object.defineProperty(input.element, "validity", { configurable: true, value: { badInput: true } });
    await input.setValue("");
    expect(wrapper.emitted("patch")?.at(-1)).toEqual([{ historicalWeight: NaN }]);
    Object.defineProperty(input.element, "validity", { configurable: true, value: { badInput: false } });
    await input.setValue("1.5");
    expect(wrapper.emitted("patch")?.at(-1)).toEqual([{ historicalWeight: 1.5 }]);
    wrapper.unmount();
  });
  it.each([
    [false, false],
    [true, false],
    [true, true],
  ])("handles edited limits with saved capability %s and stored limits %s", async (saved, stored) => {
    const edits = { a: { id: "a", limit: 0, weight: 2 }, b: { id: "b", limit: 8 } };
    const wrapper = mount(Settings, {
      props: {
        draft: { ...draft, departments: edits },
        savedMaxAllocation: saved,
        canResetResources: true,
        loadHasGpuLimits: vi.fn().mockResolvedValue(stored),
      },
      global: { plugins: [Quasar] },
    });
    const toggle = wrapper.get('[aid="max-allocation-toggle"]');
    const open = async () => {
      await toggle.trigger("click");
      await flushPromises();
    };
    await open();
    expect(document.body.textContent).toContain(stored ? "Disabling this will reset" : "You have unsaved changes.");
    (document.querySelector('[aid="keep-setting-enabled"]') as HTMLButtonElement).click();
    await flushPromises();
    expect(wrapper.emitted("patch")).toBeUndefined();
    await open();
    (document.querySelector('[aid="confirm-disable-setting"]') as HTMLButtonElement).click();
    await flushPromises();
    expect(wrapper.emitted("patch")).toEqual([[{ maxAllocation: false, departments: { a: { id: "a", weight: 2 } } }]]);
    expect(edits.b.limit).toBe(8);
    wrapper.unmount();
  });
  it("disables reset-sensitive controls without cluster-wide update scope", () => {
    const wrapper = mount(Settings, {
      props: { draft, savedMaxAllocation: true, savedCpuQuota: false, canResetResources: false },
      global: { plugins: [Quasar] },
    });
    const toggle = wrapper
      .findAllComponents(RunaiToggle)
      .find((toggle) => toggle.props("aid") === "max-allocation-toggle");
    if (!toggle) throw new Error("Missing toggle");
    expect(toggle.props("disable")).toBe(true);
    toggle.vm.$emit("update:model-value", false);
    expect(wrapper.emitted("patch")).toBeUndefined();
    wrapper.unmount();
  });
  it("allows enabling and reverting unsaved capabilities without reset scope", async () => {
    const wrapper = mount(Settings, {
      props: {
        draft: { ...draft, maxAllocation: false },
        canResetResources: false,
        savedMaxAllocation: false,
        savedCpuQuota: false,
      },
      global: { plugins: [Quasar] },
    });
    for (const aid of ["max-allocation-toggle", "cpu-quota-toggle"]) {
      const toggle = wrapper.findAllComponents(RunaiToggle).find((toggle) => toggle.props("aid") === aid);
      if (!toggle) throw new Error("Missing toggle");
      expect(toggle.props("disable")).toBe(false);
      toggle.vm.$emit("update:model-value", true);
    }
    expect(wrapper.emitted("patch")).toHaveLength(2);
    await wrapper.setProps({ draft: { ...draft, cpuQuota: true } });
    const max = wrapper.findAllComponents(RunaiToggle).find((toggle) => toggle.props("aid") === "max-allocation-toggle");
    if (!max) throw new Error("Missing max toggle");
    expect(max.props("disable")).toBe(false);
    max.vm.$emit("update:model-value", false);
    expect(wrapper.emitted("patch")?.at(-1)).toEqual([{ maxAllocation: false }]);
    wrapper.unmount();
  });
  it("never offers an organization policy mutation", () => {
    const wrapper = mount(Settings, {
      props: {
        draft,
        savedMaxAllocation: true,
        savedCpuQuota: false,
        canResetResources: true,
        loadHasGpuLimits: vi.fn().mockResolvedValue(true),
      },
      global: { plugins: [Quasar] },
    });
    const policy = wrapper
      .findAllComponents(RunaiToggle)
      .find((toggle) => toggle.props("aid") === "project-quota-policy");
    expect(policy).toBeUndefined();
    expect(wrapper.emitted("patch")).toBeUndefined();
    wrapper.unmount();
  });
});
