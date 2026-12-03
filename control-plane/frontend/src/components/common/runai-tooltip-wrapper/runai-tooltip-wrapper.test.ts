/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { mount } from "@vue/test-utils";
import { QTooltip, Quasar } from "quasar";
import { describe, expect, it, vi } from "vitest";
import RunaiTooltipWrapper from "./runai-tooltip-wrapper.vue";

function renderPointerTooltip() {
  const wrapper = mount(RunaiTooltipWrapper, {
    props: { followPointer: true, tooltipText: "Field help" },
    slots: { default: '<button type="button">Field</button>' },
    global: { plugins: [Quasar] },
  });
  wrapper.element.getBoundingClientRect = () => new DOMRect(100, 200, 500, 40);
  return { wrapper, tooltip: wrapper.getComponent(QTooltip) };
}

describe("RunaiTooltipWrapper", () => {
  it("positions opt-in hover help at each pointer position", async () => {
    const { wrapper, tooltip } = renderPointerTooltip();
    try {
      await wrapper.trigger("pointerenter", { clientX: 125, clientY: 225 });
      expect(tooltip.props()).toMatchObject({ anchor: "top left", self: "bottom middle", offset: [-25, -17] });

      await wrapper.trigger("pointermove", { clientX: 350, clientY: 218 });
      expect(tooltip.props("offset")).toEqual([-250, -10]);
    } finally {
      wrapper.unmount();
    }
  });

  it("keeps the tooltip at the pointer while it fades out after mouse leave", async () => {
    vi.useFakeTimers();
    const { wrapper, tooltip } = renderPointerTooltip();
    try {
      await wrapper.trigger("pointerenter", { clientX: 125, clientY: 225 });
      await wrapper.trigger("mouseenter", { clientX: 125, clientY: 225 });
      await vi.advanceTimersByTimeAsync(0);
      expect(tooltip.emitted("beforeShow")).toHaveLength(1);

      await wrapper.trigger("pointerleave");
      await wrapper.trigger("mouseleave");
      await vi.advanceTimersByTimeAsync(0);
      expect(tooltip.emitted("beforeHide")).toHaveLength(1);
      expect(tooltip.emitted("hide")).toBeUndefined();
      expect(tooltip.props()).toMatchObject({ anchor: "top left", self: "bottom middle", offset: [-25, -17] });

      await vi.advanceTimersByTimeAsync(Number(tooltip.props("transitionDuration")));
      expect(tooltip.emitted("hide")).toHaveLength(1);
      expect(tooltip.props()).toMatchObject({ anchor: "center right", self: "center left", offset: [14, 14] });
    } finally {
      wrapper.unmount();
      vi.useRealTimers();
    }
  });

  it("shows at the new pointer position if the pointer re-enters during the fade-out", async () => {
    vi.useFakeTimers();
    const { wrapper, tooltip } = renderPointerTooltip();
    try {
      await wrapper.trigger("pointerenter", { clientX: 125, clientY: 225 });
      tooltip.vm.show(new MouseEvent("mouseenter", { clientX: 125, clientY: 225 }));
      tooltip.vm.hide();
      await wrapper.trigger("pointerenter", { clientX: 350, clientY: 218 });
      expect(tooltip.props("offset")).toEqual([-25, -17]);

      await wrapper.trigger("mouseenter", { clientX: 350, clientY: 218 });
      await vi.advanceTimersByTimeAsync(0);
      expect(tooltip.emitted("beforeShow")).toHaveLength(2);
      expect(tooltip.props("offset")).toEqual([-250, -10]);
      await vi.advanceTimersByTimeAsync(Number(tooltip.props("transitionDuration")));
      expect(tooltip.props("offset")).toEqual([-250, -10]);
    } finally {
      wrapper.unmount();
      vi.useRealTimers();
    }
  });

  it("keeps the hovered position when dismissed, then uses the field anchor for keyboard focus", async () => {
    vi.useFakeTimers();
    const { wrapper, tooltip } = renderPointerTooltip();
    try {
      await wrapper.trigger("pointerenter", { clientX: 125, clientY: 225 });
      tooltip.vm.show(new MouseEvent("mouseenter", { clientX: 125, clientY: 225 }));
      tooltip.vm.hide(new KeyboardEvent("keydown", { key: "Escape" }));
      await wrapper.trigger("pointermove", { clientX: 350, clientY: 218 });
      expect(tooltip.props("offset")).toEqual([-25, -17]);

      tooltip.vm.show(new FocusEvent("focusin"));
      await wrapper.vm.$nextTick();
      expect(tooltip.props()).toMatchObject({ anchor: "center right", self: "center left", offset: [14, 14] });
    } finally {
      wrapper.unmount();
      vi.useRealTimers();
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
