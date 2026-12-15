<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <hybrid-section-wrapper
    default-opened
    aid="hybrid-compute-resource-section"
    class="hybrid-compute-resource-section"
    label="Compute resources"
    :selected-name="selectedName"
    :section-disabled="sectionDisabled"
    :support-linking="supportLinking"
    :show-content-header="showContentHeader"
    :is-linked="isLinked"
    @load-section-templates="$emit('load-section-templates')"
    @clear="$emit('clear')"
    @reset="$emit('reset')"
    @toggle-linked="$emit('toggle-linked')"
  >
    <template #load-action>
      <slot name="load-action" />
    </template>
    <template #subheader>
      <span>{{ computeSummary }}</span>
    </template>

    <compute-resource-section-layout
      :model-value="resourcesModel"
      :cpu-preset-key="selectedName ? `${selectedName}-${renderKey}` : undefined"
      @update:model-value="updateResourcesModel"
      :support-gpu-limit="supportGpuLimit"
      :hide-gpu-resources="hideGpuResources"
      :policy-defaults="policy?.defaults?.compute"
      :policy-rules="policy?.rules?.compute"
      :support-multi-fraction-gpu="supportMultiFractionGpu"
      :section-disabled="sectionDisabled || isLinked"
      :tooltip-text="isLinked ? linkedDisableText : undefined"
      :workers="workloadSpec.numWorkers || undefined"
      :replicas="computedReplicas"
      :section-title="sectionSubTitle || (showWorkersInfo ? 'Set the resources for the workers' : undefined)"
    >
      <template #top-left>
        <distributed-workers-input
          v-if="showWorkersInfo"
          class="worker-count-section"
          :workers="workloadSpec.numWorkers || 1"
          :section-disabled="sectionDisabled"
          :policy-rules="policy?.rules?.numWorkers"
          :title="showWorkerElasticity ? undefined : distributedWorkersInputTitle"
          @update="updateWorkers"
        />
        <distributed-segment-size-input
          v-if="showSegmentSizeInput"
          class="worker-count-section"
          :segment-size="workloadSpec.segmentSize"
          :section-disabled="sectionDisabled || isLinked"
          @update="updateSegmentSize"
        />
      </template>

      <template #gpu-type v-if="!hideGpuResources">
        <div class="gpu-model-field b-mb-m">
          <span class="gpu-model-field-sizer" aria-hidden="true" :data-labels="gpuTypeSizingLabels" />
          <runai-select
            class="gpu-model-select"
            aid="gpu-model-select"
            label="GPU type"
            stack-label
            unclearable
            emit-value
            selected-ellipsis
            :model-value="workloadSpec.gpuType || 'any'"
            :options="gpuTypeOptions"
            :disable="sectionDisabled || policy?.rules?.gpuType?.canEdit === false"
            :loading="inventoryLoading"
            :policy-rules="policy?.rules?.gpuType ? { ...policy.rules.gpuType, isClosedList: true } : undefined"
            @update:model-value="updateGpuType"
          />
        </div>
        <div v-if="inventoryFailed" role="status" class="text-b-body1">
          GPU types could not be loaded.
          <q-btn flat dense no-caps label="Retry" @click="retryInventory" />
        </div>
      </template>
      <template #below-gpu-resources-section>
        <gpu-sharing-mode
          v-if="!hideGpuResources && resourcesModel.gpuDevicesRequest > 0"
          class="b-mt-2xl b-mb-l"
          :model-value="workloadSpec.compute?.gpuComputeMode"
          :default-mode="policy?.defaults?.compute?.gpuComputeMode"
          :rules="policy?.rules?.compute?.gpuComputeMode"
          :disabled="sectionDisabled || isLinked"
          :supported="supportsComputeMode"
          @update="updateGpuMode"
        />
      </template>
      <template #scheduling v-if="!hideSpecificSections?.nodes">
        <node-pools-resource-section
          :key="`${clusterId}-${projectId}`"
          :node-pools-list-origin="ENodePoolsListOrigin.Project"
          :apply-policy-defaults="false"
          :selected-node-pools="defaultNodePools"
          :all-node-pools="capacityPoolNames ?? addablePoolNames"
          :inventory="schedulingInventory"
          :inventory-ready="inventoryReady"
          :gpu-type="hideGpuResources || workloadSpec.gpuType === 'any' ? undefined : workloadSpec.gpuType || undefined"
          :policy="nodePoolsPolicy"
          :disabled="sectionDisabled || disableFields?.nodePools"
          :disabled-tooltip="disableFields?.nodePoolsTooltip"
          @list-changed="updateNodePools"
        />
      </template>
      <template #before-cpu>
        <worker-elasticity-section
          header-class="no-padding compute-subsection-header"
          v-if="showWorkerElasticity"
          :min-workers="workloadSpec.minReplicas"
          :max-workers="workloadSpec.maxReplicas"
          :num-workers="workloadSpec.numWorkers || undefined"
          :section-disabled="sectionDisabled || isLinked"
          :policy-rules-min="policy?.rules?.minReplicas"
          :policy-rules-max="policy?.rules?.maxReplicas"
          @update:min-workers="updateMinWorkers"
          @update:max-workers="updateMaxWorkers"
        />
        <runai-folding-sub-section
          header-class="no-padding compute-subsection-header"
          v-if="workloadSpec.autoscaling"
          label="Replica autoscaling"
          aid="compute-section-auto-scale-btn"
        >
          <auto-scale-section
            v-if="autoscaleData && autoScaleOptions"
            :disabled="sectionDisabled"
            :auto-scale-data="autoscaleData"
            @on-auto-scale-changed="onAutoScaleChanged"
            :policy-rules="policy?.rules?.autoscaling"
            :policy-defaults="policy?.defaults?.autoscaling"
            :auto-scale-options="autoScaleOptions"
          />
        </runai-folding-sub-section>
      </template>
      <template #after-cpu>
        <runai-folding-sub-section
          header-class="no-padding compute-subsection-header"
          label="Extended resources"
          aid="extended-resources-sub-section"
        >
          <large-shm-toggle
            :model-value="workloadSpec.compute?.largeShmRequest || false"
            @update:model-value="updateLargeShmRequest"
            :policy-rules="policy?.rules?.compute?.largeShmRequest"
            :disable="sectionDisabled || isLinked"
            :tooltip-text="isLinked ? linkedDisableText : undefined"
          />

          <extended-resources
            :key="`extended-resources-${renderKey}`"
            :extended-resources="workloadSpec.compute?.extendedResources || undefined"
            @update:model-value="updateExtendedResources"
            :policy-defaults="policy?.defaults?.compute?.extendedResources"
            :policy-rules="policy?.rules?.compute?.extendedResources"
            :disable="sectionDisabled || isLinked"
            :tooltip-text="isLinked ? linkedDisableText : undefined"
          />
        </runai-folding-sub-section>

        <runai-folding-sub-section
          header-class="no-padding compute-subsection-header"
          v-if="!hideSpecificSections?.affinity"
          label="Node affinity"
          aid="node-affinity-sub-section"
        >
          <node-affinity
            class="q-ml-none"
            :input-type="nodeAffinities.length ? 'select' : 'input'"
            :node-type="workloadSpec.nodeType || null"
            :disabled="sectionDisabled"
            @node-type-changed="updateNodeType"
            :nodes-affinity="nodeAffinities"
            :policy-rules="policy?.rules?.nodeType || undefined"
          />
        </runai-folding-sub-section>
        <runai-folding-sub-section
          header-class="no-padding compute-subsection-header"
          v-if="supportTolerations"
          label="Tolerations"
          aid="tolerations-sub-section"
        >
          <tolerations-section
            class="q-mt-md"
            :tolerations="workloadSpec.tolerations || undefined"
            @update-tolerations="updateTolerations"
            :read-only="sectionDisabled || !!disableFields?.tolerations"
            :policy-rules="policy?.rules?.tolerations"
            :policy-defaults="policy?.defaults?.tolerations"
            :allow-any-effect="isAnyTolerationAllowed"
            :disabled-info="disableFields?.tolerations"
          />
        </runai-folding-sub-section>
        <runai-folding-sub-section
          header-class="no-padding compute-subsection-header"
          v-if="isTopologyEnabled && showTopology"
          label="Topology"
          aid="topology-sub-section"
        >
          <topology-section
            class="q-mt-md"
            :pod-affinity="workloadSpec.podAffinity"
            @update-topology="updatePodAffinity"
            :read-only="sectionDisabled"
            :policy-rules="policy?.rules?.podAffinity"
          />
        </runai-folding-sub-section>
      </template>
    </compute-resource-section-layout>
  </hybrid-section-wrapper>
</template>

<script lang="ts">
import { defineComponent, type PropType } from "vue";
// Components
import GpuSharingMode from "./gpu-sharing-mode.vue";
import { RunaiSelect } from "@/components/common/runai-select";
import { useProjectGpuInventory } from "./use-project-gpu-inventory";
import { HybridSectionWrapper } from "../hybrid-section-wrapper";
import { RunaiFoldingSubSection } from "@/components/common/runai-folding-sub-section";
import { LargeShmToggle } from "@/components/compute-resource/large-shm-toggle";
import { ExtendedResources } from "@/components/compute-resource/compute-resource-resources-section/extended-resources";
import { TolerationsSection } from "@/components/section/compute-resource-section/tolerations-section";
import { NodeAffinity } from "@/components/section/compute-resource-section/node-affinity";
import { TopologySection } from "@/components/section/compute-resource-section/topology-section";
import { ComputeResourceSectionLayout } from "@/components/compute-resource/compute-resource-resources-section/compute-resource-section-layout";
import { WorkerElasticitySection } from "@/components/compute-resource/compute-resource-resources-section/worker-elasticity-section";
import DistributedWorkersInput from "@/components/workload-creation/hybrid-compute-resource-section/distributed-workers-input/distributed-workers-input.vue";
import { DistributedSegmentSizeInput } from "@/components/workload-creation/hybrid-compute-resource-section/distributed-segment-size-input";
import {
  MIN_CLUSTER_VERSION_FOR_GPU_COMPUTE_MODE,
  MIN_CLUSTER_VERSION_FOR_ANY_EFFECT,
  MIN_CLUSTER_VERSION_FOR_TOPOLOGY,
} from "@/common/version.constant";
import type { IComputeSectionNodePoolsPolicy } from "@/components/section/compute-resource-section/node-pools-resource-section";
import {
  ENodePoolsListOrigin,
  NodePoolsResourceSection,
} from "@/components/section/compute-resource-section/node-pools-resource-section";
import { AutoScaleSection } from "@/components/section/compute-resource-section/auto-scale-section";

// Models
import type { IUISuperWorkloadSpec } from "@/models/workload.model";
import type { IResourcesSectionModel } from "@/models/compute-resource.model";
import type { IHideSpecificSectionsComputeResource } from "@/models/workload-hybrid.model";
import type { GpuComputeMode, PodAffinity, UnifiedPolicyInfoPerReplicaType } from "@/swagger-models/workloads-client";
import type { AutoScaling, ExtendedResource, Toleration } from "@/swagger-models/assets-service-client";
import type { StringOption } from "@/swagger-models/policy-service-client";
import { DistributedFramework } from "@/swagger-models/assets-service-client";
import type { IAutoScaleData } from "@/components/section/compute-resource-section/auto-scale-section";
import type { IAutoScaleOptions } from "@/components/section/compute-resource-section/auto-scale-section/auto-scale-section.model";
import type { IHybridComputeSectionDisableFields } from "./hybrid-compute-resource-section.model";

// Stores
import { useSettingStore } from "@/stores/setting.store";
import { useClusterStore } from "@/stores/cluster.store";
import { inferenceWorkloadUtil } from "@/utils/inference-workload.util/inference-workload.util";
import { computeResourceUtil } from "@/utils/compute-resource.util";

// Constants

export default defineComponent({
  name: "hybrid-compute-resource-section",
  components: {
    GpuSharingMode,
    RunaiSelect,
    NodePoolsResourceSection,
    HybridSectionWrapper,
    RunaiFoldingSubSection,
    LargeShmToggle,
    ExtendedResources,
    TolerationsSection,
    NodeAffinity,
    TopologySection,
    DistributedWorkersInput,
    DistributedSegmentSizeInput,
    WorkerElasticitySection,
    AutoScaleSection,
    ComputeResourceSectionLayout,
  },
  emits: ["load-section-templates", "reset", "clear", "update", "toggle-linked"],
  props: {
    selectedName: {
      type: String as PropType<string>,
      required: false,
    },
    workloadSpec: {
      type: Object as PropType<IUISuperWorkloadSpec>,
      required: true,
    },
    sectionDisabled: {
      type: Boolean as PropType<boolean>,
      required: false,
      default: false,
    },
    policy: {
      type: [Object, null] as PropType<UnifiedPolicyInfoPerReplicaType | null>,
      required: false,
    },
    nodePoolsResources: {
      type: Array as PropType<StringOption[]>,
      required: false,
      default: () => [],
    },
    supportMultiFractionGpu: {
      type: Boolean as PropType<boolean>,
      required: false,
      default: false,
    },
    supportTolerations: {
      type: Boolean as PropType<boolean>,
      required: false,
      default: false,
    },
    projectId: String,
    gpuInventory: Object as PropType<ReturnType<typeof useProjectGpuInventory>>,
    clusterId: {
      type: String as PropType<string>,
      required: false,
    },
    autoScaleOptions: {
      type: Object as PropType<IAutoScaleOptions>,
      required: false,
    },
    showContentHeader: {
      type: Boolean as PropType<boolean>,
      default: true,
    },
    disableFields: {
      type: Object as PropType<IHybridComputeSectionDisableFields>,
      required: false,
    },
    hideSpecificSections: {
      type: Object as PropType<IHideSpecificSectionsComputeResource>,
      required: false,
    },
    sectionSubTitle: {
      type: String as PropType<string>,
      required: false,
    },
    supportLinking: {
      type: Boolean as PropType<boolean>,
      required: false,
      default: false,
    },
    isLinked: {
      type: Boolean as PropType<boolean>,
      required: false,
      default: false,
    },
    renderKey: {
      type: String as PropType<string>,
      required: false,
      default: "",
    },
    distributedWorkersInputTitle: {
      type: String as PropType<string>,
      required: false,
    },
    showTopology: {
      type: Boolean as PropType<boolean>,
      required: false,
      default: false,
    },
    hideGpuResources: {
      type: Boolean as PropType<boolean>,
      required: false,
      default: false,
    },
  },
  data() {
    return {
      settingStore: useSettingStore(),
      clusterStore: useClusterStore(),
      ENodePoolsListOrigin,
      linkedDisableText: "This can't be modified when the Link button is active",
    };
  },
  setup(props) {
    return (
      props.gpuInventory ??
      useProjectGpuInventory(
        () => props.clusterId,
        () => props.projectId,
        () => props.policy?.rules?.nodePools?.options,
        () => props.nodePoolsResources,
      )
    );
  },
  computed: {
    gpuTypeOptions() {
      const options = this.gpuTypes.map((value) => ({ label: value, value, disable: false }));
      // A saved type can outlive its inventory. Keep it visible when reopening a workload.
      const saved = this.workloadSpec.gpuType;
      if (saved && saved !== "any" && !this.gpuTypes.includes(saved)) {
        options.push({ label: saved, value: saved, disable: true });
      }
      return [{ label: "Any", value: "any" }, ...options];
    },
    gpuTypeSizingLabels(): string {
      const labels = this.gpuTypeOptions.map(({ label }) => label);
      const inventory = new Set(this.gpuTypeOptions.map(({ value }) => value));
      for (const option of this.policy?.rules?.gpuType?.options || []) {
        if (option.displayed && option.value && inventory.has(option.value)) labels.push(option.displayed);
      }
      return labels.join("\n");
    },
    supportsComputeMode(): boolean {
      return this.clusterStore.isClusterVersionSufficient(
        this.clusterId || null,
        MIN_CLUSTER_VERSION_FOR_GPU_COMPUTE_MODE,
      );
    },
    supportGpuLimit(): boolean {
      return this.settingStore.isGPUOverProvisioningEnabled;
    },
    computeSummary(): string {
      return computeResourceUtil.computeResourceUISummary(this.resourcesModel);
    },
    nodeAffinities(): string[] {
      return this.policy?.rules?.nodeType?.options?.map((nt) => nt.value) || [];
    },
    capacityPoolNames() {
      const { gpuType, recommendedGpuCapacityBytes } = this.workloadSpec;
      if (
        !gpuType ||
        !recommendedGpuCapacityBytes ||
        !this.inventoryReady ||
        this.policy?.rules?.nodePools?.canEdit === false
      )
        return undefined;
      return this.nodePoolsForGpuType(gpuType, this.addablePoolNames, this.policy, recommendedGpuCapacityBytes);
    },
    schedulingInventory() {
      if (!this.capacityPoolNames) return this.projectPools;
      const names = new Set(this.capacityPoolNames);
      return this.projectPools.filter((pool) => names.has(pool.name));
    },
    nodePoolsPolicy(): IComputeSectionNodePoolsPolicy | null {
      return {
        rules: this.policy?.rules?.nodePools || undefined,
        defaults: this.policy?.defaults?.nodePools || undefined,
      };
    },
    isAnyTolerationAllowed(): boolean {
      if (!this.clusterId) return false;
      return this.clusterStore.isClusterVersionSufficient(this.clusterId, MIN_CLUSTER_VERSION_FOR_ANY_EFFECT);
    },
    resourcesModel(): IResourcesSectionModel {
      return {
        gpuType: this.workloadSpec.gpuType,
        gpuDevicesRequest: this.workloadSpec.compute?.gpuDevicesRequest || 0,
        gpuRequestType: this.workloadSpec.compute?.gpuRequestType,
        gpuPortionRequest: this.workloadSpec.compute?.gpuPortionRequest,
        gpuPortionLimit: this.workloadSpec.compute?.gpuPortionLimit,
        gpuMemoryRequest: this.workloadSpec.compute?.gpuMemoryRequest,
        gpuMemoryLimit: this.workloadSpec.compute?.gpuMemoryLimit,
        cpuCore: {
          request: this.workloadSpec.compute?.cpuCoreRequest || 0,
          limit: this.workloadSpec.compute?.cpuCoreLimit || null,
        },
        cpuMemory: {
          request: this.workloadSpec.compute?.cpuMemoryRequest || "0M",
          limit: this.workloadSpec.compute?.cpuMemoryLimit || null,
        },
        minWorkers: this.workloadSpec.minReplicas,
        maxWorkers: this.workloadSpec.maxReplicas,
      };
    },
    defaultNodePools(): string[] {
      return this.workloadSpec?.nodePools || [];
    },
    showWorkersInfo(): boolean {
      return this.workloadSpec.numWorkers !== undefined;
    },
    showSegmentSizeInput(): boolean {
      return this.showWorkersInfo && this.workloadSpec.distributedFramework === DistributedFramework.PyTorch;
    },
    replicasInfo(): boolean {
      return !!this.workloadSpec.autoscaling;
    },
    isTopologyEnabled(): boolean {
      if (!this.clusterId) return false;
      return this.clusterStore.isClusterVersionSufficient(this.clusterId, MIN_CLUSTER_VERSION_FOR_TOPOLOGY);
    },
    autoscaleData(): IAutoScaleData | undefined {
      if (!this.workloadSpec.autoscaling) return undefined;
      return inferenceWorkloadUtil.convertAutoScaleFlatToUI(this.workloadSpec.autoscaling);
    },
    showWorkerElasticity(): boolean {
      return this.showSegmentSizeInput && this.workloadSpec.numWorkers !== null;
    },
    computedReplicas(): { min: number | null | undefined; max: number | null | undefined } | undefined {
      // If worker elasticity is enabled
      if (this.showWorkerElasticity) {
        const hasMin = this.workloadSpec.minReplicas !== null && this.workloadSpec.minReplicas !== undefined;
        const hasMax = this.workloadSpec.maxReplicas !== null && this.workloadSpec.maxReplicas !== undefined;

        // Return replicas if at least one of min or max is set
        if (hasMin || hasMax) {
          return {
            min: this.workloadSpec.minReplicas,
            max: this.workloadSpec.maxReplicas,
          };
        }
      }
      // Otherwise, use autoscaling replicas for inference
      if (this.workloadSpec.autoscaling) {
        return {
          min: this.workloadSpec.autoscaling.minReplicas,
          max: this.workloadSpec.autoscaling.maxReplicas,
        };
      }
      return undefined;
    },
  },
  methods: {
    gpuTypePriorities(gpuType?: string) {
      const current = this.workloadSpec.nodePools;
      if (this.sectionDisabled || this.hideSpecificSections?.nodes || this.disableFields?.nodePools) return current;
      return this.nodePoolsForGpuType(gpuType, current, this.policy);
    },
    updateGpuType(value: string) {
      if (value === (this.workloadSpec.gpuType || "any")) return;
      const gpuType = value === "any" ? undefined : value;
      this.$emit("update", {
        ...this.workloadSpec,
        gpuType,
        recommendedGpuCapacityBytes: undefined,
        nodePools: this.gpuTypePriorities(gpuType),
      });
    },
    updateGpuMode(gpuComputeMode: GpuComputeMode) {
      this.$emit("update", { ...this.workloadSpec, compute: { ...this.workloadSpec.compute, gpuComputeMode } });
    },
    updateTolerations(tolerations: Toleration[]) {
      this.$emit("update", { ...this.workloadSpec, tolerations });
    },
    updatePodAffinity(podAffinity: PodAffinity) {
      this.$emit("update", { ...this.workloadSpec, podAffinity });
    },
    updateLargeShmRequest(largeShmRequest: boolean) {
      this.$emit("update", { ...this.workloadSpec, compute: { ...this.workloadSpec.compute, largeShmRequest } });
    },
    updateWorkers(numWorkers: number) {
      if (typeof numWorkers === "string") {
        numWorkers = parseInt(numWorkers);
      }
      this.$emit("update", { ...this.workloadSpec, numWorkers: numWorkers || 1 });
    },
    updateSegmentSize(segmentSize: number | null) {
      this.$emit("update", { ...this.workloadSpec, segmentSize });
    },
    updateMinWorkers(minWorkers: number | null) {
      this.$emit("update", { ...this.workloadSpec, minReplicas: minWorkers });
    },
    updateMaxWorkers(maxWorkers: number | null) {
      this.$emit("update", { ...this.workloadSpec, maxReplicas: maxWorkers });
    },
    updateResourcesModel(resourcesModel: IResourcesSectionModel) {
      const computeFields = {
        gpuDevicesRequest: resourcesModel.gpuDevicesRequest,
        gpuRequestType: resourcesModel.gpuRequestType,
        gpuPortionRequest: resourcesModel.gpuPortionRequest,
        gpuPortionLimit: resourcesModel.gpuPortionLimit,
        gpuMemoryRequest: resourcesModel.gpuMemoryRequest,
        gpuMemoryLimit: resourcesModel.gpuMemoryLimit,
        cpuCoreRequest: resourcesModel.cpuCore.request,
        cpuCoreLimit: resourcesModel.cpuCore.limit,
        cpuMemoryRequest: resourcesModel.cpuMemory.request,
        cpuMemoryLimit: resourcesModel.cpuMemory.limit,
      };

      this.$emit("update", {
        ...this.workloadSpec,
        compute: {
          ...this.workloadSpec.compute,
          ...computeFields,
          ...(resourcesModel.gpuDevicesRequest === 0 ? { gpuComputeMode: undefined } : {}),
        },
      });
    },
    updateExtendedResources(extendedResources: ExtendedResource[]) {
      this.$emit("update", { ...this.workloadSpec, compute: { ...this.workloadSpec.compute, extendedResources } });
    },
    updateNodeType(nodeType: string) {
      this.$emit("update", { ...this.workloadSpec, nodeType });
    },
    updateNodePools(nodePools: Array<string>): void {
      // Reset can restore defaults that predate a capacity-specific recommendation.
      const names = this.capacityPoolNames && new Set(this.capacityPoolNames);
      this.$emit("update", {
        ...this.workloadSpec,
        nodePools: names ? nodePools.filter((name) => names.has(name)) : nodePools,
      });
    },
    onAutoScaleChanged(autoScaleData: IAutoScaleData): void {
      const autoscaling: AutoScaling = inferenceWorkloadUtil.convertAutoScaleUIToFlat(autoScaleData);
      this.$emit("update", { ...this.workloadSpec, autoscaling });
    },
  },
  watch: {
    // Applying or resetting a compute asset increments renderKey. Reopening a saved workload does not.
    renderKey(_, __, onCleanup: (cleanup: () => void) => void) {
      const { gpuType, nodePools } = this.workloadSpec;
      if (!gpuType || gpuType === "any" || this.hideGpuResources) return;
      const { projectId, clusterId } = this;
      const apply = () => {
        if (
          this.projectId !== projectId ||
          this.clusterId !== clusterId ||
          this.workloadSpec.gpuType !== gpuType ||
          this.workloadSpec.nodePools !== nodePools
        )
          return;
        const priorities = this.gpuTypePriorities(gpuType);
        if (priorities && priorities !== nodePools) this.updateNodePools(priorities);
      };
      if (this.inventoryReady) apply();
      else onCleanup(this.$watch("inventoryReady", apply, { once: true }));
    },
  },
});
</script>

<style scoped lang="scss">
$gpu-small-input-width: 120px;

.worker-count-section {
  margin-block-end: var(--space-s);

  :deep(.runai-section-title) {
    min-height: 32px;
    margin-bottom: var(--space-xs);
  }

  // Reserve the full field row so validation has room below the underline.
  :deep(.runai-section-title + .row) {
    min-height: 74px;
    align-items: flex-start;
  }

  :deep(.q-field__control) {
    height: 31px;
  }

  :deep(input.q-field__native) {
    line-height: 21px;
    padding-block: 0 var(--space-s);
  }
}

.hybrid-compute-resource-section.q-expansion-item--popup
  :deep(.runai-expansion-content > .runai-expansion-body:not(.no-padding)) {
  // Quasar's popup border occupies the first pixel of the 16px inset.
  padding-inline: calc(var(--space-m) - 1px);
  padding-block-end: var(--space-m);
}
.gpu-model-field {
  display: grid;
  inline-size: max-content;
  min-inline-size: min(#{$gpu-small-input-width}, 100%);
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
  :deep(.q-field__native) {
    padding-bottom: map-get($space-sm, y);
  }
  :deep(.selected-text) {
    line-height: $body-line-height;
    letter-spacing: normal;
  }
}
.hybrid-compute-resource-section :deep(:is(.gpu-model-select, .gpu-memory-section .q-select)) {
  .q-field__append {
    padding-top: var(--space-l);
  }
  .q-select__dropdown-icon {
    font-size: var(--icon-size-small);
  }
}
.gpu-model-select.q-field--float :deep(.q-field__label),
.hybrid-compute-resource-section :deep(.gpu-devices-section .q-field--float .q-field__label),
.hybrid-compute-resource-section :deep(.gpu-memory-section .q-field--float .q-field__label) {
  @include text-b-body1-metrics;
  top: var(--space-xs);
  transform: none;
  letter-spacing: normal;
}
.hybrid-compute-resource-section :deep(.gpu-devices-section) {
  margin-left: 0;
  column-gap: var(--space-m);
  > * {
    margin-left: 0;
  }
  > .col-3 {
    flex: 0 1 $gpu-small-input-width;
    margin-right: var(--space-s);
  }
  input::-webkit-inner-spin-button {
    opacity: 1;
  }
  .q-toggle {
    column-gap: 0;
  }
  .q-toggle__label {
    margin-inline-start: var(--space-s);
  }
  .q-toggle__inner {
    display: flex;
    align-items: center;
    width: 30px;
    min-width: 30px;
    height: var(--button-size-small);
    padding: 0 0 0 map-get($space-xs, x);
  }
  .q-toggle__track {
    width: 100%;
    height: 11px;
  }
  .q-toggle__thumb {
    top: 6px;
    left: -2px;
  }
  .q-toggle__inner--truthy {
    padding-inline: 0 map-get($space-xs, x);
  }
  .q-toggle__inner--truthy .q-toggle__thumb {
    left: 12px;
  }
  > .q-btn {
    min-width: var(--button-size-small);
    min-height: var(--button-size-small);
  }
  > :not(.col-3) {
    position: relative;
    top: var(--space-xs);
  }
}
.hybrid-compute-resource-section {
  :deep(:is(.gpu-model-select, .gpu-devices-section .q-field, .gpu-memory-section .q-field)) {
    // Keep the validation space and the field's total height while moving its visible bottom edge.
    --gpu-field-extra-height: 2px;
    &.q-field--with-bottom {
      padding-bottom: calc(#{$field-with-bottom-padding-bottom} - var(--gpu-field-extra-height));
    }
    .q-field__control {
      height: calc(56px + var(--gpu-field-extra-height));
    }
  }
  :deep(.gpu-memory-section .q-input) {
    --gpu-field-extra-height: 4px;
  }
  :deep(
    :is(.gpu-devices-section, .gpu-memory-section)
      .q-input:not(.q-field--disabled, .q-field--error, .q-field--highlighted, .q-field--readonly)
      .q-field__control:not(:hover)::before
  ) {
    border-bottom-color: var(--border-default);
  }
  :deep(.gpu-memory-section .q-field__native) {
    padding-bottom: 6px;
  }
  :deep(.gpu-memory-section .selected-value-container) {
    line-height: $b-subtitle2-line-height;
  }
  :deep(:is(.gpu-devices-section, .gpu-memory-section) input.q-field__native) {
    line-height: $body-line-height;
  }
  :deep(.gpu-memory-section input[type="number"]:enabled::-webkit-inner-spin-button) {
    opacity: 1;
  }
  :deep(.gpu-devices-section:has(+ .gpu-memory-section)) {
    // Quasar's device field ends 69px below its label. The design reserves 75px for this row.
    padding-block-end: 6px;
  }
  :deep(.gpu-memory-section) {
    margin-top: var(--space-2xl);
    > .runai-section-title {
      // The floating label starts one space-xs inside the field.
      margin-bottom: calc(var(--space-m) - var(--space-xs));
    }
    > .q-gutter-x-md {
      min-height: calc(77px + var(--space-xs));
      margin-inline-start: 0;
      gap: var(--space-m);
      > .col-3 {
        flex: 0 1 $gpu-small-input-width;
        margin-inline-start: 0;
      }
    }
  }
}
</style>
