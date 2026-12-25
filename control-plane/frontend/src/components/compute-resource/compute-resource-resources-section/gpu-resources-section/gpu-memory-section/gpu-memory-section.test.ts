/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { mount, type VueWrapper } from "@vue/test-utils";
import GpuMemorySection from "./gpu-memory-section.vue";
import { h } from "vue";
import { Quasar, QForm, QInput } from "quasar";
import { describe, it, expect, afterEach, beforeEach, vi } from "vitest";
import type { IGpuRequestModel } from "@/models/compute-resource.model";
import type { SupersetDefaultsAllOfCompute, SupersetRulesAllOfCompute } from "@/swagger-models/workloads-client";

const defaultModelValue: IGpuRequestModel = {
  gpuDevicesRequest: 1,
  gpuRequestType: "portion",
  gpuPortionRequest: 0.5,
  gpuPortionLimit: 0.5,
};
const defaultPolicyRules: SupersetRulesAllOfCompute = {};
const defaultPolicyDefaults: SupersetDefaultsAllOfCompute = {};

const createWrapper = (props = {}) =>
  mount(GpuMemorySection, {
    global: { plugins: [Quasar] },
    props: {
      modelValue: defaultModelValue,
      policyRules: defaultPolicyRules,
      policyDefaults: defaultPolicyDefaults,
      ...props,
    },
  });

describe("gpu-memory-section.vue", () => {
  let wrapper: VueWrapper<InstanceType<typeof GpuMemorySection>>;

  afterEach(() => {
    vi.clearAllMocks();
    vi.resetAllMocks();
  });

  describe("Html elements check", () => {
    it("renders the section and select", () => {
      wrapper = createWrapper();
      expect(wrapper.html()).toContain("Set the memory fractions for each device");
      expect(wrapper.findComponent({ name: "runai-select" }).exists()).toBe(true);
    });

    it("renders portion inputs when gpuRequestType is 'portion'", () => {
      wrapper = createWrapper({
        modelValue: { ...defaultModelValue, gpuRequestType: "portion" },
        supportGpuLimit: true,
      });
      expect(wrapper.findAllComponents({ name: "policy-number-input" }).length).toBe(2);
    });

    it("renders memory inputs when gpuRequestType is 'memory'", () => {
      wrapper = createWrapper({
        modelValue: { ...defaultModelValue, gpuRequestType: "memory", gpuMemoryRequest: "500M" },
        supportGpuLimit: true,
      });
      expect(wrapper.findAllComponents({ name: "policy-quantity-input" }).length).toBe(2);
    });
  });

  describe("Props", () => {
    it("disables all inputs when sectionDisabled is true", () => {
      wrapper = createWrapper({ sectionDisabled: true });
      wrapper.findAllComponents({ name: "policy-number-input" }).forEach((input) => {
        expect(input.props("disable")).toBe(true);
      });
      wrapper.findAllComponents({ name: "policy-quantity-input" }).forEach((input) => {
        expect(input.props("disable")).toBe(true);
      });
      expect(wrapper.findComponent({ name: "runai-select" }).props("disable")).toBe(true);
    });
  });

  describe("Memory request per device", () => {
    it.each([
      { request: "1G", bytes: 40e9, max: 40, step: 0.01 },
      { request: "1M", bytes: 40e9, max: 40000, step: 1 },
      { request: "1G", bytes: 40_009_999_999, max: 40, step: 0.01 },
      { request: "1G", bytes: 40_010_000_000, max: 40.01, step: 0.01 },
      { request: "1M", bytes: 40_000_999_999, max: 40000, step: 1 },
      { request: "1G", bytes: 83_886_080_000, max: 83.88, step: 0.01 },
      { request: "1M", bytes: 12_582_912_000, max: 12582, step: 1 },
      { request: "1G", bytes: undefined, max: 1000, step: 0.01 },
      { request: "1M", bytes: undefined, max: 1000000, step: 1 },
    ])("enforces an inclusive maximum of $max for $request", async ({ request, bytes, max, step }) => {
      wrapper = createWrapper({
        modelValue: { gpuDevicesRequest: 2, gpuRequestType: "memory", gpuMemoryRequest: request },
        gpuMemoryCapacityBytes: bytes,
      });
      const input = wrapper.getComponent(QInput);
      expect(input.get("input").attributes("max")).toBe(String(bytes ? bytes / (step === 1 ? 1e6 : 1e9) : max));
      for (const value of [-step, 0, max + step]) {
        expect(await input.vm.validate(value)).toBe(false);
        expect(input.text()).toContain(`Enter a value over 0, up to ${max.toLocaleString()}`);
      }
      expect(await input.vm.validate(step)).toBe(true);
      expect(await input.vm.validate(max)).toBe(true);
    });

    it("accepts a saved binary request exactly equal to the device capacity", async () => {
      wrapper = createWrapper({
        modelValue: { gpuDevicesRequest: 1, gpuRequestType: "memory", gpuMemoryRequest: "12000Mi" },
        gpuMemoryCapacityBytes: 12_582_912_000,
      });
      const input = wrapper.getComponent(QInput);
      expect(input.props("modelValue")).toBe(12582.912);
      expect(await input.vm.validate()).toBe(true);
      expect(await input.vm.validate(12583)).toBe(false);
      expect(input.text()).toContain("Enter a value over 0, up to 12,582");
    });

    it("blocks an oversized locked request without allowing edits", async () => {
      const form = mount(QForm, {
        global: { plugins: [Quasar] },
        slots: {
          default: () =>
            h(GpuMemorySection, {
              modelValue: { gpuDevicesRequest: 1, gpuRequestType: "memory", gpuMemoryRequest: "60G" },
              policyRules: { gpuMemoryRequest: { canEdit: false, max: "100G" } },
              gpuMemoryCapacityBytes: 40e9,
            }),
        },
      });
      try {
        expect(await form.vm.validate()).toBe(false);
        const request = form.getComponent(QInput);
        expect(request.props("readonly")).toBe(true);
        expect(request.get("input").attributes("max")).toBe("40");
        expect(request.text()).toContain("Enter a value over 0, up to 40");
      } finally {
        form.unmount();
      }
    });

    it("preserves stricter policy rules and keeps the limit independent of device capacity", async () => {
      wrapper = createWrapper({
        modelValue: { gpuDevicesRequest: 1, gpuRequestType: "memory", gpuMemoryRequest: "10G", gpuMemoryLimit: "80G" },
        policyRules: { gpuMemoryRequest: { max: "20G" } },
        supportGpuLimit: true,
        gpuMemoryCapacityBytes: 40e9,
      });
      const [request, limit] = wrapper.findAllComponents(QInput);
      expect(await request.vm.validate(20)).toBe(true);
      expect(await request.vm.validate(21)).toBe(false);
      expect(await limit.vm.validate(80)).toBe(true);
    });
  });

  describe("GPU memory policy", () => {
    const memory = {
      gpuDevicesRequest: 2,
      gpuRequestType: "memory",
      gpuMemoryRequest: "20G",
      gpuMemoryLimit: "20500M",
    } satisfies IGpuRequestModel;
    const locked = { canEdit: false };

    it.each([
      { field: "gpuPortionRequest", modelValue: defaultModelValue, target: "M" },
      { field: "gpuMemoryRequest", modelValue: memory, target: "M" },
      { field: "gpuPortionLimit", modelValue: defaultModelValue, target: "G" },
      { field: "gpuMemoryLimit", modelValue: memory, target: "portion" },
      { field: "gpuRequestType", modelValue: memory, target: "portion" },
    ])("prevents the selector from replacing $field", async ({ field, modelValue, target }) => {
      wrapper = createWrapper({ modelValue, policyRules: { [field]: locked }, supportGpuLimit: true });
      const selector = wrapper.getComponent({ name: "runai-select" });
      expect(selector.getComponent({ name: "QSelect" }).props("disable")).toBe(true);
      await selector.vm.$emit("update:model-value", { value: target });
      expect(wrapper.emitted("update:model-value")).toBeUndefined();
    });

    it.each([
      ["an editable request", { policyRules: { gpuPortionRequest: { canEdit: true } } }],
      ["a required type", { policyRules: { gpuRequestType: { required: true } } }],
      ["an inactive rule", { policyRules: { gpuMemoryRequest: locked, gpuMemoryLimit: locked } }],
      ["an unsupported limit", { policyRules: { gpuPortionLimit: locked }, supportGpuLimit: false }],
      [
        "an unset limit",
        { policyRules: { gpuPortionLimit: locked }, modelValue: { ...defaultModelValue, gpuPortionLimit: null } },
      ],
      [
        "an unset request",
        { policyRules: { gpuPortionRequest: locked }, modelValue: { ...defaultModelValue, gpuPortionRequest: null } },
      ],
    ])("allows switching units with %s", async (_, props) => {
      wrapper = createWrapper({ supportGpuLimit: true, ...props });
      const selector = wrapper.getComponent({ name: "runai-select" });
      expect(selector.getComponent({ name: "QSelect" }).props("disable")).toBe(false);
      await selector.vm.$emit("update:model-value", { value: "M" });
      expect(wrapper.emitted("update:model-value")?.[0]?.[0]).toMatchObject({
        gpuRequestType: "memory",
        gpuMemoryRequest: "500M",
      });
    });

    it.each([
      {
        modelValue: defaultModelValue,
        field: "gpuPortionLimit",
        atLimit: 50,
        above: "50.1",
        expected: { gpuPortionRequest: 0.501, gpuPortionLimit: 0.5 },
      },
      {
        modelValue: memory,
        field: "gpuMemoryLimit",
        atLimit: 20.5,
        above: "20.51",
        expected: { gpuMemoryRequest: "20.51G", gpuMemoryLimit: "20500M" },
      },
    ])(
      "validates a higher request without raising a locked $field",
      async ({ modelValue, field, atLimit, above, expected }) => {
        wrapper = createWrapper({ modelValue, policyRules: { [field]: locked }, supportGpuLimit: true });
        const request = wrapper.getComponent({
          name: modelValue.gpuRequestType === "portion" ? "policy-number-input" : "policy-quantity-input",
        });
        const input = request.getComponent(QInput);
        expect(await input.vm.validate(atLimit)).toBe(true);
        expect(await input.vm.validate(+above)).toBe(false);
        await request.vm.$emit("update:model-value", above);
        expect(wrapper.emitted("update:model-value")?.[0]?.[0]).toMatchObject(expected);
      },
    );
  });

  describe("Decimal input", () => {
    function dispatch(field: HTMLInputElement, data: string, overrides: InputEventInit = {}) {
      const event = new InputEvent("beforeinput", { data, bubbles: true, cancelable: true, ...overrides });
      field.dispatchEvent(event);
      return event.defaultPrevented;
    }

    const insert = vi.fn();
    beforeEach(() => {
      Object.defineProperty(document, "execCommand", { value: insert, configurable: true });
      insert.mockReturnValue(true);
    });

    afterEach(() => {
      vi.restoreAllMocks();
      Reflect.deleteProperty(document, "execCommand");
    });

    it.each([
      ["portion", defaultModelValue],
      ["memory", { gpuDevicesRequest: 1, gpuRequestType: "memory", gpuMemoryRequest: "1G", gpuMemoryLimit: "2G" }],
    ])("uses the browser's decimal separator for native %s composition", (_, modelValue) => {
      vi.spyOn(navigator, "language", "get").mockReturnValue("de-DE");
      wrapper = createWrapper({ modelValue, supportGpuLimit: true });
      const fields = wrapper.findAll<HTMLInputElement>('input[type="number"]');
      expect(fields.map(({ element }) => element.closest("[lang]")?.getAttribute("lang"))).toEqual(["de-DE", "de-DE"]);
    });

    it("keeps native number fields usable if the browser has no valid locale", () => {
      vi.spyOn(navigator, "language", "get").mockReturnValue("undefined");
      wrapper = createWrapper();
      const field = wrapper.get<HTMLInputElement>('input[type="number"]').element;
      expect(field.value).toBe("50");
      expect(dispatch(field, ",")).toBe(false);
    });

    it("normalizes a typed comma and pasted decimal on the active request and limit", () => {
      vi.spyOn(navigator, "language", "get").mockReturnValue("de-DE");
      wrapper = createWrapper({ supportGpuLimit: true });
      const [request, limit] = wrapper.findAll<HTMLInputElement>('input[type="number"]');
      const focus = vi.spyOn(document, "activeElement", "get").mockReturnValue(request.element);
      expect(dispatch(request.element, ",")).toBe(true);
      expect(insert).toHaveBeenLastCalledWith("insertText", false, ".");
      focus.mockReturnValue(limit.element);
      expect(dispatch(limit.element, "50,1", { inputType: "insertFromPaste" })).toBe(true);
      expect(insert).toHaveBeenLastCalledWith("insertText", false, "50.1");
    });

    it("leaves native editing alone if insertion is unsupported or fails", () => {
      vi.spyOn(navigator, "language", "get").mockReturnValue("fr-FR");
      wrapper = createWrapper();
      const field = wrapper.get<HTMLInputElement>('input[type="number"]').element;
      vi.spyOn(document, "activeElement", "get").mockReturnValue(field);
      insert.mockReturnValue(false);
      expect(dispatch(field, ",")).toBe(false);
      Reflect.deleteProperty(document, "execCommand");
      expect(dispatch(field, ",")).toBe(false);
    });

    it("leaves grouping separators alone for locales with decimal points", () => {
      vi.spyOn(navigator, "language", "get").mockReturnValue("en-US");
      wrapper = createWrapper();
      const field = wrapper.get<HTMLInputElement>('input[type="number"]').element;
      vi.spyOn(document, "activeElement", "get").mockReturnValue(field);
      expect(dispatch(field, "1,000")).toBe(false);
      expect(insert).not.toHaveBeenCalled();
    });

    it("leaves decimal points, composition and inactive inputs alone", () => {
      vi.spyOn(navigator, "language", "get").mockReturnValue("fr-FR");
      wrapper = createWrapper();
      const field = wrapper.get<HTMLInputElement>('input[type="number"]').element;
      const focus = vi.spyOn(document, "activeElement", "get").mockReturnValue(field);
      expect(dispatch(field, ".")).toBe(false);
      expect(dispatch(field, ",", { isComposing: true })).toBe(false);
      expect(dispatch(field, ",", { cancelable: false })).toBe(false);
      focus.mockReturnValue(document.body);
      expect(dispatch(field, ",")).toBe(false);
      expect(insert).not.toHaveBeenCalled();
    });
  });

  describe("Emits", () => {
    it("emits update:model-value when request type is changed", async () => {
      wrapper = createWrapper();
      const select = wrapper.findComponent({ name: "runai-select" });
      await select.vm.$emit("update:model-value", { value: "memory" });
      expect(wrapper.emitted("update:model-value")).toBeTruthy();
    });
    it("emits update:model-value when portion request is changed", async () => {
      wrapper = createWrapper({ modelValue: { ...defaultModelValue, gpuRequestType: "portion" } });
      const requestInput = wrapper.findAllComponents({ name: "policy-number-input" })[0];
      await requestInput.vm.$emit("update:model-value", "60");
      expect(wrapper.emitted("update:model-value")).toBeTruthy();
    });
    it.each([
      { request: "1G", limit: "30G", redo: "2.5", undone: "25.00G", redone: "2.50G" },
      { request: "1M", limit: "30M", redo: "2", undone: "25M", redone: "2M" },
    ])("propagates each history edit before blur for a $request request and $limit limit", (example) => {
      wrapper = createWrapper({
        modelValue: { gpuRequestType: "memory", gpuMemoryRequest: example.request, gpuMemoryLimit: example.limit },
        supportGpuLimit: true,
      });

      for (const { element } of wrapper.findAll<HTMLInputElement>('input[type="number"]')) {
        element.value = "25";
        element.dispatchEvent(new InputEvent("input", { inputType: "historyUndo", bubbles: true }));
        element.value = example.redo;
        element.dispatchEvent(new InputEvent("input", { inputType: "historyRedo", bubbles: true }));
      }

      expect(wrapper.emitted("update:model-value")).toMatchObject([
        [{ gpuMemoryRequest: example.undone }],
        [{ gpuMemoryRequest: example.redone }],
        [{ gpuMemoryLimit: example.undone }],
        [{ gpuMemoryLimit: example.redone }],
      ]);
    });
    it("emits update:model-value when memory request is changed", async () => {
      wrapper = createWrapper({
        modelValue: { ...defaultModelValue, gpuRequestType: "memory", gpuMemoryRequest: "500M" },
      });
      const requestInput = wrapper.findAllComponents({ name: "policy-quantity-input" })[0];
      await requestInput.vm.$emit("update:model-value", "600");
      expect(wrapper.emitted("update:model-value")).toBeTruthy();
    });
  });

  describe("Computed", () => {
    it.each([
      ["20971M", "20972M", "1"],
      ["20.97G", "20.98G", "0.01"],
    ])("accepts the saved precision of a %s memory request and %s limit", (gpuMemoryRequest, gpuMemoryLimit, step) => {
      wrapper = createWrapper({
        modelValue: { gpuRequestType: "memory", gpuMemoryRequest, gpuMemoryLimit },
        supportGpuLimit: true,
      });
      const inputs = wrapper.findAll<HTMLInputElement>('input[type="number"]');
      expect(inputs.map((input) => input.element.validity.stepMismatch)).toEqual([false, false]);
      expect(inputs.map((input) => input.element.step)).toEqual([step, step]);
      inputs[0].element.stepUp();
      expect(inputs[0].element.value).toBe(inputs[1].element.value);
    });

    it("defaults an empty memory request to GB and displays a saved limit in that unit", () => {
      wrapper = createWrapper({
        modelValue: { gpuRequestType: "memory", gpuMemoryLimit: "500M" },
        supportGpuLimit: true,
      });
      const [request, limit] = wrapper.findAllComponents({ name: "policy-quantity-input" });
      expect(wrapper.getComponent({ name: "runai-select" }).props("modelValue")).toBe("G");
      expect(request.props()).toMatchObject({ modelValue: null, unitSize: "G", maxValue: 1000, step: 0.01 });
      expect(limit.props()).toMatchObject({ modelValue: 0.5, unitSize: "G" });
    });

    it.each([
      { request: "500M", limit: "1G", display: 1000, edit: "750", expected: "1G" },
      { request: "0.5G", limit: "800M", display: 0.8, edit: "0.9", expected: "0.90G" },
    ])("compares a saved $limit limit in the units of its $request request", async (example) => {
      wrapper = createWrapper({
        modelValue: { gpuRequestType: "memory", gpuMemoryRequest: example.request, gpuMemoryLimit: example.limit },
        supportGpuLimit: true,
      });
      const [request, limit] = wrapper.findAllComponents({ name: "policy-quantity-input" });
      expect(limit.props("modelValue")).toBe(example.display);
      await request.vm.$emit("update:model-value", example.edit);
      expect(wrapper.emitted("update:model-value")?.at(-1)?.[0]).toMatchObject({ gpuMemoryLimit: example.expected });
    });

    it("computes gpuPortionRequest and gpuPortionLimit correctly", () => {
      wrapper = createWrapper({ modelValue: { ...defaultModelValue, gpuPortionRequest: 0.25, gpuPortionLimit: 0.75 } });
      const vm = wrapper.vm as InstanceType<typeof GpuMemorySection>;
      expect(vm.gpuPortionRequest).toBe(25);
      expect(vm.gpuPortionLimit).toBe(75);
    });
    it.each([
      [0.501, 0.755, "50.1", "75.5"],
      [0.005, 0.015, "0.5", "1.5"],
      [0.29, 0.57, "29", "57"],
    ] as const)(
      "shows the full percentage for request %s and limit %s",
      (gpuPortionRequest, gpuPortionLimit, request, limit) => {
        wrapper = createWrapper({
          modelValue: { ...defaultModelValue, gpuPortionRequest, gpuPortionLimit },
          supportGpuLimit: true,
        });
        const inputs = wrapper.findAll<HTMLInputElement>('input[type="number"]');
        expect(inputs.map((input) => input.element.value)).toEqual([request, limit]);
        expect(inputs.map((input) => input.element.validity.stepMismatch)).toEqual([false, false]);
      },
    );

    it("converts fractional policy constraints without rounding to whole percentages", () => {
      wrapper = createWrapper({
        policyRules: { gpuPortionRequest: { min: 0.005, step: 0.001, max: 0.995 }, gpuPortionLimit: { step: 0.05 } },
        supportGpuLimit: true,
      });
      const [request, limit] = wrapper.findAll('input[type="number"]');
      expect(request.attributes()).toMatchObject({ min: "0.5", step: "0.1", max: "99.5" });
      expect(limit.attributes("step")).toBe("5");
    });

    it("keeps an entered percentage when raising the request above a smaller limit", async () => {
      wrapper = createWrapper({ supportGpuLimit: true });
      const [input] = wrapper.findAllComponents({ name: "policy-number-input" });
      await input.vm.$emit("update:model-value", "57.1");
      expect(wrapper.emitted("update:model-value")?.at(-1)?.[0]).toMatchObject({
        gpuPortionRequest: 0.571,
        gpuPortionLimit: 0.571,
      });
    });

    it("computes gpuMemoryRequest and gpuMemoryLimit correctly", () => {
      wrapper = createWrapper({
        modelValue: {
          ...defaultModelValue,
          gpuRequestType: "memory",
          gpuMemoryRequest: "500M",
          gpuMemoryLimit: "1000M",
        },
      });
      const vm = wrapper.vm as InstanceType<typeof GpuMemorySection>;
      expect(vm.gpuMemoryRequest).toBe(500);
      expect(vm.gpuMemoryLimit).toBe(1000);
    });
  });
});
