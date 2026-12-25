/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { defineComponent, h } from "vue";
import { flushPromises, mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import { getNodePoolWizardSteps } from "@/models/node-pool.model";
import {
  clearNodePoolStepsComplete,
  completedNodePoolSteps,
  markNodePoolStepComplete,
} from "./use-node-pool-wizard-navigation.composable";
import { useNodePoolStepGuard, type INodePoolStepGuardHandlers } from "./use-node-pool-step-guard.composable";

function mountGuard(overrides: Partial<INodePoolStepGuardHandlers> = {}) {
  const handlers: INodePoolStepGuardHandlers = {
    isDirty: vi.fn(() => true),
    validate: vi.fn(() => true),
    save: vi.fn(async () => true),
    discard: vi.fn(),
    ...overrides,
  };
  let guard: ReturnType<typeof useNodePoolStepGuard> | undefined;
  const wrapper = mount(
    defineComponent({
      setup() {
        guard = useNodePoolStepGuard("scheduling", handlers);
        return () => h("div");
      },
    }),
  );
  if (!guard) throw new Error("The guard was not created.");
  return { guard, handlers, wrapper };
}

describe("node pool step guard", () => {
  it.each([
    { name: "a clean step moves without asking", dirty: false, decision: undefined, opened: 1 },
    { name: "Discard reverts the step and moves", dirty: true, decision: "discard", opened: 1 },
    { name: "Save stores the step and moves", dirty: true, decision: "save", opened: 1 },
    { name: "closing the dialog stays on the step", dirty: true, decision: "cancel", opened: 0 },
  ] as const)("$name", async ({ dirty, decision, opened }) => {
    const { guard, handlers, wrapper } = mountGuard({ isDirty: () => dirty });
    const open = vi.fn();
    const request = guard.requestStep(open);
    await flushPromises();
    expect(guard.dialogOpen.value).toBe(dirty);
    if (decision === "save") await guard.saveChanges();
    if (decision === "discard") await guard.discardChanges();
    if (decision === "cancel") guard.cancelChanges();
    await request;
    expect(open).toHaveBeenCalledTimes(opened);
    expect(handlers.save).toHaveBeenCalledTimes(decision === "save" ? 1 : 0);
    expect(handlers.discard).toHaveBeenCalledTimes(decision === "discard" ? 1 : 0);
    expect(guard.dialogOpen.value).toBe(false);
    wrapper.unmount();
  });

  it.each([
    { name: "an invalid step blocks Save without saving", validate: () => false, save: async () => true },
    { name: "a failed save stays on the step", validate: () => true, save: async () => false },
  ])("$name", async ({ validate, save }) => {
    const { guard, wrapper } = mountGuard({ validate, save });
    const open = vi.fn();
    const request = guard.requestStep(open);
    await flushPromises();
    await guard.saveChanges();
    await request;
    expect(open).not.toHaveBeenCalled();
    expect(guard.dialogOpen.value).toBe(false);
    wrapper.unmount();
  });
});

describe("node pool wizard checkmarks", () => {
  it("marks only the steps saved in this visit, per pool, until the wizard is left", () => {
    markNodePoolStepComplete("one", "scheduling");
    markNodePoolStepComplete("one", "scheduling");
    expect(completedNodePoolSteps("one")).toEqual(["scheduling"]);
    expect(completedNodePoolSteps("two")).toEqual([]);
    expect(getNodePoolWizardSteps(false, completedNodePoolSteps("one")).map((step) => step.done)).toEqual([
      false,
      true,
      false,
    ]);
    clearNodePoolStepsComplete("one");
    expect(completedNodePoolSteps("one")).toEqual([]);
  });
});
