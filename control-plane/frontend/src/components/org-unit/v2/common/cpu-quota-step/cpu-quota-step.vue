<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <org-unit-step-wrapper
    label="CPU quota"
    :read-only="readOnly"
    :hide-save-button="isSingleNodePool"
    @save="handleSave"
    @save-and-continue="handleSaveAndContinue"
    @close="emit('close')"
  >
    <node-pool-tabs
      :node-pools="selectedNodePools"
      :available-node-pools="allNodePools"
      :model-value="selectedNodePoolId"
      disable-list-actions
      @update:model-value="handleNodePoolTabChange"
    >
      <div class="q-mt-sm q-mb-lg text-b-main text-body2">
        Set the CPU quota for the {{ entityType }} in the selected node pool
      </div>
      <div class="cpu-input-box">
        <cpu-quota-input
          v-model="cpuQuota"
          :state="cpuQuotaState"
          :message="cpuQuotaMessage"
          :disable="readOnly"
          :read-only-message="readOnlyMessage"
        />
      </div>

      <div class="cpu-memory-input-box">
        <cpu-memory-quota-input
          v-model="memoryQuota"
          :unit="memoryUnit"
          :state="memoryQuotaState"
          :message="memoryQuotaMessage"
          :read-only-message="readOnlyMessage"
          :disable="readOnly"
          @update:unit="memoryUnit = $event"
        />
      </div>
    </node-pool-tabs>
  </org-unit-step-wrapper>
</template>

<script setup lang="ts">
import { ref, computed, watch, onBeforeUnmount } from "vue";
import { NodePoolTabs } from "@/components/org-unit/v2/common/node-pool-tabs";
import { CpuQuotaInput } from "@/components/org-unit/v2/common/cpu-quota-input";
import { CpuMemoryQuotaInput } from "@/components/org-unit/v2/common/cpu-memory-quota-input";
import { OrgUnitStepWrapper } from "@/components/org-unit/v2/common/org-unit-step-wrapper";
import type { Resources, QuotaStatusNodePool, AggregatedResources } from "@/swagger-models/org-unit-service-client";
import { Units } from "@/swagger-models/org-unit-service-client";
import type { EQuotaEntity } from "@/models/resource.model";
import { CPU_VALUE_FACTOR } from "@/models/resource.model";
import { useCpuQuotaValidation } from "@/composables/org-unit/use-cpu-quota-validation.composable";
import { EStepNames, type INodePoolTotals } from "@/models/org-unit-forms.model";
import { useUnsavedChangesGuard } from "@/composables/org-unit/use-unsaved-changes-guard.composable";
import { useOrgUnitNodePools } from "@/composables/org-unit/use-org-unit-node-pools.composable";

export interface Props {
  entityType: EQuotaEntity;
  resources: Resources[];
  defaultNodePools?: string[];
  parentResources?: Resources[] | null;
  parentDefaultNodePools?: string[];
  // Generic status data - works for both projects and departments
  nodePoolQuotaStatuses?: QuotaStatusNodePool[] | null;
  // For departments only: aggregated resources of subordinate projects
  subordinateResources?: AggregatedResources[] | null;
  // For departments only: node pool total CPU/memory from cluster telemetry
  nodePoolTotals?: INodePoolTotals | null;
  loading?: boolean;
  readOnly?: boolean;
  readOnlyMessage?: string;
}

const props = withDefaults(defineProps<Props>(), {
  parentResources: null,
  parentDefaultNodePools: undefined,
  nodePoolQuotaStatuses: null,
  subordinateResources: null,
  nodePoolTotals: null,
  loading: false,
  readOnly: false,
});

const readOnly = computed(() => props.readOnly);

const emit = defineEmits<{
  (
    e: "save-cpu-quota",
    payload: {
      nodePoolName: string;
      cpuQuota: number | null;
      memoryQuota: number | null;
      memoryUnit: Units;
      navigateAfterSave?: boolean;
    },
  ): void;
  (e: "close"): void;
}>();
const STEP_NAME = EStepNames.CPUQuota;
const unsavedGuard = useUnsavedChangesGuard();

// CPU quota value
const cpuQuota = ref<number | null>(null);

// Memory quota value and unit
const memoryQuota = ref<number | null>(null);
const memoryUnit = ref<Units>(Units.Mb);

// Node pool state management (read-only mode)
const { allNodePools, selectedNodePools, selectedNodePoolId, selectedNodePoolName } = useOrgUnitNodePools({
  resources: () => props.resources || [],
  defaultNodePools: () => props.defaultNodePools ?? undefined,
  parentDefaultNodePools: () => props.parentDefaultNodePools ?? undefined,
  editable: false,
});

// Single node pool scenario - hide save button and use wizard footer instead
const isSingleNodePool = computed(() => allNodePools.value.length === 1);

const getResourceSnapshot = (nodePoolName: string) => {
  const resource = props.resources?.find((r) => (r.nodePool?.name || "") === nodePoolName);

  // CPU: treat -1 as null (unlimited)
  const cpuDeserved = resource?.cpu?.deserved;
  const cpuValue =
    cpuDeserved !== undefined && cpuDeserved !== null && cpuDeserved !== -1 ? cpuDeserved / CPU_VALUE_FACTOR : null;

  // Memory: treat -1 as null (unlimited)
  const memoryDeserved = resource?.memory?.deserved;
  const memoryValue =
    memoryDeserved !== undefined && memoryDeserved !== null && memoryDeserved !== -1 ? memoryDeserved : null;

  const unitValue = resource?.memory?.units || Units.Mb;

  return {
    cpu: cpuValue,
    memory: memoryValue,
    memoryUnit: unitValue,
  };
};

const syncFromSnapshot = (snapshot: { cpu: number | null; memory: number | null; memoryUnit: Units }) => {
  cpuQuota.value = snapshot.cpu;
  memoryQuota.value = snapshot.memory;
  memoryUnit.value = snapshot.memoryUnit;
};

// Computed: Current pool's resource snapshot (used to detect when saved data changes)
const currentPoolResourceSnapshot = computed(() => {
  if (!selectedNodePoolName.value) return null;
  return getResourceSnapshot(selectedNodePoolName.value);
});

// Load CPU/memory quota when selected node pool changes OR when its saved resource data changes
// (e.g., after a save operation updates the project)
watch(
  [() => selectedNodePoolName.value, currentPoolResourceSnapshot],
  ([nodePoolName, snapshot]) => {
    if (nodePoolName && snapshot) {
      syncFromSnapshot(snapshot);
    } else {
      syncFromSnapshot({ cpu: null, memory: null, memoryUnit: Units.Mb });
    }
  },
  { immediate: true },
);

const { cpuQuotaState, cpuQuotaMessage, memoryQuotaState, memoryQuotaMessage } = useCpuQuotaValidation({
  entityType: props.entityType,
  nodePoolName: selectedNodePoolName,
  cpuQuota,
  memoryQuota,
  memoryUnit,
  parentResources: () => props.parentResources,
  nodePoolQuotaStatuses: () => props.nodePoolQuotaStatuses,
  subordinateResources: () => props.subordinateResources,
  nodePoolTotals: () => props.nodePoolTotals,
});

// Check if current node pool has unsaved changes
const isDirty = computed(() => {
  if (!selectedNodePoolName.value) {
    return false;
  }
  const snapshot = getResourceSnapshot(selectedNodePoolName.value);
  return (
    cpuQuota.value !== snapshot.cpu || memoryQuota.value !== snapshot.memory || memoryUnit.value !== snapshot.memoryUnit
  );
});

// Handle node pool tab change (receives ID from tabs)
const handleNodePoolTabChange = async (nodePoolId: string) => {
  const pool = selectedNodePools.value.find((np) => np.id === nodePoolId);
  if (!pool) return;

  const applySwitch = () => {
    selectedNodePoolId.value = nodePoolId;
    syncFromSnapshot(getResourceSnapshot(pool.name));
  };

  if (!isDirty.value) {
    applySwitch();
    return;
  }

  await unsavedGuard.requestAction({
    stepName: STEP_NAME,
    onProceed: applySwitch,
  });
};

// Handle save button click
const handleSave = async (navigateAfterSave = false) => {
  if (props.readOnly) return;
  const cpuQuotaToSave = cpuQuota.value === -1 || cpuQuota.value === null ? null : cpuQuota.value * CPU_VALUE_FACTOR;
  const memoryQuotaToSave = memoryQuota.value === -1 ? null : memoryQuota.value;

  emit("save-cpu-quota", {
    nodePoolName: selectedNodePoolName.value,
    cpuQuota: cpuQuotaToSave,
    memoryQuota: memoryQuotaToSave,
    memoryUnit: memoryUnit.value,
    navigateAfterSave,
  });
};

const handleSaveAndContinue = () => {
  handleSave(true);
};

const discardChanges = () => {
  if (!selectedNodePoolName.value) {
    syncFromSnapshot({ cpu: null, memory: null, memoryUnit: Units.Mb });
    return;
  }
  syncFromSnapshot(getResourceSnapshot(selectedNodePoolName.value));
};

// Register unsaved changes guard - unregister on unmount
const unregisterGuard = unsavedGuard.registerStepGuard(STEP_NAME, {
  isDirty: () => isDirty.value,
  editState: () => [cpuQuota.value, memoryQuota.value, memoryUnit.value],
  save: handleSave,
  discard: discardChanges,
});

onBeforeUnmount(() => {
  unregisterGuard();
});

defineExpose({
  isDirty,
  save: handleSave,
  discardChanges,
});
</script>
<style scoped lang="scss">
.cpu-input-box {
  margin-top: 20px;
  margin-bottom: 31px;
}
</style>
