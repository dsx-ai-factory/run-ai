<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <div ref="stepRef" class="gpu-allocation-step" :aid="`department-gpu-allocation-${nodePoolName}`">
    <div class="capacity-overview">
      <div class="capacity-label text-b-subtitle1">Total node pool capacity</div>
      <div class="capacity" aid="pool-gpu-capacity">
        <q-skeleton
          v-if="isCapacityLoading"
          type="text"
          width="72px"
          height="32px"
          aid="pool-gpu-capacity-loading"
          aria-label="Loading node pool capacity"
        />
        <template v-else>
          <span class="capacity-number">{{ capacityLabel }}</span> <span class="capacity-unit">GPUs</span>
        </template>
      </div>
    </div>
    <runai-section-title flat class="capacity-description" :title="description" />
    <q-banner v-if="loadError" class="text-negative" role="alert"
      >{{ loadError
      }}<template #action><runai-btn aid="retry-gpu-allocation" flat label="Retry" @click="refresh" /></template
    ></q-banner>
    <node-pool-department-table
      :pool-id="nodePoolId"
      :department-pages="departmentPages"
      :rows="rows"
      :baseline-rows="rows"
      :draft="draft"
      :aggregates="aggregates"
      :ranks="ranks"
      :rank-counts="rankCounts"
      :capacity="resources?.gpus"
      :readonly="readOnly || saving"
      :can-view="permissions.view"
      :settings-open="showSettings"
      :can-discard="isDirty"
      :totals-complete="totalsComplete"
      :raw-weights-available="capabilities?.adjustableWeights === true"
      :can-edit-department="canEditDepartment"
      :loading="loading"
      :has-error="!!loadError"
      :search-term="search"
      :rank-filter="rank"
      :load-quota-context="loadQuotaContext"
      :current-department-id="departmentId"
      hide-new-department
      :own-row-only="ownRowOnly"
      settings-readonly
      :loading-rows="loadingRows"
      @edit="applyEdit"
      @search="search = $event"
      @filter-rank="rank = $event"
      @discard="discard"
      @advanced-settings="showSettings = !showSettings"
      @close-settings="showSettings = false"
    >
      <template #settings
        ><node-pool-scheduling-settings
          v-if="showSettings"
          :draft="draft"
          readonly
          :saved-max-allocation="!!capabilities?.limits"
          :saved-cpu-quota="!!capabilities?.cpuQuota"
          @close="showSettings = false"
      /></template>
    </node-pool-department-table>
    <div v-if="showSaveButton" class="gpu-allocation-actions row items-center justify-end no-wrap">
      <p v-if="message" class="gpu-allocation-message text-negative q-mb-none" role="alert">{{ message }}</p>
      <runai-btn
        aid="save-gpu-allocation"
        flat
        color="primary"
        label="Save"
        :loading="saving"
        :disable="!isDirty || !!validationError || loading"
        @click="saveFromCard"
      />
    </div>
    <p v-else-if="message" class="gpu-allocation-message text-negative" role="alert">{{ message }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, toRef, watch } from "vue";
import RunaiBtn from "@/components/common/runai-btn/runai-btn.vue";
import { RunaiSectionTitle } from "@/components/common/runai-section-title";
import { NodePoolDepartmentTable } from "@/components/org-unit/v2/common/node-pool-department-table";
import { NodePoolSchedulingSettings } from "@/components/node-pools/node-pool-scheduling-settings";
import { useNodePoolSchedulingData } from "@/composables/node-pool/use-node-pool-scheduling-data.composable";
import {
  createSchedulingDraft,
  isDepartmentLimitBelowQuota,
  toSchedulingCapabilities,
  type IDepartmentSchedulingEdit,
  type SchedulingDraft,
  NODE_POOL_RESOURCES_PATCH_BATCH_SIZE,
} from "@/models/node-pool-scheduling.model";
import { ENTITY_PRIORITY_SELECT_OPTIONS } from "@/models/org-unit.model";
import { getGpuSchedulingFields } from "@/models/scheduling-mode.model";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import type { IDepartmentPoolValues } from "@/components/org-unit/v2/common/node-pool-department-table/node-pool-department-table.util";
import { savedSchedulingDraft } from "@/utils/node-pool-scheduling.util/saved-scheduling-draft.util";
import {
  DepartmentNodePoolResourcesFilterSortFields,
  type DepartmentNodePoolResources,
  type FailedNodePoolResourcesPatchRequest,
} from "@/swagger-models/org-unit-service-client";
import type { Nodepool, NodepoolMinimal } from "@/swagger-models/cluster-service-client";
import { buildDepartmentSchedulingPatches } from "@/utils/node-pool-scheduling.util/node-pool-scheduling-save.util";
import { extractErrorMessages } from "@/utils/error-alert.util";
import { filterUtil } from "@/utils/filter.util/filter.util";

export interface Props {
  departmentId: string;
  nodePoolId: string;
  nodePoolName: string;
  readOnly?: boolean;
  isOnlyNodePool?: boolean;
  // The pool's settings from the node pool list, so the columns are right before the pool itself loads.
  minimalNodePool?: NodepoolMinimal;
  // Rows the previous pool's table showed; pools list the same departments, so the placeholder keeps the height.
  loadingRows?: number;
}

const props = withDefaults(defineProps<Props>(), { readOnly: false, isOnlyNodePool: false, loadingRows: 5 });

const emit = defineEmits<{
  "update:department-values": [nodePoolName: string, values: IDepartmentPoolValues | undefined];
  "update:table-rows": [count: number];
  saved: [];
}>();

const {
  snapshot: pool,
  baselineRows,
  departmentPages,
  aggregates,
  rankCounts,
  resources,
  permissions,
  totalsComplete,
  canEditDepartment,
  loadError,
  loading,
  search,
  rank,
  refresh,
  loadQuotaContext,
} = useNodePoolSchedulingData(toRef(props, "nodePoolId"), {
  fallbackPool: () => props.minimalNodePool as Nodepool | undefined,
});

const ranks = ENTITY_PRIORITY_SELECT_OPTIONS.map((option) => option.value).reverse();
const showSettings = ref(false);
const saving = ref(false);
const saveError = ref("");

// Unknown capacity reads as Unlimited, so don't show that while the pool is still loading it.
const isCapacityLoading = computed(() => loading.value && resources.value?.gpus == null);
// Unlimited means the total is unknown to this user; a failed load is not the same and reads as Unknown.
const capacityLabel = computed(() => {
  if (resources.value?.gpus != null) return String(resources.value.gpus);
  return loadError.value ? "Unknown" : "Unlimited";
});
const description = computed(() =>
  props.isOnlyNodePool
    ? "Set how GPU capacity is split between departments"
    : "Set how GPU capacity is split between departments in this node pool",
);

const capabilities = computed(() => pool.value?.schedulingCapabilities ?? props.minimalNodePool?.schedulingCapabilities);

const savedDraft = computed<SchedulingDraft>(() =>
  savedSchedulingDraft(capabilities.value, pool.value?.schedulingConfiguration),
);
const draft = ref<SchedulingDraft>(savedDraft.value);
// Reloading the same pool after a save returns a new object; new settings refresh the draft's settings, and only
// a different pool drops the department edits, so rejected and unsent ones stay for a retry.
watch(
  () => JSON.stringify([pool.value?.id, capabilities.value, pool.value?.schedulingConfiguration]),
  (_, previous) => {
    const samePool = JSON.parse(previous ?? "[]")[0] === pool.value?.id;
    const departments = samePool ? draft.value.departments : {};
    draft.value = { ...createSchedulingDraft(savedDraft.value), departments };
  },
);

// The department being edited may sit beyond the loaded pages; fetch its row so it can lead the table.
// Checked after every completed load: a reload can replace the pages that held it, and with minimal pool
// access the pool object is reused, so the pool alone doesn't show that a load happened.
const currentRow = ref<DepartmentNodePoolResources>();
let currentRowRequest = 0;
watch(
  [pool, loading],
  async ([loadedPool, isLoading]) => {
    if (isLoading) return;
    const request = ++currentRowRequest;
    if (!loadedPool || baselineRows.value.some((row) => row.orgUnitId === props.departmentId)) {
      currentRow.value = undefined;
      return;
    }
    try {
      const page = await orgUnitService.getDepartmentNodePoolResources(
        [
          filterUtil.getEqualsFilterString(DepartmentNodePoolResourcesFilterSortFields.ClusterId, loadedPool.clusterId),
          filterUtil.getEqualsFilterString(DepartmentNodePoolResourcesFilterSortFields.NodePoolId, loadedPool.id),
          filterUtil.getEqualsFilterString(DepartmentNodePoolResourcesFilterSortFields.OrgUnitId, props.departmentId),
        ],
        DepartmentNodePoolResourcesFilterSortFields.OrgUnitId,
        "asc",
        0,
        1,
      );
      if (request === currentRowRequest) currentRow.value = page.nodePoolResources[0];
    } catch {
      if (request === currentRowRequest) currentRow.value = undefined;
    }
  },
  { immediate: true },
);
// The separately fetched row can arrive after the list already includes it; counting it twice skews the totals.
const rows = computed(() =>
  currentRow.value && !baselineRows.value.some((row) => row.orgUnitId === currentRow.value?.orgUnitId)
    ? [currentRow.value, ...baselineRows.value]
    : baselineRows.value,
);

const stepRef = ref<HTMLElement>();
watch(
  () => loading.value,
  async (isLoading) => {
    if (isLoading) return;
    await nextTick();
    const count = stepRef.value?.querySelectorAll(".scheduling-table tbody tr").length ?? 0;
    if (count) emit("update:table-rows", count);
  },
);

const isDirty = computed(() => Object.keys(draft.value.departments).length > 0);

function applyEdit(edit: IDepartmentSchedulingEdit): void {
  if (saving.value || props.readOnly) return;
  const next = { ...draft.value.departments[edit.id], ...edit };
  if (edit.weight !== undefined) delete next.weightFromQuota;
  const saved = rows.value.find((row) => row.orgUnitId === edit.id);
  if (saved) {
    if (next.rank === saved.rank) delete next.rank;
    if (next.quota === saved.resources.gpu?.deserved) delete next.quota;
    if (pool.value?.schedulingCapabilities?.adjustableWeights && next.weight === saved.resources.gpu?.overQuotaWeight)
      delete next.weight;
    if ((next.limit ?? -1) === (saved.resources.gpu?.limit ?? -1)) delete next.limit;
  }
  if (Object.keys(next).length === 1) delete draft.value.departments[edit.id];
  else draft.value.departments[edit.id] = next;
}

const validationError = computed(() => {
  if (!pool.value) return "";
  try {
    buildDepartmentSchedulingPatches(pool.value, draft.value);
  } catch (error) {
    return extractErrorMessages(error).join("; ");
  }
  const fields = getGpuSchedulingFields(toSchedulingCapabilities(draft.value));
  for (const edit of Object.values(draft.value.departments)) {
    if (canEditDepartment(edit.id) === false)
      return "You do not have permission to update one of the edited departments.";
    const original = rows.value.find((row) => row.orgUnitId === edit.id)?.resources.gpu;
    const quota = edit.quota ?? original?.deserved;
    const limit = edit.limit === undefined ? original?.limit : edit.limit;
    if (fields.guaranteedGpus && fields.maxGpuAllocation && isDepartmentLimitBelowQuota(limit, quota))
      return "Maximum allocation must be at least guaranteed GPUs.";
  }
  return "";
});

const message = computed(() => saveError.value || (isDirty.value ? validationError.value : ""));
watch(draft, () => (saveError.value = ""), { deep: true });

// A user who can read only this department in the cluster sees just its row; the form's footer saves it then.
const ownRowOnly = computed(
  () =>
    !loading.value &&
    totalsComplete.value === false &&
    rows.value.length > 0 &&
    rows.value.every((row) => row.orgUnitId === props.departmentId),
);
const showSaveButton = computed(() => !props.readOnly && permissions.value.view && !ownRowOnly.value);

const currentDepartmentValues = computed<IDepartmentPoolValues | undefined>(() => {
  const row = rows.value.find((candidate) => candidate.orgUnitId === props.departmentId);
  if (!row) return undefined;
  const edit = draft.value.departments[props.departmentId];
  const gpu = row.resources.gpu;
  return {
    quota: edit?.quota ?? gpu?.deserved ?? undefined,
    rank: edit?.rank ?? row.rank,
    weight: edit?.weight ?? gpu?.overQuotaWeight ?? undefined,
    limit: edit?.limit !== undefined ? edit.limit : gpu?.limit,
  };
});
// Until the rows load, the summary keeps the department's saved values for this pool.
watch(
  [currentDepartmentValues, loading],
  ([values, isLoading]) => {
    if (!isLoading) emit("update:department-values", props.nodePoolName, values);
  },
  { immediate: true },
);

async function validateProjectQuotas(): Promise<void> {
  if (!getGpuSchedulingFields(toSchedulingCapabilities(draft.value)).guaranteedGpus) return;
  for (const edit of Object.values(draft.value.departments)) {
    if (edit.quota === undefined) continue;
    const context = await loadQuotaContext(edit.id);
    if (context.enforceChildQuota && (context.childQuotaSum == null || edit.quota < context.childQuotaSum))
      throw new Error("Guaranteed GPUs cannot be below the child project quota sum.");
  }
}

// Rejects with the reason when anything stays unsaved; saved rows leave the draft either way.
let pendingSave: Promise<void> | undefined;

// The card's Save and the unsaved-changes dialog can both ask to save; they share one request.
function save(): Promise<void> {
  pendingSave ??= runSave().finally(() => (pendingSave = undefined));
  return pendingSave;
}

// Saved rows leave the draft batch by batch, so failed rows and rows a failed request never sent stay for a retry.
async function runSave(): Promise<void> {
  if (!pool.value || !isDirty.value) return;
  if (validationError.value) throw new Error(validationError.value);
  saving.value = true;
  saveError.value = "";
  const failed: FailedNodePoolResourcesPatchRequest[] = [];
  let anyBatchSent = false;
  try {
    await validateProjectQuotas();
    const patchRequests = buildDepartmentSchedulingPatches(pool.value, draft.value);
    try {
      for (let start = 0; start < patchRequests.length; start += NODE_POOL_RESOURCES_PATCH_BATCH_SIZE) {
        const batch = patchRequests.slice(start, start + NODE_POOL_RESOURCES_PATCH_BATCH_SIZE);
        const result = await orgUnitService.batchPatchDepartmentNodePoolResources({ patchRequests: batch });
        anyBatchSent = true;
        const failedIds = new Set((result.failed ?? []).map((failure) => failure.payload?.orgUnitId));
        for (const row of batch) if (!failedIds.has(row.orgUnitId)) delete draft.value.departments[row.orgUnitId];
        failed.push(...(result.failed ?? []));
      }
    } finally {
      await refresh();
      if (anyBatchSent) emit("saved");
    }
    if (failed.length) {
      throw new Error(
        `Some departments weren't saved: ${failed.map((failure) => `${departmentName(failure.payload?.orgUnitId)}: ${failure.message || "unknown error"}`).join("; ")}`,
      );
    }
  } catch (error) {
    saveError.value = extractErrorMessages(error, "Could not save GPU allocation.").join("; ");
    throw error;
  } finally {
    saving.value = false;
  }
}

function departmentName(id?: string): string {
  return rows.value.find((row) => row.orgUnitId === id)?.orgUnitName ?? id ?? "Unknown department";
}

async function saveFromCard(): Promise<void> {
  await save().catch(() => undefined);
}

function discard(): void {
  draft.value = createSchedulingDraft(savedDraft.value);
  saveError.value = "";
}

defineExpose({ save, discard, isDirty, savesInFooter: computed(() => !props.readOnly && ownRowOnly.value) });
</script>

<style scoped lang="scss">
.gpu-allocation-step {
  display: flex;
  flex-direction: column;
  gap: var(--space-m);

  // The node pool flow keeps space under the table for its own footer; here the Save row follows directly.
  :deep(.department-table-content) {
    padding-bottom: 0;
  }
}

.capacity-overview {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 18px 20px 0;
}

.capacity-label {
  color: var(--b-text-sub);
}

.capacity {
  display: flex;
  align-items: flex-end;
  gap: var(--space-s);
}

.capacity-number {
  font-size: 24px;
  font-weight: 600;
  line-height: 32px;
  letter-spacing: 0.0703px;
  color: var(--b-text-main);
}

.capacity-unit {
  font-size: 14px;
  font-weight: 500;
  line-height: 20px;
  letter-spacing: -0.1504px;
}

.capacity-description {
  padding: 0 17px;
}

.gpu-allocation-actions {
  gap: var(--space-m);
  height: 60px;
  margin-top: calc(-1 * var(--space-m));
  padding: 0 var(--space-m);
}

.gpu-allocation-message {
  margin: 0;
  padding: 0 var(--space-m) var(--space-m);
}

.gpu-allocation-actions .gpu-allocation-message {
  padding: 0;
}
</style>
