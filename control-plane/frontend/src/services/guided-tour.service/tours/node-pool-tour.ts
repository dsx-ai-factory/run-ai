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

const MODE_SELECT_DESCRIPTION =
  "Select a mode to set how GPU capacity, including unused capacity, is split between departments and their projects.";
const ACTIVE_MODE_DESCRIPTIONS: Record<string, string> = {
  "mode-proportional":
    "Proportional splits GPU capacity, including unused capacity, between departments and their projects by weight.",
  "mode-ranked":
    "Ranked gives GPU capacity to higher-ranked departments and projects first, then to lower-ranked ones in rank order.",
  "mode-guaranteed": "Guaranteed quota reserves GPU capacity for each department and redistributes unused capacity.",
};

// With one usable mode there is nothing to select, so the step describes and points at the mode the pool will use.
// Centered on the whole group, the arrow would point at a disabled mode.
const findOnlySchedulingMode = (container: string): Element | undefined => {
  const modes = Array.from(document.querySelectorAll(`${container} [role='radio']`));
  const selectable = modes.filter((mode) => mode.getAttribute("aria-disabled") !== "true");
  if (selectable.length > 1) return undefined;
  return modes.find((mode) => mode.getAttribute("aria-checked") === "true") ?? selectable[0];
};

const SIMULATION_DESCRIPTION =
  "Enable to preview GPU split under real-time demand. The allocation varies depending on the selected mode.";
const SIMULATION_UNAVAILABLE_DESCRIPTION =
  "Simulate workload demand becomes available once this node pool has GPU capacity and departments to split it between. Then enable it to preview the GPU split under real-time demand.";

const isToggleDisabled = (selector: string): boolean => {
  const toggle = document.querySelector(selector);
  return !!toggle && (toggle.getAttribute("aria-disabled") === "true" || toggle.classList.contains("disabled"));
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
        setup: (step) => {
          const onlyMode = findOnlySchedulingMode(NODE_POOL_TOUR_SELECTORS.schedulingMode);
          const onlyModeDescription = ACTIVE_MODE_DESCRIPTIONS[onlyMode?.getAttribute("aid") ?? ""];
          step.element = onlyMode && onlyModeDescription ? onlyMode : NODE_POOL_TOUR_SELECTORS.schedulingMode;
          if (step.popover) step.popover.description = onlyModeDescription ?? MODE_SELECT_DESCRIPTION;
        },
      },
      popover: {
        description: MODE_SELECT_DESCRIPTION,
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
          // A new pool often has no GPUs yet, which keeps the switch disabled; asking to enable it would mislead.
          setup: (step) => {
            if (!step.popover) return;
            step.popover.description = isToggleDisabled(NODE_POOL_TOUR_SELECTORS.simulation)
              ? SIMULATION_UNAVAILABLE_DESCRIPTION
              : SIMULATION_DESCRIPTION;
          },
        },
        popover: {
          description: SIMULATION_DESCRIPTION,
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
