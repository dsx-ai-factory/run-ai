<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <quota-input
    v-bind="$attrs"
    :model-value="modelValue"
    :unit="unit"
    :unit-options="unitOptions"
    :state="state"
    :message="message"
    label="CPU memory"
    placeholder="Unlimited"
    min="0"
    :rules="rules"
    treat-minus-one-as-unlimited
    @update:model-value="$emit('update:model-value', $event)"
    @update:unit="changeUnit"
  />
</template>

<script setup lang="ts">
import { computed } from "vue";
import { QuotaInput } from "@/components/org-unit/v2/common/quota-input";
import type { UnitOption } from "@/components/org-unit/v2/common/quota-input/quota-input.vue";
import { CPU_MEMORY_UNIT_OPTIONS, EQuotaInputState, ECpuMemoryUnit } from "@/models/org-unit.model";
import type { Units } from "@/swagger-models/org-unit-service-client";
import { orgUnitUtil } from "@/utils/org-unit.util";

export interface Props {
  modelValue: number | null;
  unit?: string;
  state?: EQuotaInputState;
  message?: string;
}

const props = withDefaults(defineProps<Props>(), {
  unit: ECpuMemoryUnit.MB,
  state: EQuotaInputState.Default,
  message: "",
});

const emit = defineEmits<{
  (e: "update:model-value", value: number | null): void;
  (e: "update:unit", value: Units): void;
}>();

const unitOptions: UnitOption[] = CPU_MEMORY_UNIT_OPTIONS;

function changeUnit(unit: Units): void {
  const value = props.modelValue;
  if (value != null && value >= 0) {
    const converted = orgUnitUtil.convertMemoryValue(value, props.unit as Units, unit);
    if (converted != null) emit("update:model-value", Math.round(converted * 100) / 100);
  }
  emit("update:unit", unit);
}

const rules = computed(() => {
  const rule = () => {
    if (props.state === EQuotaInputState.Error) {
      return ""; // Return an empty string to indicate an error
    }
    return true;
  };
  return [rule];
});
</script>
