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
    </div>
    <div v-if="showSaveButton" class="cpu-allocation-actions row items-center justify-end no-wrap">
      <p v-if="message" class="cpu-allocation-message text-negative q-mb-none" role="alert">{{ message }}</p>
      <!-- By design, Save stays enabled without edits. The save handler skips unchanged data. -->
      <runai-btn
        aid="save-cpu-allocation"
        flat
        color="primary"
        label="Save"
        :loading="saving || resourcesPending"
        :disable="hasError || resourcesPending || resourcesLoadFailed"
        @click="saveFromCard"
      />
    </div>
    <p v-else-if="message" class="cpu-allocation-message text-negative" role="alert">{{ message }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useQuasar } from "quasar";
import { alertUtil } from "@/utils/alert.util/alert.util";
import RunaiBtn from "@/components/common/runai-btn/runai-btn.vue";
import { CpuQuotaInput } from "@/components/org-unit/v2/common/cpu-quota-input";
import { CpuMemoryQuotaInput } from "@/components/org-unit/v2/common/cpu-memory-quota-input";
import { useCpuQuotaValidation } from "@/composables/org-unit/use-cpu-quota-validation.composable";
import { CPU_VALUE_FACTOR, EQuotaEntity } from "@/models/resource.model";
import { EQuotaInputState } from "@/models/org-unit.model";
import type { INodePoolTotals } from "@/models/org-unit-forms.model";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { extractErrorMessages } from "@/utils/error-alert.util";
import { filterUtil } from "@/utils/filter.util/filter.util";
import {
  DepartmentNodePoolResourcesFilterSortFields,
  ProjectNodePoolResourcesFilterSortFields,
  Units,
} from "@/swagger-models/org-unit-service-client";
import type {
  AggregatedResources,
  QuotaStatusNodePool,
  Resources,
  ResourcesGpu,
  ResourcesPerNodePool,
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

const $q = useQuasar();
const emit = defineEmits<{ saved: [] }>();

interface ISnapshot {
  cpu: number | null;
  memory: number | null;
  memoryUnit: Units;
}

const UNLIMITED = -1;
const savedResource = computed(() => props.resources.find((resource) => resource.nodePool?.id === props.nodePoolId));
const isUnlimited = (value: number | null | undefined) => value == null || value === -1;
const snapshotOf = (resource?: Pick<Resources, "cpu" | "memory">): ISnapshot => {
  const cpu = resource?.cpu?.deserved;
  const memory = resource?.memory?.deserved;
  return {
    cpu: isUnlimited(cpu) ? null : (cpu as number) / CPU_VALUE_FACTOR,
    memory: isUnlimited(memory) ? null : (memory as number),
    // The server reads a missing unit as MiB, as does the empty department model.
    memoryUnit: resource?.memory?.units || Units.Mib,
  };
};
const resourcesSnapshot = computed<ISnapshot>(() => snapshotOf(savedResource.value));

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
const isGpuOverQuotaEnabled = (gpu?: { deserved?: number | null; limit?: number | null } | null) =>
  isUnlimited(gpu?.limit) || (gpu?.limit as number) > (gpu?.deserved ?? 0);

// The limits follow the GPU maximum, and another tab or an earlier save in this one may have changed the GPU, CPU
// or memory since this step loaded. So the request waits for this tab's earlier writes and is built from the row as
// saved now. Every org unit has a row in each of its cluster's node pools, so an empty result is a failed lookup.
async function loadLatestResources() {
  await orgUnitService.nodePoolResourcesWritesSettled();
  const isProject = props.entityType === EQuotaEntity.project;
  const fields = isProject ? ProjectNodePoolResourcesFilterSortFields : DepartmentNodePoolResourcesFilterSortFields;
  const filterBy = [
    filterUtil.getEqualsFilterString(fields.NodePoolId, props.nodePoolId),
    filterUtil.getEqualsFilterString(fields.OrgUnitId, props.orgUnitId),
  ];
  const page = isProject
    ? await orgUnitService.getProjectNodePoolResources(
        filterBy,
        ProjectNodePoolResourcesFilterSortFields.OrgUnitId,
        "asc",
        0,
        1,
      )
    : await orgUnitService.getDepartmentNodePoolResources(
        filterBy,
        DepartmentNodePoolResourcesFilterSortFields.OrgUnitId,
        "asc",
        0,
        1,
      );
  const row = page.nodePoolResources[0];
  if (!row)
    throw new Error(`The ${props.entityType}'s saved allocation in this node pool couldn't be loaded. Try again.`);
  return row;
}

// Only the fields the user changed take the typed values; the others keep their latest saved values.
function valuesToSave(latest: ResourcesPerNodePool, typed: ISnapshot, loaded: ISnapshot): ISnapshot {
  const saved = snapshotOf(latest);
  const isMemoryEdited = typed.memory !== loaded.memory || typed.memoryUnit !== loaded.memoryUnit;
  return {
    cpu: typed.cpu !== loaded.cpu ? typed.cpu : saved.cpu,
    memory: isMemoryEdited ? typed.memory : saved.memory,
    memoryUnit: isMemoryEdited ? typed.memoryUnit : saved.memoryUnit,
  };
}

// The server skips a null quota or limit instead of clearing it, so unlimited is sent as -1. The limits are sent so
// a stored one doesn't outlive a quota or unit change; weights aren't, the server derives a fixed one from the quota.
function patchRequest(values: ISnapshot, gpu?: { deserved?: number | null; limit?: number | null } | null) {
  const cpuDeserved = values.cpu === null ? UNLIMITED : Math.round(values.cpu * CPU_VALUE_FACTOR);
  const memoryDeserved = values.memory === null ? UNLIMITED : values.memory;
  const isOverQuota = isGpuOverQuotaEnabled(gpu);
  return {
    orgUnitId: props.orgUnitId,
    nodePoolId: props.nodePoolId,
    resources: {
      cpu: { deserved: cpuDeserved, limit: isOverQuota ? UNLIMITED : cpuDeserved },
      memory: {
        deserved: memoryDeserved,
        limit: isOverQuota ? UNLIMITED : memoryDeserved,
        units: values.memoryUnit,
      },
    },
  };
}

const INVALID_MESSAGE = "Fix the CPU quota before saving.";
const RESOURCES_PENDING_MESSAGE = "Wait for the latest GPU allocation to load before saving.";
const RESOURCES_LOAD_FAILED_MESSAGE =
  "The latest GPU allocation couldn't be loaded, so the CPU quota can't be saved yet. Try refreshing the page.";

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
    const typed: ISnapshot = {
      cpu: normalized(cpuQuota.value),
      memory: normalized(memoryQuota.value),
      memoryUnit: memoryUnit.value,
    };
    const loaded = snapshot.value;
    const { resources: latest, orgUnitName } = await loadLatestResources();
    const values = valuesToSave(latest, typed, loaded);
    const result = await batchPatch({ patchRequests: [patchRequest(values, latest.gpu)] }, { resolveRowFailures: true });
    const failure = result.failed?.[0];
    if (failure) throw new Error(failure.message || "The CPU quota wasn't saved.");
    savedSnapshot.value = values;
    // Unedited fields were saved with their latest values; an input the user changed while saving keeps the change.
    if (normalized(cpuQuota.value) === typed.cpu) cpuQuota.value = values.cpu;
    if (normalized(memoryQuota.value) === typed.memory && memoryUnit.value === typed.memoryUnit) {
      memoryQuota.value = values.memory;
      memoryUnit.value = values.memoryUnit;
    }
    const label = props.entityType === EQuotaEntity.project ? "Project" : "Department";
    $q.notify(alertUtil.getSuccess(`${label} ${orgUnitName} saved`, { group: false }));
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

.cpu-allocation-content :deep(.q-input) {
  .q-field__control {
    height: auto;
  }

  .q-field__label {
    top: 0;
    transform: none;
    font-size: 12px;
    line-height: 17px;
  }

  .q-field__native {
    padding: 22px 0 10px;
    line-height: 21px;
  }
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

.cpu-allocation-message {
  margin: 0;
  padding: 0 var(--space-m) var(--space-m);
}

.cpu-allocation-actions .cpu-allocation-message {
  padding: 0;
}
</style>
