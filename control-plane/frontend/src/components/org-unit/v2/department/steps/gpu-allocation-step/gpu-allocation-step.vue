<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <div ref="stepRef" class="gpu-allocation-step" :aid="`department-gpu-allocation-${nodePoolName}`">
    <capacity-overview
      aid="pool-gpu-capacity"
      :title="capacityHeader.title"
      :value="capacityHeader.value"
      :tooltip="capacityHeader.tooltip"
      :loading="isCapacityLoading"
      loading-label="Loading node pool capacity"
    />
    <runai-section-title flat class="capacity-description" :title="description" />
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
      :totals-complete="totalsComplete"
      :raw-weights-available="capabilities?.adjustableWeights === true"
      :saved-capabilities="capabilities"
      :can-edit-department="canEditDepartment"
      :loading="loading"
      :has-error="!!loadError"
      :show-error-state="showsErrorState"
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
        :disable="!(isDirty || isOrderDirty) || !!validationError || loading"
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
import { useOrgUnitSchedulingEdits } from "@/composables/org-unit/use-org-unit-scheduling-edits.composable";
import { CapacityOverview } from "@/components/org-unit/v2/common/capacity-overview";
import {
  ECapacityHeaderTitle,
  adjustableSchedulerWeight,
  EOrgUnitSchedulingEntity,
  WEIGHT_SHARE_CAPACITY_TOOLTIP,
  schedulingTotalsWithEdits,
  toSchedulingCapabilities,
  weightShareOfCapacity,
  type SchedulingDraft,
} from "@/models/node-pool-scheduling.model";
import { ENTITY_PRIORITY_SELECT_OPTIONS } from "@/models/org-unit.model";
import { getGpuSchedulingFields } from "@/models/scheduling-mode.model";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import type { IDepartmentPoolValues } from "@/components/org-unit/v2/common/node-pool-department-table/node-pool-department-table.util";
import { savedSchedulingDraft } from "@/utils/node-pool-scheduling.util/saved-scheduling-draft.util";
import {
  DepartmentNodePoolResourcesFilterSortFields,
  type DepartmentNodePoolResources,
} from "@/swagger-models/org-unit-service-client";
import type { Nodepool, NodepoolMinimal } from "@/swagger-models/cluster-service-client";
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
  // The pool order is edited in the form's node pool list, but this card's Save saves it too.
  isOrderDirty?: boolean;
  saveOrder?: () => Promise<void>;
}

const props = withDefaults(defineProps<Props>(), {
  readOnly: false,
  isOnlyNodePool: false,
  loadingRows: 5,
  isOrderDirty: false,
  saveOrder: undefined,
});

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

// A missing capacity reads as Unlimited and a missing department row as Unknown, so show neither while they load.
const isCapacityLoading = computed(
  () =>
    (loading.value && (resources.value?.gpus == null || !currentDepartmentValues.value)) || isCurrentRowLoading.value,
);
// Unlimited means the total is unknown to this user; a failed load is not the same and reads as Unknown.
const capacityLabel = computed(() => {
  if (resources.value?.gpus != null) return String(resources.value.gpus);
  return loadError.value ? "Unknown" : "Unlimited";
});
const capacityHeader = computed(() => {
  const fields = toSchedulingCapabilities(draft.value);
  const values = currentDepartmentValues.value;
  if (getGpuSchedulingFields(fields).guaranteedGpus) {
    const quota = values?.quota;
    const department = quota == null ? "Unknown" : quota < 0 ? "Unlimited" : String(quota);
    return { title: ECapacityHeaderTitle.Department, value: `${department}/${capacityLabel.value}` };
  }
  if (!fields.ranks && totalsComplete.value) {
    const weightsSum = schedulingTotalsWithEdits(
      aggregates.value,
      departmentBaseline.value,
      draft.value.departments,
      false,
    ).all?.weightsSum;
    const share = weightShareOfCapacity(
      values ? adjustableSchedulerWeight(values.weight) : undefined,
      weightsSum,
      resources.value?.gpus,
    );
    if (share != null)
      return {
        title: ECapacityHeaderTitle.Department,
        value: `~${share}/${capacityLabel.value}`,
        tooltip: WEIGHT_SHARE_CAPACITY_TOOLTIP,
      };
  }
  return { title: ECapacityHeaderTitle.Pool, value: capacityLabel.value };
});
const departmentBaseline = computed(() =>
  Object.fromEntries(
    rows.value.map((row) => [
      row.orgUnitId,
      {
        id: row.orgUnitId,
        quota: row.resources.gpu?.deserved ?? undefined,
        weight: row.resources.gpu?.overQuotaWeight ?? undefined,
        rank: row.rank,
      },
    ]),
  ),
);
const description = computed(() =>
  props.isOnlyNodePool
    ? "Set how GPU capacity is split between departments"
    : "Set how GPU capacity is split between departments in this node pool",
);

const capabilities = computed(() => pool.value?.schedulingCapabilities ?? props.minimalNodePool?.schedulingCapabilities);

const savedDraft = computed<SchedulingDraft>(() =>
  savedSchedulingDraft(capabilities.value, pool.value?.schedulingConfiguration),
);

// The department being edited may sit beyond the loaded pages; fetch its row so it can lead the table.
// Checked after every completed load: a reload can replace the pages that held it, and with minimal pool
// access the pool object is reused, so the pool alone doesn't show that a load happened.
const currentRow = ref<DepartmentNodePoolResources>();
const isCurrentRowLoading = ref(false);
const hasCurrentRowError = ref(false);
let currentRowRequest = 0;
watch(
  [pool, loading],
  async ([loadedPool, isLoading]) => {
    if (isLoading) return;
    const request = ++currentRowRequest;
    hasCurrentRowError.value = false;
    if (!loadedPool || baselineRows.value.some((row) => row.orgUnitId === props.departmentId)) {
      currentRow.value = undefined;
      isCurrentRowLoading.value = false;
      return;
    }
    isCurrentRowLoading.value = true;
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
      // Every department has a row in each of its cluster's node pools, so an empty result is a failed lookup.
      const row = page.nodePoolResources[0];
      if (!row) throw new Error("The department's row is missing");
      if (request === currentRowRequest) currentRow.value = row;
    } catch {
      if (request !== currentRowRequest) return;
      currentRow.value = undefined;
      hasCurrentRowError.value = true;
    } finally {
      if (request === currentRowRequest) isCurrentRowLoading.value = false;
    }
  },
  { immediate: true },
);
// Other departments without the one being edited would read as if it had no allocation in this node pool.
const showsErrorState = computed(() => !!loadError.value || hasCurrentRowError.value);
// The separately fetched row can arrive after the list already includes it; counting it twice skews the totals.
const rows = computed(() =>
  currentRow.value && !baselineRows.value.some((row) => row.orgUnitId === currentRow.value?.orgUnitId)
    ? [currentRow.value, ...baselineRows.value]
    : baselineRows.value,
);

const { draft, saving, isDirty, applyEdit, validationError, message, save, discard } = useOrgUnitSchedulingEdits({
  entity: EOrgUnitSchedulingEntity.Department,
  pool,
  savedDraft,
  rows,
  readOnly: () => props.readOnly,
  canEdit: (id) => canEditDepartment(id) !== false,
  refresh,
  batchPatch: (request) => orgUnitService.batchPatchDepartmentNodePoolResources(request, { resolveRowFailures: true }),
  validateBeforeSave: validateProjectQuotas,
  onSaved: () => emit("saved"),
});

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

// A user who can read only this department in the cluster sees just its row.
const ownRowOnly = computed(
  () =>
    !loading.value &&
    totalsComplete.value === false &&
    rows.value.length > 0 &&
    rows.value.every((row) => row.orgUnitId === props.departmentId),
);
// With one node pool, or only its own row, there's a single thing to save, so the form's footer saves it.
const savesInFooter = computed(() => !props.readOnly && (ownRowOnly.value || props.isOnlyNodePool));
const showSaveButton = computed(() => !props.readOnly && permissions.value.view && !savesInFooter.value);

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

async function validateProjectQuotas(edits: SchedulingDraft): Promise<void> {
  if (!getGpuSchedulingFields(toSchedulingCapabilities(edits)).guaranteedGpus) return;
  for (const edit of Object.values(edits.departments)) {
    if (edit.quota === undefined) continue;
    const context = await loadQuotaContext(edit.id);
    if (context.enforceChildQuota && (context.childQuotaSum == null || edit.quota < context.childQuotaSum))
      throw new Error("Guaranteed GPUs cannot be below the child project quota sum.");
  }
}

async function saveFromCard(): Promise<void> {
  try {
    if (isDirty.value) await save();
    if (props.isOrderDirty) await props.saveOrder?.();
  } catch {
    // The step or the form already says why the save failed.
  }
}

defineExpose({ save, discard, isDirty, savesInFooter });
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
