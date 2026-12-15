/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { onScopeDispose, ref } from "vue";
import { errorMessages } from "@/common/error-message.constant";
import type { NodePoolWizardStepName } from "@/models/node-pool.model";
import { provideUnsavedChangesGuard } from "@/composables/org-unit/use-unsaved-changes-guard.composable";

export interface INodePoolStepGuardHandlers {
  isDirty: () => boolean;
  validate: () => boolean | Promise<boolean>;
  save: () => Promise<boolean>;
  discard: () => void | Promise<void>;
}

export function useNodePoolStepGuard(step: NodePoolWizardStepName, handlers: INodePoolStepGuardHandlers) {
  const guard = provideUnsavedChangesGuard();
  const savingChanges = ref(false);

  onScopeDispose(
    guard.registerStepGuard(step, {
      isDirty: handlers.isDirty,
      save: async () => {
        if (!(await handlers.save())) throw new Error(errorMessages.NODE_POOL_SAVE_FAILED);
      },
      discard: handlers.discard,
    }),
  );

  async function requestStep(open: () => void | Promise<void>): Promise<void> {
    try {
      await guard.requestAction({
        stepName: step,
        onProceed: async () => {
          if (await handlers.validate()) await open();
        },
      });
    } catch {
      /* A failed save keeps the user on the current step. */
    }
  }

  async function saveChanges(): Promise<void> {
    if (savingChanges.value) return;
    savingChanges.value = true;
    try {
      if (!(await handlers.validate())) {
        guard.cancelPending();
        return;
      }
      await guard.confirmAction("save");
    } finally {
      savingChanges.value = false;
    }
  }

  function cancelChanges(): void {
    if (!savingChanges.value) guard.cancelPending();
  }

  return {
    dialogOpen: guard.dialog.isOpen,
    requestStep,
    saveChanges,
    discardChanges: () => guard.confirmAction("discard"),
    cancelChanges,
  };
}
