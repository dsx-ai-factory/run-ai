<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->
<template>
  <div class="pool-card b-pt-s b-px-m b-pb-xs">
    <div class="pool-toolbar row items-center justify-end b-pb-xs">
      <q-btn
        flat
        no-caps
        icon="ph-bold ph-arrow-counter-clockwise"
        class="reset-pools text-b-subtitle1 btn-icon-sm"
        :label="resetTooltipText"
        :disable="disabled"
        @click="emit('reset')"
      />
    </div>
    <div class="pool-scroll" role="region" aria-label="Node pool priorities">
      <div class="pool-table-layout" :class="{ 'is-reordering': isReordering }">
        <div v-if="isReordering" ref="dragPriorities" class="drag-priorities" aria-hidden="true">
          <div v-for="pool in list" :key="pool.name">
            <q-badge class="rank-badge" :label="priorityByName.get(pool.name)" />
          </div>
        </div>
        <q-markup-table flat square wrap-cells separator="none" class="pool-table">
          <caption class="table-caption">
            Node pool scheduling priority
          </caption>
          <colgroup>
            <col v-for="column in columns" :key="column.name" :class="column.name" />
          </colgroup>
          <thead>
            <q-tr class="text-b-body1-md">
              <q-th v-for="column in columns" :key="column.name" scope="col" :aria-label="column.ariaLabel">
                {{ column.label }}
              </q-th>
            </q-tr>
          </thead>
          <vue-draggable
            tag="tbody"
            :model-value="list"
            :disabled="disabled"
            handle=".pool-grip"
            direction="vertical"
            :force-fallback="true"
            :fallback-on-body="true"
            :fallback-tolerance="3"
            fallback-class="pool-drag-preview"
            chosen-class="pool-row-chosen"
            ghost-class="pool-row-placeholder"
            :animation="reorderDuration"
            easing="ease-out"
            @choose="isReordering = true"
            @start="sizeDragPreview"
            @unchoose="isReordering = false"
            @end="finishReorder"
          >
            <q-tr
              v-for="({ item, models, devices, status, statusClass }, index) in rows"
              :key="item.name"
              class="text-b-body1"
              no-hover
              :aid="'pool-row-' + item.name"
            >
              <q-td>
                <q-badge class="rank-badge" :label="priorityByName.get(item.name)" />
              </q-td>
              <q-td>
                <div class="row no-wrap items-center b-gap-s">
                  <q-btn
                    v-if="!disabled"
                    flat
                    dense
                    padding="none"
                    class="pool-grip text-icon-default"
                    :aria-label="'Reorder ' + item.name + ' using up and down arrow keys'"
                    @keydown.up.prevent="move(index, index - 1)"
                    @keydown.down.prevent="move(index, index + 1)"
                  >
                    <q-icon name="ph-bold ph-dots-six-vertical" size="var(--icon-size-small)" />
                  </q-btn>
                  <q-btn
                    flat
                    dense
                    no-caps
                    padding="none"
                    class="pool-name"
                    @mouseenter="showTooltip($event, item.name)"
                    @focus="showTooltip($event, item.name)"
                    @click="showTooltip($event, item.name)"
                    @mouseleave="tooltip = undefined"
                    @blur="tooltip = undefined"
                  >
                    <span class="ellipsis">{{ item.name }}</span>
                  </q-btn>
                </div>
              </q-td>
              <q-td>
                <div class="row no-wrap items-center b-gap-2xs">
                  <runai-ellipsis-text-with-tooltip
                    v-for="model in models.slice(0, 2)"
                    :key="model"
                    class="model-badge"
                    :class="{ 'text-black-40': gpuType && model !== gpuType }"
                    :text="badgeLabel(model)"
                  />
                  <q-btn
                    v-if="models.length > 2"
                    flat
                    dense
                    no-caps
                    padding="0 var(--space-xs)"
                    class="more-models"
                    :class="gpuType ? 'text-black-40' : 'text-b-main'"
                    :aria-label="'Show all GPU types for ' + item.name"
                    :aria-describedby="tooltip?.models && tooltip.pool === item.name ? tooltipId : undefined"
                    @mouseenter="showTooltip($event, item.name, models)"
                    @focus="showTooltip($event, item.name, models)"
                    @click="showTooltip($event, item.name, models)"
                    @mouseleave="tooltip = undefined"
                    @blur="tooltip = undefined"
                  >
                    +{{ models.length - 2 }} more
                  </q-btn>
                  <span v-if="!models.length">—</span>
                </div>
              </q-td>
              <q-td>{{ devices ?? "—" }}</q-td>
              <q-td class="status-cell" :class="statusClass">
                {{ status || "—" }}
              </q-td>
              <q-td v-if="canRemove" class="remove-cell">
                <q-btn
                  class="runai-icon-btn--default text-icon-default"
                  flat
                  round
                  icon="ph-bold ph-x"
                  :aria-label="'Remove ' + item.name"
                  @click="emit('remove', item)"
                >
                  <q-tooltip
                    class="workload-pool-tooltip text-b-body1 b-pa-s"
                    anchor="center right"
                    self="center left"
                    :offset="[7, 0]"
                    max-width="300px"
                  >
                    Remove
                  </q-tooltip>
                </q-btn>
              </q-td>
            </q-tr>
          </vue-draggable>
        </q-markup-table>
      </div>
    </div>
    <div v-if="$slots.footer" class="row items-center b-pt-m"><slot name="footer" /></div>
    <q-menu
      v-if="tooltip"
      :key="tooltip.pool + (tooltip.models ? '-models' : '-name')"
      :id="tooltipId"
      :target="tooltip.anchor"
      :model-value="true"
      role="tooltip"
      class="workload-pool-tooltip text-b-body1 b-pa-s"
      max-width="300px"
      no-parent-event
      no-focus
      no-refocus
      anchor="bottom middle"
      self="top left"
      @update:model-value="closeTooltip"
    >
      <q-list v-if="tooltip.models" class="pool-models-tooltip">
        <q-item v-for="model in tooltip.models" :key="model" :class="{ 'text-black-40': gpuType && model !== gpuType }">
          <q-item-section>{{ badgeLabel(model) }}</q-item-section>
        </q-item>
      </q-list>
      <template v-else>{{ tooltip.pool }}</template>
    </q-menu>
  </div>
</template>
<script setup lang="ts">
import { computed, shallowRef, useId } from "vue";
import { VueDraggable, type SortableEvent } from "vue-draggable-plus";
import { RunaiEllipsisTextWithTooltip } from "@/components/common/runai-ellipsis-text-with-tooltip";
import { NodePoolPhaseMap } from "@/models/node-pool.model";
import type { NodepoolMinimal } from "@/swagger-models/cluster-service-client";
import type { INodePoolsRow } from "./node-pools-resource-section.vue";
const props = defineProps<{
  list: INodePoolsRow[];
  priorityByName: Map<string, number>;
  inventory: NodepoolMinimal[];
  gpuType?: string;
  resetTooltipText: string;
  disabled: boolean;
}>();
const emit = defineEmits<{ change: [rows: INodePoolsRow[]]; reset: []; remove: [row: INodePoolsRow] }>();
const canRemove = computed(() => !props.disabled && props.list.length > 1);
const columns = computed(() => [
  { name: "rank", label: "Priority" },
  { name: "pool", label: "Pool name" },
  { name: "models", label: "GPU type" },
  { name: "devices", label: "Device" },
  { name: "status", label: "Status" },
  ...(canRemove.value ? [{ name: "action", label: "", ariaLabel: "Actions" }] : []),
]);
const isReordering = shallowRef(false);
const dragPriorities = shallowRef<HTMLElement | null>(null);
const reorderDuration = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ? 0 : 120;
const tooltipId = useId();
const tooltip = shallowRef<{ anchor: HTMLElement; pool: string; models?: string[] }>();
const rows = computed(() => {
  const inventoryByName = new Map(props.inventory.map((pool) => [pool.name, pool]));
  return props.list.map((item) => {
    const pool = inventoryByName.get(item.name);
    const phase = pool?.phase && NodePoolPhaseMap[pool.phase];
    const models = [...new Set(pool?.gpuTypes?.map((gpu) => gpu.type))].sort();
    const selectedIndex = props.gpuType ? models.indexOf(props.gpuType) : -1;
    if (selectedIndex > 0) models.unshift(...models.splice(selectedIndex, 1));
    return {
      item,
      models,
      devices: pool?.gpuTypes?.reduce((total, gpu) => total + gpu.totalDevices, 0),
      status: phase?.status === "Missing Prerequisites" ? "Missing prerequisites" : phase?.status,
      statusClass: phase?.color && "pool-status-" + phase.color,
    };
  });
});
function badgeLabel(model: string) {
  return model.startsWith("NVIDIA-") ? model.slice("NVIDIA-".length).replace(/-/g, " ") : model;
}
function showTooltip(event: Event, pool: string, models?: string[]) {
  const anchor = event.currentTarget as HTMLElement;
  const label = anchor.querySelector(".ellipsis");
  if (label && event.type !== "click" && label.scrollWidth <= label.clientWidth) return;
  tooltip.value = { anchor, pool, models };
}
function closeTooltip(visible: boolean) {
  if (!visible) tooltip.value = undefined;
}
function sizeDragPreview({ item }: SortableEvent) {
  // The floating row is outside the table, so it needs the source column widths.
  const preview = document.querySelector<HTMLTableRowElement>("body > .pool-drag-preview");
  if (!preview || !(item instanceof HTMLTableRowElement)) return;
  preview.inert = true;
  Array.from(preview.cells).forEach((cell, index) => {
    cell.style.width = `${item.cells[index].getBoundingClientRect().width}px`;
  });
}
function finishReorder({
  item,
  from,
  oldIndex,
  newIndex,
  originalEvent,
}: SortableEvent & { originalEvent?: MouseEvent | TouchEvent }) {
  if (oldIndex === undefined || newIndex === undefined) return;
  if (oldIndex === newIndex) {
    // A quick fallback drag can end before Sortable's first dragover. The row is reattached
    // without a release click, leaving Sortable set to cancel the next form action.
    // Consume the guard on the table body without bubbling a click to the form.
    from.dispatchEvent(new MouseEvent("click", { cancelable: true }));
  }
  // The placeholder may be mid-transition. The released row should paint in its final slot immediately.
  item.style.removeProperty("transition");
  item.style.removeProperty("transform");
  // On a quick drop Sortable's animated placeholder can still be catching up to the pointer.
  // The stationary priority slots give us the row where the pointer was released.
  const pointer = originalEvent instanceof MouseEvent ? originalEvent : originalEvent?.changedTouches?.[0];
  if (dragPriorities.value && pointer) {
    const { left, right } = from.getBoundingClientRect();
    const { top, bottom, height } = dragPriorities.value.getBoundingClientRect();
    if (pointer.clientX >= left && pointer.clientX < right && pointer.clientY >= top && pointer.clientY < bottom) {
      newIndex = Math.floor(((pointer.clientY - top) / height) * props.list.length);
    }
  }
  move(oldIndex, newIndex);
}
function move(index: number, next: number) {
  if (next === index || next < 0 || next >= props.list.length) return;
  const rows = [...props.list];
  rows.splice(next, 0, rows.splice(index, 1)[0]);
  emit("change", rows);
}
</script>
<style scoped lang="scss">
$pool-row-height: 50px;
$priority-width: 55px;

.pool-card {
  box-shadow: inset 0 0 0 1px var(--border-subtle);
}
.pool-toolbar {
  border-bottom: 1px solid var(--border-subtle);
}
.reset-pools {
  min-height: var(--button-size-default);
  padding: 0 var(--space-s);
  color: var(--interactive-tertiary-default-text);
  &:enabled:hover {
    color: var(--b-text-main);
    background-color: var(--interactive-tertiary-hover-bg);
    &:not(:focus-visible) :deep(.q-focus-helper) {
      opacity: 0;
    }
  }
  :deep(.q-icon) {
    color: var(--icon-default);
  }
}
.pool-scroll {
  overflow-x: auto;
}
.pool-table {
  overflow: visible;
  color: inherit;
  background-color: transparent;
  :deep(table) {
    table-layout: fixed;
    min-width: 635px;
  }
}
.table-caption {
  position: absolute;
  clip-path: inset(50%);
  white-space: nowrap;
}
.pool-table-layout {
  position: relative;
}
.drag-priorities {
  position: absolute;
  inset: $pool-row-height auto auto 0;
  width: $priority-width;
  pointer-events: none;
  > div {
    height: $pool-row-height;
    display: flex;
    align-items: center;
  }
}
.is-reordering td .rank-badge,
.pool-row-chosen .rank-badge {
  opacity: 0;
}
.pool-row-chosen {
  position: relative;
  // Leave the stationary priority column outside the dragged surface.
  > td:nth-child(2) {
    position: static;
  }
  > td:not(:first-child) {
    background-color: var(--bg-primary-default);
  }
  > td:nth-child(2)::after {
    content: "";
    z-index: 1;
    position: absolute;
    inset: 0 0 0 $priority-width;
    pointer-events: none;
    border: 1px solid var(--border-subtle);
    background: transparent;
    box-shadow: var(--shadow-s);
  }
}
.pool-row-placeholder {
  position: relative;
  > td {
    visibility: hidden;
  }
  // A pseudo-element on the row itself creates an extra anonymous table cell during drag.
  > td:nth-child(2)::before {
    content: "";
    visibility: visible;
    position: absolute;
    inset: 0 0 0 $priority-width;
    color: var(--interactive-secondary-disabled-border);
    --horizontal-dashes: repeating-linear-gradient(to right, currentColor 0 7px, transparent 7px 13px);
    --vertical-dashes: repeating-linear-gradient(to bottom, currentColor 0 7px, transparent 7px 13px);
    background:
      var(--horizontal-dashes) top / 100% 1px no-repeat,
      var(--horizontal-dashes) bottom / 100% 1px no-repeat,
      var(--vertical-dashes) left / 1px 100% no-repeat,
      var(--vertical-dashes) right / 1px 100% no-repeat;
    background-color: var(--interactive-secondary-disabled-bg);
    pointer-events: none;
  }
}
.pool-drag-preview {
  display: table;
  td {
    vertical-align: middle;
  }
  table-layout: fixed;
  border-spacing: 0;
}
.rank {
  width: $priority-width;
}
.pool {
  width: 160px;
}
.devices {
  width: 60px;
}
.status {
  width: 142px;
}
.action {
  width: 48px;
}
.status:has(+ .action) {
  width: 133px;
}
.pool-table th,
.pool-table td,
.pool-drag-preview td {
  font-size: inherit;
  text-align: left;
  height: $pool-row-height;
  padding: 0 var(--space-s);
}
.pool-table th {
  font-weight: inherit;
}
td:not(:first-child),
th:not(:first-child) {
  border-bottom: 1px solid var(--border-subtle);
}
.pool-table tr:has(+ .pool-row-placeholder) > td,
.pool-table:has(tbody > .pool-row-placeholder:first-child) th {
  border-bottom-color: transparent;
}
td:first-child,
th:first-child,
td.remove-cell {
  padding: 0;
}
.model-badge,
.rank-badge {
  background: var(--b-bg-secondary-default);
}
.rank-badge {
  display: inline-grid;
  place-items: center;
  min-width: 18px;
  padding: 0;
  height: 18px;
  border-radius: $generic-border-radius;
  color: var(--text-tertiary);
  font-size: 10px;
  font-weight: 700;
  line-height: 15px;
}
.model-badge {
  height: 17px;
  padding: 0 var(--space-xs);
  border-radius: var(--b-border-radius-radius-xs);
}
:global(.q-menu.workload-pool-tooltip),
:global(.q-tooltip.workload-pool-tooltip) {
  background: var(--bg-primary-default);
  border-radius: var(--b-border-radius-radius-xs);
  box-shadow: var(--shadow-s);
  overflow-wrap: anywhere;
}
:global(.q-tooltip.workload-pool-tooltip) {
  line-height: $body-line-height;
}
.pool-models-tooltip .q-item {
  min-height: 0;
  padding: 0;
  line-height: $body-line-height;
}
.remove-cell .q-btn {
  min-height: var(--button-size-default);
  min-width: var(--button-size-default);
  padding: 0;
}
.status-cell {
  white-space: nowrap;
  padding-right: 0;
}
.pool-grip,
.pool-name,
.more-models {
  min-height: 0;
  font: inherit;
}
.pool-name {
  min-width: 0;
  color: inherit;
  :deep(.q-btn__content) {
    min-width: 0;
  }
  text-align: left;
}
.pool-status-success {
  color: var(--text-success);
}
.pool-status-negative {
  color: var(--text-error);
}
.pool-status-warning {
  color: var(--text-warning);
}
.pool-grip {
  cursor: grab;
  line-height: 1;
  &:active {
    cursor: grabbing;
  }
}
.more-models {
  flex-shrink: 0;
  white-space: nowrap;
  cursor: pointer;
}
</style>
