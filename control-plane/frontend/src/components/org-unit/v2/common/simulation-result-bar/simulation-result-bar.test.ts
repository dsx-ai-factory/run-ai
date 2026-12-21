/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { mount } from "@vue/test-utils";
import { Quasar } from "quasar";
import { describe, expect, it, vi } from "vitest";
import SimulationResultBar from "./simulation-result-bar.vue";

describe("simulation numbers", () => {
  it.each([
    { allocated: 72, unmet: 0, visible: ["72"] },
    { allocated: 0, unmet: 72, visible: ["72"] },
    { allocated: 14, unmet: 58, visible: ["14", "58"] },
    { allocated: 2, unmet: 70, visible: ["70"] },
    { allocated: 70, unmet: 2, visible: ["70"] },
    { allocated: 0, unmet: 0, visible: [] },
  ])("shows the labels that fit for $allocated allocated and $unmet unmet", async ({ allocated, unmet, visible }) => {
    const wrapper = mount(SimulationResultBar, {
      props: { allocated, unmet, demand: allocated + unmet, guaranteed: 0, capacity: 144, independentLabels: true },
      global: { plugins: [Quasar] },
    });
    try {
      const segments = wrapper.get(".simulation-segments");
      Object.defineProperty(segments.element, "clientWidth", { value: 242 });
      for (const [name, value] of [
        ["allocated", allocated],
        ["unmet", unmet],
      ] as const) {
        const segment = wrapper.get("." + name);
        Object.defineProperty(segment.element, "clientWidth", { value: Math.round((242 * value) / 144) });
        const label = segment.get(".segment-value").element;
        vi.spyOn(label, "getBoundingClientRect").mockReturnValue(new DOMRect(0, 0, String(value).length * 7, 17));
      }
      const labels = () =>
        wrapper
          .findAll(".segment-value")
          .filter((label) => !label.classes().includes("invisible"))
          .map((label) => label.text());
      await segments.trigger("transitionend");
      expect(labels()).toEqual(visible);
      expect(wrapper.attributes("aria-label")).toBe(`Allocated ${allocated}, unmet ${unmet}`);

      await wrapper.setProps({ independentLabels: false });
      await segments.trigger("transitionend");
      expect(labels()).toEqual(visible.length === 2 ? visible : []);
    } finally {
      wrapper.unmount();
    }
  });
});
