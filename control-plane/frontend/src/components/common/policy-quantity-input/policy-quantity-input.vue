<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <runai-tooltip-wrapper
    :display-tooltip="disableInput"
    :tooltip-text="disabledTooltipText"
    anchor="bottom middle"
    self="bottom middle"
  >
    <!-- QInput schedules a timer even for zero. Omit the delay for synchronous updates. -->
    <q-input
      :debounce="debounce || undefined"
      type="number"
      class="policy-quantity-input"
      :aid="aid"
      :min="min"
      :max="max"
      :step="step"
      :class="elementClasses"
      :style="inlineStyle"
      :model-value="modelValue"
      :disable="disableInput && !validateWhenDisabled"
      :readonly="disableInput && validateWhenDisabled"
      :stack-label="stackLabel"
      :placeholder="placeholder"
      :label="label"
      :input-class="inputClass"
      :rules="rulesWithPolicy"
      :ref="customRef"
      :bg-color="bgColor"
      :outlined="outlined"
      no-error-icon
      @update:model-value="updateValue"
    />
    <q-tooltip class="explanatory-tooltip" v-if="showExplanatoryTooltip" max-width="300px">{{ tooltip }}</q-tooltip>
  </runai-tooltip-wrapper>
</template>

<script lang="ts">
import { defineComponent, type PropType } from "vue";
import type { QuantityRules } from "@/swagger-models/policy-service-client";
import { RunaiTooltipWrapper } from "@/components/common/runai-tooltip-wrapper";
import type { QInput, ValidationRule } from "quasar";
import { isMaxEqualOrHigherThenMin, isValueLowerOrEqualToMax } from "@/common/form.validators";
import { errorMessages } from "@/common/error-message.constant";
import { isNullOrUndefined } from "@/utils/common.util";
import type { EMemoryUnitValue } from "@/models/global.model";
import { resourceUtil } from "@/utils/resource.util";

export default defineComponent({
  name: "policy-quantity-input",
  components: {
    RunaiTooltipWrapper,
  },
  props: {
    modelValue: {
      type: [Number, null, undefined] as PropType<number | null | undefined>,
      required: true,
    },
    unitSize: {
      type: String as PropType<EMemoryUnitValue>,
      required: true,
    },
    policyRules: {
      type: [Object, null] as PropType<QuantityRules | null>,
      required: false,
    },
    label: {
      type: String as PropType<string>,
      required: false,
    },
    tooltip: {
      type: String as PropType<string>,
      required: false,
    },
    // Read-only fields stay registered with QForm when another control can invalidate them.
    validateWhenDisabled: {
      type: Boolean,
      default: false,
    },
    disable: {
      type: Boolean as PropType<boolean>,
      required: false,
    },
    placeholder: {
      type: String as PropType<string>,
      required: false,
    },
    stackLabel: {
      type: Boolean as PropType<boolean>,
      required: false,
      default: false,
    },
    maxValue: {
      type: Number as PropType<number>,
      required: false,
    },
    minValue: {
      type: Number as PropType<number>,
      required: false,
    },
    step: {
      type: Number as PropType<number>,
      required: false,
    },
    debounce: {
      type: Number as PropType<number>,
      required: false,
      default: 300,
    },
    inputClass: {
      type: String as PropType<string>,
      required: false,
    },
    inlineStyle: {
      type: Object as PropType<Record<string, string>>,
      required: false,
    },
    elementClasses: {
      type: String as PropType<string>,
      required: false,
    },
    dense: {
      type: Boolean as PropType<boolean>,
      required: false,
      default: false,
    },
    hint: {
      type: String as PropType<string>,
      required: false,
    },
    rules: {
      type: Array as PropType<ValidationRule[]>,
      required: false,
    },
    aid: {
      type: String as PropType<string>,
      required: false,
    },
    customRef: {
      type: String as PropType<string>,
      required: false,
      default: "policyQuantityInputRef",
    },
    outlined: {
      type: Boolean as PropType<boolean>,
      required: false,
    },
    bgColor: {
      type: String as PropType<string>,
      required: false,
    },
  },
  computed: {
    disableInput(): boolean {
      if (this.policyRules?.canEdit === false) return true;
      return !!this.disable;
    },
    disabledTooltipText(): string {
      if (this.policyRules?.canEdit === false) {
        return errorMessages.CANT_BE_MODIFIED_POLICY;
      }
      return "";
    },
    max(): number | undefined {
      if (!this.policyRules?.max) return this.maxValue;
      try {
        const maxInBytes = resourceUtil.parseK8sResourceSizeToBytes(this.policyRules?.max || "");
        const maxInUnitSize = resourceUtil.convertBytesToK8sResourceSizeUnit(maxInBytes, this.unitSize);
        return Math.min(maxInUnitSize, this.maxValue ?? Infinity);
      } catch (e) {
        console.error(e);
        return this.maxValue;
      }
    },
    min(): number | undefined {
      if (!this.policyRules?.min) return this.minValue;
      try {
        const minInBytes = resourceUtil.parseK8sResourceSizeToBytes(this.policyRules?.min || "");
        const minInUnitSize = resourceUtil.convertBytesToK8sResourceSizeUnit(minInBytes, this.unitSize);
        return minInUnitSize;
      } catch (e) {
        console.error(e);
        return this.minValue;
      }
    },
    rulesWithPolicy(): ValidationRule[] {
      const rules = [...(this.rules ?? [])];
      this.policyRules?.required && rules.push(this.requiredRule);
      this.max && rules.push(this.maxRule);
      !isNullOrUndefined(this.min) && rules.push(this.minRule);

      return rules;
    },
    showExplanatoryTooltip(): boolean {
      if (this.policyRules?.canEdit === false) return false;
      return !!this.tooltip;
    },
  },
  methods: {
    validate() {
      (this.$refs[this.customRef] as QInput)?.validate();
    },
    requiredRule(val: number): boolean | string {
      return !isNullOrUndefined(val) || errorMessages.REQUIRED_FIELD;
    },
    maxRule(val: number): boolean | string {
      const max = this.max || Infinity;
      return isValueLowerOrEqualToMax(val, max) || errorMessages.ENTER_A_VALUE_BELOW_MAX.replace("${max}", `${max}`);
    },
    minRule(val: number): boolean | string {
      const min = this.min || 0;
      return isMaxEqualOrHigherThenMin(val, min) || errorMessages.ENTER_A_VALUE_ABOVE_MIN.replace("${min}", `${min}`);
    },
    updateValue(val: string | number | null): void {
      this.$emit("update:model-value", val);
    },
  },
  watch: {
    unitSize: { handler: "validate", flush: "post" },
    maxValue: { handler: "validate", flush: "post" },
  },
});
</script>
