<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <div
    ref="stepRef"
    class="projects-step"
    :aid="`${currentProjectId ? 'project-gpu-allocation' : 'department-projects'}-${nodePoolName}`"
  >
    <capacity-overview
      aid="projects-gpu-capacity"
      :title="capacityHeader.title"
      :value="capacityHeader.value"
      :tooltip="capacityHeader.tooltip"
      :loading="isCapacityLoading"
    />
    <runai-section-title flat class="capacity-description" :title="description" />
    <q-banner v-if="loadError" class="text-negative" role="alert"
      >{{ loadError }}<template #action><runai-btn aid="retry-projects" flat label="Retry" @click="refresh" /></template
    ></q-banner>
    <q-banner
      v-else-if="hasQuota && departmentQuotaError"
      class="text-negative"
      role="alert"
      aid="department-quota-error"
      >{{ departmentQuotaError
      }}<template #action
        ><runai-btn aid="retry-department-quota" flat label="Retry" @click="reloadDepartmentQuota" /></template
    ></q-banner>
    <node-pool-department-table
      :entity="EOrgUnitSchedulingEntity.Project"
      :parent-id="departmentId"
      :quota-ceiling="quotaCeiling"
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
      :search-term="search"
      :rank-filter="rank"
      :load-quota-context="loadRowQuotaContext"
      :hide-new-department="readOnly || !!currentProjectId || !canCreateProject || !pool"
      :current-department-id="currentProjectId"
      settings-readonly
      :loading-rows="loadingRows"
      @edit="applyEdit"
      @search="search = $event"
      @filter-rank="rank = $event"
      @discard="discard"
      @new-org-unit="showNewProject = true"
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
    <div v-if="showSaveButton" class="projects-actions row items-center justify-end no-wrap">
      <p v-if="message" class="projects-message text-negative q-mb-none" role="alert">{{ message }}</p>
      <runai-btn
        aid="save-projects"
        flat
        color="primary"
        label="Save"
        :loading="saving"
        :disable="!isDirty || !!validationError || loading"
        @click="saveFromCard"
      />
    </div>
    <p v-else-if="message" class="projects-message text-negative" role="alert">{{ message }}</p>
    <node-pool-new-project-dialog
      v-if="showNewProject && pool"
      :cluster-id="pool.clusterId"
      :cluster-name="clusterName"
      :department-id="departmentId"
      :can-create="canCreateProject"
      @created="projectCreated"
      @close="showNewProject = false"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, toRef, watch } from "vue";
import { useQuasar } from "quasar";
import RunaiBtn from "@/components/common/runai-btn/runai-btn.vue";
import { RunaiSectionTitle } from "@/components/common/runai-section-title";
import { NodePoolDepartmentTable } from "@/components/org-unit/v2/common/node-pool-department-table";
import { NodePoolSchedulingSettings } from "@/components/node-pools/node-pool-scheduling-settings";
import { NodePoolNewProjectDialog } from "@/components/node-pools/node-pool-new-project-dialog";
import { useNodePoolSchedulingData } from "@/composables/node-pool/use-node-pool-scheduling-data.composable";
import { useOrgUnitSchedulingEdits } from "@/composables/org-unit/use-org-unit-scheduling-edits.composable";
import { CapacityOverview } from "@/components/org-unit/v2/common/capacity-overview";
import {
  ECapacityHeaderTitle,
  EOrgUnitSchedulingEntity,
  WEIGHT_SHARE_CAPACITY_TOOLTIP,
  adjustableSchedulerWeight,
  schedulingTotalsWithEdits,
  roundGpuQuota,
  toSchedulingCapabilities,
  weightShareOfCapacity,
  type SchedulingDraft,
} from "@/models/node-pool-scheduling.model";
import {
  loadSchedulingTotals,
  projectNonPreemptibleUsage,
} from "@/composables/node-pool/node-pool-scheduling-data.util";
import { ENTITY_PRIORITY_SELECT_OPTIONS } from "@/models/org-unit.model";
import { getGpuSchedulingFields } from "@/models/scheduling-mode.model";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { savedSchedulingDraft } from "@/utils/node-pool-scheduling.util/saved-scheduling-draft.util";
import {
  DepartmentNodePoolResourcesFilterSortFields,
  ProjectNodePoolResourcesFilterSortFields,
  type Project,
  type ProjectNodePoolResources,
} from "@/swagger-models/org-unit-service-client";
import type { IDepartmentPoolValues } from "@/components/org-unit/v2/common/node-pool-department-table/node-pool-department-table.util";
import type { Nodepool, NodepoolMinimal } from "@/swagger-models/cluster-service-client";
import { filterUtil } from "@/utils/filter.util/filter.util";
import { alertUtil } from "@/utils/alert.util/alert.util";

export interface Props {
  departmentId: string;
  // Set by the project form: this project's row leads the table, and projects aren't created from here.
  currentProjectId?: string;
  nodePoolId: string;
  nodePoolName: string;
  clusterName?: string;
  readOnly?: boolean;
  isOnlyNodePool?: boolean;
  minimalNodePool?: NodepoolMinimal;
  loadingRows?: number;
}

const props = withDefaults(defineProps<Props>(), {
  currentProjectId: undefined,
  readOnly: false,
  isOnlyNodePool: false,
  loadingRows: 5,
});

const $q = useQuasar();
const emit = defineEmits<{
  "update:current-values": [nodePoolName: string, values: IDepartmentPoolValues | undefined];
  "update:table-rows": [count: number];
  "project-created": [project: Project];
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
  departmentTotalsComplete,
  canEditDepartment,
  loadError,
  loading,
  search,
  rank,
  refresh,
  loadQuotaContext,
  quotaPolicy,
  canCreateProject,
} = useNodePoolSchedulingData(toRef(props, "nodePoolId"), {
  fallbackPool: () => props.minimalNodePool as Nodepool | undefined,
  entity: EOrgUnitSchedulingEntity.Project,
  parentId: props.departmentId,
});

const ranks = ENTITY_PRIORITY_SELECT_OPTIONS.map((option) => option.value).reverse();
const showSettings = ref(false);
const showNewProject = ref(false);

const capabilities = computed(() => pool.value?.schedulingCapabilities ?? props.minimalNodePool?.schedulingCapabilities);
const savedDraft = computed<SchedulingDraft>(() =>
  savedSchedulingDraft(capabilities.value, pool.value?.schedulingConfiguration),
);

async function loadProjectRow(loadedPool: Nodepool, projectId: string): Promise<ProjectNodePoolResources | undefined> {
  const page = await orgUnitService.getProjectNodePoolResources(
    [
      filterUtil.getEqualsFilterString(ProjectNodePoolResourcesFilterSortFields.ClusterId, loadedPool.clusterId),
      filterUtil.getEqualsFilterString(ProjectNodePoolResourcesFilterSortFields.NodePoolId, loadedPool.id),
      filterUtil.getEqualsFilterString(ProjectNodePoolResourcesFilterSortFields.OrgUnitId, projectId),
    ],
    ProjectNodePoolResourcesFilterSortFields.OrgUnitId,
    "asc",
    0,
    1,
  );
  return page.nodePoolResources[0];
}

// A save sends each project's whole GPU, CPU and memory blocks, so it completes them from the rows as saved now:
// another editor, or a CPU save still in flight, may have changed them since this step loaded.
async function loadLatestRows(projectIds: string[]): Promise<ProjectNodePoolResources[]> {
  const loadedPool = pool.value;
  if (!loadedPool) return [];
  await orgUnitService.nodePoolResourcesWritesSettled();
  const latest = await Promise.all(projectIds.map((id) => loadProjectRow(loadedPool, id)));
  return latest.filter((row): row is ProjectNodePoolResources => !!row);
}

// The project being edited may sit beyond the loaded pages; fetch its row so it can lead the table.
// Checked after every completed load, since a reload can replace the pages that held it.
const currentRow = ref<ProjectNodePoolResources>();
let currentRowRequest = 0;
watch(
  [pool, loading],
  async ([loadedPool, isLoading]) => {
    if (isLoading) return;
    const request = ++currentRowRequest;
    const projectId = props.currentProjectId;
    if (!projectId || !loadedPool || baselineRows.value.some((row) => row.orgUnitId === projectId)) {
      currentRow.value = undefined;
      return;
    }
    try {
      const row = await loadProjectRow(loadedPool, projectId);
      if (request === currentRowRequest) currentRow.value = row;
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
// The composable only sees the loaded pages, so the usage of a separately fetched current row would be missed.
async function loadRowQuotaContext(id: string) {
  const context = await loadQuotaContext(id);
  const row = rows.value.find((candidate) => candidate.orgUnitId === id);
  return { ...context, nonPreemptibleUsage: projectNonPreemptibleUsage(row as ProjectNodePoolResources | undefined) };
}

const { draft, saving, isDirty, applyEdit, validationError, message, save, discard } = useOrgUnitSchedulingEdits({
  entity: EOrgUnitSchedulingEntity.Project,
  pool,
  savedDraft,
  rows,
  readOnly: () => props.readOnly,
  canEdit: (id) => canEditDepartment(id) !== false,
  refresh,
  loadLatestRows,
  batchPatch: (request) => orgUnitService.batchPatchProjectNodePoolResources(request, { resolveRowFailures: true }),
  validateDraft: projectsOverDepartmentQuota,
  onSaved: () => emit("saved"),
});

function projectsOverDepartmentQuota(edited: SchedulingDraft): string | undefined {
  const ceiling = quotaCeiling.value;
  if (!quotaPolicy.value || ceiling == null || !totalsComplete.value) return;
  const baseline = Object.fromEntries(
    rows.value.map((row) => [
      row.orgUnitId,
      { id: row.orgUnitId, quota: row.resources.gpu?.deserved ?? undefined, rank: row.rank },
    ]),
  );
  const assigned = schedulingTotalsWithEdits(aggregates.value, baseline, edited.departments, false).all;
  const assignedTotal = assigned?.finiteQuotaSum ?? assigned?.deservedSum;
  if (assignedTotal == null || !Number.isFinite(assignedTotal)) return;
  const finiteTotal = roundGpuQuota(assignedTotal);
  if (finiteTotal <= roundGpuQuota(ceiling)) return;
  return `Projects' quota totals ${finiteTotal} GPUs, above the department's quota of ${ceiling} GPUs. Reduce projects' quota to save.`;
}

const poolFields = computed(() => toSchedulingCapabilities(draft.value));
const hasQuota = computed(() => getGpuSchedulingFields(poolFields.value).guaranteedGpus);
const showsWeightShare = computed(() => !hasQuota.value && !poolFields.value.ranks);

const departmentQuota = ref<number>();
const departmentWeight = ref<number>();
const departmentWeightsSum = ref<number>();
const departmentQuotaLoading = ref(true);
const departmentQuotaError = ref("");
let departmentQuotaRequest = 0;
async function loadDepartmentTotals(loadedPool: { id: string; clusterId: string }) {
  try {
    return await loadSchedulingTotals({ poolId: loadedPool.id, clusterId: loadedPool.clusterId });
  } catch {
    return undefined;
  }
}
async function loadDepartmentQuota(loadedPool: { id: string; clusterId: string }): Promise<void> {
  const request = ++departmentQuotaRequest;
  departmentQuotaLoading.value = true;
  departmentQuotaError.value = "";
  try {
    const [page, departmentTotals] = await Promise.all([
      orgUnitService.getDepartmentNodePoolResources(
        [
          filterUtil.getEqualsFilterString(DepartmentNodePoolResourcesFilterSortFields.ClusterId, loadedPool.clusterId),
          filterUtil.getEqualsFilterString(DepartmentNodePoolResourcesFilterSortFields.NodePoolId, loadedPool.id),
          filterUtil.getEqualsFilterString(DepartmentNodePoolResourcesFilterSortFields.OrgUnitId, props.departmentId),
        ],
        DepartmentNodePoolResourcesFilterSortFields.OrgUnitId,
        "asc",
        0,
        1,
      ),
      loadDepartmentTotals(loadedPool),
    ]);
    if (request !== departmentQuotaRequest) return;
    const department = page.nodePoolResources[0];
    departmentQuota.value = department?.resources.gpu?.deserved ?? undefined;
    departmentWeight.value = department
      ? adjustableSchedulerWeight(department.resources.gpu?.overQuotaWeight)
      : undefined;
    departmentWeightsSum.value = departmentTotals?.ranks?.reduce((sum, entry) => sum + (entry.weightsSum ?? 0), 0);
  } catch {
    if (request === departmentQuotaRequest) {
      departmentQuota.value = undefined;
      departmentWeight.value = undefined;
      departmentWeightsSum.value = undefined;
      departmentQuotaError.value =
        "The department's quota couldn't be loaded, so projects' quota isn't checked against it.";
    }
  } finally {
    if (request === departmentQuotaRequest) departmentQuotaLoading.value = false;
  }
}
watch(
  () => pool.value && { id: pool.value.id, clusterId: pool.value.clusterId },
  (loadedPool, previousPool) => {
    if (!loadedPool || (loadedPool.id === previousPool?.id && loadedPool.clusterId === previousPool?.clusterId)) return;
    void loadDepartmentQuota(loadedPool);
  },
  { immediate: true },
);
function reloadDepartmentQuota(): void {
  if (pool.value) void loadDepartmentQuota({ id: pool.value.id, clusterId: pool.value.clusterId });
}
// An unlimited department quota sets no ceiling.
const quotaCeiling = computed(() =>
  hasQuota.value && departmentQuota.value != null && departmentQuota.value >= 0 ? departmentQuota.value : undefined,
);

const isCapacityLoading = computed(
  () =>
    (loading.value && resources.value?.gpus == null) ||
    ((hasQuota.value || showsWeightShare.value) && departmentQuotaLoading.value && !loadError.value),
);
// GPU telemetry can still be retrying in the background; a pool's capacity is never unlimited.
const poolCapacityLabel = computed(() => (resources.value?.gpus != null ? String(resources.value.gpus) : "Unknown"));
const capacityHeader = computed(() => {
  if (hasQuota.value) {
    const department =
      departmentQuota.value == null ? "Unknown" : departmentQuota.value < 0 ? "Unlimited" : departmentQuota.value;
    return { title: ECapacityHeaderTitle.Department, value: `${department}/${poolCapacityLabel.value}` };
  }
  // A user who can't read every department in the cluster gets a partial weight total, which overstates the share.
  const share = departmentTotalsComplete.value
    ? weightShareOfCapacity(departmentWeight.value, departmentWeightsSum.value, resources.value?.gpus)
    : undefined;
  if (showsWeightShare.value && share != null)
    return {
      title: ECapacityHeaderTitle.Department,
      value: `~${share}/${poolCapacityLabel.value}`,
      tooltip: WEIGHT_SHARE_CAPACITY_TOOLTIP,
    };
  return { title: ECapacityHeaderTitle.Pool, value: poolCapacityLabel.value };
});
const description = computed(() =>
  props.isOnlyNodePool
    ? "Set how GPU capacity is split between projects"
    : "Set how GPU capacity is split between projects in this node pool",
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

const currentProjectValues = computed<IDepartmentPoolValues | undefined>(() => {
  const projectId = props.currentProjectId;
  const row = projectId ? rows.value.find((candidate) => candidate.orgUnitId === projectId) : undefined;
  if (!projectId || !row) return undefined;
  const edit = draft.value.departments[projectId];
  const gpu = row.resources.gpu;
  return {
    quota: edit?.quota ?? gpu?.deserved ?? undefined,
    rank: edit?.rank ?? row.rank,
    weight: edit?.weight ?? gpu?.overQuotaWeight ?? undefined,
    limit: edit?.limit !== undefined ? edit.limit : gpu?.limit,
  };
});
// Until the rows load, the summary keeps the project's saved values for this pool.
watch(
  [currentProjectValues, loading],
  ([values, isLoading]) => {
    if (props.currentProjectId && !isLoading) emit("update:current-values", props.nodePoolName, values);
  },
  { immediate: true },
);

const savesInFooter = computed(() => !props.readOnly && props.isOnlyNodePool);
const showSaveButton = computed(() => !props.readOnly && permissions.value.view && !savesInFooter.value);

async function projectCreated(project: Project): Promise<void> {
  $q.notify(alertUtil.getSuccess(`Project ${project.name} created`));
  emit("project-created", project);
  await refresh();
}

async function saveFromCard(): Promise<void> {
  await save().catch(() => undefined);
}

defineExpose({ save, discard, isDirty, savesInFooter });
</script>

<style scoped lang="scss">
.projects-step {
  display: flex;
  flex-direction: column;
  gap: var(--space-m);

  :deep(.department-table-content) {
    padding-bottom: 0;
  }
}

.capacity-description {
  padding: 0 17px;
}

.projects-actions {
  gap: var(--space-m);
  height: 60px;
  margin-top: calc(-1 * var(--space-m));
  padding: 0 var(--space-m);
}

.projects-message {
  margin: 0;
  padding: 0 var(--space-m) var(--space-m);
}

.projects-actions .projects-message {
  padding: 0;
}
</style>
