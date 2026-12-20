<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->
<template>
  <section class="gpu-sharing-mode">
    <runai-radio-options
      title="Set how workloads share the GPU"
      aid="gpu-sharing-mode"
      horizontal
      tooltip-width="300px"
      :options="options"
      :model-value="configuredMode ?? GpuComputeMode.TimeSlicing"
      :disable="disabled || locked || !supported"
      :disable-tooltip="locked ? errorMessages.CANT_BE_MODIFIED_POLICY : undefined"
      :policy-rules="rules || undefined"
      @update:model-value="emit('update', $event)"
    />
    <div v-if="!supported && !locked" class="text-b-body1 text-b-sub" role="note">
      Changing compute mode in this form requires cluster version {{ MIN_CLUSTER_VERSION_FOR_GPU_COMPUTE_MODE }} or
      later.
    </div>
  </section>
</template>
<script setup lang="ts">
import { computed, watch } from "vue";
import { errorMessages } from "@/common/error-message.constant";
import { MIN_CLUSTER_VERSION_FOR_GPU_COMPUTE_MODE } from "@/common/version.constant";
import type { ISelectOption } from "@/models/global.model";
import { RunaiRadioOptions } from "@/components/common/runai-radio-options";
import { GpuComputeMode, type GpuComputeModeRules } from "@/swagger-models/workloads-client";

const props = defineProps<{
  modelValue?: GpuComputeMode | null;
  defaultMode?: GpuComputeMode | null;
  rules?: GpuComputeModeRules | null;
  disabled: boolean;
  supported: boolean;
}>();
const emit = defineEmits<{ update: [value: GpuComputeMode] }>();
const options: ISelectOption[] = [
  {
    label: "Time-slicing",
    value: GpuComputeMode.TimeSlicing,
    toolTip:
      "Workloads take turns using the GPU. Strong isolation, but switching between workloads adds overhead and latency.",
    toolTipProps: { anchor: "bottom right", self: "top right", offset: [0, 5], popupClass: "gpu-sharing-help" },
  },
  {
    label: "SM sharing",
    value: GpuComputeMode.SmSharing,
    toolTip:
      "Workloads run on the GPU’s streaming multiprocessors (SMs) at the same time. Lower latency, but weaker isolation.",
    toolTipProps: { anchor: "bottom left", self: "top left", offset: [0, 5], popupClass: "gpu-sharing-help" },
  },
];
const enforcedMode = computed(() => {
  if (props.rules?.options?.length === 1) return props.rules.options[0].value;
  return props.rules?.canEdit === false ? props.defaultMode : undefined;
});
const locked = computed(() => props.rules?.canEdit === false || !!enforcedMode.value);
const configuredMode = computed(() => enforcedMode.value ?? props.modelValue ?? props.defaultMode);
watch(
  [configuredMode, () => props.modelValue, () => props.supported],
  ([mode, savedMode, supported]) => {
    // Leave an untouched built-in default implicit for older clusters and templates.
    if (supported && mode && mode !== savedMode) {
      emit("update", mode);
    }
  },
  { immediate: true },
);
</script>
<style scoped lang="scss">
:global(.q-tooltip.gpu-sharing-help) {
  @include text-b-body1-metrics;
  padding: var(--space-s);
  color: var(--b-text-main);
  background-color: var(--bg-primary-default);
  box-shadow: var(--shadow-s);
  border-radius: var(--b-border-radius-radius-xs);
}

.gpu-sharing-mode {
  :deep(.runai-section-title) {
    margin-bottom: var(--space-m);
  }
  :deep(.horizontal-options) {
    margin-left: 0;
    > div {
      margin-left: 0;
    }
  }
  :deep(.ellipsis-label) {
    line-height: $body-line-height;
  }
  :deep(.q-radio + .q-btn) {
    margin-left: var(--space-xs);
    min-width: var(--button-size-small);
    min-height: var(--button-size-small);
  }
}
</style>
