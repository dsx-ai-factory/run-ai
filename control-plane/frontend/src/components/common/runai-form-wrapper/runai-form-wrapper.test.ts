/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { mount, flushPromises, type VueWrapper } from "@vue/test-utils";
import { QInput, Quasar } from "quasar";
import { h, ref } from "vue";
import { createTestingPinia } from "@pinia/testing";
import { afterEach, describe, expect, it, vi } from "vitest";
import { RunaiDurationInput } from "@/components/common/runai-duration-input";
import RunaiFormWrapper from "./runai-form-wrapper.vue";
import { requestToLeave } from "@/services/infra/router.service/router.service";
import { eventEmitter } from "@/services/infra/event-emitter.service/event-emitter.service";
import { NAVIGATION_EVENTS } from "@/common/event.constant";

const wrappers: VueWrapper[] = [];
function render(preventLeave = false) {
  const wrapper = mount(RunaiFormWrapper, {
    props: { formState: { name: "Initial" }, preventLeave },
    global: { plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })] },
  });
  wrappers.push(wrapper);
  return wrapper;
}
afterEach(() => {
  eventEmitter.emit(NAVIGATION_EVENTS.LEAVE_PAGE_STATUS, { allowToLeave: false });
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount());
});

it("reveals only the first invalid field when scrolling is enabled", async () => {
  const field = () => h(QInput, { modelValue: "", rules: [() => "Required"] });
  const wrapper = mount(RunaiFormWrapper, {
    props: { formState: {}, greedy: true },
    global: { plugins: [Quasar] },
    slots: { default: () => [field(), field()] },
  });
  wrappers.push(wrapper);
  const [first, second] = wrapper.findAll(".q-field").map((input) => input.element);
  first.scrollIntoView = vi.fn();
  second.scrollIntoView = vi.fn();

  expect(await wrapper.vm.validate()).toBe(false);
  expect(first.scrollIntoView).not.toHaveBeenCalled();

  await wrapper.setProps({ scrollToError: true });
  expect(await wrapper.vm.validate()).toBe(false);
  expect(first.scrollIntoView).toHaveBeenCalledWith({ block: "nearest" });
  expect(second.scrollIntoView).not.toHaveBeenCalled();
});

it.each(["Days", "Hours"])("focuses %s when the duration validator fails", async (field) => {
  const duration = ref(0);
  const wrapper = mount(RunaiFormWrapper, {
    attachTo: document.body,
    props: { formState: {}, scrollToError: true },
    global: { plugins: [Quasar] },
    slots: {
      default: () => [
        h(RunaiDurationInput, {
          modelValue: duration.value,
          "onUpdate:modelValue": (value: number | null) => (duration.value = value ?? 0),
          hideSeconds: true,
          highlightNegativeFields: true,
          rules: [(value: number) => value > 0 || "Required"],
        }),
        h("button", "Save"),
      ],
    },
  });
  wrappers.push(wrapper);
  const input = wrapper.get<HTMLInputElement>(`input[aria-label="${field}"]`);
  if (field === "Hours") await input.setValue("-2");
  const container = input.element.closest(".q-field");
  if (!container) throw new Error("Missing duration field");
  container.scrollIntoView = vi.fn();
  wrapper.get("button").element.focus();

  expect(await wrapper.vm.validate()).toBe(false);
  expect(container.scrollIntoView).toHaveBeenCalledWith({ block: "nearest" });
  expect(document.activeElement).toBe(input.element);
});

it("stops at the first field on screen even when it was added last", async () => {
  const showFirst = ref(false);
  const field = (key: string) => h(QInput, { key, modelValue: "", rules: [() => "Required"] });
  const wrapper = mount(RunaiFormWrapper, {
    props: { formState: {}, scrollToError: true },
    global: { plugins: [Quasar] },
    slots: { default: () => [showFirst.value && field("first"), field("second")] },
  });
  wrappers.push(wrapper);
  showFirst.value = true;
  await wrapper.vm.$nextTick();
  const [first, second] = wrapper.findAll(".q-field");
  first.element.scrollIntoView = vi.fn();
  second.element.scrollIntoView = vi.fn();

  expect(await wrapper.vm.validate()).toBe(false);
  expect(first.element.scrollIntoView).toHaveBeenCalledWith({ block: "nearest" });
  expect(second.classes()).not.toContain("q-field--error");
});

describe("form navigation while persistence is pending", () => {
  it.each([false, true])("immediately refuses header leave without a dialog when dirty=%s", async (dirty) => {
    const wrapper = render(true);
    if (dirty) await wrapper.setProps({ formState: { name: "Changed" } });
    let allowed: boolean | undefined;
    void requestToLeave().then((value) => {
      allowed = value;
    });
    await flushPromises();
    expect(allowed).toBe(false);
    expect(document.querySelector('[aid="leave-page-modal-cancel-btn"]')).toBeNull();
    expect(wrapper.emitted("leave-page")).toBeUndefined();
  });

  it("restores the existing dirty confirmation once persistence finishes", async () => {
    const wrapper = render(true);
    await wrapper.setProps({ formState: { name: "Changed" }, preventLeave: false });
    let allowed: boolean | undefined;
    const decision = requestToLeave().then((value) => {
      allowed = value;
    });
    await flushPromises();
    expect(allowed).toBeUndefined();
    (document.querySelector('[aid="leave-page-modal-cancel-btn"]') as HTMLButtonElement).click();
    await decision;
    expect(allowed).toBe(true);
    expect(wrapper.emitted("leave-page")).toHaveLength(1);
  });

  it("warns before unloading a clean form while persistence is pending", () => {
    render(true);
    const event = new Event("beforeunload", { cancelable: true });
    window.dispatchEvent(event);
    expect(event.defaultPrevented).toBe(true);
  });
});
