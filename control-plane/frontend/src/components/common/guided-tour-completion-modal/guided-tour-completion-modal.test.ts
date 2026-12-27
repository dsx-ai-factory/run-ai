/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { mount } from "@vue/test-utils";
import { Quasar } from "quasar";
import { expect, it } from "vitest";
import GuidedTourCompletionModal from "./guided-tour-completion-modal.vue";

it("tells users how to revisit a completed tour and closes on confirmation", async () => {
  const wrapper = mount(GuidedTourCompletionModal, {
    props: { open: true },
    global: {
      plugins: [Quasar],
      stubs: {
        RunaiBaseDialog: { template: "<div><slot name='header' /><slot name='body' /><slot name='footer' /></div>" },
      },
    },
  });
  expect(wrapper.text()).toContain("Guide Completed!");
  expect(wrapper.text()).toContain("Help > Guided steps");
  await wrapper.get('[aid="guided-tour-completion-leave-btn"]').trigger("click");
  expect(wrapper.emitted("close")).toHaveLength(1);
  wrapper.unmount();
});
