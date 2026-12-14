/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useGuidedTourStore } from "@/stores/guided-tour.store";
import { getNodePoolGuidedTourSteps, NODE_POOL_TOUR_SELECTORS } from "./node-pool-tour";

describe("node pool guided tour", () => {
  beforeEach(() => setActivePinia(createPinia()));

  it("walks through creation, mode, advanced settings, simulation and continue", () => {
    const steps = getNodePoolGuidedTourSteps({ canViewDepartments: true });

    expect(steps.map((step) => step.element)).toEqual([
      NODE_POOL_TOUR_SELECTORS.createAndContinue,
      NODE_POOL_TOUR_SELECTORS.schedulingMode,
      NODE_POOL_TOUR_SELECTORS.advancedSettings,
      NODE_POOL_TOUR_SELECTORS.simulation,
      NODE_POOL_TOUR_SELECTORS.continue,
    ]);
    expect(steps.every((step) => step.beforeShowStep?.waitForElement === step.element)).toBe(true);
  });

  it("drops the steps a user who can't view departments has no control for", () => {
    const steps = getNodePoolGuidedTourSteps({ canViewDepartments: false });

    expect(steps.map((step) => step.element)).toEqual([
      NODE_POOL_TOUR_SELECTORS.createAndContinue,
      NODE_POOL_TOUR_SELECTORS.schedulingMode,
      NODE_POOL_TOUR_SELECTORS.continue,
    ]);
  });

  it("keeps the form usable in the first step, which only the creation itself advances", () => {
    const [first] = getNodePoolGuidedTourSteps({ canViewDepartments: true });

    expect(first.hideOverlay).toBe(true);
    expect(first.disableActiveInteraction).toBe(false);
    expect(first.popover?.showButtons).toEqual(["close"]);
    expect(first.nextOn).toBeUndefined();
  });

  it("after creation, waits for the created pool's scheduling view before moving on", () => {
    const store = useGuidedTourStore();
    const moveNext = vi.spyOn(store, "moveNext").mockImplementation(() => undefined);

    store.continueNodePoolTourAfterCreate("saved");
    expect(store.awaitingNodePoolScheduling).toBe(false);

    store.isNodePoolTourActive = true;
    store.tourState.activeIndex = 0;
    store.showPopover = true;
    store.continueNodePoolTourAfterCreate("saved");
    expect(store.showPopover).toBe(false);
    expect(moveNext).not.toHaveBeenCalled();

    store.nodePoolSchedulingReady("another-pool");
    expect(moveNext).not.toHaveBeenCalled();

    store.nodePoolSchedulingReady("saved");
    store.nodePoolSchedulingReady("saved");
    expect(moveNext).toHaveBeenCalledTimes(1);
  });

  it.each([
    {
      enabled: ["mode-proportional", "mode-ranked", "mode-guaranteed"],
      expected: /^Select a mode/,
      target: "group",
    },
    {
      enabled: ["mode-guaranteed"],
      expected: /^Guaranteed quota reserves GPU capacity for each department/,
      target: "mode-guaranteed",
    },
  ])("asks to select a mode only when there is a choice ($enabled)", async ({ enabled, expected, target }) => {
    const group = document.createElement("div");
    group.setAttribute("aid", "scheduling-mode-options");
    for (const aid of ["mode-proportional", "mode-ranked", "mode-guaranteed"]) {
      const mode = document.createElement("button");
      mode.setAttribute("role", "radio");
      mode.setAttribute("aid", aid);
      mode.setAttribute("aria-disabled", String(!enabled.includes(aid)));
      mode.setAttribute("aria-checked", String(aid === enabled[0]));
      group.appendChild(mode);
    }
    document.body.appendChild(group);
    const step = getNodePoolGuidedTourSteps({ canViewDepartments: true })[1];

    await step.beforeShowStep?.setup?.(step, useGuidedTourStore().context);

    expect(step.popover?.description).toMatch(expected);
    expect(step.element).toBe(
      target === "group" ? NODE_POOL_TOUR_SELECTORS.schedulingMode : group.querySelector(`[aid='${target}']`),
    );
    group.remove();
  });

  it.each([
    { disabled: true, expected: /becomes available once this node pool has GPU capacity and departments/ },
    { disabled: false, expected: /^Enable to preview GPU split/ },
  ])("describes simulation by whether its switch is usable (disabled=$disabled)", async ({ disabled, expected }) => {
    const toggle = document.createElement("div");
    toggle.setAttribute("aid", "simulate-demand");
    if (disabled) toggle.setAttribute("aria-disabled", "true");
    document.body.appendChild(toggle);
    const step = getNodePoolGuidedTourSteps({ canViewDepartments: true })[3];
    const store = useGuidedTourStore();

    await step.beforeShowStep?.setup?.(step, store.context);

    expect(step.popover?.description).toMatch(expected);
    toggle.remove();
  });

  it("ends with the completion dialog", () => {
    const steps = getNodePoolGuidedTourSteps({ canViewDepartments: true });
    const last = steps[steps.length - 1];
    const store = useGuidedTourStore();
    const destroy = vi.spyOn(store, "destroy");

    expect(last.popover?.description).toBe("Continue to configure topology and placement, or close the form.");
    last.popover?.onNextClick?.(document.body, last, store.context);

    expect(destroy).toHaveBeenCalled();
    expect(store.showCompletionModal).toBe(true);
  });
});
