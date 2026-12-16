<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <div class="cpu-allocation-step" :aid="`${entityType}-cpu-allocation-${nodePoolName}`">
    <div class="cpu-allocation-content">
      <p class="cpu-allocation-description text-b-subtitle2">{{ description }}</p>
      <!-- eslint-disable vuejs-accessibility/no-autofocus -- turns off the input's default autofocus -->
      <cpu-quota-input
        v-model="cpuQuota"
        aid="cpu-quota-input"
        :state="cpuQuotaState"
        :message="flowing(cpuQuotaMessage)"
        :autofocus="false"
        always-show-hint
        :disable="readOnly || saving"
      />
      <cpu-memory-quota-input
        v-model="memoryQuota"
        aid="cpu-memory-quota-input"
        :unit="memoryUnit"
        :state="memoryQuotaState"
        :message="flowing(memoryQuotaMessage)"
        :autofocus="false"
        always-show-hint
        :disable="readOnly || saving"
        @update:unit="memoryUnit = $event"
      />
      <!-- eslint-enable vuejs-accessibility/no-autofocus -->
    </div>
    <div v-if="resourcesLoadFailed && !readOnly" class="cpu-allocation-actions row items-center justify-end no-wrap">
      <p class="cpu-allocation-message text-negative q-mb-none" role="alert">{{ RESOURCES_LOAD_FAILED_MESSAGE }}</p>
      <runai-btn
        aid="retry-cpu-allocation-resources"
        flat
        color="primary"
        label="Retry"
        @click="emit('retry-resources')"
      />
    </div>
    <div v-if="showSaveButton" class="cpu-allocation-actions row items-center justify-end no-wrap">
      <p v-if="message" class="cpu-allocation-message text-negative q-mb-none" role="alert">{{ message }}</p>
      <runai-btn
        aid="save-cpu-allocation"
        flat
        color="primary"
        label="Save"
        :loading="saving || resourcesPending"
        :disable="!isDirty || hasError || resourcesLoadFailed"
        @click="saveFromCard"
      />
    </div>
    <p v-else-if="message" class="cpu-allocation-message text-negative" role="alert">{{ message }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from "vue";
import RunaiBtn from "@/components/common/runai-btn/runai-btn.vue";
import { CpuQuotaInput } from "@/components/org-unit/v2/common/cpu-quota-input";
import { CpuMemoryQuotaInput } from "@/components/org-unit/v2/common/cpu-memory-quota-input";
import { useCpuQuotaValidation } from "@/composables/org-unit/use-cpu-quota-validation.composable";
import { CPU_VALUE_FACTOR, EQuotaEntity } from "@/models/resource.model";
import { EQuotaInputState } from "@/models/org-unit.model";
import type { INodePoolTotals } from "@/models/org-unit-forms.model";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { extractErrorMessages } from "@/utils/error-alert.util";
import { Units } from "@/swagger-models/org-unit-service-client";
import type {
  AggregatedResources,
  QuotaStatusNodePool,
  Resources,
  ResourcesGpu,
} from "@/swagger-models/org-unit-service-client";

export interface ICpuStepResources extends Omit<Resources, "gpu"> {
  gpu?: Partial<ResourcesGpu>;
}

export interface Props {
  entityType?: EQuotaEntity;
  orgUnitId: string;
  nodePoolId: string;
  nodePoolName: string;
  resources?: ICpuStepResources[];
  // Projects only: the department's resources, which the project's quota is checked against.
  parentResources?: Resources[] | null;
  nodePoolQuotaStatuses?: QuotaStatusNodePool[] | null;
  subordinateResources?: AggregatedResources[] | null;
  nodePoolTotals?: INodePoolTotals | null;
  readOnly?: boolean;
  isOnlyNodePool?: boolean;
  resourcesPending?: boolean;
  resourcesLoadFailed?: boolean;
}

const props = withDefaults(defineProps<Props>(), {
  entityType: EQuotaEntity.department,
  resources: () => [],
  parentResources: null,
  nodePoolQuotaStatuses: null,
  subordinateResources: null,
  nodePoolTotals: null,
  readOnly: false,
  isOnlyNodePool: false,
  resourcesPending: false,
  resourcesLoadFailed: false,
});

const emit = defineEmits<{ saved: []; "retry-resources": [] }>();

interface ISnapshot {
  cpu: number | null;
  memory: number | null;
  memoryUnit: Units;
}

const UNLIMITED = -1;
const savedResource = computed(() => props.resources.find((resource) => resource.nodePool?.id === props.nodePoolId));
const isUnlimited = (value: number | null | undefined) => value == null || value === -1;
const resourcesSnapshot = computed<ISnapshot>(() => {
  const cpu = savedResource.value?.cpu?.deserved;
  const memory = savedResource.value?.memory?.deserved;
  return {
    cpu: isUnlimited(cpu) ? null : (cpu as number) / CPU_VALUE_FACTOR,
    memory: isUnlimited(memory) ? null : (memory as number),
    // The server reads a missing unit as MiB, as does the empty department model.
    memoryUnit: savedResource.value?.memory?.units || Units.Mib,
  };
});

// What this step last saved, until the form's copy of the department catches up with it.
const savedSnapshot = ref<ISnapshot>();
const snapshot = computed(() => savedSnapshot.value ?? resourcesSnapshot.value);

const cpuQuota = ref<number | null>(null);
const memoryQuota = ref<number | null>(null);
const memoryUnit = ref<Units>(Units.Mib);
const saving = ref(false);
const message = ref("");

const normalized = (value: number | null) => (isUnlimited(value) ? null : value);
const isEditedFrom = (base: ISnapshot) =>
  normalized(cpuQuota.value) !== base.cpu ||
  normalized(memoryQuota.value) !== base.memory ||
  memoryUnit.value !== base.memoryUnit;
const isDirty = computed(() => isEditedFrom(snapshot.value));

function discard(): void {
  cpuQuota.value = snapshot.value.cpu;
  memoryQuota.value = snapshot.value.memory;
  memoryUnit.value = snapshot.value.memoryUnit;
  message.value = "";
}

const isSameSnapshot = (a: ISnapshot, b: ISnapshot) =>
  a.cpu === b.cpu && a.memory === b.memory && a.memoryUnit === b.memoryUnit;

// The parent reloads the department after a save and recomputes its resources on unrelated changes, so the inputs
// follow them only when they bring new values and the user hasn't started another edit. Resources that still hold
// the pre-save values (a failed reload) leave what this step saved in place.
watch(
  resourcesSnapshot,
  (next, previous) => {
    if (!previous) return discard();
    if (isSameSnapshot(next, previous)) return;
    if (savedSnapshot.value && isSameSnapshot(next, savedSnapshot.value)) {
      savedSnapshot.value = undefined;
      return;
    }
    const hasEdits = isEditedFrom(savedSnapshot.value ?? previous);
    savedSnapshot.value = undefined;
    if (!hasEdits) discard();
  },
  { immediate: true, deep: true },
);

watch([cpuQuota, memoryQuota, memoryUnit], () => (message.value = ""));

const nodePoolName = computed(() => props.nodePoolName);
const { cpuQuotaState, cpuQuotaMessage, memoryQuotaState, memoryQuotaMessage } = useCpuQuotaValidation({
  entityType: props.entityType,
  nodePoolName,
  cpuQuota,
  memoryQuota,
  memoryUnit,
  parentResources: () => props.parentResources,
  nodePoolQuotaStatuses: () => props.nodePoolQuotaStatuses,
  subordinateResources: () => props.subordinateResources,
  nodePoolTotals: () => props.nodePoolTotals,
});

// The shared hint breaks after each sentence; this step's design runs it as one paragraph.
const flowing = (text: string) => text.replace(/<br>/g, "");

const hasError = computed(
  () => cpuQuotaState.value === EQuotaInputState.Error || memoryQuotaState.value === EQuotaInputState.Error,
);

const description = computed(() =>
  props.isOnlyNodePool
    ? `Set the CPU quota for the ${props.entityType}`
    : `Set the CPU quota for the ${props.entityType} in the selected node pool`,
);
const savesInFooter = computed(() => !props.readOnly && props.isOnlyNodePool);
const showSaveButton = computed(() => !props.readOnly && !savesInFooter.value);

// Matches orgUnitUtil.alignCpuAndMemoryLimitsByGpu: without GPU over-quota, CPU and memory are capped at their quota.
const isGpuOverQuotaEnabled = computed(() => {
  const limit = savedResource.value?.gpu?.limit;
  return isUnlimited(limit) || (limit as number) > (savedResource.value?.gpu?.deserved ?? 0);
});

// The server skips a null quota or limit instead of clearing it, so unlimited is sent as -1. The limits are sent so
// a stored one doesn't outlive a quota or unit change; weights aren't, the server derives a fixed one from the quota.
function patchRequest() {
  const cpu = normalized(cpuQuota.value);
  const memory = normalized(memoryQuota.value);
  const cpuDeserved = cpu === null ? UNLIMITED : Math.round(cpu * CPU_VALUE_FACTOR);
  const memoryDeserved = memory === null ? UNLIMITED : memory;
  return {
    orgUnitId: props.orgUnitId,
    nodePoolId: props.nodePoolId,
    resources: {
      cpu: { deserved: cpuDeserved, limit: isGpuOverQuotaEnabled.value ? UNLIMITED : cpuDeserved },
      memory: {
        deserved: memoryDeserved,
        limit: isGpuOverQuotaEnabled.value ? UNLIMITED : memoryDeserved,
        units: memoryUnit.value,
      },
    },
  };
}

const INVALID_MESSAGE = "Fix the CPU quota before saving.";
const RESOURCES_PENDING_MESSAGE = "Wait for the latest GPU allocation to load before saving.";
const RESOURCES_LOAD_FAILED_MESSAGE =
  "The latest GPU allocation couldn't be loaded, so the CPU quota can't be saved yet.";

watch(
  () => props.resourcesPending,
  (pending) => {
    if (!pending && message.value === RESOURCES_PENDING_MESSAGE) message.value = "";
  },
);

function showInvalid(): void {
  if (hasError.value) message.value = INVALID_MESSAGE;
}

// The card's Save and the unsaved-changes dialog can both ask to save; they share one request.
let pendingSave: Promise<void> | undefined;
function save(): Promise<void> {
  pendingSave ??= runSave().finally(() => (pendingSave = undefined));
  return pendingSave;
}

async function runSave(): Promise<void> {
  if (props.readOnly || !isDirty.value) return;
  if (hasError.value) {
    message.value = INVALID_MESSAGE;
    throw new Error(message.value);
  }
  if (props.resourcesPending || props.resourcesLoadFailed) {
    if (props.resourcesPending) message.value = RESOURCES_PENDING_MESSAGE;
    throw new Error(props.resourcesPending ? RESOURCES_PENDING_MESSAGE : RESOURCES_LOAD_FAILED_MESSAGE);
  }
  saving.value = true;
  message.value = "";
  try {
    const batchPatch =
      props.entityType === EQuotaEntity.project
        ? orgUnitService.batchPatchProjectNodePoolResources
        : orgUnitService.batchPatchDepartmentNodePoolResources;
    const result = await batchPatch({ patchRequests: [patchRequest()] }, { resolveRowFailures: true });
    const failure = result.failed?.[0];
    if (failure) throw new Error(failure.message || "The CPU quota wasn't saved.");
    savedSnapshot.value = {
      cpu: normalized(cpuQuota.value),
      memory: normalized(memoryQuota.value),
      memoryUnit: memoryUnit.value,
    };
    emit("saved");
  } catch (error) {
    message.value = extractErrorMessages(error, "The CPU quota wasn't saved.").join("; ");
    throw error;
  } finally {
    saving.value = false;
  }
}

async function saveFromCard(): Promise<void> {
  await save().catch(() => undefined);
}

defineExpose({ save, discard, showInvalid, isDirty, savesInFooter });
</script>

<style scoped lang="scss">
.cpu-allocation-content {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--space-xl);
  padding: var(--space-l) var(--space-m);
}

.cpu-allocation-description {
  display: flex;
  align-items: center;
  min-height: 42px;
  margin: 0;
}

.cpu-allocation-content :deep(.q-field) {
  width: 180px;
}

.cpu-allocation-content :deep(.q-select) {
  width: 60px;
}

.cpu-allocation-content :deep(.q-placeholder::placeholder) {
  color: var(--b-text-main);
}

// Keeps the message under the number input instead of running under the unit select.
.cpu-allocation-content :deep(.quota-message) {
  width: 180px;
  min-width: 0;
  margin-top: 7px;
}

.cpu-allocation-actions {
  gap: var(--space-m);
  height: 48px;
  padding: 0 var(--space-m);
  border-top: 1px solid var(--border-subtle);
}

.cpu-allocation-actions :deep(.q-btn) {
  min-height: 38px;
  padding: 0 10px;
}

.cpu-allocation-message {
  margin: 0;
  padding: 0 var(--space-m) var(--space-m);
}

.cpu-allocation-actions .cpu-allocation-message {
  padding: 0;
}
</style>
