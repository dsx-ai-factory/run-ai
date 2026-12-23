<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <section
    class="compute-resource-section-layout"
    :class="{ 'q-pb-sm q-mb-sm': !$slots.scheduling && !$slots['after-cpu'] }"
  >
    <div
      class="resource-grid"
      :class="{
        'single-column': hasComputeSummary,
        'full-width-subsections': !!$slots.scheduling || !!$slots['after-cpu'],
      }"
    >
      <div class="left-panel">
        <slot name="top-left" />
        <runai-section :title="sectionTitle">
          <slot name="gpu-type" />
          <gpu-resources-section
            v-if="!hideGpuResources"
            :model-value="gpuResourcesModel"
            :gpu-memory-capacity-bytes="gpuMemoryCapacityBytes"
            @update:model-value="updateGpuResourcesModel"
            :section-disabled="sectionDisabled"
            :support-multi-fraction-gpu="supportMultiFractionGpu"
            :support-gpu-fractioning="supportGpuFractioning"
            :support-gpu-limit="supportGpuLimit"
            :policy-rules="policyRules"
            :policy-defaults="policyDefaults"
          />
          <slot name="below-gpu-resources-section" />
        </runai-section>
      </div>
      <div v-if="!hasComputeSummary" class="right-panel">
        <gpu-resources-summary
          v-if="showGpuResourcesSummary"
          :gpu-resources="gpuResourcesModel"
          :workers="workers"
          :replicas="replicas"
        />
        <preempted-warning-section :resources="modelValue" />
      </div>
      <slot name="scheduling" />
      <div class="cpu-section-container" :class="{ 'compute-subsections': $slots['after-cpu'] }">
        <slot name="before-cpu" />
        <cpu-resources-section
          :key="cpuPresetKey"
          :default-opened="!!cpuPresetKey"
          :header-class="$slots['after-cpu'] ? 'no-padding compute-subsection-header' : undefined"
          :model-value="cpuResourcesModel"
          @update:model-value="updateCpuResourcesModel"
          @validation-state-changed="$emit('validation-state-changed', $event)"
          :section-disabled="sectionDisabled"
          :policy-rules="policyRules"
          :policy-defaults="policyDefaults"
        />
        <slot name="after-cpu" />
      </div>
    </div>
    <q-tooltip anchor="center middle" v-if="tooltipText">{{ tooltipText }}</q-tooltip>
  </section>
</template>

<script lang="ts">
import { useComputeSummary } from "@/components/workload-creation/compute-summary/compute-summary-key";
import { defineComponent } from "vue";
import type { PropType } from "vue";
// Components
import { GpuResourcesSummary } from "./gpu-resources-summary";
import { PreemptedWarningSection } from "./preempted-warning-section";
import { CpuResourcesSection } from "../cpu-resources-section";
import { GpuResourcesSection } from "../gpu-resources-section";
import { RunaiSection } from "@/components/common/runai-section";
// Models
import type { ICpuRequestModel, IGpuRequestModel, IResourcesSectionModel } from "@/models/compute-resource.model";
import type { SupersetRulesAllOfCompute } from "@/swagger-models/policy-service-client";
import type { SupersetDefaultsAllOfCompute } from "@/swagger-models/policy-service-client";
export default defineComponent({
  name: "compute-resource-section-layout",
  components: {
    GpuResourcesSummary,
    PreemptedWarningSection,
    CpuResourcesSection,
    GpuResourcesSection,
    RunaiSection,
  },
  emits: {
    "update:model-value": (_: IResourcesSectionModel) => true,
    "validation-state-changed": (_: boolean) => true,
  },
  props: {
    gpuMemoryCapacityBytes: {
      type: Number,
      required: false,
    },
    cpuPresetKey: {
      type: String,
      required: false,
    },
    modelValue: {
      type: Object as PropType<IResourcesSectionModel>,
      required: true,
    },
    workers: {
      type: Number as PropType<number>,
      required: false,
    },
    replicas: {
      type: Object as PropType<{ min: number | null | undefined; max: number | null | undefined }>,
      required: false,
    },
    policyRules: {
      type: [Object, null] as PropType<SupersetRulesAllOfCompute | null>,
      required: false,
    },
    policyDefaults: {
      type: [Object, null] as PropType<SupersetDefaultsAllOfCompute | null>,
      required: false,
    },
    sectionDisabled: {
      type: Boolean as PropType<boolean>,
      required: false,
      default: false,
    },
    supportMultiFractionGpu: {
      type: Boolean as PropType<boolean>,
      default: false,
    },
    supportGpuLimit: {
      type: Boolean as PropType<boolean>,
      default: false,
    },
    supportGpuFractioning: {
      type: Boolean as PropType<boolean>,
      default: true,
    },
    hideGpuResources: {
      type: Boolean as PropType<boolean>,
      required: false,
      default: false,
    },
    sectionTitle: {
      type: String as PropType<string>,
      required: false,
      default: "Set the resources",
    },
    tooltipText: {
      type: String as PropType<string>,
      required: false,
    },
  },
  setup() {
    return { hasComputeSummary: useComputeSummary() };
  },
  computed: {
    showGpuResourcesSummary(): boolean {
      return !this.hideGpuResources && (!this.$slots.scheduling || this.modelValue.gpuDevicesRequest > 0);
    },
    gpuResourcesModel(): IGpuRequestModel {
      return {
        gpuType: this.modelValue.gpuType,
        gpuDevicesRequest: this.modelValue.gpuDevicesRequest,
        gpuRequestType: this.modelValue.gpuRequestType,
        gpuMemoryRequest: this.modelValue.gpuMemoryRequest,
        gpuMemoryLimit: this.modelValue.gpuMemoryLimit,
        gpuPortionRequest: this.modelValue.gpuPortionRequest,
        gpuPortionLimit: this.modelValue.gpuPortionLimit,
      };
    },
    cpuResourcesModel(): ICpuRequestModel {
      return {
        cpuCore: this.modelValue.cpuCore,
        cpuMemory: this.modelValue.cpuMemory,
      };
    },
  },
  methods: {
    updateGpuResourcesModel(model: IGpuRequestModel) {
      this.$emit("update:model-value", {
        ...this.modelValue,
        gpuDevicesRequest: model.gpuDevicesRequest,
        gpuRequestType: model.gpuRequestType,
        gpuMemoryRequest: model.gpuMemoryRequest,
        gpuMemoryLimit: model.gpuMemoryLimit,
        gpuPortionRequest: model.gpuPortionRequest,
        gpuPortionLimit: model.gpuPortionLimit,
      });
    },
    updateCpuResourcesModel(model: ICpuRequestModel) {
      this.$emit("update:model-value", {
        ...this.modelValue,
        cpuCore: model.cpuCore,
        cpuMemory: model.cpuMemory,
      });
    },
  },
});
</script>

<style lang="scss" scoped>
.compute-resource-section-layout {
  container-type: inline-size;
}
.resource-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) $distributed-gpu-summary-width;
  align-items: start;
  &.single-column {
    grid-template-columns: minmax(0, 1fr);
  }
}
.right-panel {
  grid-column: 2;
  grid-row: 1 / span 2;
}
.full-width-subsections {
  .right-panel {
    grid-row: 1;
  }
  > :deep(.node-pools-resource-section),
  > .cpu-section-container {
    grid-column: 1 / -1;
  }
}
.compute-subsections {
  display: grid;
  grid-template-columns: subgrid;
  row-gap: var(--space-xl);
  margin-block-start: var(--space-xl);

  > * {
    grid-column: 1 / -1;
  }
  > .cpu-resources-section {
    grid-column: 1;
  }
  :deep(.compute-subsection-header) {
    min-height: 24px;
  }
}
@container (max-width: 620px) {
  .resource-grid {
    grid-template-columns: minmax(0, 1fr);
  }
  .resource-grid .right-panel {
    grid-column: 1;
    grid-row: auto;
  }
}
</style>
