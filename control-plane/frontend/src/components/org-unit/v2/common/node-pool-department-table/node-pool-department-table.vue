<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->
<template>
  <section
    class="department-section"
    :class="{ 'department-section--view-only': wizardViewOnly }"
    :aria-label="`${entityTitle} scheduling`"
  >
    <notification-alert-bar
      v-if="quotaExcess != null"
      class="quota-warning"
      role="status"
      :variant="ENotificationBarVariant.Warning"
    >
      The total assigned quota exceeds {{ isProject ? "the department's quota" : "the node pool's total" }} by
      {{ formatGpuCount(quotaExcess) }}. {{ entityTitle }}s may not receive their full guaranteed quota.
    </notification-alert-bar>
    <runai-page-actions
      class="scheduling-actions"
      :class="{ 'actions-readonly': readonly }"
      :columns="[]"
      :filters="{ ...filters, searchTerm }"
      advanced-filters
      hide-cluster-filter
      hide-columns-btn
      :show-primary-btn="!hideNewDepartment"
      hide-export-csv
      :show-search="showToolbarActions"
      :support-refresh="false"
      :primary-btn-disable="readonly"
      :selected-rows-amount="ranked ? selected.size : 0"
      :disable-actions="readonly"
      @filters-changed="updateFilters"
      @selected-actions-close="selected = new Set()"
    >
      <template #filters>
        <scheduling-filters
          v-if="!ownRowOnly"
          :inert="wizardViewOnly || undefined"
          :filter-by="{ ...filters, searchTerm }"
          :ranked="ranked"
          :name-label="entityTitle"
          @update-filter-by="updateFilters"
        />
      </template>
      <template #primary-btn
        ><runai-btn
          :aid="`new-${entityName}`"
          color="primary"
          icon="ph-bold ph-plus"
          :label="`New ${entityName}`"
          :disable="readonly"
          @click="emit('new-org-unit')"
      /></template>
      <template #selected-rows-actions>
        <span
          class="inline-flex"
          :tabindex="moveUnsupported ? 0 : undefined"
          :aria-label="moveUnsupported ? moveHint : undefined"
        >
          <runai-action-button
            btn-action="moveToRank"
            :aid="`move-${entityName}s`"
            :disable="moveUnsupported"
            @click="showMove = true"
          />
          <q-tooltip v-if="moveUnsupported">{{ moveHint }}</q-tooltip>
        </span>
      </template>
      <template #right-actions>
        <q-btn
          v-if="showToolbarActions"
          aid="reset-scheduling"
          flat
          stack
          size="sm"
          icon="ph-bold ph-arrow-counter-clockwise"
          label="Reset"
          :disable="readonly || loading"
          @click="emit('discard')" />
        <q-btn
          v-if="showToolbarActions"
          ref="settingsTrigger"
          aid="advanced-settings"
          flat
          stack
          size="sm"
          icon="ph-bold ph-gear-six"
          :label="props.searchTerm || noMatchingDepartments ? 'Show settings' : 'Advanced settings'"
          :disable="readonly"
          :aria-expanded="!!settingsOpen"
          :aria-controls="settingsOpen ? settingsPanelId : undefined"
          @click="emit('advanced-settings')"
      /></template>
    </runai-page-actions>
    <div class="table-settings-layout" :class="{ 'table-settings-layout--open': panelVisible }">
      <div
        v-if="panelVisible"
        ref="settingsPanel"
        :id="settingsPanelId"
        role="presentation"
        class="department-settings-panel"
        @keydown.esc.stop="emit('close-settings')"
      >
        <slot name="settings" />
      </div>
      <div
        ref="tableContent"
        class="department-table-content"
        :style="preserveTableSpace ? { minHeight: `${unfilteredHeight}px` } : undefined"
        @focusin="revealFocusedControl"
      >
        <q-resize-observer @resize="rememberTableHeight" />
        <q-table
          flat
          square
          class="scheduling-table"
          :rows="canView && !resolvingFilters && !showErrorState ? displayRows : []"
          :columns="columns"
          row-key="key"
          :loading="(loading || resolvingFilters) && !showLoadingRows"
          :pagination="{ rowsPerPage: 0 }"
          hide-pagination
          :rows-per-page-options="[0]"
          :style="{ '--scheduling-table-min-width': maxAllocation ? '998px' : '960px' }"
        >
          <template #header="{ cols }"
            ><q-tr>
              <q-th v-for="col in cols" :key="col.name" :class="`column-${col.name}`">
                <template v-if="col.name === 'selection'">
                  <q-icon name="ph-fill ph-question" size="20px" tabindex="0" role="img" aria-label="About selection"
                    ><q-tooltip class="scheduling-help-popup" max-width="340px">{{
                      headerTooltips.selection
                    }}</q-tooltip></q-icon
                  >
                </template>
                <template v-else>
                  <div v-if="order(col.name)" :class="`column-order order-${col.name}`">{{ order(col.name) }}</div>
                  <div class="column-label">
                    {{ col.label }}
                    <q-icon
                      v-if="col.name !== 'department' || ranked"
                      name="ph-bold ph-question"
                      size="16px"
                      tabindex="0"
                      role="img"
                      :aria-label="`About ${col.label}`"
                      ><q-tooltip class="scheduling-help-popup" max-width="340px">{{
                        headerTooltips[col.name]
                      }}</q-tooltip></q-icon
                    >
                  </div>
                  <div v-if="col.name === 'result'" class="simulation-control">
                    Simulate workload demand
                    <span
                      :class="{ 'simulation-toggle--empty': showEmptySimulationHint }"
                      :tabindex="showEmptySimulationHint ? 0 : undefined"
                      :role="showEmptySimulationHint ? 'group' : undefined"
                      :aria-label="showEmptySimulationHint ? 'Simulate workload demand' : undefined"
                      :aria-describedby="showEmptySimulationHint ? simulationHintId : undefined"
                    >
                      <q-toggle
                        v-model="simulation"
                        dense
                        size="35px"
                        :disable="!canView || simulationCapacity == null || !hasVisibleDepartments"
                        aid="simulate-demand"
                        aria-label="Simulate workload demand"
                        :aria-describedby="simulationValidationMessage ? simulationHintId : undefined"
                      />
                      <q-tooltip
                        v-if="simulationHint"
                        class="scheduling-help-popup"
                        anchor="bottom right"
                        self="top left"
                        :offset="[4, 4]"
                        max-width="380px"
                      >
                        {{ simulationHint }}
                      </q-tooltip>
                      <span v-if="simulationHint" :id="simulationHintId" hidden>{{ simulationHint }}</span>
                    </span>
                  </div>
                </template>
              </q-th>
            </q-tr></template
          >
          <template #body="{ row }">
            <q-tr
              v-if="row.pageEnd && row.loading"
              :key="`${row.key}-loading`"
              class="department-page-loading"
              :aid="`page-loading-${row.rank}`"
              aria-busy="true"
              :aria-label="`Loading more ${entityName}s`"
            >
              <q-td :colspan="columns.length"><q-skeleton type="rect" height="38px" /></q-td>
            </q-tr>
            <q-tr v-else-if="row.pageEnd" :key="row.key" class="department-page-end" aria-hidden="true">
              <q-td :colspan="columns.length"
                ><div
                  v-intersection.once="
                    (entry: IntersectionObserverEntry) => {
                      if (entry.isIntersecting) showNextPage(row.rank);
                      return true;
                    }
                  "
              /></q-td>
            </q-tr>
            <q-tr v-else-if="row.group" :key="row.key" class="rank-header">
              <q-td :colspan="columns.length"
                ><div class="rank-row">
                  <q-btn
                    flat
                    round
                    dense
                    :icon="expanded.has(row.rank) ? 'ph-bold ph-caret-up' : 'ph-bold ph-caret-down'"
                    :aid="`rank-${row.rank}`"
                    :aria-label="`${expanded.has(row.rank) ? 'Collapse' : 'Expand'} ${row.name}`"
                    :aria-expanded="expanded.has(row.rank)"
                    @click="toggle(row.rank)"
                  />
                  <span :class="{ 'rank-label-quota': hasQuota }"
                    >{{ row.name }} ({{ row.count }} {{ row.count === 1 ? entityName : `${entityName}s` }})</span
                  ><span
                    v-if="currentDepartmentRank === row.rank && !expanded.has(row.rank)"
                    class="current-department-chip text-b-body1 q-ml-sm"
                    aid="current-department-rank-chip"
                    >Current</span
                  >
                </div></q-td
              >
            </q-tr>
            <q-tr v-else :key="row.key" :class="{ 'selected-department': selected.has(row.id) }">
              <q-td class="column-selection"
                ><q-checkbox
                  v-if="ranked"
                  :model-value="selected.has(row.id)"
                  :disable="readonly || cannotEdit(row.id)"
                  :aria-label="`Select ${row.name}`"
                  @update:model-value="select(row.id, $event)"
                /><q-tooltip v-if="ranked && cannotEdit(row.id)">{{ NO_PERMISSION_TOOLTIP }}</q-tooltip></q-td
              >
              <department-resource-editor
                v-if="hasQuota"
                :id="row.id"
                :kind="EResourceEditorKind.Quota"
                :node-pool-wizard="nodePoolWizard"
                :entity="entity"
                :department-name="row.name"
                :value="row.quota"
                :limit="maxAllocation ? row.limit : undefined"
                :class="{ 'resource-cell--no-permission': cannotEdit(row.id) }"
                :disabled="readonly || cannotEdit(row.id)"
                :disabled-tooltip="cannotEdit(row.id) ? NO_PERMISSION_TOOLTIP : ''"
                :load-context="() => quotaContext(row)"
                @apply="emit('edit', { id: row.id, quota: $event })"
              />
              <q-td class="department-name"
                ><div class="department-name-content">
                  <runai-ellipsis-text-with-tooltip :text="row.name" /><span
                    v-if="row.id === currentDepartmentId"
                    class="current-department-chip text-b-body1"
                    aid="current-department-chip"
                    >Current</span
                  ><span v-if="ownRowOnly && ranked && row.rank" class="own-row-rank text-b-sub" aid="own-row-rank">{{
                    rankDisplayName(row.rank)
                  }}</span>
                </div></q-td
              >
              <department-resource-editor
                v-if="gpuFields.weight"
                :id="row.id"
                :kind="EResourceEditorKind.Weight"
                :node-pool-wizard="nodePoolWizard"
                :entity="entity"
                :department-name="row.name"
                :title="ranked ? 'Weight within rank' : 'Weight'"
                :value="row.weight"
                :display-value="percentage(row)"
                :load-context="
                  !automatic && totalsComplete && hasMore && weightTotal(row) == null ? loadWeightPeers : undefined
                "
                :preview-weight-percentage="(weight) => previewWeightPercentage(row, weight)"
                :class="{ 'resource-cell--no-permission': cannotEdit(row.id) }"
                :disabled="readonly || automatic || cannotEdit(row.id)"
                :disabled-tooltip="weightTooltip(row.id)"
                @apply="emit('edit', { id: row.id, weight: $event })"
              />
              <department-resource-editor
                v-if="maxAllocation"
                :id="row.id"
                :kind="EResourceEditorKind.Limit"
                :node-pool-wizard="nodePoolWizard"
                :entity="entity"
                :department-name="row.name"
                :value="row.limit ?? -1"
                :quota="hasQuota ? row.quota : undefined"
                :class="{ 'resource-cell--no-permission': cannotEdit(row.id) }"
                :disabled="readonly || cannotEdit(row.id)"
                :disabled-tooltip="cannotEdit(row.id) ? NO_PERMISSION_TOOLTIP : ''"
                @apply="emit('edit', { id: row.id, limit: $event })"
              />
              <q-td class="result-cell">
                <scheduling-result-hover
                  :vertical-offset="simulation ? 30 : 8"
                  :focus-fraction="
                    simulation && capacity ? sliderDemand(row) / capacity : (rowWeightPercentage(row) ?? 50) / 100
                  "
                  :tabindex="simulation ? undefined : 0"
                  class="result-bar"
                  :class="{ 'simulation-bar': simulation, 'guaranteed-mode': guaranteedMode }"
                  :style="{ '--max-allocation': maxAllocationPosition(row) }"
                  :aria-busy="simulation && simulationStatus === 'loading'"
                >
                  <simulation-result-bar
                    v-if="simulation && simulationResults?.[row.id]"
                    :hide-allocation-marker="guaranteedMode"
                    :allocated="simulationResults[row.id].allocated"
                    :unmet="simulationResults[row.id].unmet"
                    :capacity="capacity ?? 0"
                    :demand="simulationResults[row.id].demand"
                    :guaranteed="hasQuota ? simulationResults[row.id].guaranteed : simulationResults[row.id].allocated"
                  />
                  <q-skeleton
                    v-else-if="simulation && simulationStatus === 'loading'"
                    type="rect"
                    width="100%"
                    height="100%"
                    aria-hidden="true"
                  />
                  <span
                    v-else-if="!simulation && guaranteedMode && row.quota > 0 && capacityShare(row.quota)"
                    class="guaranteed-allocation"
                    aria-hidden="true"
                    :style="{ width: capacityShare(row.quota) }"
                  />
                  <div v-if="showWeightMarker(row)" class="weight-track">
                    <span
                      class="weight-marker"
                      aria-hidden="true"
                      :style="{
                        left: `${Math.min(100, Math.max(0, rowWeightPercentage(row) ?? 0))}%`,
                      }"
                    />
                  </div>
                  <template #tooltip>
                    <div class="result-tooltip-title">{{ row.name }}</div>
                    <div class="result-tooltip-legend">
                      <div v-for="entry in resultLegend(row)" :key="entry.label" class="result-tooltip-entry">
                        <span
                          v-if="entry.kind === 'weight' || entry.kind === 'maximum'"
                          class="result-tooltip-line"
                          :class="`marker-${entry.kind}`"
                          aria-hidden="true"
                        />
                        <span v-else class="result-tooltip-swatch" :class="`swatch-${entry.kind}`" aria-hidden="true" />
                        <span class="result-tooltip-description"
                          ><span>{{ entry.label }}</span
                          >{{ " " }}<strong>{{ entry.value }}</strong></span
                        >
                      </div>
                    </div>
                  </template>
                  <span
                    v-if="(guaranteedMode || simulation) && maxAllocationPosition(row)"
                    class="max-allocation-marker"
                    aria-hidden="true"
                  />
                  <input
                    v-if="simulation"
                    @input="previewDemand(row, $event)"
                    @change="setDemand(row, $event)"
                    type="range"
                    step="1"
                    min="0"
                    :max="maximumDemand"
                    :value="sliderDemand(row)"
                    :aria-valuetext="formatGpuCount(sliderDemand(row))"
                    :disabled="!canView || simulationCapacity == null"
                    :aria-label="`Simulated GPU demand for ${row.name}`"
                    class="demand-slider"
                  />
                  <q-chip
                    v-if="simulation"
                    aria-hidden="true"
                    class="demand-chip"
                    :style="{ '--demand-fraction': capacity ? sliderDemand(row) / capacity : 0 }"
                  >
                    <strong>{{ sliderDemand(row) }}</strong> {{ gpuUnit(sliderDemand(row)) }}
                  </q-chip>
                </scheduling-result-hover>
              </q-td>
            </q-tr>
          </template>
          <template #no-data
            ><runai-table-no-data
              v-if="showErrorState"
              aid="scheduling-error-state"
              role="alert"
              :entity-name="entityName"
              :filter-by="{}"
              show-error />
            <div
              v-else-if="!canView || (!loading && !resolvingFilters && !hasError)"
              class="scheduling-empty"
              role="status"
            >
              {{
                !canView
                  ? `You’re missing permissions to view ${entityName}s`
                  : searchTerm || rankFilter || filters.advancedFilters?.length
                    ? `No ${entityName}s match your filters`
                    : `No ${entityName}s yet`
              }}
            </div>
            <div
              v-else-if="showLoadingRows"
              class="scheduling-loading-rows"
              aid="scheduling-loading-rows"
              aria-busy="true"
              :aria-label="`Loading ${entityName}s`"
            >
              <div v-for="index in loadingRows" :key="index" class="scheduling-loading-row">
                <q-skeleton type="rect" height="38px" />
              </div></div
          ></template>
        </q-table>
      </div>
    </div>
    <move-to-rank-modal
      v-if="showMove"
      :selected-count="selected.size"
      :current-rank="currentRank"
      :entity-type="isProject ? EQuotaEntity.project : EQuotaEntity.department"
      @close="showMove = false"
      @move="move"
    />
  </section>
</template>
<script setup lang="ts">
import {
  ESchedulingMode,
  isSupportedSchedulingMode,
  getGpuSchedulingFields,
  type IGpuSchedulingFields,
} from "@/models/scheduling-mode.model";
import { EOrgUnitSchedulingEntity, EResourceEditorKind } from "@/models/node-pool-scheduling.model";

import { NotificationAlertBar, ENotificationBarVariant } from "@/components/common/notification-alert-bar/index";
import { MIN_CLUSTER_VERSION_FOR_MOVE_TO_RANK } from "@/common/version.constant";
import { useClusterStore } from "@/stores/cluster.store";
import { isNewerVersion } from "@/utils/version.util";
import { usePermissionStore } from "@/stores/permissions.store";
import { Action, ResourceType } from "@/swagger-models/authorization-client";
import SchedulingResultHover from "./scheduling-result-hover.vue";
import { SimulationResultBar } from "@/components/org-unit/v2/common/simulation-result-bar";
import { SchedulingFilters } from "@/components/org-unit/v2/common/scheduling-filters";
import { computed, inject, nextTick, ref, useId, watch } from "vue";
import { VIEW_ONLY_SECTIONS_KEY } from "@/components/common/runai-view-only-badge";
import { QBtn, Intersection as vIntersection } from "quasar";
import { RunaiPageActions } from "@/components/common/runai-page-actions/index";
import { RunaiEllipsisTextWithTooltip } from "@/components/common/runai-ellipsis-text-with-tooltip/index";
import { RunaiActionButton } from "@/components/common/runai-page-actions/runai-action-button/index";
import type { IFilterBy } from "@/models/filter.model";
import { matchesSchedulingFilters } from "@/components/org-unit/v2/common/scheduling-filters/scheduling-filters.util";
import { useNodePoolSimulation } from "@/composables/org-unit/use-node-pool-simulation.composable";
import { useNodePoolErrorNotification } from "@/composables/node-pool/use-node-pool-error-notification.composable";
import { defaultSimulationDemand } from "@/utils/node-pool-scheduling.util/node-pool-simulation.util";
import { integerSimulationValues } from "@/utils/node-pool-scheduling.util/node-pool-simulation-display.util";
import { formatUtil } from "@/utils/format.util/format.util";
import { completePeerSchedulingTotals } from "@/utils/node-pool-scheduling.util/node-pool-scheduling-totals.util";
import {
  departmentTableColumns,
  rankDisplayName,
  schedulingColumnOrder,
  rankedDepartmentRows,
  previewDepartmentWeightPercentage,
} from "@/components/org-unit/v2/common/node-pool-department-table/node-pool-department-table.util";
import RunaiBtn from "@/components/common/runai-btn/runai-btn.vue";
import { RunaiTableNoData } from "@/components/common/runai-table/runai-table-no-data";
import { SchedulingMoveToRankDialog as MoveToRankModal } from "@/components/node-pools/scheduling-move-to-rank-dialog";
import { ENTITY_PRIORITY_DEFAULT_VALUE } from "@/models/org-unit.model";
import { EQuotaEntity } from "@/models/resource.model";
import type { DepartmentNodePoolResources } from "@/swagger-models/org-unit-service-client/index";
import type { SchedulingCapabilitiesNullable } from "@/swagger-models/cluster-service-client/index";
import { DepartmentResourceEditor } from "@/components/node-pools/department-resource-editor";
import {
  DEPARTMENT_PAGE_SIZE,
  formatGpuCount,
  gpuUnit,
  schedulingTotalsWithEdits,
  effectiveDepartmentEdit,
  adjustableSchedulerWeight,
  automaticWeightFromQuota,
  weightFromGuaranteedQuota,
  weightPercentage,
  type SchedulingDraft,
  toSchedulingCapabilities,
  type IDepartmentPages,
  type IDepartmentSchedulingEdit,
  type ISchedulingTotals,
  type IDepartmentValidationContext,
} from "@/models/node-pool-scheduling.model";
const props = withDefaults(
  defineProps<{
    poolId?: string;
    nodePoolWizard?: boolean;
    rows: DepartmentNodePoolResources[];
    departmentPages?: IDepartmentPages;
    baselineRows?: DepartmentNodePoolResources[];
    draft: SchedulingDraft;
    aggregates: Record<string, ISchedulingTotals>;
    ranks: string[];
    rankCounts?: Record<string, number>;
    capacity?: number;
    readonly: boolean;
    canView?: boolean;
    settingsOpen?: boolean;
    totalsComplete?: boolean;
    rawWeightsAvailable?: boolean;
    canEditDepartment?: (id: string) => boolean;
    loading: boolean;
    hasError?: boolean;
    showErrorState?: boolean;
    searchTerm?: string;
    rankFilter?: string;
    loadQuotaContext?: (id: string) => Promise<IDepartmentValidationContext>;
    currentDepartmentId?: string;
    hideNewDepartment?: boolean;
    loadingRows?: number;
    // Only the department being edited is visible, so there's nothing to group, search or filter.
    ownRowOnly?: boolean;
    // Settings can't be changed here, so help text mustn't send users to Advanced settings.
    settingsReadonly?: boolean;
    entity?: EOrgUnitSchedulingEntity;
    // Projects share their department's quota instead of the node pool's capacity; undefined when unlimited.
    quotaCeiling?: number;
    parentId?: string;
    // Org-unit editors can't change the pool's settings, and the server rejects a field whose saved capability is
    // off, so their columns follow the saved capabilities rather than what the draft's mode implies.
    savedCapabilities?: SchedulingCapabilitiesNullable;
  }>(),
  {
    totalsComplete: true,
    rawWeightsAvailable: true,
    canView: true,
    entity: EOrgUnitSchedulingEntity.Department,
  },
);
const emit = defineEmits<{
  edit: [IDepartmentSchedulingEdit];
  search: [string];
  "filter-rank": [string | undefined];
  discard: [];
  "new-org-unit": [];
  "advanced-settings": [];
  "close-settings": [];
  "automatic-weights": [boolean];
}>();
const isProject = computed(() => props.entity === EOrgUnitSchedulingEntity.Project);
const entityName = computed(() => (isProject.value ? "project" : "department"));
const entityTitle = computed(() => (isProject.value ? "Project" : "Department"));
const quotaLimit = computed(() => (isProject.value ? props.quotaCeiling : props.capacity));
const initializingCustomWeights = computed(
  () =>
    props.draft.mode === ESchedulingMode.Guaranteed &&
    !props.draft.automaticWeights &&
    props.draft.capabilities?.quota === true &&
    props.draft.capabilities.adjustableWeights === false &&
    !props.rawWeightsAvailable,
);
const knownRows = ref<Record<string, DepartmentNodePoolResources>>({});
watch(
  [() => props.baselineRows, () => props.rows],
  ([snapshot, rows]) => {
    if (snapshot) {
      knownRows.value = Object.fromEntries(snapshot.map((row) => [row.orgUnitId, row]));
    } else {
      for (const row of rows) knownRows.value[row.orgUnitId] = row;
    }
  },
  { immediate: true },
);
const baseline = computed(() => {
  const departments: Record<string, IDepartmentSchedulingEdit> = {};
  for (const row of props.baselineRows ?? Object.values(knownRows.value)) {
    const gpu = row.resources.gpu;
    departments[row.orgUnitId] = {
      id: row.orgUnitId,
      weight: initializingCustomWeights.value
        ? gpu?.deserved == null
          ? undefined
          : weightFromGuaranteedQuota(gpu.deserved)
        : props.rawWeightsAvailable
          ? adjustableSchedulerWeight(gpu?.overQuotaWeight)
          : undefined,
      quota: gpu?.deserved ?? undefined,
      limit: gpu?.limit,
      rank: row.rank,
    };
  }
  return departments;
});
const selected = ref(new Set<string>());
const expanded = ref(new Set<string>([ENTITY_PRIORITY_DEFAULT_VALUE]));
const showMove = ref(false);
const clusterStore = useClusterStore();
const moveHint = `Move to Rank requires cluster version ${MIN_CLUSTER_VERSION_FOR_MOVE_TO_RANK} or higher.`;
const moveUnsupported = computed(() => {
  if (props.nodePoolWizard) return false;
  const clusterId = props.baselineRows?.[0]?.clusterId ?? props.rows[0]?.clusterId;
  if (!clusterId) return true;
  const version = clusterStore.getClusterVersion(clusterId);
  return !version || !isNewerVersion(version, MIN_CLUSTER_VERSION_FOR_MOVE_TO_RANK);
});
// A saved pool whose settings match no mode keeps its saved fields; before a new pool's mode is chosen,
// the table shows weights only.
const gpuFields = computed<IGpuSchedulingFields>(() => {
  if (props.savedCapabilities) return getGpuSchedulingFields(props.savedCapabilities);
  return isSupportedSchedulingMode(props.draft.mode) || props.draft.capabilities
    ? getGpuSchedulingFields(toSchedulingCapabilities(props.draft))
    : { ...getGpuSchedulingFields({ quota: false, ranks: false, limits: false }), weight: true };
});
const hasQuota = computed(() => gpuFields.value.guaranteedGpus);
const guaranteedMode = computed(() => props.draft.mode === ESchedulingMode.Guaranteed);
const maxAllocation = computed(() => gpuFields.value.maxGpuAllocation);
const ranked = computed(() => gpuFields.value.rank);
const automatic = computed(() => gpuFields.value.automaticWeight);
const hasMore = computed(() => props.departmentPages?.nextOffset != null);
// Without adjustable weights the server's weightsSum is the scheduler's quota-based weights, so automatic
// percentages don't need every row. With adjustable weights it holds the custom weights instead.
const serverSumsAutomaticWeights = computed(() => automatic.value && !props.rawWeightsAvailable);
const completeEffectiveRows = computed(() =>
  hasMore.value
    ? undefined
    : props.baselineRows?.map((row) => effectiveDepartmentEdit(baseline.value, props.draft.departments, row.orgUnitId)),
);
const peerTotals = computed(() =>
  props.totalsComplete && completeEffectiveRows.value
    ? completePeerSchedulingTotals(completeEffectiveRows.value)
    : undefined,
);
const totals = computed(() =>
  schedulingTotalsWithEdits(props.aggregates, baseline.value, props.draft.departments, automatic.value),
);
const quotaExcess = computed(() => {
  const capacity = quotaLimit.value;
  const assigned = totals.value.all;
  if (
    !hasQuota.value ||
    !props.canView ||
    props.totalsComplete === false ||
    capacity == null ||
    !Number.isFinite(capacity) ||
    capacity < 0 ||
    !assigned ||
    !Number.isFinite(assigned.deservedSum) ||
    assigned.deservedSum <= capacity
  )
    return undefined;
  const finiteTotal = assigned.finiteQuotaSum ?? assigned.deservedSum;
  return Number.isFinite(finiteTotal) && finiteTotal > capacity ? finiteTotal - capacity : undefined;
});

const filters = ref<IFilterBy>({ advancedFilters: [], displayedColumns: [] });
const unfilteredHeight = ref(0);
const preserveTableSpace = computed(
  () => props.loading || !!props.searchTerm || !!props.rankFilter || !!filters.value.advancedFilters?.length,
);
function rememberTableHeight(size: { height: number }) {
  if (!preserveTableSpace.value) unfilteredHeight.value = size.height;
}
function updateFilters(value: IFilterBy) {
  filters.value = value;
  if (value.searchTerm !== props.searchTerm) emit("search", value.searchTerm ?? "");
}
const viewOnlySections = inject(VIEW_ONLY_SECTIONS_KEY, null);
const wizardViewOnly = computed(() => props.nodePoolWizard && viewOnlySections?.value);
const showToolbarActions = computed(() => props.canView && !props.ownRowOnly && !wizardViewOnly.value);
const panelVisible = computed(() => props.canView && props.settingsOpen && !wizardViewOnly.value);
const columns = computed(() => departmentTableColumns(gpuFields.value, entityTitle.value));
const simulation = ref(false);
const emptySimulationHint = "The demand can’t be simulated since the node pool is empty and no GPUs were found";
const simulationHintId = useId();
const simulationCapacity = computed(() => {
  const capacity = props.capacity;
  return capacity != null && Number.isFinite(capacity) && capacity > 0 ? capacity : undefined;
});
const showEmptySimulationHint = computed(() => props.canView && simulationCapacity.value == null);
const settingsPanelId = useId();
const settingsTrigger = ref<QBtn>();
const tableContent = ref<HTMLElement>();
const settingsPanel = ref<HTMLElement>();
function revealFocusedControl(event: FocusEvent) {
  if (!settingsPanel.value || !(event.target instanceof HTMLElement)) return;
  const panel = settingsPanel.value.getBoundingClientRect();
  const control = event.target.getBoundingClientRect();
  if (
    control.right > panel.left &&
    control.left < panel.right &&
    control.bottom > panel.top &&
    control.top < panel.bottom
  )
    emit("close-settings");
}
watch(
  () => props.settingsOpen,
  (open) => {
    if (!open && !tableContent.value?.contains(document.activeElement)) settingsTrigger.value?.$el.focus();
  },
  { flush: "post" },
);
const demand = ref<Record<string, number>>({});
const demandPreview = ref<Record<string, number>>({});
const currentRank = computed(() => {
  const ranks = new Set([...selected.value].map((id) => props.draft.departments[id]?.rank ?? baseline.value[id]?.rank));
  return ranks.size === 1 ? [...ranks][0] : undefined;
});
const headerTooltips = computed<Record<string, string>>(() => {
  const name = entityName.value;
  return {
    selection: "The numbers indicate the order in which the Scheduler considers resource allocation in real time.",
    quota: `These GPUs are guaranteed to the ${name} and allocated before any sharing whenever its workloads request them. Cluster conditions such as fragmentation can occasionally prevent the full quota from being allocated. ${isProject.value ? "Across all projects, quota can’t exceed the department’s quota." : "Across all departments, quota can’t exceed the node pool’s capacity."}`,
    department: `The highest rank receives over-quota capacity first. Unused capacity flows down to the next rank, where it is distributed proportionally by weight within the rank. Select ${name}s to move them to another rank.`,
    weight: ranked.value
      ? `The weight determines each ${name}’s proportional share of the over-quota resources within its rank. Unused capacity flows down to the next rank, where it is distributed by weight. A ${name} with 0 guaranteed GPUs gets the minimum weight (<0.1%${isProject.value ? " share" : ""}) and receives resources only when higher ranks or other ${name}s in its rank leave capacity unused.`
      : automatic.value && !props.settingsReadonly
        ? `Automatic weight is derived from the ${name}’s Guaranteed GPU quota. Zero-quota ${name}s receive a small minimum weight. Custom weights can be set in Advanced settings.`
        : `The weight determines each ${name}’s proportional share of the resources. A ${name} with 0 guaranteed GPUs gets the minimum weight (<0.1%) and receives resources only when others leave them unused.`,
    limit: hasQuota.value
      ? `This is the upper limit of GPUs a ${name} can consume from a node pool, combining assigned quota and over-quota.`
      : `The maximum number of GPUs a ${name} can use from this node pool.`,
    result: isProject.value
      ? "View a visual summary of each project's resource settings. Simulate workload demand to see how GPUs would be allocated based on real-time demand. The simulation assumes no other department is using GPUs."
      : `View a visual summary of each ${name}'s resource settings. Turn on Simulate workload demand to see how GPUs would be allocated based on real-time demand.`,
  };
});
const order = (name: string) => schedulingColumnOrder(name, gpuFields.value);
const effectiveRows = computed(() => {
  const source = filters.value.advancedFilters?.length ? (props.baselineRows ?? props.rows) : props.rows;
  const visible = new Map(source.map((row) => [row.orgUnitId, row]));
  // Keep moved rows visible even when their original rank was the active server filter.
  for (const [id, edit] of Object.entries(props.draft.departments))
    if (
      edit.rank &&
      knownRows.value[id] &&
      (!props.searchTerm || knownRows.value[id].orgUnitName.toLowerCase().includes(props.searchTerm.toLowerCase()))
    )
      visible.set(id, knownRows.value[id]);
  // The department being edited leads the table, and its rank group.
  const ordered = [...visible.values()].sort(
    (a, b) => Number(b.orgUnitId === props.currentDepartmentId) - Number(a.orgUnitId === props.currentDepartmentId),
  );
  return ordered
    .map((row) => ({
      key: row.orgUnitId,
      ...effectiveDepartmentEdit(baseline.value, props.draft.departments, row.orgUnitId),
      id: row.orgUnitId,
      name: row.orgUnitName,
    }))
    .filter(
      (row) =>
        (!ranked.value || !props.rankFilter || row.rank === props.rankFilter) &&
        (!props.searchTerm || row.name.toLowerCase().includes(props.searchTerm.toLowerCase())) &&
        matchesSchedulingFilters(row, filters.value.advancedFilters ?? []),
    );
});
// The placeholder rows already show progress and keep the table's height, unlike the header's loading bar.
const showLoadingRows = computed(
  () => !!props.loadingRows && props.loading && !props.hasError && !displayRows.value.length,
);
const filtering = computed(() => !!(props.searchTerm || props.rankFilter || filters.value.advancedFilters?.length));
const resolvingFilters = computed(() => filtering.value && hasMore.value && !props.hasError);
const noMatchingDepartments = computed(
  () =>
    !!(
      props.canView &&
      !props.loading &&
      !props.hasError &&
      !resolvingFilters.value &&
      (props.searchTerm || props.rankFilter || filters.value.advancedFilters?.length) &&
      !effectiveRows.value.length
    ),
);
const currentDepartmentRank = computed(
  () => effectiveRows.value.find((row) => row.id === props.currentDepartmentId)?.rank,
);
const NO_PERMISSION_TOOLTIP = "You don’t have permission to perform this action";
const cannotEdit = (id: string) => props.canEditDepartment?.(id) === false;
const canEditPool = computed(() => usePermissionStore().hasPermission(ResourceType.Nodepools, Action.Update));
function weightTooltip(id: string) {
  const rowReadOnly = cannotEdit(id);
  if (automatic.value && (props.nodePoolWizard || !rowReadOnly)) {
    let action = "contact your administrator";
    if (!rowReadOnly && !props.settingsReadonly) action = "select Custom in Advanced settings";
    else if (!props.nodePoolWizard && canEditPool.value)
      action = "select Custom in Advanced settings on the node pool’s form";
    return `The ${entityName.value}’s weight is proportional to its assigned GPU quota. To set a custom value, ${action}.`;
  }
  return rowReadOnly ? NO_PERMISSION_TOOLTIP : "";
}
const matchingRows = computed(() =>
  ranked.value && !props.ownRowOnly
    ? rankedDepartmentRows(effectiveRows.value, {
        ranks: props.ranks,
        expanded: expanded.value,
        rankCounts: props.rankCounts,
        filtered: !!props.searchTerm || !!filters.value.advancedFilters?.length,
        rankFilter: props.rankFilter,
        baseline: baseline.value,
        edits: props.draft.departments,
      })
    : effectiveRows.value,
);
// Keep the DOM paged even when a search, bulk selection or simulation has needed every peer.
const shownByRank = ref<Record<string, number>>({});
watch([filtering, () => props.searchTerm, () => filters.value, ranked], () => {
  shownByRank.value = {};
});
const displayRows = computed(() => {
  if (!props.departmentPages) return matchingRows.value;
  type Row = (typeof matchingRows.value)[number];
  type PageEnd = { key: string; pageEnd: true; rank: string; loading: boolean };
  const result: (Row | PageEnd)[] = [];
  let rank = "all",
    shown = 0,
    available = 0,
    count = 0;
  function finishGroup() {
    if (props.hasError || props.loading) return;
    if (ranked.value && !expanded.value.has(rank)) return;
    if (ranked.value && shown >= available && props.departmentPages?.exhaustedRanks?.has(rank)) return;
    const limit = shownByRank.value[rank] ?? DEPARTMENT_PAGE_SIZE;
    if ((shown < count && (shown >= limit || hasMore.value)) || (!ranked.value && hasMore.value))
      result.push({
        key: `page-end-${rank}-${shown}-${props.departmentPages?.nextOffset ?? props.rows.length}`,
        pageEnd: true,
        rank,
        // Loading every page has no scroll target to wait for, so the group shows it is still filling.
        loading: !!props.departmentPages?.loadingAll || loadingPageRanks.value.has(rank),
      });
  }
  for (const row of matchingRows.value) {
    if ("group" in row) {
      finishGroup();
      rank = row.rank;
      count = row.count;
      shown = 0;
      available = 0;
      result.push(row);
    } else {
      available++;
      if (shown < (shownByRank.value[rank] ?? DEPARTMENT_PAGE_SIZE)) {
        result.push(row);
        shown++;
      }
    }
  }
  if (!ranked.value) count = matchingRows.value.length;
  finishGroup();
  return result;
});
const loadingPageRanks = ref(new Set<string>());
function setPageLoading(rank: string, isLoading: boolean) {
  const next = new Set(loadingPageRanks.value);
  if (isLoading) next.add(rank);
  else next.delete(rank);
  loadingPageRanks.value = next;
}
function showNextPage(rank: string) {
  const limit = shownByRank.value[rank] ?? DEPARTMENT_PAGE_SIZE;
  const cached = effectiveRows.value.filter((row) => rank === "all" || row.rank === rank).length;
  if (cached >= limit) shownByRank.value = { ...shownByRank.value, [rank]: limit + DEPARTMENT_PAGE_SIZE };
  if (cached <= limit && hasMore.value && props.departmentPages) {
    setPageLoading(rank, true);
    void props.departmentPages.loadNext(rank).finally(() => setPageLoading(rank, false));
  }
}
watch(
  () =>
    hasMore.value &&
    !props.loading &&
    !props.hasError &&
    (filtering.value ||
      simulation.value ||
      (((automatic.value && !serverSumsAutomaticWeights.value) || initializingCustomWeights.value) &&
        props.totalsComplete) ||
      Object.keys(props.draft.departments).some((id) => !baseline.value[id])),
  (needsAll) => {
    if (needsAll) void props.departmentPages?.loadAll();
  },
  { immediate: true },
);
watch(
  simulationCapacity,
  (capacity) => {
    if (capacity == null) {
      simulation.value = false;
      return;
    }
    for (const values of [demand.value, demandPreview.value])
      for (const id of Object.keys(values)) values[id] = clampDemand(values[id]);
  },
  { flush: "sync" },
);
const visibleDepartmentIds = computed(() => matchingRows.value.flatMap((row) => ("id" in row ? [row.id] : [])));
const hasVisibleDepartments = computed(() => visibleDepartmentIds.value.length > 0);
watch([hasVisibleDepartments, () => props.loading], ([visible, loading]) => {
  if (!visible && !loading) simulation.value = false;
});
const initialSimulationWeights = computed(() =>
  initializingCustomWeights.value
    ? Object.fromEntries(Object.values(baseline.value).map((row) => [row.id, row.weight]))
    : undefined,
);
const scenario = computed(() => {
  const capacity = simulationCapacity.value;
  if (
    !simulation.value ||
    hasMore.value ||
    !hasVisibleDepartments.value ||
    !props.canView ||
    !props.poolId ||
    capacity == null
  )
    return;
  return {
    poolId: props.poolId,
    capacity,
    draft: props.draft,
    initialWeights: initialSimulationWeights.value,
    ids: visibleDepartmentIds.value,
    demand: demand.value,
    entity: props.entity,
    parentId: props.parentId,
  };
});
const {
  results: serverResults,
  status: simulationStatus,
  message: simulationMessage,
  validationMessage: simulationValidationMessage,
} = useNodePoolSimulation(scenario);
const simulationHint = computed(() =>
  showEmptySimulationHint.value ? emptySimulationHint : simulationValidationMessage.value,
);
useNodePoolErrorNotification(() => (simulation.value ? simulationMessage.value : undefined));
// A newly lowered maximum can take effect while the next simulation is pending.
const simulationResults = computed(() => {
  if (!serverResults.value) return;
  return Object.fromEntries(
    Object.entries(serverResults.value).map(([id, result]) => {
      const row = effectiveDepartmentEdit(baseline.value, props.draft.departments, id);
      const limit = maxAllocation.value && row.limit != null && row.limit >= 0 ? row.limit : Infinity;
      if (result.allocated <= limit) return [id, result] as const;
      const allocated = limit;
      const guaranteed = Math.min(result.guaranteed, allocated);
      return [
        id,
        {
          ...result,
          allocated,
          guaranteed,
          unmet: result.demand - allocated,
          overQuota: allocated - guaranteed,
        },
      ] as const;
    }),
  );
});
type LegendMarker = "guaranteed" | "over-quota" | "weight" | "maximum" | "unmet" | "demand";
function resultLegend(row: IDepartmentSchedulingEdit) {
  const entries: { label: string; value: string | number; kind: LegendMarker }[] = [];
  if (hasQuota.value)
    entries.push({
      label: "Guaranteed GPU allocation",
      value: row.quota === -1 ? "Unlimited" : (row.quota ?? "Unknown"),
      kind: "guaranteed",
    });
  entries.push({
    label: ranked.value ? "Weight within rank" : "Weight",
    value: percentage(row),
    kind: "weight",
  });
  if (maxAllocation.value)
    entries.push({
      label: "Max GPU allocation",
      value: row.limit == null || row.limit === -1 ? "Unlimited" : row.limit,
      kind: "maximum",
    });
  const result = simulation.value ? simulationResults.value?.[row.id] : undefined;
  if (result) {
    const display = integerSimulationValues(result);
    if (hasQuota.value && !guaranteedMode.value)
      entries.push({
        label: "Expected guaranteed GPU allocation",
        value: display.guaranteed,
        kind: "guaranteed",
      });
    entries.push({
      label: hasQuota.value ? "Expected over-quota GPU allocation" : "Expected GPU allocation",
      value: hasQuota.value ? display.overQuota : display.allocated,
      kind: hasQuota.value ? "over-quota" : "guaranteed",
    });
    entries.push({ label: "Unmet GPU demand", value: display.unmet, kind: "unmet" });
    entries.push({
      label: "Simulated real-time GPU demand",
      value: display.demand,
      kind: "demand",
    });
  }
  return entries.map((entry) => ({
    ...entry,
    value: typeof entry.value === "number" ? formatUtil.roundToDecimal(entry.value) : entry.value,
  }));
}
function weightTotal(row: IDepartmentSchedulingEdit) {
  const key = ranked.value ? (row.rank ?? "") : "all";
  if (automatic.value || initializingCustomWeights.value) {
    if (peerTotals.value)
      return automatic.value ? peerTotals.value[key]?.automaticWeightsSum : peerTotals.value[key]?.rawWeightsSum;
    if (hasMore.value && !serverSumsAutomaticWeights.value) return undefined;
  }
  return totals.value[key]?.weightsSum ?? peerTotals.value?.[key]?.rawWeightsSum;
}
async function loadWeightPeers() {
  if (!(await props.departmentPages?.loadAll())) throw new Error(`${entityTitle.value} weights are unavailable.`);
  return {};
}
function previewWeightPercentage(row: IDepartmentSchedulingEdit, weight: number) {
  if (automatic.value || props.totalsComplete === false) return undefined;
  return previewDepartmentWeightPercentage(row, weight, weightTotal(row), completeEffectiveRows.value, ranked.value);
}
function rowWeightPercentage(row: IDepartmentSchedulingEdit): number | undefined {
  const simulated = simulation.value ? simulationResults.value?.[row.id] : undefined;
  if (simulated) return simulated.weightPercentage;
  if (props.totalsComplete === false) return undefined;
  const value = automatic.value ? automaticWeightFromQuota(row.quota) : row.weight;
  return value == null ? undefined : weightPercentage(value, weightTotal(row));
}
function percentage(row: IDepartmentSchedulingEdit) {
  const value = rowWeightPercentage(row);
  if (value == null || !Number.isFinite(value)) return "Unknown";
  const rounded = formatUtil.roundToDecimal(value, 2);
  return value > 0 && rounded === 0 ? "<0.01%" : `${rounded}%`;
}
function showWeightMarker(row: IDepartmentSchedulingEdit) {
  if (
    !guaranteedMode.value &&
    simulation.value &&
    (simulationResults.value?.[row.id] || simulationStatus.value === "loading")
  )
    return false;
  return Number.isFinite(rowWeightPercentage(row));
}
function capacityShare(gpus: number | null | undefined) {
  const capacity = simulationCapacity.value;
  if (!capacity || gpus == null || !Number.isFinite(gpus) || gpus < 0) return;
  return `${Math.min(100, (gpus / capacity) * 100)}%`;
}
function maxAllocationPosition(row: IDepartmentSchedulingEdit) {
  return maxAllocation.value ? capacityShare(row.limit) : undefined;
}
const maximumDemand = computed(() => Math.max(0, Math.floor(props.capacity ?? 0)));
function clampDemand(value: number) {
  return Math.min(maximumDemand.value, Math.max(0, Number.isFinite(value) ? Math.round(value) : 0));
}
function sliderDemand({ id }: IDepartmentSchedulingEdit) {
  return clampDemand(
    demandPreview.value[id] ??
      demand.value[id] ??
      serverResults.value?.[id]?.demand ??
      defaultSimulationDemand(props.capacity ?? 0),
  );
}
function previewDemand(row: IDepartmentSchedulingEdit, event: Event) {
  const input = event.target as HTMLInputElement;
  const value = clampDemand(Number(input.value));
  input.value = String(value);
  demandPreview.value[row.id] = value;
}
function setDemand(row: IDepartmentSchedulingEdit, event: Event) {
  const input = event.target as HTMLInputElement;
  const value = clampDemand(Number(input.value));
  input.value = String(value);
  demand.value[row.id] = value;
  delete demandPreview.value[row.id];
}
watch(
  () => knownRows.value[props.currentDepartmentId ?? ""]?.rank,
  (rank) => {
    if (rank) expanded.value = new Set([...expanded.value, rank]);
  },
  { immediate: true },
);
function toggle(rank: string) {
  const next = new Set(expanded.value);
  if (next.has(rank)) next.delete(rank);
  else next.add(rank);
  expanded.value = next;
}
function select(id: string, value: boolean) {
  const next = new Set(selected.value);
  if (value) next.add(id);
  else next.delete(id);
  selected.value = next;
}
function move(rank: string) {
  for (const id of selected.value) emit("edit", { id, rank });
  expanded.value = new Set([...expanded.value, rank]);
  showMove.value = false;
  selected.value = new Set();
}
async function quotaContext(row: IDepartmentSchedulingEdit) {
  if (props.totalsComplete && hasMore.value && props.aggregates.all?.deservedSum < 0) {
    if (!(await props.departmentPages?.loadAll())) throw new Error(`${entityTitle.value} quotas are unavailable.`);
    await nextTick();
  }
  const result = await props.loadQuotaContext?.(row.id);
  return {
    ...result,
    entity: props.entity,
    capacity: quotaLimit.value,
    totalsComplete: props.totalsComplete !== false,
    finiteQuotaSum: props.totalsComplete !== false ? totals.value.all?.finiteQuotaSum : undefined,
    unlimitedQuotaCount: props.totalsComplete !== false ? totals.value.all?.unlimitedQuotaCount : undefined,
    totalQuota:
      props.totalsComplete !== false && totals.value.all?.deservedSum >= 0 ? totals.value.all.deservedSum : undefined,
  };
}
</script>
<style scoped lang="scss">
.table-settings-layout {
  --selection-width: 56px;
  --department-width: 220px;
  --resource-width: 150px;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}
.department-settings-panel {
  grid-area: 1 / 1;
  place-self: stretch end;
  width: min(380px, 100%);
  z-index: 1;
  background: var(--bg-primary-default);
}
@container department-section (max-width: 520px) {
  .table-settings-layout--open .department-table-content {
    grid-row: 2;
  }
}
.department-table-content {
  grid-area: 1 / 1;
  z-index: 0;
  align-self: start;
  min-width: 0;
  overflow: hidden;
  padding-bottom: 40px;
}
.department-section {
  container: department-section / inline-size;
  min-width: 0;
}
.scheduling-actions {
  padding-right: 16px;
  border-top: 1px solid var(--border-subtle);
  min-height: 60px;
  height: 60px;
}
.scheduling-actions :deep([aid="new-department"]),
.scheduling-actions :deep([aid="new-project"]) {
  height: 38px;
  min-height: 38px;
  width: 174px;
  padding: 0 10px;
  font-weight: 500;
  line-height: 20px;
  letter-spacing: 0;
}
.scheduling-actions :deep([aid="new-department"] .q-icon),
.scheduling-actions :deep([aid="new-project"] .q-icon) {
  width: 20px;
  height: 20px;
  font-size: 20px;
  margin-right: 10px;
}
.scheduling-actions :deep(.runai-general-search .icon-container) {
  height: 40px;
  padding: 0 10px;
  gap: 3px;
}
.scheduling-actions :deep(.runai-general-search .icon-container i) {
  font-size: 20px;
  line-height: 20px;
}
.scheduling-actions :deep(.runai-general-search .icon-container span) {
  font-size: 10px;
  line-height: 14px;
  color: var(--b-text-sub);
}
.scheduling-actions :deep(.runai-general-search:not(.focus):not(.filled)) {
  width: 59px;
}
.scheduling-actions :deep(.left-actions) {
  margin-right: 26px;
  flex-shrink: 0;
}
.scheduling-actions :deep(.add-filter-btn) {
  margin-left: 0;
  height: 38px;
  min-height: 38px;
  width: 78px;
  padding: 0 10px;
  line-height: 20px;
}
.scheduling-actions :deep(.main-actions) {
  height: 40px;
}
.scheduling-actions :deep(.right-actions-container > .q-btn) {
  height: 40px;
  min-height: 40px;
  padding: 0 10px;
  line-height: 14px;
  color: var(--b-text-sub);
}
.scheduling-actions :deep(.right-actions-container > .q-btn .q-btn__content) {
  gap: 3px;
}
.scheduling-actions :deep(.right-actions-container > .q-btn .q-icon) {
  font-size: 20px;
  width: 20px;
  height: 20px;
}
.scheduling-actions :deep(.right-actions-container > .q-btn .q-btn__content > span.block) {
  font-size: 10px;
  line-height: 14px;
}
.scheduling-actions :deep([aid="reset-scheduling"]) {
  margin-inline: 16px;
  width: 63px;
}
.scheduling-actions :deep([aid="advanced-settings"]) {
  width: 121px;
}
.scheduling-actions :deep(.right-actions-container) {
  flex-shrink: 0;
}
.actions-readonly :deep(.advanced-filters) {
  pointer-events: none;
  opacity: 0.5;
}
.scheduling-actions :deep(.q-btn__content) {
  white-space: nowrap;
}
.scheduling-actions :deep(.right-actions-container .q-btn__label) {
  font-size: 10px;
}
.scheduling-table {
  min-width: 0;
  width: 100%;
  max-width: 100%;
}
.scheduling-table :deep(table) {
  min-width: var(--scheduling-table-min-width);
  table-layout: fixed;
  width: 100%;
}
.scheduling-table th {
  height: 60px;
  padding: 10px;
  vertical-align: top;
  line-height: 16.8px;
  text-align: left;
  font-size: 12px;
  background: var(--table-bg);
  white-space: normal;
  font-weight: 500;
  color: var(--b-text-main);
  border-bottom: 0;
  box-shadow: inset 0 -1px var(--border-subtle);
}
.scheduling-table :deep(td) {
  height: 60px;
  font-size: 14px;
  line-height: 21px;
  padding: 5px 10px;
  border-bottom: 0;
  box-shadow: inset 0 -1px var(--border-subtle);
  color: var(--b-text-main);
}
.scheduling-table :deep(.q-table__middle) {
  overflow-x: auto;
  min-width: 0;
  max-width: 100%;
}
.scheduling-table :deep(th.column-selection) {
  vertical-align: middle;
  text-align: center;
  border-right: 1px solid var(--border-subtle);
}
.scheduling-table :deep(.column-selection) {
  width: var(--selection-width);
  padding: 0 10px;
  color: var(--b-text-sub);
}
.scheduling-table :deep(.column-department) {
  width: var(--department-width);
}
.scheduling-table :deep(.column-quota),
.scheduling-table :deep(.column-weight),
.scheduling-table :deep(.column-limit) {
  width: var(--resource-width);
}
.scheduling-table :deep(.column-result) {
  min-width: 220px;
}
.column-order {
  font-weight: 700;
  line-height: 18px;
  margin-bottom: 3px;
  color: var(--b-text-main);
}
.order-quota {
  color: $blue-5;
}
.order-department {
  color: $purple-10;
}
.order-limit {
  color: $orange-10;
}
.column-label {
  min-height: 17px;
  display: flex;
  align-items: center;
  gap: 7px;
}
.scheduling-table :deep(th.column-department:not(:has(.column-order))) {
  vertical-align: bottom;
}
.scheduling-table :deep(th.column-department:not(:has(.column-order))) .column-label {
  min-height: 21px;
}
.column-label .q-icon {
  color: var(--b-text-sub);
}
.simulation-control {
  display: flex;
  align-items: center;
  gap: 10px;
  font-weight: 400;
  line-height: 18px;
  margin-top: 5px;
  white-space: nowrap;
}
.simulation-toggle--empty {
  cursor: not-allowed;
}
.simulation-control :deep(.q-toggle__inner) {
  padding-top: 3px;
  padding-bottom: 0;
}
.simulation-control :deep(.q-toggle__inner--truthy .q-toggle__track) {
  background: var(--interactive-primary-default-bg);
  opacity: 0.5;
}
.simulation-control :deep(.q-toggle__inner--truthy .q-toggle__thumb) {
  left: 13px;
}
.simulation-control :deep(.q-toggle__inner--truthy .q-toggle__thumb::after) {
  box-shadow: var(--shadow-s);
}
.scheduling-table :deep(.department-page-end td) {
  height: 1px;
  padding: 0;
  box-shadow: none;
}
.department-page-end div {
  height: 1px;
}
.scheduling-table :deep(.department-page-loading td) {
  height: 60px;
  padding: 0 var(--space-m);

  .q-skeleton {
    width: 100%;
  }
}
.rank-header td {
  height: 60px !important;
  font-size: 12px;
  line-height: 16.8px;
}
.rank-row {
  display: flex;
  align-items: center;
  gap: 28px;
}
.rank-row > .q-btn {
  flex-shrink: 0;
  color: var(--icon-default);
}
.rank-row .rank-label-quota {
  margin-left: 150px;
}
.scheduling-table :deep(.q-checkbox__inner) {
  font-size: 40px;
}
.scheduling-table :deep(.cell-trigger) {
  height: 50px;
  width: 100px;
  justify-content: flex-start;
  padding: 0 15px;
  font-size: 14px;
  border-radius: 3px;
  border-color: var(--border-default);
}
.scheduling-table :deep(.cell--disabled .cell-trigger),
.scheduling-table :deep(.unlimited-allocation .cell-trigger) {
  color: var(--text-disabled);
}
.department-section--view-only {
  :deep([aid="new-department"]:disabled) {
    opacity: 0.5 !important;
  }
  :deep(.advanced-filters) {
    opacity: 0.4;
  }
  .scheduling-table {
    --text-disabled: #{$black-40};
  }
  .rank-row,
  .department-name-content {
    color: var(--text-disabled);
  }
  .rank-row {
    gap: 22px;
  }
  .rank-row > .q-btn {
    color: var(--icon-disabled);
  }
  .department-name-content {
    line-height: 19.5px;
  }
  :deep(td.column-selection) {
    padding: 0;
    text-align: center;
  }
  :deep(.column-selection .q-checkbox.disabled) {
    opacity: 1 !important;
  }
  :deep(.column-selection .q-checkbox__bg) {
    border-width: 1.5px;
    border-radius: var(--b-border-radius-radius-xs);
    border-color: var(--interactive-secondary-disabled-border);
  }
}
.selected-department {
  background: var(--table-selected);
}
.selected-department :deep(.cell-trigger) {
  background: var(--bg-primary-default);
  border-color: var(--border-pressed);
}
.result-bar {
  display: flex;
  align-items: center;
  position: relative;
  width: 100%;
  height: 18px;
  border: 1px solid var(--border-default);
  border-radius: 3px;
  overflow: visible;
  font-size: 12px;
  line-height: 16.8px;
  font-weight: 500;
}
.weight-marker {
  border-inline: 1px solid var(--text-inverse);
  background: repeating-linear-gradient(to bottom, var(--b-text-main) 0 3px, var(--text-inverse) 3px 6px);
  position: absolute;
  top: 50%;
  width: 4px;
  height: 38px;
  transform: translate(-3px, -50%);
}
.guaranteed-allocation {
  height: 100%;
  border-radius: 2px;
  background: $blue-5;
}
.weight-track {
  position: absolute;
  inset: 0;
  overflow: hidden;
  pointer-events: none;
}
// The demand thumb can land directly on a marker. Keep both visible and let clicks reach the slider.
.guaranteed-mode .weight-track,
.guaranteed-mode .max-allocation-marker {
  z-index: 1;
}
.guaranteed-mode .weight-track {
  // Keep the full 4px marker visible even at zero and 100%.
  inset-inline: 3px 1px;
  overflow: visible;
}
.guaranteed-mode .weight-track .weight-marker {
  height: 100%;
}
.simulation-bar {
  container-type: inline-size;
}
.demand-chip {
  position: absolute;
  bottom: calc(100% + 4px);
  left: 0;
  visibility: hidden;
  pointer-events: none;
  margin: 0;
  padding: 0 10px;
  height: 21px;
  border-radius: 999px;
  background: var(--b-text-main);
  color: var(--text-inverse);
  font-size: 12px;
  font-weight: 400;
  // The native thumb center travels from 5px inside the bar to 5px from its end.
  // Center the chip on that point, keeping it within the bar at either end.
  transform: translateX(clamp(0px, calc(5px + var(--demand-fraction) * (100cqw - 10px) - 50%), calc(100cqw - 100%)));
}
.demand-chip strong {
  margin-right: 5px;
}
.demand-slider:enabled:is(:hover, :active, :focus-visible) + .demand-chip {
  visibility: visible;
}
.demand-slider {
  appearance: none;
  position: absolute;
  top: 0;
  left: -5px;
  margin: 0;
  width: calc(100% + 10px);
  height: 100%;
  background: transparent;
  cursor: pointer;
}
.demand-slider::-webkit-slider-thumb {
  appearance: none;
  width: 20px;
  height: 20px;
  border: 1px solid var(--text-inverse);
  border-radius: 50%;
  background: var(--b-text-main);
  box-shadow: var(--shadow-s);
}
.demand-slider::-moz-range-thumb {
  width: 18px;
  height: 18px;
  border: 1px solid var(--text-inverse);
  border-radius: 50%;
  background: var(--b-text-main);
}
.scheduling-empty {
  width: 100%;
  min-height: 100px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--b-text-main);
  font-size: 14px;
  font-weight: 400;
  line-height: 1.4;
}
.scheduling-table :deep(.q-table__bottom:has(.scheduling-empty)) {
  padding: 0;
}
.quota-warning {
  border-radius: 0;
}
.scheduling-table :deep(.result-cell) {
  padding-right: 20px;
}
:global(.q-tooltip.scheduling-result-tooltip) {
  background: var(--b-text-main);
  color: var(--text-inverse);
  padding: 10px;
  border-radius: 3px;
  font-size: 12px;
  line-height: 16.8px;
  box-shadow: var(--shadow-m);
}
.result-tooltip-title {
  margin-bottom: 7px;
  font-weight: 400;
  min-height: 17px;
}
.result-tooltip-legend {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.result-tooltip-entry {
  display: flex;
  align-items: center;
  gap: 7px;
  white-space: nowrap;
  min-height: 17px;
}
.result-tooltip-entry strong {
  font-weight: 800;
}
.result-tooltip-description {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}
.result-tooltip-entry:first-child:has(> .swatch-guaranteed) {
  min-height: 20px;
}
.result-tooltip-entry:first-child > .swatch-guaranteed {
  margin-right: 8px;
}
.result-tooltip-line {
  width: 20px;
  height: 20px;
  overflow: hidden;
  position: relative;
  flex-shrink: 0;
}
.result-tooltip-line::before {
  content: "";
  position: absolute;
  left: 4px;
  top: -9px;
  width: 4px;
  height: 38px;
  border-inline: 1px solid var(--text-inverse);
  background: repeating-linear-gradient(to bottom, var(--b-text-main) 0 3px, var(--text-inverse) 3px 6px);
}
.max-allocation-marker {
  position: absolute;
  inset-block: 0;
  left: clamp(0px, calc(var(--max-allocation) - 2px), calc(100% - 4px));
  width: 4px;
  border-inline: 1px solid var(--text-inverse);
  pointer-events: none;
}
.max-allocation-marker,
.result-tooltip-line.marker-maximum::before {
  background: repeating-linear-gradient(to bottom, #{$orange-7} 0 3px, var(--text-inverse) 3px 6px);
}
.result-tooltip-swatch {
  width: 12px;
  height: 12px;
  border-radius: 3px;
  flex-shrink: 0;
}
.swatch-guaranteed {
  background: $blue-5;
}
.swatch-over-quota {
  background: $blue-3;
}
.swatch-unmet {
  background: $amber-3;
}
.swatch-demand {
  background: var(--b-text-main);
  border: 2px solid var(--text-inverse);
  border-radius: 50%;
}
.department-name-content {
  display: flex;
  align-items: center;
  gap: var(--space-s);
  min-width: 0;
}
.current-department-chip {
  flex: none;
  padding: 0 var(--space-xs);
  border-radius: var(--space-3xs);
  background: var(--interactive-primary-default-bg);
}
// Beats the shared typography class, which sets the main text color.
.scheduling-table .current-department-chip {
  color: var(--text-inverse);
}
.scheduling-loading-rows {
  width: 100%;
}
// Quasar pads its no-data area; the placeholder rows fill it edge to edge like real rows.
.scheduling-table :deep(.q-table__bottom--nodata:has(.scheduling-loading-rows)) {
  padding: 0;
}
.scheduling-loading-row {
  display: flex;
  align-items: center;
  height: 60px;
  padding: 0 var(--space-m);
  border-bottom: 1px solid var(--border-subtle);

  .q-skeleton {
    width: 100%;
  }
}
.resource-cell--no-permission :deep(.cell-trigger) {
  color: var(--text-disabled);
}
</style>
