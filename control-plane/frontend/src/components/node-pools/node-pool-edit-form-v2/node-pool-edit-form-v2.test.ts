/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { mount, shallowMount, flushPromises } from "@vue/test-utils";
import { createTestingPinia } from "@pinia/testing";
import { Quasar, QSelect, QInput, Notify } from "quasar";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { nodeLabelsService } from "@/services/control-plane/node-labels.service/node-labels.service";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import RunaiNameValidation from "@/components/common/runai-name-validation/runai-name-validation.vue";
import RunaiDescriptionInput from "@/components/common/runai-description-input/runai-description-input.vue";
import NodePoolEditFormV2 from "./node-pool-edit-form-v2.vue";
import { BadRequestError } from "@/models/http-response.model";
import * as unsavedChanges from "@/composables/org-unit/use-unsaved-changes-guard.composable";
import { requestToLeave } from "@/services/infra/router.service/router.service";
import { eventEmitter } from "@/services/infra/event-emitter.service/event-emitter.service";
import { NAVIGATION_EVENTS } from "@/common/event.constant";
import type { Nodepool } from "@/swagger-models/cluster-service-client";
vi.mock("@/services/control-plane/cluster.service/cluster.service", () => ({
  clusterService: { getNodepool: vi.fn(), getNodepools: vi.fn().mockResolvedValue([]), createNodepool: vi.fn() },
}));
vi.mock("@/services/control-plane/node-labels.service/node-labels.service", () => ({
  nodeLabelsService: { keys: vi.fn().mockResolvedValue([]), values: vi.fn().mockResolvedValue([]) },
}));
describe("Step 1 form", () => {
  beforeEach(() => vi.clearAllMocks());
  it("shows description and reveals the value field only after a key is selected", async () => {
    const wrapper = shallowMount(NodePoolEditFormV2, {
      global: {
        plugins: [[Quasar, { plugins: { Notify } }], createTestingPinia({ createSpy: vi.fn })],
        renderStubDefaultSlot: true,
        stubs: {
          QInput: { props: ["prefix"], template: "<div />" },
          QSelect: { props: ["prefix"], emits: ["update:model-value"], template: "<div />" },
        },
      },
    });
    expect(wrapper.findComponent(RunaiDescriptionInput).props("customAid")).toBe("node-pool-description");
    expect(wrapper.find('[aid="node-pool-label-value"]').exists()).toBe(false);
    wrapper.findComponent(QSelect).vm.$emit("update:model-value", "node-type");
    await flushPromises();
    expect(wrapper.find('[aid="node-pool-label-value"]').exists()).toBe(true);
    wrapper.unmount();
  });
  function renderForm(initialClusterId = "", attachTo?: HTMLElement) {
    return mount(NodePoolEditFormV2, {
      props: { initialClusterId },
      attachTo,
      global: {
        plugins: [[Quasar, { plugins: { Notify } }], createTestingPinia({ createSpy: vi.fn })],
        mocks: { $route: { query: {} } },
        stubs: {
          RunaiWizardLayout: { template: '<div><slot /><slot name="content-footer" /></div>' },
          RunaiExpansionWrapper: { template: "<div><slot /></div>" },
          RunaiExpansionItem: { template: "<section><slot /></section>" },
          RunaiClusterDropdown: {
            components: { QSelect },
            props: ["clusterId", "disabled"],
            template: `<q-select label="Cluster" :model-value="clusterId" :disable="disabled" :rules="[v => !!v || 'Select a cluster']" />`,
          },
        },
      },
    });
  }
  it("populates the key selector from the cluster API and keeps manual entry available after failure", async () => {
    const wrapper = renderForm("cluster");
    await flushPromises();
    vi.mocked(nodeLabelsService.keys).mockResolvedValueOnce(["gpu-type"]);
    const key = wrapper.findAllComponents(QSelect).find((input) => input.props("label") === "Key");
    if (!key) throw new Error("Key selector missing");
    const update = vi.fn((fn) => fn());
    key.vm.$emit("filter", "gpu", update);
    await flushPromises();
    expect(nodeLabelsService.keys).toHaveBeenLastCalledWith("cluster", { search: "gpu", offset: 0, limit: 50 });
    expect(key.props("options")).toContainEqual({ label: "gpu-type", value: "gpu-type", disable: false });
    expect(update).toHaveBeenCalled();
    vi.mocked(nodeLabelsService.keys).mockRejectedValueOnce(new Error("404"));
    key.vm.$emit("filter", "custom-key", update);
    await flushPromises();
    expect(key.props("disable")).toBe(false);
    expect(key.props("hint")).toContain("manually");
    expect(key.props("options")).toContainEqual({ label: "custom-key (new key)", value: "custom-key", disable: false });
    wrapper.unmount();
  });
  it("offers a new label key and value on the first input", async () => {
    const wrapper = renderForm("cluster", document.body);
    try {
      for (const [field, text] of [
        ["Key", "pool.test/type"],
        ["Value", "training"],
      ]) {
        const input = wrapper.get<HTMLInputElement>(`input[aria-label="${field}"]`);
        input.element.focus();
        await input.setValue(text);
        const optionText = `${text} (new ${field.toLowerCase()})`;
        const option = await vi.waitFor(() => {
          expect(input.element.value).toBe(text);
          const match = Array.from(document.querySelectorAll<HTMLElement>('[role="option"]')).find(
            (option) => option.textContent?.trim() === optionText,
          );
          if (!match) throw new Error(`Missing label option: ${optionText}`);
          return match;
        });
        option.click();
        await flushPromises();
        expect(input.element.value).toBe(text);
      }
    } finally {
      wrapper.unmount();
    }
  });
  it.each([
    { field: "value", replacement: "H100", discard: false },
    { field: "key", replacement: "other-type", discard: true },
  ])("blocks Create after typing over a label $field and blurring", async ({ field, replacement, discard }) => {
    const wrapper = renderForm("cluster", document.body);
    const notify = vi.spyOn(wrapper.vm.$q, "notify").mockImplementation(() => () => {});
    try {
      await flushPromises();
      wrapper.getComponent(RunaiNameValidation).vm.$emit("update:modelValue", "valid-pool");
      const key = wrapper.findAllComponents(QSelect).find((select) => select.props("label") === "Key");
      if (!key) throw new Error("Key selector missing");
      key.vm.add("gpu-type");
      await flushPromises();
      const value = wrapper.findAllComponents(QSelect).find((select) => select.props("label") === "Value");
      if (!value) throw new Error("Value selector missing");
      value.vm.add("T4");
      await flushPromises();

      const select = field === "value" ? value : key;
      const input = select.get("input");
      input.element.focus();
      await input.setValue(replacement);
      input.element.blur();
      await vi.waitFor(() => expect(select.emitted("blur")).toHaveLength(1));
      const create = wrapper.get('[aid="create-node-pool-continue"]');
      await create.trigger("click");
      await flushPromises();
      expect(clusterService.createNodepool).not.toHaveBeenCalled();
      expect(input.element.value).toBe(replacement);

      input.element.focus();
      await input.trigger(
        discard ? "keyup" : "keydown",
        discard ? { key: "Escape", keyCode: 27 } : { key: "Enter", keyCode: 13 },
      );
      await flushPromises();
      vi.mocked(clusterService.createNodepool).mockResolvedValueOnce({ id: "new", phase: "Empty" } as Nodepool);
      await create.trigger("click");
      await flushPromises();
      expect(clusterService.createNodepool).toHaveBeenCalledWith(
        expect.objectContaining({ labelKey: "gpu-type", labelValue: discard ? "T4" : "H100" }),
      );
    } finally {
      notify.mockRestore();
      wrapper.unmount();
    }
  });
  it("keeps labels editable after a pool lookup failure and rechecks duplicates on Create", async () => {
    const authError = new Error("Authentication failed - unable to refresh token");
    vi.mocked(clusterService.getNodepools)
      .mockRejectedValueOnce(authError)
      .mockRejectedValueOnce(authError)
      .mockResolvedValueOnce([{ id: "taken", name: "training", labelKey: "type", labelValue: "gpu" } as Nodepool]);
    const wrapper = renderForm("cluster");
    const notify = vi.spyOn(wrapper.vm.$q, "notify").mockImplementation(() => () => {});
    try {
      await flushPromises();
      expect(wrapper.text()).not.toContain(authError.message);
      expect(wrapper.find('[aid="retry-node-pools"]').exists()).toBe(false);
      wrapper.getComponent(RunaiNameValidation).vm.$emit("update:modelValue", "training");
      const key = wrapper.findAllComponents(QSelect).find((field) => field.props("label") === "Key");
      if (!key) throw new Error("Key selector missing");
      expect(key.props("disable")).toBe(false);
      key.vm.$emit("update:modelValue", "type");
      await flushPromises();
      const value = wrapper.findAllComponents(QSelect).find((field) => field.props("label") === "Value");
      if (!value) throw new Error("Value selector missing");
      expect(value.props("disable")).toBe(false);
      value.vm.$emit("update:modelValue", "gpu");
      await flushPromises();
      const create = wrapper.get('[aid="create-node-pool-continue"]');
      await create.trigger("click");
      await flushPromises();
      expect(notify).toHaveBeenCalledWith(
        expect.objectContaining({ type: "negative", message: expect.stringContaining("existing node pools") }),
      );
      expect(clusterService.createNodepool).not.toHaveBeenCalled();
      await create.trigger("click");
      await flushPromises();
      expect(clusterService.getNodepools).toHaveBeenCalledTimes(3);
      expect(wrapper.text()).toContain("This name already exists");
      expect(wrapper.text()).toContain("This key-value pair is already in use");
      expect(clusterService.createNodepool).not.toHaveBeenCalled();
      wrapper.getComponent(RunaiNameValidation).vm.$emit("update:modelValue", "new-pool");
      value.vm.$emit("update:modelValue", "free");
      vi.mocked(clusterService.createNodepool).mockResolvedValueOnce({ id: "new", phase: "Empty" } as Nodepool);
      await flushPromises();
      await create.trigger("click");
      await flushPromises();
      expect(clusterService.createNodepool).toHaveBeenCalledTimes(1);
      expect(wrapper.emitted("created")).toHaveLength(1);
    } finally {
      notify.mockRestore();
      wrapper.unmount();
    }
  });
  it("validates the shared description input before submitting without a debounce delay", async () => {
    const wrapper = renderForm("cluster");
    await flushPromises();
    const description = wrapper.findAllComponents(QInput).find((input) => input.props("label") === "Description");
    expect(description?.props("debounce")).toBe(0);
    await description?.find("input, textarea").setValue("א".repeat(126));
    await wrapper.find('[aid="create-node-pool-continue"]').trigger("click");
    await flushPromises();
    expect(wrapper.text()).toContain("Description exceeds the 250-byte limit");
    expect(clusterService.createNodepool).not.toHaveBeenCalled();
    wrapper.unmount();
  });
  it("keeps the missing cluster error visible after submitting", async () => {
    const wrapper = renderForm();
    await flushPromises();
    await wrapper.find('[aid="create-node-pool-continue"]').trigger("click");
    await flushPromises();
    expect(wrapper.text()).toContain("Select a cluster");
    expect(wrapper.text()).toContain("Enter a name");
    wrapper.unmount();
  });
  it("keeps missing key and value errors visible after submitting", async () => {
    const wrapper = renderForm("cluster");
    await flushPromises();
    wrapper.findComponent(RunaiNameValidation).vm.$emit("update:modelValue", "valid-pool");
    await flushPromises();
    await wrapper.find('[aid="create-node-pool-continue"]').trigger("click");
    await flushPromises();
    expect(wrapper.text()).toContain("Enter a key");
    wrapper
      .findAllComponents(QSelect)
      .find((c) => c.props("label") === "Key")
      ?.vm.$emit("update:modelValue", "node-type");
    await flushPromises();
    await wrapper.find('[aid="create-node-pool-continue"]').trigger("click");
    await flushPromises();
    expect(wrapper.text()).toContain("Select a value");
    wrapper.unmount();
  });
  it("shows a single failure toast and preserves the input for a successful retry", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.mocked(clusterService.createNodepool)
      .mockRejectedValueOnce(new BadRequestError("This label is reserved by the cluster administrator"))
      .mockResolvedValueOnce({ id: "created-pool", name: "valid-pool", clusterId: "cluster", phase: "Empty" } as never);
    const wrapper = renderForm("cluster");
    const notify = vi.spyOn(wrapper.vm.$q, "notify").mockImplementation(() => () => {});
    await flushPromises();
    wrapper.findComponent(RunaiNameValidation).vm.$emit("update:modelValue", "valid-pool");
    wrapper.findComponent(RunaiDescriptionInput).vm.$emit("update:modelValue", "Keep this description");
    wrapper
      .findAllComponents(QSelect)
      .find((c) => c.props("label") === "Key")
      ?.vm.$emit("update:modelValue", "node-type");
    await flushPromises();
    wrapper
      .findAllComponents(QSelect)
      .find((c) => c.props("label") === "Value")
      ?.vm.$emit("update:modelValue", "training");
    await flushPromises();
    await wrapper.find('[aid="create-node-pool-continue"]').trigger("click");
    await flushPromises();
    expect(wrapper.find('[role="alert"]').exists()).toBe(false);
    expect(notify).toHaveBeenCalledTimes(1);
    expect(notify).toHaveBeenCalledWith(
      expect.objectContaining({ type: "negative", message: "Node pool valid-pool couldn't be created" }),
    );
    expect(wrapper.findComponent(RunaiNameValidation).props("modelValue")).toBe("valid-pool");
    expect(wrapper.findComponent(RunaiDescriptionInput).props("modelValue")).toBe("Keep this description");
    expect(wrapper.findComponent(RunaiNameValidation).findComponent(QInput).props("disable")).toBe(false);
    await wrapper.find('[aid="create-node-pool-continue"]').trigger("click");
    await flushPromises();
    expect(wrapper.text()).not.toContain("This label is reserved by the cluster administrator");
    expect(wrapper.emitted("created")).toHaveLength(1);
    expect(clusterService.createNodepool).toHaveBeenCalledTimes(2);
    wrapper.unmount();
  });
  it("shows name-format and cluster-specific duplicate-name errors", async () => {
    vi.mocked(clusterService.getNodepools).mockResolvedValueOnce([
      { id: "taken", name: "occupied", clusterId: "cluster" },
    ] as never);
    const wrapper = renderForm("cluster");
    await flushPromises();
    for (const [name, error] of [
      ["1pool", "Enter a name starting with a lowercase letter"],
      ["occupied", "This name already exists"],
    ]) {
      wrapper.findComponent(RunaiNameValidation).vm.$emit("update:modelValue", name);
      await flushPromises();
      await wrapper.find('[aid="create-node-pool-continue"]').trigger("click");
      await flushPromises();
      expect(wrapper.text()).toContain(error);
    }
    expect(clusterService.createNodepool).not.toHaveBeenCalled();
    wrapper.unmount();
  });
  async function fillCreateForm(wrapper: ReturnType<typeof renderForm>) {
    await flushPromises();
    wrapper.getComponent(RunaiNameValidation).vm.$emit("update:modelValue", "training");
    for (const label of ["Key", "Value"]) {
      wrapper
        .findAllComponents(QSelect)
        .find((select) => select.props("label") === label)
        ?.vm.$emit("update:modelValue", "training");
      await flushPromises();
    }
  }

  it("saves through the unsaved changes dialog without waiting for nodes or navigating twice", async () => {
    const provide = vi.spyOn(unsavedChanges, "provideUnsavedChangesGuard");
    const wrapper = renderForm("cluster");
    const notify = vi.spyOn(wrapper.vm.$q, "notify").mockImplementation(() => () => {});
    try {
      await fillCreateForm(wrapper);
      const guard = provide.mock.results[0].value as unsavedChanges.IUnsavedChangesGuard;
      const proceed = vi.fn();
      vi.mocked(clusterService.createNodepool).mockResolvedValueOnce({ id: "new", phase: "Creating" } as Nodepool);
      const decision = guard.requestAction({ stepName: "identity", onProceed: proceed });
      await flushPromises();
      expect(guard.dialog.isOpen.value).toBe(true);
      await guard.confirmAction("save");
      expect(await decision).toBe(true);
      expect(proceed).toHaveBeenCalledTimes(1);
      expect(clusterService.createNodepool).toHaveBeenCalledTimes(1);
      expect(clusterService.getNodepool).not.toHaveBeenCalled();
      expect(wrapper.emitted("created")).toBeUndefined();
      expect(notify).toHaveBeenCalledWith(expect.objectContaining({ message: "Node pool training created" }));
    } finally {
      wrapper.unmount();
      provide.mockRestore();
      notify.mockRestore();
    }
  });

  it.each(["footer", "header", "timeout", "retry"])("completes creation exactly once on %s exit", async (exit) => {
    const wrapper = renderForm("cluster");
    const dismiss = vi.fn();
    const notify = vi.spyOn(wrapper.vm.$q, "notify").mockReturnValue(dismiss);
    const pool = { id: "new", phase: "Creating", name: "training" } as Nodepool;
    let finish!: (value: Nodepool) => void;
    const read = vi.mocked(clusterService.getNodepool);
    const retryShown = exit === "timeout" || exit === "retry";
    vi.mocked(clusterService.createNodepool).mockResolvedValueOnce(pool);
    if (retryShown) read.mockResolvedValueOnce({ ...pool, phase: "MissingPrerequisites" });
    if (exit !== "timeout")
      read.mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            finish = resolve;
          }),
      );
    try {
      await fillCreateForm(wrapper);
      const next = wrapper.get('[aid="create-node-pool-continue"]');
      const close = wrapper.get('[aid="create-node-pool-close"]');
      await next.trigger("click");
      await flushPromises();
      if (retryShown) {
        expect(next.text()).toBe("Retry");
        expect(notify).toHaveBeenCalledWith(expect.objectContaining({ type: "warning" }));
        if (exit === "retry") {
          await next.trigger("click");
          await flushPromises();
          expect(dismiss).toHaveBeenCalledTimes(1);
        }
      }
      expect(close.text()).toBe("Close");
      expect(close.attributes("disabled")).toBeUndefined();
      expect(wrapper.emitted("busy-change")?.at(-1)).toEqual([false]);
      if (exit !== "timeout") expect(next.find(".q-spinner").exists()).toBe(true);
      if (exit === "header") {
        await expect(requestToLeave()).resolves.toBe(true);
        expect(wrapper.emitted("leave-approved")).toHaveLength(1);
        expect(wrapper.emitted("created")).toBeUndefined();
      } else {
        await close.trigger("click");
        await close.trigger("click");
        expect(wrapper.emitted("created")).toEqual([[pool, expect.anything(), "close"]]);
      }
      if (exit !== "timeout") finish({ ...pool, phase: "Empty" });
      await flushPromises();
      expect(clusterService.createNodepool).toHaveBeenCalledTimes(1);
      expect(wrapper.emitted("created") ?? []).toHaveLength(exit === "header" ? 0 : 1);
      expect(dismiss).toHaveBeenCalledTimes(retryShown ? 1 : 0);
      expect(notify).toHaveBeenCalledTimes(retryShown ? 2 : 1);
      expect(notify).toHaveBeenLastCalledWith(expect.objectContaining({ message: "Node pool training created" }));
    } finally {
      read.mockReset();
      wrapper.unmount();
      notify.mockRestore();
    }
  });

  it.each(["continue", "close", "retry"])(
    "keeps the label and spinner on the clicked %s action and prevents duplicate submission",
    async (target) => {
      const wrapper = renderForm("cluster");
      const notify = vi.spyOn(wrapper.vm.$q, "notify").mockImplementation(() => () => {});
      let finish!: (pool: Nodepool) => void;
      let discover!: (pool: Nodepool) => void;
      const pool = { id: "new", name: "training", phase: "Creating" } as Nodepool;
      vi.mocked(clusterService.createNodepool).mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            finish = resolve;
          }),
      );
      vi.mocked(clusterService.getNodepool).mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            discover = resolve;
          }),
      );
      try {
        await fillCreateForm(wrapper);
        const action = target === "close" ? "close" : "continue";
        const button = wrapper.get('[aid="create-node-pool-' + action + '"]');
        await button.trigger("click");
        await flushPromises();
        expect(button.text()).toContain("Create node pool & " + action);
        expect(button.find(".q-spinner").exists()).toBe(true);
        expect(button.attributes("aria-busy")).toBe("true");
        expect(wrapper.findAll(".creation-footer .q-spinner")).toHaveLength(1);
        expect(wrapper.findAll(".creation-footer button:disabled")).toHaveLength(2);
        finish(pool);
        await flushPromises();
        if (action === "continue") {
          expect(wrapper.emitted("created")).toBeUndefined();
          expect(button.find(".q-spinner").exists()).toBe(true);
          expect(notify).not.toHaveBeenCalled();
          await button.trigger("click");
          if (target === "retry") {
            discover({ ...pool, phase: "MissingPrerequisites" });
            await flushPromises();
            expect(wrapper.emitted("created")).toBeUndefined();
            expect(button.text()).toBe("Retry");
            expect(notify).toHaveBeenCalledWith(expect.objectContaining({ type: "warning" }));
            notify.mockClear();
            vi.mocked(clusterService.getNodepool).mockResolvedValueOnce({ ...pool, phase: "Empty" });
            await button.trigger("click");
          } else discover({ ...pool, phase: "Empty" });
          await flushPromises();
        } else expect(clusterService.getNodepool).not.toHaveBeenCalled();
        expect(clusterService.createNodepool).toHaveBeenCalledTimes(1);
        expect(wrapper.emitted("created")).toHaveLength(1);
        expect(notify).toHaveBeenCalledTimes(1);
      } finally {
        vi.mocked(clusterService.getNodepool).mockReset();
        wrapper.unmount();
        notify.mockRestore();
      }
    },
  );
  it("refuses header Close while creation is pending without queuing a leave dialog", async () => {
    let finish!: (value: Nodepool) => void;
    vi.mocked(clusterService.getNodepools).mockResolvedValue([]);
    vi.mocked(clusterService.createNodepool)
      .mockReset()
      .mockImplementation(
        () =>
          new Promise((resolve) => {
            finish = resolve;
          }),
      );
    const wrapper = renderForm("cluster");
    vi.spyOn(wrapper.vm.$q, "notify").mockImplementation(() => () => {});
    try {
      await flushPromises();
      wrapper.findComponent(RunaiNameValidation).vm.$emit("update:modelValue", "pending-pool");
      wrapper
        .findAllComponents(QSelect)
        .find((input) => input.props("label") === "Key")
        ?.vm.$emit("update:modelValue", "night.test/pool");
      await flushPromises();
      wrapper
        .findAllComponents(QSelect)
        .find((input) => input.props("label") === "Value")
        ?.vm.$emit("update:modelValue", "pending");
      await flushPromises();
      await wrapper.get('[aid="create-node-pool-continue"]').trigger("click");
      await flushPromises();
      expect(clusterService.createNodepool).toHaveBeenCalledTimes(1);
      let allowed: boolean | undefined;
      void requestToLeave().then((value) => {
        allowed = value;
      });
      await flushPromises();
      expect(allowed).toBe(false);
      expect(document.querySelector('[aid="leave-page-modal-cancel-btn"]')).toBeNull();
      expect(wrapper.emitted("leave-approved")).toBeUndefined();
    } finally {
      eventEmitter.emit(NAVIGATION_EVENTS.LEAVE_PAGE_STATUS, { allowToLeave: false });
      finish?.({ id: "created", name: "pending-pool", clusterId: "cluster", phase: "Empty" } as Nodepool);
      await flushPromises();
      wrapper.unmount();
    }
  });
});
