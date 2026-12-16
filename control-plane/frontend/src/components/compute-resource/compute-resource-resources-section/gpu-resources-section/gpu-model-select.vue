<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <div class="gpu-model-field b-mb-m">
    <span class="gpu-model-field-sizer" aria-hidden="true" :data-labels="sizingLabels" />
    <runai-select
      class="gpu-model-select"
      aid="gpu-model-select"
      label="GPU type"
      stack-label
      unclearable
      emit-value
      selected-ellipsis
      :model-value="modelValue || 'any'"
      :options="options"
      :disable="disabled || rules?.canEdit === false"
      :loading="loading"
      :policy-rules="rules ? { ...rules, isClosedList: true } : undefined"
      @update:model-value="update"
    />
  </div>
  <div v-if="failed" role="status" class="text-b-body1">
    {{ ErrorAlert.failedLoadingMessage("GPU types") }}.
    <runai-btn aid="retry-gpu-types" flat dense no-caps label="Retry" @click="emit('retry')" />
  </div>
</template>

<script setup lang="ts">
import { computed } from "vue";
import { RunaiBtn } from "@/components/common/runai-btn";
import { RunaiSelect } from "@/components/common/runai-select";
import type { StringRules } from "@/swagger-models/workloads-client";
import { ErrorAlert } from "@/utils/error-alert.util";

const props = defineProps<{
  modelValue?: string | null;
  gpuTypes: string[];
  rules?: StringRules | null;
  disabled?: boolean;
  loading: boolean;
  failed: boolean;
}>();
const emit = defineEmits<{
  "update:modelValue": [value: string | undefined];
  retry: [];
}>();

const options = computed(() => {
  const types = props.gpuTypes.map((value) => ({ label: value, value, disable: false }));
  // Keep a saved model visible if its pool has been removed or inventory is still loading.
  const saved = props.modelValue;
  if (saved && saved !== "any" && !props.gpuTypes.includes(saved)) {
    types.push({ label: saved, value: saved, disable: true });
  }
  return [{ label: "Any", value: "any" }, ...types];
});

const sizingLabels = computed(() => {
  const labels = options.value.map(({ label }) => label);
  const inventory = new Set(options.value.map(({ value }) => value));
  for (const option of props.rules?.options || []) {
    if (option.displayed && inventory.has(option.value)) labels.push(option.displayed);
  }
  return labels.join("\n");
});

function update(value: string) {
  if (value === (props.modelValue || "any")) return;
  // The asset API reserves the literal "any". An absent type clears the restriction.
  emit("update:modelValue", value === "any" ? undefined : value);
}
</script>

<style scoped lang="scss">
.gpu-model-field {
  display: grid;
  inline-size: max-content;
  min-inline-size: min(var(--gpu-model-min-width, 120px), 100%);
  max-inline-size: min(360px, 100%);
  grid-template-columns: minmax(0, 1fr);
  > * {
    grid-area: 1 / 1;
  }
}
.gpu-model-field-sizer {
  visibility: hidden;
  height: 0;
  white-space: pre;
  overflow: hidden;
  // Quasar reserves 12px before the dropdown icon.
  padding-inline-end: calc(var(--icon-size-small) + 12px);
  &::before {
    content: attr(data-labels);
  }
}
.gpu-model-select {
  &.q-field--with-bottom {
    padding-bottom: calc(#{$field-with-bottom-padding-bottom} - 2px);
  }
  :deep(.q-field__control) {
    height: 58px;
  }
  :deep(.q-field__native) {
    padding-bottom: map-get($space-sm, y);
  }
  :deep(.selected-text) {
    line-height: $body-line-height;
    letter-spacing: normal;
  }
  :deep(.q-field__append) {
    padding-top: var(--space-l);
  }
  :deep(.q-select__dropdown-icon) {
    font-size: var(--icon-size-small);
  }
  &.q-field--float :deep(.q-field__label) {
    @include text-b-body1-metrics;
    top: var(--space-xs);
    transform: none;
    letter-spacing: normal;
  }
}
</style>
