/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { shallowMount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import { RunaiRadioOptions } from "@/components/common/runai-radio-options";
import { GpuComputeMode } from "@/swagger-models/workloads-client";
import GpuSharingMode from "./gpu-sharing-mode.vue";

describe("read-only GPU sharing mode", () => {
  function mountLocked(modelValue?: GpuComputeMode, defaultMode?: GpuComputeMode) {
    return shallowMount(GpuSharingMode, {
      props: { modelValue, defaultMode, rules: { canEdit: false }, supported: true, disabled: false },
    });
  }

  it("preserves a saved SM sharing mode when policy only disables editing", () => {
    const wrapper = mountLocked(GpuComputeMode.SmSharing);
    const radios = wrapper.getComponent(RunaiRadioOptions);

    expect(radios.props("disable")).toBe(true);
    expect(radios.props("modelValue")).toBe(GpuComputeMode.SmSharing);
    expect(wrapper.emitted("update")).toBeUndefined();
  });

  it("displays the implicit time-slicing default without writing it into an unset field", () => {
    const wrapper = mountLocked();
    const radios = wrapper.getComponent(RunaiRadioOptions);

    expect(radios.props("disable")).toBe(true);
    expect(radios.props("modelValue")).toBe(GpuComputeMode.TimeSlicing);
    expect(wrapper.emitted("update")).toBeUndefined();
  });

  it("applies the explicit policy default even when a different mode was saved", () => {
    const wrapper = mountLocked(GpuComputeMode.SmSharing, GpuComputeMode.TimeSlicing);
    const radios = wrapper.getComponent(RunaiRadioOptions);

    expect(radios.props("disable")).toBe(true);
    expect(radios.props("modelValue")).toBe(GpuComputeMode.TimeSlicing);
    expect(wrapper.emitted("update")).toEqual([[GpuComputeMode.TimeSlicing]]);
  });
});
