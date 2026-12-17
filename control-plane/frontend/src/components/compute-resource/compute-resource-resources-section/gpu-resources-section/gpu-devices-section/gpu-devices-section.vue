<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <section class="gpu-devices-section row items-center">
    <policy-number-input
      ref="devices"
      aid="gpu-devices-input"
      class="col-3 gpu-devices-input"
      label="GPU devices"
      :min-value="0"
      :model-value="modelValue.gpuDevicesRequest"
      @update:model-value="updateGpuDevicesRequest"
      :policy-rules="policyRules?.gpuDevicesRequest"
      :rules="[isValidDeviceCount]"
      reactive-rules
      :disable="sectionDisabled"
      is-integer
    />
    <runai-toggle
      :model-value="isFractioning"
      @update:model-value="updateIsFractioning"
      label="GPU fractioning"
      :left-label="false"
      :disable="isFractioningDisabled"
      :tooltip="fractioningDisabledTooltip"
      aid="gpu-fraction-toggle"
    />
    <runai-tooltip
      class="q-ml-sm"
      tooltip-text="Enable GPU fractioning to allocate a portion of the GPU memory to each device"
    />
  </section>
</template>

<script lang="ts">
import { defineComponent, type PropType } from "vue";
// Components
import { PolicyNumberInput } from "@/components/common/policy-number-input";
import { RunaiTooltip } from "@/components/common/runai-tooltip";
import { RunaiToggle } from "@/components/common/runai-toggle";
// Models
import type { IGpuRequestModel } from "@/models/compute-resource.model";
import type { SupersetDefaultsAllOfCompute, SupersetRulesAllOfCompute } from "@/swagger-models/workloads-client";
import { GpuRequestType } from "@/swagger-models/assets-service-client";
import { errorMessages } from "@/common/error-message.constant";

export enum EEmitNames {
  UpdateModelValue = "update:model-value",
}

export default defineComponent({
  name: "gpu-devices-section",
  components: {
    PolicyNumberInput,
    RunaiTooltip,
    RunaiToggle,
  },
  emits: {
    [EEmitNames.UpdateModelValue]: (_: IGpuRequestModel) => {
      return true;
    },
  },
  props: {
    modelValue: {
      type: Object as PropType<IGpuRequestModel>,
      required: true,
    },
    supportMultiFractionGpu: {
      type: Boolean as PropType<boolean>,
      default: false,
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
      required: false,
      default: false,
    },
    supportGpuFractioning: {
      type: Boolean as PropType<boolean>,
      default: true,
    },
  },
  computed: {
    hasSpecificGpuType(): boolean {
      return !!this.modelValue.gpuType && this.modelValue.gpuType !== "any";
    },
    defaultPortionRequest(): number {
      return this.policyDefaults?.gpuPortionRequest || 0.5;
    },
    isFractioning(): boolean {
      return !!this.modelValue.gpuRequestType;
    },
    isFractioningDisabled(): boolean {
      return (
        this.sectionDisabled ||
        !this.supportsFractioning(this.modelValue.gpuDevicesRequest) ||
        this.policyLocksFractioning(this.modelValue.gpuRequestType)
      );
    },
    fractioningDisabledTooltip(): string {
      if (this.sectionDisabled || !this.isFractioningDisabled) {
        return "";
      }
      if (!this.supportGpuFractioning) {
        return "GPU fractioning is not supported for the selected cluster";
      }
      if (this.modelValue.gpuDevicesRequest > 1 && !this.supportMultiFractionGpu) {
        return "Cluster version does not support GPU fractioning for multiple devices, to enable this set 1 GPU device";
      }
      if (this.modelValue.gpuDevicesRequest < 1) return errorMessages.GPU_FRACTIONING_REQUIRES_DEVICE;
      return errorMessages.CANT_BE_MODIFIED_POLICY;
    },
  },
  methods: {
    isValidDeviceCount(devices: number): boolean | string {
      if (this.hasSpecificGpuType && !(devices > 0)) return errorMessages.VALUE_ABOVE_ZERO;
      if (this.isFractioning && !this.supportMultiFractionGpu && devices > 1) {
        return errorMessages.GPU_FRACTIONING_REQUIRES_SINGLE_DEVICE;
      }
      return true;
    },
    supportsFractioning(devices: number): boolean {
      return this.supportGpuFractioning && devices >= 1 && (devices === 1 || this.supportMultiFractionGpu);
    },
    policyLocksFractioning(type?: GpuRequestType | null): boolean {
      const rules = this.policyRules;
      if (rules?.gpuRequestType?.blocked) return !type;
      if (rules?.gpuRequestType?.canEdit === false) return true;
      // Whole GPUs omit both fields. A required fraction can be set but cannot be cleared.
      if (!type) return false;
      const memory = type === GpuRequestType.Memory;
      const request = memory ? rules?.gpuMemoryRequest : rules?.gpuPortionRequest;
      const limit = memory ? rules?.gpuMemoryLimit : rules?.gpuPortionLimit;
      return (
        !!rules?.gpuRequestType?.required ||
        [request, this.supportGpuLimit ? limit : undefined].some((rule) => rule?.required || rule?.canEdit === false)
      );
    },
    updateIsFractioning(value: boolean): void {
      if (this.isFractioningDisabled) return;
      const defaultPortionLimit = this.supportGpuLimit ? this.policyDefaults?.gpuPortionLimit || 0.5 : undefined;

      this.$emit(EEmitNames.UpdateModelValue, {
        ...this.modelValue,
        gpuRequestType: value ? GpuRequestType.Portion : undefined,
        gpuPortionRequest: value ? this.defaultPortionRequest : undefined,
        gpuPortionLimit: value ? defaultPortionLimit : undefined,
        gpuMemoryRequest: undefined,
        gpuMemoryLimit: undefined,
      });
    },
    updateGpuDevicesRequest(gpuDevicesRequest: number): void {
      if (!+gpuDevicesRequest) {
        // If gpuDevicesRequest is 0 we reset all the gpu fields
        this.$emit(EEmitNames.UpdateModelValue, {
          gpuDevicesRequest: +gpuDevicesRequest,
          gpuMemoryRequest: undefined,
          gpuMemoryLimit: undefined,
          gpuPortionRequest: undefined,
          gpuPortionLimit: undefined,
          gpuRequestType: undefined,
        });
        return;
      }

      const next = { ...this.modelValue, gpuDevicesRequest: +gpuDevicesRequest };
      const defaults = this.policyDefaults;
      // After a reset the first nonzero count may still be ineligible for fractions.
      if (
        !this.isFractioning &&
        !this.supportsFractioning(this.modelValue.gpuDevicesRequest) &&
        defaults?.gpuRequestType &&
        this.supportsFractioning(next.gpuDevicesRequest) &&
        this.policyLocksFractioning(defaults.gpuRequestType)
      ) {
        if (defaults.gpuRequestType === GpuRequestType.Memory) {
          next.gpuRequestType = GpuRequestType.Memory;
          next.gpuMemoryRequest = defaults.gpuMemoryRequest;
          if (this.supportGpuLimit) next.gpuMemoryLimit = defaults.gpuMemoryLimit;
        } else if (this.defaultPortionRequest < 1) {
          next.gpuRequestType = GpuRequestType.Portion;
          next.gpuPortionRequest = this.defaultPortionRequest;
          if (this.supportGpuLimit) next.gpuPortionLimit = defaults.gpuPortionLimit;
        }
      }
      this.$emit(EEmitNames.UpdateModelValue, next);
    },
  },
  watch: {
    hasSpecificGpuType: {
      immediate: true,
      handler(specific: boolean, previous?: boolean) {
        if (specific || previous) {
          this.$nextTick(() => (this.$refs.devices as InstanceType<typeof PolicyNumberInput>)?.validate());
        }
      },
    },
  },
});
</script>
<style lang="scss" scoped>
.gpu-devices-section {
  margin-bottom: 18px;
}

.gpu-devices-input {
  // Quasar insets the visible switch by 10px inside its click target.
  margin-inline-end: calc(var(--space-xl, 26px) - 10px);
}
</style>
