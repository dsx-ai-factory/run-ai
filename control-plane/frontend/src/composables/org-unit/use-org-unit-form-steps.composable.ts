/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { computed, ref, type Ref } from "vue";
import type { SubmittingAction } from "@/components/org-unit/v2/org-unit-form-footer/org-unit-form-footer.vue";
import type { IUseWizardLayoutReturn } from "@/composables/use-wizard-layout.composable";
import { EStepNames } from "@/models/org-unit-forms.model";
import type { IRunaiWizardLayoutStep } from "@/models/runai-wizard-layout.model";
import type { useOrgUnitNodePools } from "./use-org-unit-node-pools.composable";
import { provideUnsavedChangesGuard } from "./use-unsaved-changes-guard.composable";

interface IAllocationStep {
  isDirty: boolean;
  savesInFooter: boolean;
  save: () => Promise<void>;
  discard: () => void;
}

interface IOrgUnitFormStepsOptions {
  wizard: IUseWizardLayoutReturn;
  nodePools: Pick<
    ReturnType<typeof useOrgUnitNodePools>,
    "selectedNodePool" | "isNodePoolOrderDirty" | "saveNodePoolOrder" | "discardNodePoolOrder"
  >;
  gpuAllocationRef: Ref<IAllocationStep | undefined>;
  cpuAllocationRef: Ref<(IAllocationStep & { showInvalid: () => void }) | undefined>;
  projectsStepRef?: Ref<IAllocationStep | undefined>;
  isNew: () => boolean;
  readOnly: () => boolean;
  validate: () => Promise<boolean>;
  onClose: () => void;
}

export function useOrgUnitFormSteps(options: IOrgUnitFormStepsOptions) {
  const { wizard, nodePools, gpuAllocationRef, cpuAllocationRef, projectsStepRef, validate } = options;
  const { selectedNodePool, isNodePoolOrderDirty, saveNodePoolOrder, discardNodePoolOrder } = nodePools;
  const unsavedGuard = provideUnsavedChangesGuard();
  const submittingAction = ref<SubmittingAction>(null);
  const stepName = computed(() => wizard.currentStep.value?.name);

  // Only the GPU step can reorder pools. The card may already have saved the order with its edits.
  function registerAllocation(name: EStepNames, step: Ref<IAllocationStep | undefined>) {
    const canReorder = name === EStepNames.GpuQuota;
    const hasPendingOrder = () => canReorder && !options.isNew() && isNodePoolOrderDirty.value;
    async function save() {
      await step.value?.save();
      if (hasPendingOrder()) await saveNodePoolOrder();
    }
    unsavedGuard.registerStepGuard(name, {
      isDirty: () => !!step.value?.isDirty || hasPendingOrder(),
      save,
      discard: () => {
        step.value?.discard();
        if (canReorder) discardNodePoolOrder();
      },
    });
    return { name, step, save };
  }

  const allocations = [
    registerAllocation(EStepNames.GpuQuota, gpuAllocationRef),
    registerAllocation(EStepNames.CPUQuota, cpuAllocationRef),
  ];
  if (projectsStepRef) allocations.push(registerAllocation(EStepNames.Projects, projectsStepRef));

  const allocation = computed(() => allocations.find(({ name }) => name === stepName.value));
  const isNodePoolStep = computed(() => !!allocation.value);
  const isReorderStep = computed(() => stepName.value === EStepNames.GpuQuota);
  const footerSavesStep = computed(() => !!allocation.value?.step.value?.savesInFooter);

  async function saveStepFromFooter(action: SubmittingAction, then: () => void | Promise<void>) {
    if (!allocation.value) return;
    submittingAction.value = action;
    try {
      await allocation.value.save();
      await then();
    } catch {
      // The step shows why the save failed.
    } finally {
      submittingAction.value = null;
    }
  }

  const isSavingUnsavedChanges = ref(false);
  const unsavedDialogModel = computed({
    get: () => unsavedGuard.dialog.isOpen.value,
    set: (value: boolean) => {
      if (!value && !isSavingUnsavedChanges.value) unsavedGuard.cancelPending();
    },
  });

  async function runGuardedAction(action: () => Promise<void> | void): Promise<boolean> {
    if (!stepName.value) {
      await action();
      return true;
    }
    try {
      return await unsavedGuard.requestAction({ stepName: stepName.value, onProceed: action });
    } catch {
      return false;
    }
  }

  const guardedSelectedNodePool = computed({
    get: () => selectedNodePool.value,
    set: (name: string) => {
      if (name === selectedNodePool.value) return;
      // Switching pools preserves the order, so only the GPU table edits need a prompt here.
      if (isReorderStep.value && !gpuAllocationRef.value?.isDirty) {
        selectedNodePool.value = name;
        return;
      }
      runGuardedAction(() => {
        selectedNodePool.value = name;
      });
    },
  });

  async function handleSaveUnsavedChanges() {
    if (isSavingUnsavedChanges.value) return;
    isSavingUnsavedChanges.value = true;
    try {
      if (!(await validate())) {
        if (stepName.value === EStepNames.CPUQuota) cpuAllocationRef.value?.showInvalid();
        unsavedGuard.cancelPending();
        return;
      }
      await unsavedGuard.confirmAction("save");
    } finally {
      isSavingUnsavedChanges.value = false;
    }
  }

  // Allocation edits have already been saved or discarded by the guard. Revalidating the saved values
  // against rules that changed since the save could trap the user on this step.
  const validateBeforeLeaving = async () => isNodePoolStep.value || (await validate());

  function completeStepAndContinue() {
    wizard.markStepComplete(wizard.activeStep.value);
    wizard.nextStep();
  }

  async function onStepClick(payload: { step: IRunaiWizardLayoutStep; name: string }) {
    await runGuardedAction(async () => {
      if (await validateBeforeLeaving()) wizard.handleStepClick(payload);
    });
  }

  async function handleNext() {
    if (options.readOnly()) return completeStepAndContinue();
    await runGuardedAction(async () => {
      if (await validateBeforeLeaving()) completeStepAndContinue();
    });
  }

  async function handleClose() {
    await runGuardedAction(options.onClose);
  }

  return {
    isNodePoolStep,
    isReorderStep,
    guardedSelectedNodePool,
    footerSavesStep,
    submittingAction,
    saveStepFromFooter,
    unsavedGuard,
    unsavedDialogModel,
    isSavingUnsavedChanges,
    handleSaveUnsavedChanges,
    runGuardedAction,
    onStepClick,
    handleNext,
    handleClose,
    completeStepAndContinue,
  };
}
