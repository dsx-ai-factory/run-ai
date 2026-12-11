/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { TourStep } from "@/components/common/guided-tour-popup/guided-tour.types";
import { useGuidedTourStore } from "@/stores/guided-tour.store";

export interface INodePoolTourOptions {
  /** Without it the scheduling step has no Advanced settings button and its simulation toggle is disabled. */
  canViewDepartments: boolean;
}

export const NODE_POOL_TOUR_SELECTORS = {
  createAndContinue: "[aid='create-node-pool-continue']",
  schedulingMode: "[aid='scheduling-mode-options']",
  advancedSettings: "[aid='advanced-settings']",
  simulation: "[aid='simulate-demand']",
  // A user who can't edit departments gets "Continue" in place of "Save & continue".
  continue: "[aid='scheduling-save-continue'], [aid='scheduling-continue']",
};

export const getNodePoolGuidedTourSteps = (options: INodePoolTourOptions): TourStep[] => {
  const steps: TourStep[] = [
    {
      element: NODE_POOL_TOUR_SELECTORS.createAndContinue,
      hideOverlay: true,
      disableActiveInteraction: false,
      beforeShowStep: {
        waitForElement: NODE_POOL_TOUR_SELECTORS.createAndContinue,
      },
      popover: {
        description:
          "Name your node pool and set its label key and value. Then either create the node pool, and close to use the system defaults, or continue to configure how GPU capacity is split between departments and how resources are placed in the cluster.",
        side: "top",
        align: "center",
        offset: [0, 10],
        showProgress: true,
        showButtons: ["close"],
      },
    },
    {
      element: NODE_POOL_TOUR_SELECTORS.schedulingMode,
      disableActiveInteraction: true,
      beforeShowStep: {
        waitForElement: NODE_POOL_TOUR_SELECTORS.schedulingMode,
      },
      popover: {
        description:
          "Select a mode to set how GPU capacity, including unused capacity, is split between departments and their projects.",
        side: "top",
        align: "center",
        offset: [0, 10],
        showProgress: true,
      },
    },
  ];

  if (options.canViewDepartments) {
    steps.push(
      {
        element: NODE_POOL_TOUR_SELECTORS.advancedSettings,
        disableActiveInteraction: true,
        beforeShowStep: {
          waitForElement: NODE_POOL_TOUR_SELECTORS.advancedSettings,
        },
        popover: {
          description: "Refine scheduling preferences. The available settings depend on the selected mode.",
          side: "top",
          align: "end",
          offset: [0, 10],
          showProgress: true,
        },
      },
      {
        element: NODE_POOL_TOUR_SELECTORS.simulation,
        disableActiveInteraction: true,
        beforeShowStep: {
          waitForElement: NODE_POOL_TOUR_SELECTORS.simulation,
        },
        popover: {
          description:
            "Enable to preview GPU split under real-time demand. The allocation varies depending on the selected mode.",
          side: "top",
          align: "center",
          offset: [0, 10],
          showProgress: true,
        },
      },
    );
  }

  steps.push({
    element: NODE_POOL_TOUR_SELECTORS.continue,
    disableActiveInteraction: true,
    beforeShowStep: {
      waitForElement: NODE_POOL_TOUR_SELECTORS.continue,
    },
    popover: {
      description: "Continue to configure topology and placement, or close the form.",
      side: "top",
      align: "center",
      offset: [0, 25],
      showProgress: true,
      doneBtnText: "Done",
      onNextClick: () => {
        const store = useGuidedTourStore();
        store.destroy();
        store.openCompletionModal();
      },
    },
  });

  return steps;
};
