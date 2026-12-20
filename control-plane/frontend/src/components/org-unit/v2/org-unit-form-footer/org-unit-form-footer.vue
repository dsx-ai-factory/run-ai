<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <q-card-section class="org-unit-form-footer row justify-end q-gutter-x-md q-px-none">
    <template v-if="readOnly && continueInReadOnly && !isLastStep">
      <q-btn flat aid="wizard-close-btn" color="primary" label="Close" @click="emit('close')" />
      <q-btn aid="wizard-primary-btn" color="primary" label="Continue" @click="emit('next')" />
    </template>
    <template v-else-if="readOnly">
      <q-btn aid="wizard-close-btn" color="primary" label="Close" @click="emit('close')" />
    </template>

    <!-- Edit mode: show normal buttons -->
    <template v-else>
      <q-btn
        v-if="showSecondaryButton"
        flat
        color="primary"
        :label="secondaryLabel"
        :loading="submittingAction === 'close'"
        :disable="disabled"
        aid="wizard-secondary-btn"
        @click="handleSecondaryClick"
      />

      <q-btn
        color="primary"
        :label="primaryLabel"
        :loading="submittingAction === 'continue'"
        :disable="disabled"
        aid="wizard-primary-btn"
        @click="handlePrimaryClick"
      />
    </template>
  </q-card-section>
</template>

<script setup lang="ts">
import { computed } from "vue";

export type SubmittingAction = "close" | "continue" | null;

// --- Props ---
export interface Props {
  entityType: string;
  isNewEntity: boolean;
  isFirstStep: boolean;
  isLastStep: boolean;
  submittingAction?: SubmittingAction;
  readOnly?: boolean;
  continueInReadOnly?: boolean;
  omitEntityWhenSaving?: boolean;
  disabled?: boolean;
}

const props = withDefaults(defineProps<Props>(), {
  submittingAction: null,
  readOnly: false,
  continueInReadOnly: false,
  omitEntityWhenSaving: false,
  disabled: false,
});

// --- Emits ---
const emit = defineEmits<{
  (e: "close"): void;
  (e: "next"): void;
  (e: "submit-and-close"): void;
  (e: "submit-and-continue"): void;
}>();

const showSecondaryButton = computed(() => {
  return props.isFirstStep || !props.isLastStep;
});

const firstStepAction = computed(() => {
  if (props.isNewEntity) return `Create ${props.entityType}`;
  return props.omitEntityWhenSaving ? "Save" : `Save ${props.entityType}`;
});

const secondaryLabel = computed(() => (props.isFirstStep ? `${firstStepAction.value} & Close` : "Close"));

const primaryLabel = computed(() => {
  if (props.isFirstStep) {
    return `${firstStepAction.value} & Continue`;
  }

  if (!props.isLastStep) {
    return "Continue";
  }

  return "Close";
});

const handleSecondaryClick = () => {
  if (props.isFirstStep) {
    emit("submit-and-close");
  } else {
    emit("close");
  }
};

const handlePrimaryClick = () => {
  if (props.isFirstStep) {
    emit("submit-and-continue");
  } else if (!props.isLastStep) {
    emit("next");
  } else {
    emit("submit-and-close");
  }
};
</script>

<style scoped lang="scss">
.org-unit-form-footer .q-btn {
  min-height: 38px;
  padding: 0 10px;
}
</style>
