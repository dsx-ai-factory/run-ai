<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <runai-expansion-item
    class="compute-resource-resources-section"
    label="Resources"
    default-opened
    should-validate
    :section-invalid="hasFoldingSubSectionErrors"
  >
    <template #subheader>
      <div class="summary">{{ summary }}</div>
    </template>

    <compute-resource-section-layout
      :model-value="resourcesModel"
      :gpu-memory-capacity-bytes="gpuMemoryCapacityBytes"
      :support-multi-fraction-gpu="supportMultiFractionGpu"
      :support-gpu-limit="supportGpuLimit"
      @update:model-value="updateResources"
      @validation-state-changed="cpuResourcesHasError = $event"
      section-title="Set the resources"
    >
      <template #gpu-type>
        <gpu-model-select
          :model-value="resourcesModel.gpuType"
          :gpu-types="gpuTypes"
          :loading="inventoryLoading"
          :failed="inventoryFailed"
          @update:model-value="updateResources({ ...resourcesModel, gpuType: $event })"
          @retry="retryInventory"
        />
      </template>
    </compute-resource-section-layout>

    <runai-folding-sub-section
      label="Extended resources"
      aid="more-settings"
      @validation-state-changed="moreSettingsHasError = $event"
    >
      <large-shm-toggle :model-value="largeShmRequest" @update:model-value="$emit('update-shm-request', $event)" />

      <extended-resources
        :extended-resources="extendedResources"
        @update:model-value="$emit('update-extended-resources', $event)"
        aid="extended-resources"
      />
    </runai-folding-sub-section>
  </runai-expansion-item>
</template>

<script lang="ts">
import { computed, defineComponent, type PropType, watchEffect } from "vue";

// Models
import type { IResourcesSectionModel } from "@/models/compute-resource.model";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { maxDeviceMemoryBytes } from "@/utils/gpu-inventory.util/gpu-capacity.util";
import { gpuTypesForPools, loadGpuPools } from "@/utils/gpu-inventory.util/gpu-inventory.util";
import type { ExtendedResource } from "@/swagger-models/assets-service-client";

// Components
import { RunaiExpansionItem } from "@/components/common/runai-expansion-item";
import { ExtendedResources } from "./extended-resources";
import { LargeShmToggle } from "../large-shm-toggle";
import { computeResourceUtil } from "@/utils/compute-resource.util";
import { ComputeResourceSectionLayout } from "./compute-resource-section-layout";
import { RunaiFoldingSubSection } from "@/components/common/runai-folding-sub-section";
import GpuModelSelect from "./gpu-resources-section/gpu-model-select.vue";
import { useScopedData } from "@/components/workload-creation/use-submission-inventory.composable";
import { useProjectGpuInventory } from "@/components/workload-creation/hybrid-compute-resource-section/use-project-gpu-inventory";

export default defineComponent({
  components: {
    GpuModelSelect,
    RunaiExpansionItem,
    ExtendedResources,
    LargeShmToggle,
    ComputeResourceSectionLayout,
    RunaiFoldingSubSection,
  },
  emits: [
    "update-resources-model",
    "update-shm-request",
    "update-extended-resources",
    "is-section-invalid",
    "inventory-loading",
    "inventory-pools",
  ],
  props: {
    clusterId: String,
    projectId: String,
    departmentId: String,
    tenantScope: Boolean,
    recheckGpuType: Boolean,
    resourcesModel: {
      type: Object as PropType<IResourcesSectionModel>,
      required: true,
    },
    largeShmRequest: {
      type: Boolean as PropType<boolean>,
      required: true,
    },
    extendedResources: {
      type: Array as PropType<ExtendedResource[]>,
      required: true,
    },
    supportMultiFractionGpu: {
      type: Boolean as PropType<boolean>,
      default: false,
    },
    supportGpuLimit: {
      type: Boolean as PropType<boolean>,
      default: false,
    },
  },
  data() {
    return {
      isCpuCoreManuallySet: false,
      isCpuMemoryManuallySet: false,
      moreSettingsHasError: false,
      cpuResourcesHasError: false,
    };
  },
  setup(props, { emit }) {
    // Project and cluster assets share the summary inventory. Tenant assets span clusters,
    // while department assets only offer the pools granted to that department.
    const departmentId = computed(() => (props.projectId ? undefined : props.departmentId));
    const department = useScopedData(
      () => departmentId.value,
      (id) => orgUnitService.getDepartment(id),
    );
    const tenantPools = useScopedData(
      () => (props.tenantScope ? "tenant" : undefined),
      (_, current) => loadGpuPools(undefined, undefined, current),
    );
    const inventory = useProjectGpuInventory(
      () => props.clusterId || department.data.value?.clusterId,
      () => props.projectId,
    );
    const departmentPools = computed(() => {
      const ids = new Set(department.data.value?.resources?.map(({ nodePool }) => nodePool?.id));
      return inventory.projectPools.value.filter((pool) => ids.has(pool.id));
    });
    const pools = computed(() => {
      if (props.tenantScope) return tenantPools.data.value ?? [];
      return departmentId.value ? departmentPools.value : inventory.projectPools.value;
    });
    const gpuTypes = computed(() => gpuTypesForPools(pools.value));
    const gpuMemoryCapacityBytes = computed(() => maxDeviceMemoryBytes(pools.value, props.resourcesModel));
    const inventoryComplete = computed(() => {
      if (props.tenantScope) return tenantPools.data.value?.every((pool) => !!pool.gpuTypes);
      if (!inventory.inventoryComplete.value) return false;
      if (!departmentId.value) return true;
      return department.data.value?.resources?.length === departmentPools.value.length;
    });
    const inventoryLoading = computed(
      () => department.loading.value || tenantPools.loading.value || inventory.inventoryLoading.value,
    );
    const inventoryFailed = computed(
      () => department.error.value || tenantPools.error.value || inventory.inventoryFailed.value,
    );
    function retryInventory() {
      if (department.error.value) department.refresh();
      if (tenantPools.error.value) tenantPools.refresh();
      if (inventory.inventoryFailed.value) inventory.retryInventory();
    }
    watchEffect(() => emit("inventory-loading", inventoryLoading.value));
    watchEffect(() => emit("inventory-pools", pools.value));
    watchEffect(() => {
      const { gpuType } = props.resourcesModel;
      if (!props.recheckGpuType || !gpuType || !inventoryComplete.value) return;
      if (!gpuTypes.value.includes(gpuType)) {
        emit("update-resources-model", { ...props.resourcesModel, gpuType: undefined });
      }
    });
    return { gpuTypes, gpuMemoryCapacityBytes, inventoryLoading, inventoryFailed, retryInventory };
  },
  computed: {
    hasFoldingSubSectionErrors(): boolean {
      return this.moreSettingsHasError || this.cpuResourcesHasError;
    },
    summary(): string {
      return `Total Requested GPU Resources: ${computeResourceUtil.totalGpuResources(this.resourcesModel).totalGpus}`;
    },
    shmTooltip(): string {
      return "When enabled, the shared memory size available to the workload will be increased from the default 64MB to the node's total available memory or the CPU memory limit, if set above";
    },
  },
  methods: {
    updateResources(resources: IResourcesSectionModel): void {
      this.$emit("update-resources-model", resources);
    },
  },
  watch: {
    hasFoldingSubSectionErrors: {
      handler() {
        this.$emit("is-section-invalid", this.hasFoldingSubSectionErrors);
      },
      immediate: true,
    },
  },
});
</script>

<style lang="scss" scoped>
.compute-resource-resources-section {
  --gpu-model-min-width: 250px;
}
</style>
