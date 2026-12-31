/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { mount } from "@vue/test-utils";
import { Quasar } from "quasar";
import { afterEach, describe, expect, it } from "vitest";
import GuidedTourPopup from "./guided-tour-popup.vue";

const rect = (left: number, top: number, width: number, height: number) =>
  ({ left, top, width, height, right: left + width, bottom: top + height, x: left, y: top }) as DOMRect;

function mountPopup() {
  return mount(GuidedTourPopup, {
    props: { modelValue: true, target: "#target" },
    global: {
      plugins: [Quasar],
      stubs: { QMenu: { template: "<div class='q-menu guided-tour-popover'><slot /></div>" } },
    },
  });
}

describe("guided tour popup", () => {
  afterEach(() => document.querySelectorAll(".other-menu").forEach((el) => el.remove()));

  it("points the arrow at the target inside an end-aligned popup", () => {
    const wrapper = mountPopup();
    const popup = document.createElement("div");

    const arrow = wrapper.vm.placeArrow(popup, rect(500, 100, 450, 120), rect(840, 260, 110, 36), "down");

    expect(arrow).toBe("q-menu--arrow-down");
    expect(popup.style.getPropertyValue("--guided-tour-arrow-offset")).toBe("395px");
    wrapper.unmount();
  });

  it("points at the overlapping part of a wide target when its center falls outside the popup", () => {
    const wrapper = mountPopup();
    const popup = document.createElement("div");

    const arrow = wrapper.vm.placeArrow(popup, rect(550, 100, 450, 120), rect(0, 230, 1000, 300), "down");

    expect(arrow).toBe("q-menu--arrow-down");
    expect(popup.style.getPropertyValue("--guided-tour-arrow-offset")).toBe("225px");
    wrapper.unmount();
  });

  it("hides the arrow when the target is beyond the popup's span or offscreen", () => {
    const wrapper = mountPopup();
    const popup = document.createElement("div");

    expect(wrapper.vm.placeArrow(popup, rect(100, 100, 300, 120), rect(800, 260, 100, 36), "down")).toBe("");
    expect(
      wrapper.vm.placeArrow(popup, rect(100, 100, 300, 120), rect(150, window.innerHeight + 40, 100, 36), "down"),
    ).toBe("");
    wrapper.unmount();
  });

  it("leaves Escape to another open menu and closes the guide otherwise", async () => {
    const wrapper = mountPopup();
    const other = document.createElement("div");
    other.className = "q-menu other-menu";
    document.body.appendChild(other);

    document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    expect(wrapper.emitted("close")).toBeUndefined();

    other.remove();
    document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    expect(wrapper.emitted("close")).toHaveLength(1);
    wrapper.unmount();
  });
});
