/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { shallowMount } from "@vue/test-utils";
import { createTestingPinia } from "@pinia/testing";
import { ref } from "vue";
import { describe, expect, it, vi } from "vitest";
import { GeneralSection } from "@/components/section/general-section";
import DistributedHybridSetup, { type Props } from "./distributed-hybrid-setup.vue";

describe("distributed-hybrid-setup.vue", () => {
  it.each([0, 45, null, undefined])("preserves grace period %s through the general section", async (value) => {
    const hybridContext = {
      hybridWorkloadModel: ref({ spec: { terminationGracePeriodSeconds: value } }),
      isDrawerOpen: ref(false),
      closeDrawer: vi.fn(),
    } as unknown as Props["hybridContext"];
    const wrapper = shallowMount(DistributedHybridSetup, {
      props: { hybridContext, submitting: false, supportTerminationGracePeriod: true },
      global: {
        plugins: [createTestingPinia({ createSpy: vi.fn })],
        renderStubDefaultSlot: true,
      },
    });

    const generalSection = wrapper.findComponent(GeneralSection);
    const model = generalSection.props("generalModel");
    expect(model.terminationGracePeriodSeconds).toBe(value ?? null);
    await generalSection.vm.$emit("general-model-changed", model);
    expect(wrapper.emitted("update")?.[0]).toEqual([
      expect.objectContaining({ terminationGracePeriodSeconds: value ?? null }),
    ]);
    wrapper.unmount();
  });
});
