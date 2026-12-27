/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useGuidedTourStore } from "@/stores/guided-tour.store";
import { EStepNames } from "@/models/org-unit-forms.model";
import {
  DEPARTMENT_V3_TOUR_SELECTORS as S,
  EDepartmentTourVariant,
  getDepartmentV3GuidedTourSteps,
  type IDepartmentV3TourOptions,
} from "./department-v3-tour";

const CREATION: IDepartmentV3TourOptions = {
  variant: EDepartmentTourVariant.Creation,
  hasMultipleNodePools: true,
  hasProjectsStep: true,
  hasCpuQuota: false,
};

describe("V3 department guided tour", () => {
  beforeEach(() => setActivePinia(createPinia()));

  it("walks through creation, node pools, GPU simulation, projects, projects simulation and continue", () => {
    const steps = getDepartmentV3GuidedTourSteps(CREATION);

    expect(steps.map((step) => step.element)).toEqual([
      S.primaryButton,
      S.nodePools,
      S.gpuSimulation,
      S.projectsTable,
      S.projectsSimulation,
      S.primaryButton,
    ]);
    expect(steps.every((step) => step.beforeShowStep?.waitForElement === step.element)).toBe(true);
  });

  it("leaves out the node pools list when the cluster has a single node pool", () => {
    const steps = getDepartmentV3GuidedTourSteps({ ...CREATION, hasMultipleNodePools: false });

    expect(steps.map((step) => step.element)).not.toContain(S.nodePools);
    expect(steps).toHaveLength(5);
  });

  it("ends on the GPU simulation when the form has no Projects step", () => {
    const steps = getDepartmentV3GuidedTourSteps({ ...CREATION, hasProjectsStep: false });

    expect(steps.map((step) => step.element)).toEqual([S.primaryButton, S.nodePools, S.gpuSimulation]);
    expect(steps[2].popover?.doneBtnText).toBe("Done");
  });

  it("names CPU allocation in the last step only when a node pool has CPU quota", () => {
    const withoutCpu = getDepartmentV3GuidedTourSteps(CREATION).at(-1);
    const withCpu = getDepartmentV3GuidedTourSteps({ ...CREATION, hasCpuQuota: true }).at(-1);

    expect(withoutCpu?.popover?.description).toBe(
      "Continue to configure projects, scheduling and access rules, or close the form.",
    );
    expect(withCpu?.popover?.description).toBe(
      "Continue to configure CPU allocation, projects, scheduling and access rules, or close the form.",
    );
  });

  it("shows department administrators only the Projects step", () => {
    const steps = getDepartmentV3GuidedTourSteps({ ...CREATION, variant: EDepartmentTourVariant.Projects });

    expect(steps.map((step) => step.element)).toEqual([S.projectsTable, S.projectsSimulation]);
    expect(steps[1].popover?.doneBtnText).toBe("Done");
  });

  it("keeps the form usable in the first step, which only the creation itself advances", () => {
    const [first] = getDepartmentV3GuidedTourSteps(CREATION);

    expect(first.hideOverlay).toBe(true);
    expect(first.disableActiveInteraction).toBe(false);
    expect(first.popover?.showButtons).toEqual(["close"]);
    expect(first.nextOn).toBeUndefined();
  });

  it("opens the Projects step before showing the projects table", () => {
    const store = useGuidedTourStore();
    const navigate = vi.spyOn(store, "navigateDepartmentWizardStep");
    const moveNext = vi.spyOn(store, "moveNext").mockImplementation(() => undefined);
    const gpuSimulation = getDepartmentV3GuidedTourSteps(CREATION)[2];

    gpuSimulation.popover?.onNextClick?.(null, gpuSimulation, store.context);

    expect(navigate).toHaveBeenCalledWith(EStepNames.Projects);
    expect(moveNext).toHaveBeenCalled();
  });

  it("moves past the first step once the department is created, and only from the first step", () => {
    const store = useGuidedTourStore();
    const moveNext = vi.spyOn(store, "moveNext").mockImplementation(() => undefined);

    store.continueDepartmentTourAfterCreate();
    expect(moveNext).not.toHaveBeenCalled();

    store.isDepartmentTourActive = true;
    store.tourState.activeIndex = 0;
    store.continueDepartmentTourAfterCreate();
    expect(moveNext).toHaveBeenCalledTimes(1);

    store.tourState.activeIndex = 1;
    store.continueDepartmentTourAfterCreate();
    expect(moveNext).toHaveBeenCalledTimes(1);
  });

  it("resolves the steps after creation from the pools loaded since the tour started", () => {
    const store = useGuidedTourStore();
    vi.spyOn(store, "initialize").mockImplementation(() => undefined);
    vi.spyOn(store, "drive").mockResolvedValue(undefined);
    vi.spyOn(store, "moveNext").mockImplementation(() => undefined);
    let options: IDepartmentV3TourOptions = { ...CREATION, hasMultipleNodePools: true, hasCpuQuota: false };
    store.openDepartmentV3GuidedTour(
      () => options,
      () => undefined,
    );
    store.tourState.activeIndex = 0;

    options = { ...options, hasMultipleNodePools: false, hasCpuQuota: true };
    store.continueDepartmentTourAfterCreate();

    expect(store.steps.map((step) => step.element)).not.toContain(S.nodePools);
    expect(store.steps.at(-1)?.popover?.description).toBe(
      "Continue to configure CPU allocation, projects, scheduling and access rules, or close the form.",
    );
    expect(store.moveNext).toHaveBeenCalledOnce();
  });

  it("ends with the completion dialog", () => {
    const store = useGuidedTourStore();
    const destroy = vi.spyOn(store, "destroy");
    const last = getDepartmentV3GuidedTourSteps(CREATION).at(-1);

    last?.popover?.onNextClick?.(null, last, store.context);

    expect(destroy).toHaveBeenCalled();
    expect(store.showCompletionModal).toBe(true);
  });
});
