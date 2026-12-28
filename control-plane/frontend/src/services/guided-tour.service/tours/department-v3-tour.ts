/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { TourStep } from "@/components/common/guided-tour-popup/guided-tour.types";
import { useGuidedTourStore } from "@/stores/guided-tour.store";
import { EStepNames } from "@/models/org-unit-forms.model";

export enum EDepartmentTourVariant {
  Creation = "creation",
  // A department administrator can't create departments, so only the Projects step is theirs to learn.
  Projects = "projects",
}

export interface IDepartmentV3TourOptions {
  variant: EDepartmentTourVariant;
  /** The priority list is hidden when the cluster has a single node pool. */
  hasMultipleNodePools: boolean;
  /** The Projects step is left out of the form without project read permission. */
  hasProjectsStep: boolean;
  hasCpuQuota: boolean;
}

export const DEPARTMENT_V3_TOUR_SELECTORS = {
  primaryButton: "[aid='wizard-primary-btn']",
  nodePools: "[aid='node-pools-priority-list'] .priority-list-item:first-child",
  gpuSimulation: ".gpu-allocation-step [aid='simulate-demand']",
  projectsTable: ".projects-step .department-section",
  projectsSimulation: ".projects-step [aid='simulate-demand']",
};

const SIMULATION_DESCRIPTION =
  "Enable to preview GPU split under real-time demand. The allocation varies depending on the pool's scheduling mode.";

const completeTour = (): void => {
  const store = useGuidedTourStore();
  store.destroy();
  store.openCompletionModal();
};

const withDone = (step: TourStep): TourStep => ({
  ...step,
  popover: { ...step.popover, doneBtnText: "Done", onNextClick: completeTour },
});

const popoverStep = (element: string, description: string, align: "start" | "center" | "end" = "center"): TourStep => ({
  element,
  disableActiveInteraction: true,
  beforeShowStep: { waitForElement: element },
  popover: { description, side: "top", align, offset: [0, 10], showProgress: true },
});

const projectsSteps = (): TourStep[] => [
  popoverStep(
    DEPARTMENT_V3_TOUR_SELECTORS.projectsTable,
    "Allocate resources to each project, per node pool. The table changes depending on the pool's scheduling mode.",
    "end",
  ),
  popoverStep(DEPARTMENT_V3_TOUR_SELECTORS.projectsSimulation, SIMULATION_DESCRIPTION),
];

export const getDepartmentV3GuidedTourSteps = (options: IDepartmentV3TourOptions): TourStep[] => {
  if (options.variant === EDepartmentTourVariant.Projects) {
    const steps = projectsSteps();
    return [...steps.slice(0, -1), withDone(steps[steps.length - 1])];
  }

  const steps: TourStep[] = [
    {
      element: DEPARTMENT_V3_TOUR_SELECTORS.primaryButton,
      hideOverlay: true,
      disableActiveInteraction: false,
      beforeShowStep: { waitForElement: DEPARTMENT_V3_TOUR_SELECTORS.primaryButton },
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
      DEPARTMENT_V3_TOUR_SELECTORS.nodePools,
      "Arrange node pools in the order workloads should use them. Set the department's GPU allocation in each node pool. The table changes depending on the pool's scheduling mode.",
      "start",
    );
    steps.push({ ...nodePools, popover: { ...nodePools.popover, side: "right", offset: [10, 0] } });
  }

  const gpuSimulation = popoverStep(DEPARTMENT_V3_TOUR_SELECTORS.gpuSimulation, SIMULATION_DESCRIPTION);
  if (!options.hasProjectsStep) return [...steps, withDone(gpuSimulation)];

  steps.push(
    {
      ...gpuSimulation,
      popover: {
        ...gpuSimulation.popover,
        onNextClick: () => {
          const store = useGuidedTourStore();
          store.navigateDepartmentWizardStep(EStepNames.Projects);
          store.moveNext();
        },
      },
    },
    ...projectsSteps(),
    withDone(
      popoverStep(
        DEPARTMENT_V3_TOUR_SELECTORS.primaryButton,
        options.hasCpuQuota
          ? "Continue to configure CPU allocation, projects, scheduling and access rules, or close the form."
          : "Continue to configure projects, scheduling and access rules, or close the form.",
      ),
    ),
  );
  return steps;
};
