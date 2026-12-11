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

  it("moves past the first step once the node pool is created, and only from the first step", () => {
    const store = useGuidedTourStore();
    const moveNext = vi.spyOn(store, "moveNext").mockImplementation(() => undefined);

    store.continueNodePoolTourAfterCreate();
    expect(moveNext).not.toHaveBeenCalled();

    store.isNodePoolTourActive = true;
    store.tourState.activeIndex = 0;
    store.continueNodePoolTourAfterCreate();
    expect(moveNext).toHaveBeenCalledTimes(1);

    store.tourState.activeIndex = 1;
    store.continueNodePoolTourAfterCreate();
    expect(moveNext).toHaveBeenCalledTimes(1);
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
