/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { mount } from "@vue/test-utils";
import { describe, it, expect } from "vitest";
import { Quasar } from "quasar";
import CpuMemoryQuotaInput from "./cpu-memory-quota-input.vue";
import { EQuotaInputState, ECpuMemoryUnit } from "@/models/org-unit.model";
import { Units } from "@/swagger-models/org-unit-service-client";

describe("CpuMemoryQuotaInput", () => {
  const mountComponent = (props = {}) => {
    return mount(CpuMemoryQuotaInput, {
      global: {
        plugins: [Quasar],
      },
      props: {
        modelValue: null,
        ...props,
      },
    });
  };

  describe("Rendering", () => {
    it("renders correctly with default props", () => {
      const wrapper = mountComponent();
      expect(wrapper.exists()).toBe(true);
      expect(wrapper.find("input").exists()).toBe(true);
    });

    it("displays label as CPU memory", () => {
      const wrapper = mountComponent();
      expect(wrapper.text()).toContain("CPU memory");
    });

    it("offers the units as MB, MiB and GB, in that order", () => {
      const wrapper = mountComponent();
      const select = wrapper.findComponent({ name: "QSelect" });
      expect(select.props("options")).toEqual([
        { label: "MB", value: Units.Mb },
        { label: "MiB", value: Units.Mib },
        { label: "GB", value: Units.Gb },
      ]);
    });

    it("defaults to MB unit", () => {
      const wrapper = mountComponent();
      const select = wrapper.findComponent({ name: "QSelect" });
      expect(select.props("modelValue")).toBe(ECpuMemoryUnit.MB);
    });
  });

  describe("Props", () => {
    it("accepts and displays modelValue", () => {
      const wrapper = mountComponent({ modelValue: 1024 });
      const input = wrapper.find("input");
      expect(input.element.value).toBe("1024");
    });

    it("accepts custom unit", () => {
      const wrapper = mountComponent({ unit: ECpuMemoryUnit.GB });
      const select = wrapper.findComponent({ name: "QSelect" });
      expect(select.props("modelValue")).toBe(ECpuMemoryUnit.GB);
    });

    it("accepts MiB unit", () => {
      const wrapper = mountComponent({ unit: ECpuMemoryUnit.MiB });
      const select = wrapper.findComponent({ name: "QSelect" });
      expect(select.props("modelValue")).toBe(ECpuMemoryUnit.MiB);
    });
  });

  describe("Validation States", () => {
    it("applies error state", () => {
      const wrapper = mountComponent({
        state: EQuotaInputState.Error,
        message: "Error message",
      });
      const messageEl = wrapper.find(".quota-message");
      expect(messageEl.exists()).toBe(true);
      expect(messageEl.text()).toBe("Error message");
    });

    it("applies warning state", () => {
      const wrapper = mountComponent({
        state: EQuotaInputState.Warning,
        message: "Warning message",
      });
      const messageEl = wrapper.find(".quota-message");
      expect(messageEl.exists()).toBe(true);
      expect(messageEl.text()).toBe("Warning message");
    });

    it("applies default state message", async () => {
      const wrapper = mountComponent({
        state: EQuotaInputState.Default,
        message: "Default message",
      });

      // Trigger focus on the q-input component (not the native input)
      const qInput = wrapper.findComponent({ name: "QInput" });
      qInput.vm.$emit("focus");
      await wrapper.vm.$nextTick();

      const messageEl = wrapper.find(".quota-message");
      expect(messageEl.exists()).toBe(true);
      expect(messageEl.text()).toBe("Default message");
    });
  });

  describe("Events", () => {
    it("emits update:model-value on input change", async () => {
      const wrapper = mountComponent();
      const input = wrapper.find("input");
      await input.setValue(2048);
      expect(wrapper.emitted("update:model-value")).toBeTruthy();
      expect(wrapper.emitted("update:model-value")?.[0]).toEqual([2048]);
    });

    it("emits update:unit on unit change", async () => {
      const wrapper = mountComponent({ unit: ECpuMemoryUnit.MB });
      const select = wrapper.findComponent({ name: "QSelect" });
      await select.vm.$emit("update:modelValue", ECpuMemoryUnit.GB); // QSelect (Quasar) declares emits in camelCase — must match to avoid Vue warn
      expect(wrapper.emitted("update:unit")).toBeTruthy();
      expect(wrapper.emitted("update:unit")?.[0]).toEqual([ECpuMemoryUnit.GB]);
    });

    it.each([
      { from: Units.Mb, to: Units.Gb, value: 2000, want: 2 },
      { from: Units.Mb, to: Units.Gb, value: 2048, want: 2.048 },
      { from: Units.Mb, to: Units.Gb, value: 4, want: 0.004 },
      { from: Units.Mib, to: Units.Gb, value: 1, want: 0.001049 },
      { from: Units.Gb, to: Units.Mb, value: 2, want: 2000 },
      { from: Units.Gb, to: Units.Mib, value: 2, want: 1907.35 },
      { from: Units.Mib, to: Units.Mb, value: 1024, want: 1073.74 },
    ])("keeps the same memory when the unit changes from $from to $to", async ({ from, to, value, want }) => {
      const wrapper = mountComponent({ modelValue: value, unit: from });
      await wrapper.findComponent({ name: "QSelect" }).vm.$emit("update:modelValue", to);
      expect(wrapper.emitted("update:model-value")).toEqual([[want]]);
      expect(wrapper.emitted("update:unit")).toEqual([[to]]);
    });

    const switchUnit = async (wrapper: ReturnType<typeof mountComponent>, unit: Units) => {
      await wrapper.findComponent({ name: "QSelect" }).vm.$emit("update:modelValue", unit);
      const values = wrapper.emitted("update:model-value") ?? [];
      await wrapper.setProps({ modelValue: values[values.length - 1]?.[0] as number, unit });
    };

    it.each([
      { value: 2048, path: [Units.Gb, Units.Mb] },
      { value: 1000, path: [Units.Mib, Units.Gb, Units.Mb] },
      { value: 1234.56, path: [Units.Gb, Units.Mib, Units.Mb] },
    ])("returns $value MB unchanged after switching through $path", async ({ value, path }) => {
      const wrapper = mountComponent({ modelValue: value, unit: Units.Mb });
      for (const unit of path) await switchUnit(wrapper, unit);

      expect(wrapper.props("modelValue")).toBe(value);
    });

    it("converts from a newly typed value rather than the earlier origin", async () => {
      const wrapper = mountComponent({ modelValue: 2048, unit: Units.Mb });
      await switchUnit(wrapper, Units.Gb);
      await wrapper.setProps({ modelValue: 3 });
      await switchUnit(wrapper, Units.Mb);

      expect(wrapper.props("modelValue")).toBe(3000);
    });

    it.each([null, -1])("leaves %s (unlimited) as is when the unit changes", async (value) => {
      const wrapper = mountComponent({ modelValue: value, unit: Units.Mb });
      await wrapper.findComponent({ name: "QSelect" }).vm.$emit("update:modelValue", Units.Gb);
      expect(wrapper.emitted("update:model-value")).toBeUndefined();
      expect(wrapper.emitted("update:unit")).toEqual([[Units.Gb]]);
    });
  });
});
