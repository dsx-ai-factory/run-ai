/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { afterEach, describe, expect, it } from "vitest";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { QBtn, Quasar } from "quasar";
import { RunaiBaseDialog } from "@/components/common/runai-base-dialog";
import UnsavedChangesDialog from "./unsaved-changes-dialog.vue";

describe("UnsavedChangesDialog", () => {
  let wrapper: VueWrapper;

  const mountDialog = async (saving: boolean) => {
    wrapper = mount(UnsavedChangesDialog, { props: { modelValue: true, saving }, global: { plugins: [Quasar] } });
    await flushPromises();
  };
  const button = (aid: string) => wrapper.findAllComponents(QBtn).find((btn) => btn.attributes("aid") === aid);

  afterEach(() => wrapper?.unmount());

  it("lets the user discard or close while nothing is saving", async () => {
    await mountDialog(false);

    expect(button("unsaved-changes-discard")?.props("disable")).toBe(false);
    expect(button("unsaved-changes-save")?.props("loading")).toBe(false);
    wrapper.findComponent(RunaiBaseDialog).vm.$emit("close");
    button("unsaved-changes-discard")?.vm.$emit("click");

    expect(wrapper.emitted("update:model-value")).toEqual([[false]]);
    expect(wrapper.emitted("discard")).toHaveLength(1);
  });

  it("disables Discard and close and shows the save in progress while saving", async () => {
    await mountDialog(true);

    expect(button("unsaved-changes-discard")?.props("disable")).toBe(true);
    expect(button("unsaved-changes-save")?.props("loading")).toBe(true);
    wrapper.findComponent(RunaiBaseDialog).vm.$emit("close");
    button("unsaved-changes-discard")?.vm.$emit("click");

    expect(wrapper.emitted("update:model-value")).toBeUndefined();
    expect(wrapper.emitted("discard")).toBeUndefined();
  });
});
