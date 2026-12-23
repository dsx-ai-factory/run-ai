/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { flushPromises, mount } from "@vue/test-utils";
import { computed, ref } from "vue";
import { describe, expect, it, onTestFinished, vi } from "vitest";
import { useWizardLayout } from "@/composables/use-wizard-layout.composable";
import { EStepNames } from "@/models/org-unit-forms.model";
import { useOrgUnitFormSteps } from "./use-org-unit-form-steps.composable";

function allocationStep() {
  return ref({ isDirty: false, savesInFooter: true, save: vi.fn().mockResolvedValue(undefined), discard: vi.fn() });
}

function setup() {
  const wizard = useWizardLayout(
    [EStepNames.GpuQuota, EStepNames.CPUQuota, EStepNames.Projects].map((name) => ({ name, title: name, done: false })),
  );
  const gpu = allocationStep();
  const cpu = ref({ ...allocationStep().value, showInvalid: vi.fn() });
  const projects = allocationStep();
  const dirtyOrder = ref(true);
  const nodePools = {
    selectedNodePool: ref("first"),
    isNodePoolOrderDirty: computed(() => dirtyOrder.value),
    saveNodePoolOrder: vi.fn().mockResolvedValue(undefined),
    discardNodePoolOrder: vi.fn(),
  };
  const validate = vi.fn().mockResolvedValue(true);
  let steps!: ReturnType<typeof useOrgUnitFormSteps>;
  const wrapper = mount({
    setup() {
      steps = useOrgUnitFormSteps({
        wizard,
        nodePools,
        gpuAllocationRef: gpu,
        cpuAllocationRef: cpu,
        projectsStepRef: projects,
        isNew: () => false,
        readOnly: () => false,
        validate,
        onClose: vi.fn(),
      });
      return () => null;
    },
  });
  onTestFinished(() => wrapper.unmount());
  return { steps, wizard, gpu, cpu, projects, dirtyOrder, nodePools, validate };
}

describe("useOrgUnitFormSteps", () => {
  it("switches pools with only a pending order but asks before leaving the GPU step", async () => {
    const { steps, wizard, nodePools, gpu } = setup();
    steps.guardedSelectedNodePool.value = "second";
    expect(nodePools.selectedNodePool.value).toBe("second");
    const next = steps.handleNext();
    await flushPromises();
    expect(steps.unsavedDialogModel.value).toBe(true);
    await steps.unsavedGuard.confirmAction("discard");
    await next;
    expect(gpu.value.discard).toHaveBeenCalledOnce();
    expect(nodePools.discardNodePoolOrder).toHaveBeenCalledOnce();
    expect(wizard.activeStep.value).toBe(EStepNames.CPUQuota);
  });

  it("does not repeat an order save completed by the GPU card", async () => {
    const { steps, gpu, dirtyOrder, nodePools } = setup();
    gpu.value.save.mockImplementationOnce(async () => {
      dirtyOrder.value = false;
    });
    const proceed = vi.fn();
    await steps.saveStepFromFooter("continue", proceed);
    expect(nodePools.saveNodePoolOrder).not.toHaveBeenCalled();
    expect(proceed).toHaveBeenCalledOnce();
  });

  it("keeps the user on the step when saving the order fails", async () => {
    const { steps, nodePools } = setup();
    nodePools.saveNodePoolOrder.mockRejectedValueOnce(new Error("save failed"));
    const proceed = vi.fn();
    await steps.saveStepFromFooter("close", proceed);
    expect(proceed).not.toHaveBeenCalled();
    expect(steps.submittingAction.value).toBeNull();
  });

  it("cancels a pool switch when the current CPU allocation is invalid", async () => {
    const { steps, wizard, cpu, validate, nodePools } = setup();
    wizard.goToStep(EStepNames.CPUQuota);
    cpu.value.isDirty = true;
    validate.mockResolvedValueOnce(false);
    steps.guardedSelectedNodePool.value = "second";
    await flushPromises();
    await steps.handleSaveUnsavedChanges();
    expect(cpu.value.showInvalid).toHaveBeenCalledOnce();
    expect(cpu.value.save).not.toHaveBeenCalled();
    expect(nodePools.selectedNodePool.value).toBe("first");
    expect(steps.unsavedDialogModel.value).toBe(false);
  });

  it("saves the department's Projects step independently of pool order", async () => {
    const { steps, wizard, projects, nodePools } = setup();
    wizard.goToStep(EStepNames.Projects);
    expect(steps.footerSavesStep.value).toBe(true);
    await steps.saveStepFromFooter("continue", vi.fn());
    expect(projects.value.save).toHaveBeenCalledOnce();
    expect(nodePools.saveNodePoolOrder).not.toHaveBeenCalled();
  });
});
