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
});
