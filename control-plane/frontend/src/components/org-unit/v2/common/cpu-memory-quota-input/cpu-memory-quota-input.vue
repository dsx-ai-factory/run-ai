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
import { Units } from "@/swagger-models/org-unit-service-client";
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

interface IConversionOrigin {
  value: number;
  unit: Units;
  convertedValue: number;
  convertedUnit: Units;
}

// Converting from the value the user typed, not from the last rounded conversion, keeps MB -> GB -> MB lossless.
let origin: IConversionOrigin | null = null;

function changeUnit(unit: Units): void {
  const value = props.modelValue;
  if (value != null && value >= 0) {
    const isOriginCurrent = origin?.convertedValue === value && origin.convertedUnit === props.unit;
    const source = isOriginCurrent && origin ? origin : { value, unit: props.unit as Units };
    const converted =
      unit === source.unit ? source.value : orgUnitUtil.convertMemoryValue(source.value, source.unit, unit);
    if (converted != null) {
      // Rounding could turn a fractional GB (4 MB is 0.004 GB) into a whole one and hide it from the whole-GB validation.
      const keepsExact = unit === source.unit || (unit === Units.Gb && !Number.isInteger(converted));
      const rounded = keepsExact ? converted : Math.round(converted * 100) / 100;
      origin = { value: source.value, unit: source.unit, convertedValue: rounded, convertedUnit: unit };
      emit("update:model-value", rounded);
    }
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
