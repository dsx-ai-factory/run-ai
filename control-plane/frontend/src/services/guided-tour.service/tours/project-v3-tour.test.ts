/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { mount } from "@vue/test-utils";
import { Quasar } from "quasar";
import NodePoolsPriorityList from "@/components/org-unit/v2/common/node-pools-priority-list/node-pools-priority-list.vue";
import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it } from "vitest";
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
    expect(steps[2].beforeShowStep?.waitForElement).toBe(S.gpuSimulation);
    expect(steps[1].popover).toMatchObject({ side: "right", align: "start", offset: [10, 0] });
  });

  it("anchors the pool hint to the first rendered priority item", () => {
    const wrapper = mount(NodePoolsPriorityList, {
      props: { nodePools: ["first", "second"], modelValue: "second" },
      global: { plugins: [Quasar] },
    });
    expect(wrapper.get(S.nodePools).attributes("aid")).toBe("node-pools-priority-list-item-first");
    wrapper.unmount();
  });

  it("leaves out the node pools list when the cluster has a single node pool", () => {
    const steps = getProjectV3GuidedTourSteps({ ...CREATION, hasMultipleNodePools: false });

    expect(steps.some((step) => step.element === S.nodePools)).toBe(false);
    expect(steps[1].element).toBe(S.gpuSimulation);
  });

  it("names CPU allocation in the last step only when a node pool has CPU quota", () => {
    const withoutCpu = getProjectV3GuidedTourSteps(CREATION).at(-1);
    const withCpu = getProjectV3GuidedTourSteps({ ...CREATION, hasCpuQuota: true }).at(-1);

    expect(withoutCpu?.popover?.description).not.toContain("CPU allocation");
    expect(withCpu?.popover?.description).toContain("CPU allocation");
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
    store.isProjectTourActive = true;
    const last = getProjectV3GuidedTourSteps(CREATION).at(-1);
    if (!last) throw new Error("Expected a final project tour step");
    last.popover?.onNextClick?.(document.createElement("button"), last, store.context);

    expect(store.isProjectTourActive).toBe(false);
    expect(store.showCompletionModal).toBe(true);
  });
});
