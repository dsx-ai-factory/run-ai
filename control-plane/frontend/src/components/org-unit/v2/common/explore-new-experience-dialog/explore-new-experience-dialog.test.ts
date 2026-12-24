/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { mount } from "@vue/test-utils";
import { Quasar } from "quasar";
import { describe, expect, it, vi } from "vitest";
import { defineComponent, nextTick, ref } from "vue";
import ExploreNewExperienceDialog from "./explore-new-experience-dialog.vue";

vi.mock("@/components/common/runai-base-dialog", () => ({
  RunaiBaseDialog: { template: "<div><slot name='header' /><slot name='body' /><slot name='footer' /></div>" },
}));
vi.mock("@/components/common/guided-tour-popup", () => ({
  GuidedTourLeaveConfirmModal: {
    props: ["modelValue"],
    emits: ["leave"],
    template: "<div v-if='modelValue' class='confirm'><button class='leave' @click=\"$emit('leave')\" /></div>",
  },
}));

describe("explore new experience dialog", () => {
  it("responds to Skip again when reopened on the same page after starting or leaving", async () => {
    const open = ref(true);
    const Host = defineComponent({
      components: { ExploreNewExperienceDialog },
      setup: () => ({ open }),
      template: "<div><explore-new-experience-dialog v-model='open' entity-type='node-pool' /></div>",
    });
    const wrapper = mount(Host, { global: { plugins: [Quasar] } });
    const skip = () => wrapper.get("[aid='explore-dialog-skip-btn-node-pool']").trigger("click");

    await wrapper.get("[aid='explore-dialog-start-btn-node-pool']").trigger("click");
    expect(open.value).toBe(false);
    await skip();
    expect(wrapper.find(".confirm").exists()).toBe(false);

    open.value = true;
    await nextTick();
    await skip();
    expect(wrapper.find(".confirm").exists()).toBe(true);

    await wrapper.get(".leave").trigger("click");
    expect(open.value).toBe(false);
    open.value = true;
    await nextTick();
    await skip();
    expect(wrapper.find(".confirm").exists()).toBe(true);
  });
});
