/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useGuidedTourStore } from "./guided-tour.store";
import { guidedTourService } from "@/services/guided-tour.service/guided-tour.service";

describe("guided tour store", () => {
  beforeEach(() => setActivePinia(createPinia()));

  it("refreshes project steps on creation only while the first step is active", () => {
    const store = useGuidedTourStore();
    const options = vi.fn().mockReturnValue({ hasMultipleNodePools: false, hasCpuQuota: false });
    const drive = vi.spyOn(store, "drive").mockResolvedValue();
    try {
      store.openProjectV3GuidedTour(options);
      expect(drive).toHaveBeenCalledWith(0);
      expect(store.steps).toHaveLength(3);
      store.tourState.activeIndex = 0;
      options.mockReturnValue({ hasMultipleNodePools: true, hasCpuQuota: true });
      store.continueProjectTourAfterCreate();
      expect(store.steps).toHaveLength(4);
      expect(store.steps.at(-1)?.popover?.description).toContain("CPU allocation");
      expect(drive).toHaveBeenLastCalledWith(1);
      store.tourState.activeIndex = 1;
      store.continueProjectTourAfterCreate();
      expect(drive).toHaveBeenCalledTimes(2);
    } finally {
      store.destroy();
    }
    expect(store.isProjectTourActive).toBe(false);
    expect(store.projectV3TourOptions).toBeNull();
    store.tourState.activeIndex = 0;
    store.continueProjectTourAfterCreate();
    expect(drive).toHaveBeenCalledTimes(2);
  });

  it("drops a step whose element wait finishes after the tour has ended", async () => {
    let release: () => void = () => undefined;
    vi.spyOn(guidedTourService, "handleBeforeShowStep").mockImplementation(
      () => new Promise<void>((resolve) => (release = resolve)),
    );
    const getTarget = vi.spyOn(guidedTourService, "getTargetElement");
    const store = useGuidedTourStore();
    store.setSteps([{ element: "#late", beforeShowStep: { waitForElement: "#late" }, popover: { description: "x" } }]);

    const pending = store.highlightStep(0);
    store.destroy();
    release();
    await pending;

    expect(getTarget).not.toHaveBeenCalled();
    expect(store.currentStep).toBeNull();
    expect(store.isActive).toBe(false);
  });

  it("leaves no overlay when the tour ends between finding the target and the next frame", async () => {
    let nextFrame: FrameRequestCallback = () => undefined;
    vi.spyOn(window, "requestAnimationFrame").mockImplementation((callback) => {
      nextFrame = callback;
      return 1;
    });
    vi.spyOn(guidedTourService, "handleBeforeShowStep").mockResolvedValue();
    vi.spyOn(guidedTourService, "getTargetElement").mockReturnValue(document.body);
    const createOverlay = vi.spyOn(guidedTourService, "createOverlay");
    const store = useGuidedTourStore();
    store.setSteps([{ element: "body", popover: { description: "x" } }]);

    const pending = store.highlightStep(0);
    await vi.waitFor(() => expect(store.currentStep).not.toBeNull());
    store.destroy();
    nextFrame(0);
    await pending;

    expect(createOverlay).not.toHaveBeenCalled();
    expect(store.showPopover).toBe(false);
    expect(document.body.style.position).not.toBe("fixed");
  });
});
