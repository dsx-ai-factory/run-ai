/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { mount, type VueWrapper } from "@vue/test-utils";
import GpuDevicesSection from "./gpu-devices-section.vue";
import { QInput, Quasar } from "quasar";
import { createTestingPinia } from "@pinia/testing";
import { setActivePinia } from "pinia";
import { afterEach, describe, expect, it, vi } from "vitest";
import { errorMessages } from "@/common/error-message.constant";
import type { IGpuRequestModel } from "@/models/compute-resource.model";
import type { SupersetDefaultsAllOfCompute, SupersetRulesAllOfCompute } from "@/swagger-models/workloads-client";

const pinia = createTestingPinia({ createSpy: vi.fn });
setActivePinia(pinia);

const defaultModelValue: IGpuRequestModel = {
  gpuDevicesRequest: 1,
  gpuRequestType: undefined,
};
const defaultPolicyRules: SupersetRulesAllOfCompute = {
  gpuDevicesRequest: { min: 0 },
} as SupersetRulesAllOfCompute;
const defaultPolicyDefaults: SupersetDefaultsAllOfCompute = {
  gpuPortionRequest: 0.5,
  gpuPortionLimit: 0.5,
} as SupersetDefaultsAllOfCompute;

const createWrapper = (props = {}) => {
  return mount(GpuDevicesSection, {
    global: { plugins: [Quasar, pinia] },
    props: {
      modelValue: defaultModelValue,
      policyRules: defaultPolicyRules,
      policyDefaults: defaultPolicyDefaults,
      supportGpuLimit: true,
      ...props,
    },
  });
};

describe("gpu-devices-section.vue", () => {
  let wrapper: VueWrapper<InstanceType<typeof GpuDevicesSection>>;

  afterEach(() => {
    vi.clearAllMocks();
    vi.resetAllMocks();
  });

  describe("Html elements check", () => {
    it("renders GPU devices input and toggle", () => {
      wrapper = createWrapper();
      expect(wrapper.html()).toContain("GPU devices");
      expect(wrapper.findComponent({ name: "policy-number-input" }).exists()).toBe(true);
      expect(wrapper.findComponent({ name: "runai-toggle" }).exists()).toBe(true);
    });
  });

  describe("Props", () => {
    it("disables input and toggle when sectionDisabled is true", () => {
      wrapper = createWrapper({ sectionDisabled: true });
      expect(wrapper.findComponent({ name: "policy-number-input" }).props("disable")).toBe(true);
      expect(wrapper.findComponent({ name: "runai-toggle" }).props("disable")).toBe(true);
    });

    it("sets is-integer prop to true for GPU devices input", () => {
      wrapper = createWrapper();
      expect(wrapper.findComponent({ name: "policy-number-input" }).props("isInteger")).toBe(true);
    });

    it("enables toggle for >1 device only if supportMultiFractionGpu is true", async () => {
      wrapper = createWrapper({ modelValue: { gpuDevicesRequest: 2 }, supportMultiFractionGpu: false });
      expect(wrapper.findComponent({ name: "runai-toggle" }).props("disable")).toBe(true);
      await wrapper.setProps({ supportMultiFractionGpu: true });
      expect(wrapper.findComponent({ name: "runai-toggle" }).props("disable")).toBe(false);
    });

    it("uses policyDefaults when enabling fractioning", async () => {
      const customDefaults = { gpuPortionRequest: 0.7, gpuPortionLimit: 0.7 };
      wrapper = createWrapper({ policyDefaults: customDefaults });
      await wrapper.findComponent({ name: "runai-toggle" }).vm.$emit("update:modelValue", true);
      const emits = wrapper.emitted("update:model-value");
      expect((emits as IGpuRequestModel[][])[0][0].gpuPortionRequest).toBe(0.7);
      expect((emits as IGpuRequestModel[][])[0][0].gpuPortionLimit).toBe(0.7);
    });

    it("disables toggle when gpu fractioning is not supported for the cluster", () => {
      wrapper = createWrapper({ supportGpuFractioning: false });
      expect(wrapper.findComponent({ name: "runai-toggle" }).props("disable")).toBe(true);
      expect(wrapper.vm.fractioningDisabledTooltip).toBe("GPU fractioning is not supported for the selected cluster");
    });
  });

  describe("GPU fractioning policy", () => {
    const portion = { gpuRequestType: "portion", gpuPortionRequest: 0.25, gpuPortionLimit: 0.5 };
    const memory = { gpuRequestType: "memory", gpuMemoryRequest: "2G", gpuMemoryLimit: "4G" };
    const locked = { canEdit: false };
    const required = { required: true };

    it.each([
      ["blocked type", {}, { gpuRequestType: { blocked: true } }],
      ["locked whole GPU", {}, { gpuRequestType: locked }],
      ["locked type", portion, { gpuRequestType: locked }],
      ["required type", memory, { gpuRequestType: required }],
      ["locked percentage", portion, { gpuPortionRequest: locked }],
      ["required percentage", portion, { gpuPortionRequest: required }],
      ["locked memory", memory, { gpuMemoryRequest: locked }],
      ["required memory", memory, { gpuMemoryRequest: required }],
      ["locked percentage limit", portion, { gpuPortionLimit: locked }],
      ["required memory limit", memory, { gpuMemoryLimit: required }],
    ])("prevents toggling a %s and explains why", async (_, request, policyRules) => {
      wrapper = createWrapper({
        modelValue: { gpuDevicesRequest: 1, ...request },
        policyDefaults: request,
        policyRules,
      });
      const toggle = wrapper.findComponent({ name: "runai-toggle" });
      expect(toggle.props("disable")).toBe(true);
      expect(toggle.props("tooltip")).toBe(errorMessages.CANT_BE_MODIFIED_POLICY);
      await toggle.vm.$emit("update:modelValue", !toggle.props("modelValue"));
      expect(wrapper.emitted("update:model-value")).toBeUndefined();
    });

    it.each([
      ["an optional percentage", { gpuPortionRequest: { required: false, canEdit: true } }],
      ["a locked device count", { gpuDevicesRequest: locked }],
      ["a lock on the inactive memory field", { gpuMemoryRequest: locked }],
      ["defaults and no rules", null],
      ["a policy blocking a previously selected fraction", { gpuRequestType: { blocked: true } }],
    ])("allows a whole GPU with %s", async (_, policyRules) => {
      wrapper = createWrapper({
        modelValue: { gpuDevicesRequest: 1, ...portion },
        policyDefaults: portion,
        policyRules,
      });
      const toggle = wrapper.findComponent({ name: "runai-toggle" });
      expect(toggle.props("disable")).toBe(false);
      expect(toggle.props("tooltip")).toBe("");
      await toggle.vm.$emit("update:modelValue", false);
      expect(wrapper.emitted("update:model-value")).toEqual([[{ gpuDevicesRequest: 1 }]]);
    });

    it("ignores limit rules when GPU limits are unsupported", () => {
      wrapper = createWrapper({
        modelValue: { gpuDevicesRequest: 1, ...portion },
        policyRules: { gpuPortionLimit: locked },
        supportGpuLimit: false,
      });
      expect(wrapper.findComponent({ name: "runai-toggle" }).props("disable")).toBe(false);
    });

    it("allows enabling a required request when the form starts with whole GPUs", async () => {
      wrapper = createWrapper({ policyRules: { gpuRequestType: required }, policyDefaults: portion });
      const toggle = wrapper.findComponent({ name: "runai-toggle" });
      expect(toggle.props("disable")).toBe(false);
      await toggle.vm.$emit("update:modelValue", true);
      expect(wrapper.emitted("update:model-value")).toEqual([[{ gpuDevicesRequest: 1, ...portion }]]);
    });

    it.each([
      ["locked type", portion, { gpuRequestType: locked }],
      ["required type", memory, { gpuRequestType: required }],
      ["locked percentage", portion, { gpuPortionRequest: locked }],
      ["locked memory", memory, { gpuMemoryRequest: locked }],
    ])("restores a %s after resetting the device count", async (_, request, policyRules) => {
      wrapper = createWrapper({
        modelValue: { gpuDevicesRequest: 0 },
        policyRules,
        policyDefaults: request,
      });
      expect(wrapper.vm.fractioningDisabledTooltip).toBe(errorMessages.GPU_FRACTIONING_REQUIRES_DEVICE);
      await wrapper.findComponent({ name: "policy-number-input" }).vm.$emit("update:model-value", 1);
      expect(wrapper.emitted("update:model-value")).toEqual([[{ gpuDevicesRequest: 1, ...request }]]);
    });

    it.each([
      { mode: "required", rule: required, policyDefaults: { gpuRequestType: "portion" } },
      { mode: "locked", rule: locked, policyDefaults: { gpuRequestType: "portion", gpuPortionRequest: null } },
    ])("restores a $mode GPU fraction at 50% when no amount is set", async ({ rule, policyDefaults }) => {
      wrapper = createWrapper({
        modelValue: { gpuDevicesRequest: 0 },
        policyRules: { gpuRequestType: rule },
        policyDefaults,
      });
      await wrapper.getComponent({ name: "policy-number-input" }).vm.$emit("update:model-value", 1);
      expect(wrapper.emitted("update:model-value")).toEqual([
        [{ gpuDevicesRequest: 1, gpuRequestType: "portion", gpuPortionRequest: 0.5 }],
      ]);
    });

    it.each([portion, memory])(
      "preserves the $gpuRequestType draft while rejecting an unsupported second device",
      async (request) => {
        wrapper = createWrapper({
          modelValue: { gpuDevicesRequest: 1, ...request },
          policyRules: { gpuRequestType: locked },
          supportMultiFractionGpu: false,
        });
        const input = wrapper.getComponent(QInput);
        expect(await input.vm.validate()).toBe(true);
        expect(wrapper.vm.isValidDeviceCount(2)).toBe(errorMessages.GPU_FRACTIONING_REQUIRES_SINGLE_DEVICE);
        for (const devices of [2, 1]) {
          await input.get("input").setValue(String(devices));
          const draft = wrapper.emitted<[IGpuRequestModel]>("update:model-value")?.at(-1)?.[0];
          expect(draft).toEqual({ gpuDevicesRequest: devices, ...request });
          await wrapper.setProps({ modelValue: draft });
          expect(await input.vm.validate()).toBe(devices === 1);
        }
      },
    );

    it("allows multiple devices for whole GPUs and supported fractions", async () => {
      wrapper = createWrapper({ modelValue: { gpuDevicesRequest: 2 } });
      const input = wrapper.getComponent(QInput);
      expect(await input.vm.validate()).toBe(true);
      await wrapper.setProps({
        modelValue: { gpuDevicesRequest: 2, gpuRequestType: "portion", gpuPortionRequest: 0.5 },
        supportMultiFractionGpu: true,
      });
      expect(await input.vm.validate()).toBe(true);
    });

    it("restores a locked fraction when returning from an unsupported device count after a reset", async () => {
      wrapper = createWrapper({
        modelValue: { gpuDevicesRequest: 0 },
        policyRules: { gpuRequestType: locked },
        policyDefaults: memory,
      });
      const input = wrapper.getComponent({ name: "policy-number-input" });
      await input.vm.$emit("update:model-value", 2);
      await wrapper.setProps({ modelValue: { gpuDevicesRequest: 2 } });
      await input.vm.$emit("update:model-value", 1);
      expect(wrapper.emitted("update:model-value")).toEqual([
        [{ gpuDevicesRequest: 2 }],
        [{ gpuDevicesRequest: 1, ...memory }],
      ]);
    });

    it.each([
      ["the default is editable", {}, portion, 1],
      ["the default is a whole GPU", { gpuRequestType: locked }, { gpuRequestType: "portion", gpuPortionRequest: 1 }, 1],
      ["the cluster does not support multiple fractions", { gpuRequestType: locked }, portion, 2],
    ])("keeps whole GPUs after a reset when %s", async (_, policyRules, policyDefaults, devices) => {
      wrapper = createWrapper({ modelValue: { gpuDevicesRequest: 0 }, policyRules, policyDefaults });
      await wrapper.findComponent({ name: "policy-number-input" }).vm.$emit("update:model-value", devices);
      expect(wrapper.emitted("update:model-value")).toEqual([[{ gpuDevicesRequest: devices }]]);
    });
  });

  describe("Emits", () => {
    it("emits update:model-value when GPU devices input changes", async () => {
      wrapper = createWrapper();
      await wrapper.findComponent({ name: "policy-number-input" }).vm.$emit("update:model-value", 2);
      const emits = wrapper.emitted("update:model-value");
      expect(Array.isArray(emits)).toBe(true);
      expect((emits as IGpuRequestModel[][])[0][0].gpuDevicesRequest).toBe(2);
    });

    it("emits reset when GPU devices set to 0", async () => {
      wrapper = createWrapper();
      await wrapper.findComponent({ name: "policy-number-input" }).vm.$emit("update:model-value", 0);
      const emits = wrapper.emitted("update:model-value");
      expect(Array.isArray(emits)).toBe(true);
      expect((emits as IGpuRequestModel[][])[0][0]).toMatchObject({
        gpuDevicesRequest: 0,
        gpuMemoryRequest: undefined,
        gpuMemoryLimit: undefined,
        gpuPortionRequest: undefined,
        gpuPortionLimit: undefined,
        gpuRequestType: undefined,
      });
    });

    it("emits update:model-value with portion fields when fractioning enabled", async () => {
      wrapper = createWrapper();
      await wrapper.findComponent({ name: "runai-toggle" }).vm.$emit("update:modelValue", true);
      const emits = wrapper.emitted("update:model-value");
      expect(Array.isArray(emits)).toBe(true);
      expect((emits as IGpuRequestModel[][])[0][0].gpuRequestType).toBeDefined();
      expect((emits as IGpuRequestModel[][])[0][0].gpuPortionRequest).toBe(defaultPolicyDefaults.gpuPortionRequest);
      expect((emits as IGpuRequestModel[][])[0][0].gpuPortionLimit).toBe(defaultPolicyDefaults.gpuPortionLimit);
    });

    it("emits update:model-value with portion fields undefined when fractioning disabled", async () => {
      wrapper = createWrapper();
      await wrapper.findComponent({ name: "runai-toggle" }).vm.$emit("update:modelValue", true);
      await wrapper.findComponent({ name: "runai-toggle" }).vm.$emit("update:modelValue", false);
      const emits = wrapper.emitted("update:model-value");
      expect(Array.isArray(emits)).toBe(true);
      const lastEmit = (emits as IGpuRequestModel[][])[(emits as IGpuRequestModel[][]).length - 1][0];
      expect(lastEmit.gpuRequestType).toBeUndefined();
      expect(lastEmit.gpuPortionRequest).toBeUndefined();
      expect(lastEmit.gpuPortionLimit).toBeUndefined();
    });
  });

  describe("Computed", () => {
    it("fractioning toggle is enabled/disabled based on devices and prop", async () => {
      wrapper = createWrapper({ modelValue: { gpuDevicesRequest: 1 } });
      expect(wrapper.findComponent({ name: "runai-toggle" }).props("disable")).toBe(false);
      await wrapper.setProps({ modelValue: { gpuDevicesRequest: 0 } });
      expect(wrapper.findComponent({ name: "runai-toggle" }).props("disable")).toBe(true);
      await wrapper.setProps({ modelValue: { gpuDevicesRequest: 2 }, supportMultiFractionGpu: false });
      expect(wrapper.findComponent({ name: "runai-toggle" }).props("disable")).toBe(true);
      await wrapper.setProps({ supportMultiFractionGpu: true });
      expect(wrapper.findComponent({ name: "runai-toggle" }).props("disable")).toBe(false);
    });

    it("shows multi-device cluster version tooltip when fractioning is disabled", () => {
      wrapper = createWrapper({ modelValue: { gpuDevicesRequest: 2 }, supportMultiFractionGpu: false });
      expect(wrapper.vm.fractioningDisabledTooltip).toBe(
        "Cluster version does not support GPU fractioning for multiple devices, to enable this set 1 GPU device",
      );
    });

    it("shows minimum device tooltip when no gpu devices are set", () => {
      wrapper = createWrapper({ modelValue: { gpuDevicesRequest: 0 } });
      expect(wrapper.vm.fractioningDisabledTooltip).toBe(errorMessages.GPU_FRACTIONING_REQUIRES_DEVICE);
    });
  });
});
