/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useGuidedTourStore } from "@/stores/guided-tour.store";
import {
  PROJECT_V3_TOUR_SELECTORS as S,
  getProjectV3GuidedTourSteps,
  type IProjectV3TourOptions,
} from "./project-v3-tour";

const CREATION: IProjectV3TourOptions = {
  hasMultipleNodePools: true,
  hasCpuQuota: false,
};

describe("V3 project guided tour", () => {
  beforeEach(() => setActivePinia(createPinia()));

  it("walks through creation, node pools, GPU simulation and continue", () => {
    const steps = getProjectV3GuidedTourSteps(CREATION);

    expect(steps.map((step) => step.element)).toEqual([S.primaryButton, S.nodePools, S.gpuSimulation, S.primaryButton]);
    expect(steps.every((step) => step.beforeShowStep?.waitForElement === step.element)).toBe(true);
    expect(steps[1].popover).toMatchObject({ side: "right", align: "start", offset: [16, 0] });
  });

  it("leaves out the node pools list when the cluster has a single node pool", () => {
    const steps = getProjectV3GuidedTourSteps({ ...CREATION, hasMultipleNodePools: false });

    expect(steps.map((step) => step.element)).toEqual([S.primaryButton, S.gpuSimulation, S.primaryButton]);
  });

  it("names CPU allocation in the last step only when a node pool has CPU quota", () => {
    const withoutCpu = getProjectV3GuidedTourSteps(CREATION).at(-1);
    const withCpu = getProjectV3GuidedTourSteps({ ...CREATION, hasCpuQuota: true }).at(-1);

    expect(withoutCpu?.popover?.description).toBe(
      "Next you'll be able to configure scheduling and access rules, or close the form.",
    );
    expect(withCpu?.popover?.description).toBe(
      "Next you'll be able to configure CPU allocation, scheduling and access rules, or close the form.",
    );
  });

  it("keeps the form usable in the first step, which only the creation itself advances", () => {
    const [first] = getProjectV3GuidedTourSteps(CREATION);

    expect(first.hideOverlay).toBe(true);
    expect(first.disableActiveInteraction).toBe(false);
    expect(first.popover?.showButtons).toEqual(["close"]);
    expect(first.popover?.side).toBe("bottom");
  });

  it("opens the completion modal when the last step is done", () => {
    const store = useGuidedTourStore();
    const destroy = vi.spyOn(store, "destroy").mockImplementation(() => undefined);
    const openCompletionModal = vi.spyOn(store, "openCompletionModal").mockImplementation(() => undefined);

    const last = getProjectV3GuidedTourSteps(CREATION).at(-1);
    if (last) last.popover?.onNextClick?.(null, last, store.context);

    expect(destroy).toHaveBeenCalled();
    expect(openCompletionModal).toHaveBeenCalled();
  });
});
