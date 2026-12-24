/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { TourStep } from "@/components/common/guided-tour-popup/guided-tour.types";
import { useGuidedTourStore } from "@/stores/guided-tour.store";

export interface IProjectV3TourOptions {
  /** The priority list is hidden when the cluster has a single node pool. */
  hasMultipleNodePools: boolean;
  hasCpuQuota: boolean;
}

export const PROJECT_V3_TOUR_SELECTORS = {
  primaryButton: "[aid='wizard-primary-btn']",
  nodePools: "[aid='node-pools-priority-list'] .priority-list-item:first-child",
  gpuSimulation: ".projects-step [aid='simulate-demand']",
};

const completeTour = (): void => {
  const store = useGuidedTourStore();
  store.destroy();
  store.openCompletionModal();
};

const popoverStep = (element: string, description: string, align: "start" | "center" | "end" = "center"): TourStep => ({
  element,
  disableActiveInteraction: true,
  beforeShowStep: { waitForElement: element },
  popover: { description, side: "top", align, offset: [0, 10], showProgress: true },
});

export const getProjectV3GuidedTourSteps = (options: IProjectV3TourOptions): TourStep[] => {
  const steps: TourStep[] = [
    {
      element: PROJECT_V3_TOUR_SELECTORS.primaryButton,
      hideOverlay: true,
      disableActiveInteraction: false,
      beforeShowStep: { waitForElement: PROJECT_V3_TOUR_SELECTORS.primaryButton },
      popover: {
        description:
          "Continue to configure custom resources, scheduling and access rules, or close to proceed with system defaults.",
        // Above the button it would cover the empty form's only field; the menu flips above once the form fills the page.
        side: "bottom",
        align: "center",
        offset: [0, 10],
        showProgress: true,
        showButtons: ["close"],
      },
    },
  ];

  if (options.hasMultipleNodePools) {
    const nodePools = popoverStep(
      PROJECT_V3_TOUR_SELECTORS.nodePools,
      "Arrange node pools in the order workloads should use them. Set the project's GPU allocation in each node pool. The table changes depending on the pool's scheduling mode.",
      "start",
    );
    steps.push({ ...nodePools, popover: { ...nodePools.popover, side: "right", offset: [10, 0] } });
  }

  steps.push(
    popoverStep(
      PROJECT_V3_TOUR_SELECTORS.gpuSimulation,
      "Enable to preview GPU split under real-time demand. The allocation varies depending on the pool's scheduling mode.",
    ),
  );
  const closingStep = popoverStep(
    PROJECT_V3_TOUR_SELECTORS.primaryButton,
    options.hasCpuQuota
      ? "Next you'll be able to configure CPU allocation, scheduling and access rules, or close the form."
      : "Next you'll be able to configure scheduling and access rules, or close the form.",
  );
  steps.push({ ...closingStep, popover: { ...closingStep.popover, doneBtnText: "Done", onNextClick: completeTour } });
  return steps;
};
