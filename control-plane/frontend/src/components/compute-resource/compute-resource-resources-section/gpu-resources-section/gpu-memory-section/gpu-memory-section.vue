<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <runai-section class="gpu-memory-section" title="Set the memory fractions for each device">
    <section class="row q-gutter-x-md" @beforeinput="onDecimalInput">
      <runai-select
        class="col-3"
        aid="gpu-type-select"
        label="GPU memory"
        :model-value="selectedRequestType"
        :options="requestTypeOptions"
        :policy-rules="requestTypeRules"
        :policy-defaults="policyDefaults?.gpuRequestType"
        :disable="requestTypeDisabled"
        unclearable
        @update:model-value="updateGpuRequestType"
      />

      <template v-if="modelValue.gpuRequestType === 'portion'">
        <policy-number-input
          class="col-3"
          aid="gpu-request-input"
          :lang="numberInputLanguage"
          label="Request"
          :min-value="0"
          input-step="any"
          :max-value="99"
          :rules="[isValidPortionRequest]"
          :model-value="gpuPortionRequest"
          :policy-defaults="policyDefaults?.gpuPortionRequest"
          :policy-rules="gpuPortionRules"
          :disable="sectionDisabled"
          @update:model-value="updateGpuPortionRequest"
        />

        <policy-number-input
          v-if="supportGpuLimit"
          class="col-3"
          aid="gpu-limit-input"
          :lang="numberInputLanguage"
          stack-label
          label="Limit"
          :model-value="gpuPortionLimit"
          :min-value="0"
          input-step="any"
          :max-value="100"
          :disable="sectionDisabled"
          @update:model-value="updateGpuPortionLimit"
          reactive-rules
          :rules="[isValidPortionLimit]"
          :policy-rules="gpuPortionLimitRules"
        />
      </template>

      <template v-else-if="modelValue.gpuRequestType === 'memory'">
        <!-- WebKit can replay several request and limit edits in a single undo or redo. -->
        <policy-quantity-input
          aid="gpu-request-input"
          :lang="numberInputLanguage"
          label="Request"
          class="col-3"
          :model-value="gpuMemoryRequest"
          :unit-size="gpuMemoryRequestUnit"
          :min-value="0"
          :max-value="gpuMemoryRequestMax"
          validate-when-disabled
          :step="gpuMemoryStep"
          :debounce="0"
          :rules="[isValidMemoryRequest]"
          @update:model-value="updateGpuMemoryRequest"
          :disable="sectionDisabled"
          :policy-rules="policyRules?.gpuMemoryRequest"
        />

        <policy-quantity-input
          v-if="supportGpuLimit"
          aid="gpu-limit-input"
          :lang="numberInputLanguage"
          label="Limit"
          stack-label
          class="col-3"
          :model-value="gpuMemoryLimit"
          :unit-size="gpuMemoryRequestUnit"
          :min-value="0"
          :max-value="gpuMemoryMaxValue"
          :step="gpuMemoryStep"
          :debounce="0"
          @update:model-value="updateGpuMemoryLimit"
          :disable="sectionDisabled"
          :rules="[isValidMemoryLimit]"
          reactive-rules
          :policy-rules="policyRules?.gpuMemoryLimit"
        />
      </template>
    </section>
  </runai-section>
</template>

<script lang="ts">
import { defineComponent, type PropType } from "vue";
// Components
import { RunaiSection } from "@/components/common/runai-section";
import { RunaiSelect } from "@/components/common/runai-select";
import { PolicyNumberInput } from "@/components/common/policy-number-input";
import { PolicyQuantityInput } from "@/components/common/policy-quantity-input";
// Models
import { gpuRequestTypeOptions, type IGpuRequestModel } from "@/models/compute-resource.model";
import type {
  SupersetDefaultsAllOfCompute,
  SupersetRulesAllOfCompute,
  GpuRequestOptionsOptionsInner,
} from "@/swagger-models/workloads-client";
import type { IGenericSelectPolicyRules } from "@/models/policy.model";
import { EMemoryUnitValue, type ISelectOption } from "@/models/global.model";
import { GpuRequestType } from "@/swagger-models/assets-service-client";
import { resourceUtil } from "@/utils/resource.util";
import type { NumberRules } from "@/swagger-models/policy-service-client";
import { errorMessagesUtils } from "@/common/error-message.constant";

const MB_STEP = 1;
const GB_STEP = 0.01;
const GPU_PORTION_FACTOR = 100;
const PortionRequestMax = 99;

// Convert units without turning 50.1% into 50% or 0.29 into 28.999999999999996%.
function portionToPercent(portion: number): number {
  return Number((portion * GPU_PORTION_FACTOR).toPrecision(15));
}

function percentToPortion(percent: string): number {
  return Number((Number(percent) / GPU_PORTION_FACTOR).toPrecision(15));
}

function memoryInUnit(quantity: string | null | undefined, unit: EMemoryUnitValue): number | null {
  if (!quantity) return null;
  try {
    const bytes = Number(quantity);
    return resourceUtil.convertBytesToK8sResourceSizeUnit(
      Number.isFinite(bytes) ? bytes : resourceUtil.parseK8sResourceSizeToBytes(quantity),
      unit,
    );
  } catch {
    return null;
  }
}

export enum EEmitNames {
  UpdateModelValue = "update:model-value",
}

export default defineComponent({
  name: "gpu-memory-section",
  components: {
    RunaiSection,
    RunaiSelect,
    PolicyNumberInput,
    PolicyQuantityInput,
  },
  emits: {
    "update:model-value": (_: IGpuRequestModel) => {
      return true;
    },
  },
  props: {
    gpuMemoryCapacityBytes: {
      type: Number,
      required: false,
    },
    modelValue: {
      type: Object as PropType<IGpuRequestModel>,
      required: true,
    },
    sectionDisabled: {
      type: Boolean as PropType<boolean>,
      required: false,
      default: false,
    },
    policyRules: {
      type: [Object, null] as PropType<SupersetRulesAllOfCompute | null>,
      required: false,
    },
    policyDefaults: {
      type: [Object, null] as PropType<SupersetDefaultsAllOfCompute | null>,
      required: false,
    },
    supportGpuLimit: {
      type: Boolean as PropType<boolean>,
      default: false,
    },
  },
  computed: {
    numberInputLanguage(): string | undefined {
      // Firefox parses noncancelable composition events using the number field's language.
      const language = navigator.language;
      try {
        return new Intl.NumberFormat(language).format(1.1) === "1,1" ? language : undefined;
      } catch {
        // Headless Firefox can return an invalid language tag. Keep native parsing in that case.
        return undefined;
      }
    },
    selectedRequestType(): string {
      if (this.modelValue.gpuRequestType === GpuRequestType.Memory) {
        return this.gpuMemoryRequestUnit;
      }
      return this.modelValue.gpuRequestType || GpuRequestType.Portion;
    },
    lockedLimit(): number | null {
      if (!this.supportGpuLimit) return null;
      if (this.modelValue.gpuRequestType === GpuRequestType.Memory) {
        return this.policyRules?.gpuMemoryLimit?.canEdit === false ? this.gpuMemoryLimit : null;
      }
      return this.policyRules?.gpuPortionLimit?.canEdit === false ? this.gpuPortionLimit : null;
    },
    requestTypeDisabled(): boolean {
      if (this.sectionDisabled || this.policyRules?.gpuRequestType?.canEdit === false) return true;
      // Changing units replaces both values. Even equivalent quantities can violate a policy lock.
      if (this.lockedLimit !== null) return true;
      if (this.modelValue.gpuRequestType === GpuRequestType.Memory) {
        return this.policyRules?.gpuMemoryRequest?.canEdit === false && this.modelValue.gpuMemoryRequest != null;
      }
      return this.policyRules?.gpuPortionRequest?.canEdit === false && this.modelValue.gpuPortionRequest != null;
    },
    requestTypeOptions(): ISelectOption[] {
      return gpuRequestTypeOptions;
    },
    requestTypeRules(): IGenericSelectPolicyRules | undefined {
      const options = this.policyRules?.gpuRequestType?.options?.reduce(
        (acc: IGenericSelectPolicyRules["options"], o: GpuRequestOptionsOptionsInner) => {
          if (o.value === GpuRequestType.Memory) {
            acc = [
              ...(acc || []),
              { displayed: o.displayed, value: EMemoryUnitValue.MB },
              { displayed: o.displayed, value: EMemoryUnitValue.GB },
            ];
          } else acc && acc.push(o);
          return acc;
        },
        [],
      );
      return this.policyRules?.gpuRequestType
        ? { ...this.policyRules?.gpuRequestType, options, isClosedList: true }
        : undefined;
    },
    gpuPortionRules(): NumberRules | undefined {
      if (!this.policyRules?.gpuPortionRequest) return undefined;
      return this.convertGpuPortionRules(this.policyRules.gpuPortionRequest);
    },
    gpuPortionLimitRules(): NumberRules | undefined {
      if (!this.policyRules?.gpuPortionLimit) return undefined;
      return this.convertGpuPortionRules(this.policyRules.gpuPortionLimit);
    },
    gpuPortionRequest(): number {
      if (!this.modelValue.gpuPortionRequest) return 0;
      return portionToPercent(this.modelValue.gpuPortionRequest);
    },
    gpuPortionLimit(): number | null {
      if (!this.modelValue.gpuPortionLimit) return null;
      return portionToPercent(this.modelValue.gpuPortionLimit);
    },
    gpuMemoryRequest(): number | null {
      return memoryInUnit(this.modelValue.gpuMemoryRequest, this.gpuMemoryRequestUnit);
    },
    gpuMemoryLimit(): number | null {
      return memoryInUnit(this.modelValue.gpuMemoryLimit, this.gpuMemoryRequestUnit);
    },
    gpuMemoryRequestUnit(): EMemoryUnitValue {
      const request = this.modelValue.gpuMemoryRequest;
      return !request || request.endsWith(EMemoryUnitValue.GB) ? EMemoryUnitValue.GB : EMemoryUnitValue.MB;
    },
    gpuMemoryMaxValue(): number {
      return this.selectedRequestType === EMemoryUnitValue.MB ? 1000000 : 1000;
    },
    gpuMemoryRequestMax(): number {
      if (!this.gpuMemoryCapacityBytes) return this.gpuMemoryMaxValue;
      return resourceUtil.convertBytesToK8sResourceSizeUnit(this.gpuMemoryCapacityBytes, this.gpuMemoryRequestUnit);
    },
    suggestedRequestMax(): number {
      if (!this.gpuMemoryCapacityBytes) return this.gpuMemoryMaxValue;
      // Count whole steps in bytes so a value exactly on a decimal boundary stays valid.
      const unit = this.gpuMemoryRequestUnit;
      const stepBytes = resourceUtil.parseK8sResourceSizeToBytes(`${this.gpuMemoryStep}${unit}`);
      const maxBytes = Math.floor(this.gpuMemoryCapacityBytes / stepBytes) * stepBytes;
      return resourceUtil.convertBytesToK8sResourceSizeUnit(maxBytes, unit);
    },
    gpuMemoryStep(): number {
      return this.gpuMemoryRequestUnit === EMemoryUnitValue.MB ? MB_STEP : GB_STEP;
    },
  },
  methods: {
    onDecimalInput(event: InputEvent) {
      const { data, target } = event;
      if (!data?.includes(",") || event.isComposing || !event.cancelable || event.defaultPrevented) return;
      if (!(target instanceof HTMLInputElement) || target.type !== "number" || target.disabled || target.readOnly)
        return;
      if (!/^\d*,\d*$/.test(data) || !this.numberInputLanguage) return;

      // Some browsers silently turn 2,5 into 25. Native number fields have no selection API.
      // Insert at the caret with undo support and leave native editing alone if unsupported.
      const doc = target.ownerDocument;
      if (doc.activeElement === target && doc.execCommand?.("insertText", false, data.replace(",", "."))) {
        event.preventDefault();
      }
    },
    updateGpuRequestType(requestType: ISelectOption): void {
      if (this.requestTypeDisabled) return;
      const fieldsDefaults = {
        gpuDevicesRequest: this.modelValue.gpuDevicesRequest,
        gpuPortionRequest: undefined,
        gpuPortionLimit: undefined,
        gpuMemoryLimit: undefined,
        gpuMemoryRequest: undefined,
      };

      const updatedResources: IGpuRequestModel = {
        ...fieldsDefaults,
      };

      if (requestType.value === EMemoryUnitValue.MB) {
        updatedResources.gpuRequestType = GpuRequestType.Memory;
        updatedResources.gpuMemoryRequest = "500M";
        if (this.supportGpuLimit) {
          updatedResources.gpuMemoryLimit = "500M";
        }
      } else if (requestType.value === EMemoryUnitValue.GB) {
        updatedResources.gpuRequestType = GpuRequestType.Memory;
        updatedResources.gpuMemoryRequest = "1G";
        if (this.supportGpuLimit) {
          updatedResources.gpuMemoryLimit = "1G";
        }
      } else if (requestType.value === GpuRequestType.Portion) {
        updatedResources.gpuRequestType = GpuRequestType.Portion;
        updatedResources.gpuPortionRequest = this.policyDefaults?.gpuPortionRequest || 0.5;
        if (this.supportGpuLimit) {
          updatedResources.gpuPortionLimit = this.policyDefaults?.gpuPortionLimit || 0.5;
        }
      }

      this.$emit("update:model-value", updatedResources);
    },
    // Portion
    updateGpuPortionRequest(gpuPortionRequest: string): void {
      const request: number = percentToPortion(gpuPortionRequest);
      const portionLimit = this.modelValue.gpuPortionLimit;
      if (this.lockedLimit === null && portionLimit && request > portionLimit) {
        this.$emit("update:model-value", {
          ...this.modelValue,
          gpuPortionRequest: request,
          gpuPortionLimit: this.supportGpuLimit ? request : undefined,
        });
      } else {
        this.$emit("update:model-value", {
          ...this.modelValue,
          gpuPortionRequest: request,
        });
      }
    },
    updateGpuPortionLimit(gpuPortionLimit: string): void {
      const limit: number | null = gpuPortionLimit === "" ? null : percentToPortion(gpuPortionLimit);
      this.$emit("update:model-value", {
        ...this.modelValue,
        gpuPortionLimit: limit,
      });
    },
    // Memory
    updateGpuMemoryRequest(gpuMemoryRequest: string): void {
      let request: string;
      if (this.gpuMemoryRequestUnit === EMemoryUnitValue.GB) {
        request = (+gpuMemoryRequest).toFixed(2);
      } else {
        request = (+gpuMemoryRequest).toFixed(0);
      }
      request += this.selectedRequestType;

      if (this.lockedLimit === null && this.gpuMemoryLimit !== null && parseFloat(request) > this.gpuMemoryLimit) {
        this.$emit("update:model-value", {
          ...this.modelValue,
          gpuMemoryRequest: request,
          gpuMemoryLimit: this.supportGpuLimit ? request : undefined,
        });
      } else {
        this.$emit("update:model-value", {
          ...this.modelValue,
          gpuMemoryRequest: request,
        });
      }
    },
    updateGpuMemoryLimit(gpuMemoryLimit: string): void {
      let limit: string | null = null;
      if (this.gpuMemoryRequestUnit === EMemoryUnitValue.GB) {
        limit = (+gpuMemoryLimit).toFixed(2);
      } else {
        limit = (+gpuMemoryLimit).toFixed(0);
      }

      if (gpuMemoryLimit === "") {
        limit = null;
      } else {
        limit += this.selectedRequestType;
      }

      this.$emit("update:model-value", {
        ...this.modelValue,
        gpuMemoryLimit: limit,
      });
    },
    convertGpuPortionRules(portionRules: NumberRules): NumberRules | undefined {
      if (!portionRules) return undefined;
      const { min, max, step } = portionRules;
      return {
        ...portionRules,
        min: min == null ? undefined : portionToPercent(min),
        max: max == null ? undefined : portionToPercent(max),
        step: step == null ? undefined : portionToPercent(step),
      };
    },
    // Rules
    isWithinLockedLimit(value: number): boolean | string {
      return (
        this.lockedLimit === null ||
        value <= this.lockedLimit ||
        errorMessagesUtils.VALUE_OVER_UP_TO(0, this.lockedLimit)
      );
    },
    isValidMemoryRequest(value: number): boolean | string {
      if (value <= 0 || value > this.gpuMemoryRequestMax) {
        return errorMessagesUtils.VALUE_OVER_UP_TO(0, this.suggestedRequestMax);
      }
      return this.isWithinLockedLimit(value);
    },
    isValidPortionRequest(value: number): boolean | string {
      if (value <= 0 || value >= 100) {
        return errorMessagesUtils.VALUE_OVER_UP_TO(0, PortionRequestMax);
      }
      return this.isWithinLockedLimit(value);
    },
    isValidPortionLimit(value: number | null): boolean | string {
      if (value === null) {
        return true;
      }
      if (value < this.gpuPortionRequest || value > 100) {
        return errorMessagesUtils.LIMIT_FROM_REQUEST_TO_MAX(100);
      }
      return true;
    },
    isValidMemoryLimit(value: number): boolean | string {
      if (this.gpuMemoryRequest === null || this.gpuMemoryRequest === undefined || value === null) {
        return true;
      }

      if (value < this.gpuMemoryRequest || value > this.gpuMemoryMaxValue) {
        return errorMessagesUtils.LIMIT_FROM_REQUEST_TO_MAX(this.gpuMemoryMaxValue);
      }
      return true;
    },
  },
});
</script>
