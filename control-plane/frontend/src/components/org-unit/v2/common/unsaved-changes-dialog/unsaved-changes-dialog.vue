<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <runai-base-dialog
    :model-value="modelValue"
    custom-class="unsaved-changes-dialog"
    :is-modal-persistent="true"
    @close="handleClose"
  >
    <template #header>Save Changes</template>

    <template #body>
      <div class="text-b-subtitle2">You have unsaved changes. Do you want to save them?</div>
    </template>

    <template #footer>
      <q-btn
        flat
        color="primary"
        label="Discard"
        aid="unsaved-changes-discard"
        :disable="saving"
        @click="handleDiscard"
      />
      <q-btn color="primary" label="Save changes" aid="unsaved-changes-save" :loading="saving" @click="handleSave" />
    </template>
  </runai-base-dialog>
</template>

<script setup lang="ts">
import { RunaiBaseDialog } from "@/components/common/runai-base-dialog";

export interface Props {
  modelValue: boolean;
  saving?: boolean;
}

const props = withDefaults(defineProps<Props>(), { saving: false });

const emit = defineEmits<{
  (e: "update:model-value", value: boolean): void;
  (e: "save"): void;
  (e: "discard"): void;
}>();

const handleClose = (): void => {
  if (props.saving) return;
  emit("update:model-value", false);
};

const handleSave = (): void => {
  emit("save");
};

const handleDiscard = (): void => {
  if (props.saving) return;
  emit("discard");
};
</script>

<style lang="scss">
// Teleported with the dialog, so these can't be scoped.
.runai-base-dialog .dialog-content-container.unsaved-changes-dialog {
  width: 500px;
  border-radius: 5px;

  .runai-base-dialog-header {
    height: 64px;
    padding: 0 var(--space-m);

    h6 {
      font-size: 20px;
      line-height: 28px;

      b {
        font-weight: 500;
      }
    }
  }

  .runai-base-dialog-close-btn {
    width: 32px;
    min-width: 32px;
    height: 32px;
    min-height: 32px;

    .q-icon {
      font-size: 20px !important;
    }
  }

  .runai-base-dialog-body {
    padding: var(--space-xl) var(--space-m);
  }

  .runai-base-dialog-footer {
    padding: var(--space-m);

    .q-btn {
      min-height: 38px;
      padding: 0 10px;
    }

    .q-btn + .q-btn {
      margin-left: var(--space-m);
      padding-inline: 10px;
    }
  }
}
</style>
