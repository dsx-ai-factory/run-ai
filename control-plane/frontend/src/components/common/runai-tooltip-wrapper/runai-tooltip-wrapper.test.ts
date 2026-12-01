/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { mount } from "@vue/test-utils";
import { QTooltip, Quasar } from "quasar";
import { describe, expect, it } from "vitest";
import RunaiTooltipWrapper from "./runai-tooltip-wrapper.vue";

describe("RunaiTooltipWrapper", () => {
  it("positions opt-in hover help at each pointer position and uses the field anchor on keyboard focus", async () => {
    const wrapper = mount(RunaiTooltipWrapper, {
      props: { followPointer: true, tooltipText: "This field is locked" },
      slots: { default: '<input disabled aria-label="Locked field">' },
      global: { plugins: [Quasar] },
    });
    try {
      const tooltip = wrapper.getComponent(QTooltip);
      wrapper.element.getBoundingClientRect = () => new DOMRect(100, 200, 500, 40);

      await wrapper.trigger("pointerenter", { clientX: 125, clientY: 225 });
      expect(tooltip.props()).toMatchObject({ anchor: "top left", self: "bottom middle", offset: [-25, -17] });

      await wrapper.trigger("pointermove", { clientX: 350, clientY: 218 });
      expect(tooltip.props("offset")).toEqual([-250, -10]);

      await wrapper.trigger("focusin");
      expect(tooltip.props()).toMatchObject({ anchor: "center right", self: "center left", offset: [14, 14] });
    } finally {
      wrapper.unmount();
    }
  });

  it("keeps the configured field anchor when pointer positioning is omitted", async () => {
    const wrapper = mount(RunaiTooltipWrapper, {
      props: { tooltipText: "Field help", anchor: "bottom left", self: "top left", offset: [6, 6] },
      global: { plugins: [Quasar] },
    });
    try {
      await wrapper.trigger("pointerenter", { clientX: 125, clientY: 225 });
      expect(wrapper.getComponent(QTooltip).props()).toMatchObject({
        anchor: "bottom left",
        self: "top left",
        offset: [6, 6],
      });
    } finally {
      wrapper.unmount();
    }
  });
});
