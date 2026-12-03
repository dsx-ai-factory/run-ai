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
          <div v-for="rank in list.length" :key="rank">
            <span class="rank-badge">{{ rank }}</span>
          </div>
        </div>
        <table class="pool-table full-width text-b-body1" aria-label="Node pool scheduling priority">
          <colgroup>
            <col class="rank" />
            <col class="pool" />
            <col />
            <col class="devices" />
            <col class="status" />
            <col v-if="canRemove" class="action" />
          </colgroup>
          <thead>
            <tr class="text-b-body1-md">
              <th scope="col">Priority</th>
              <th scope="col">Pool name</th>
              <th scope="col">GPU type</th>
              <th scope="col">Device</th>
              <th scope="col">Status</th>
              <th v-if="canRemove" scope="col" aria-label="Actions" />
            </tr>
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
            <tr v-for="(item, index) in list" :key="item.name" :aid="'pool-row-' + item.name">
              <td>
                <span class="rank-badge">{{ index + 1 }}</span>
              </td>
              <td>
                <div class="row no-wrap items-center b-gap-s">
                  <button
                    v-if="!disabled"
                    type="button"
                    class="pool-grip text-icon-default"
                    :aria-label="'Reorder ' + item.name + ' using up and down arrow keys'"
                    @keydown.up.prevent="move(index, index - 1)"
                    @keydown.down.prevent="move(index, index + 1)"
                  >
                    <q-icon name="ph-bold ph-dots-six-vertical" size="var(--icon-size-small)" />
                  </button>
                  <button
                    type="button"
                    class="pool-name ellipsis"
                    @mouseenter="showTooltip($event, item.name, 'name')"
                    @focus="showTooltip($event, item.name, 'name')"
                    @click="showTooltip($event, item.name, 'name')"
                    @mouseleave="tooltip = undefined"
                    @blur="tooltip = undefined"
                  >
                    {{ item.name }}
                  </button>
                </div>
              </td>
              <td>
                <div class="row no-wrap items-center b-gap-2xs">
                  <runai-ellipsis-text-with-tooltip
                    v-for="model in details.get(item.name)?.models.slice(0, 2)"
                    :key="model"
                    class="model-badge"
                    :class="{ 'text-black-40': gpuType && model !== gpuType }"
                    :text="badgeLabel(model)"
                  />
                  <button
                    v-if="(details.get(item.name)?.models.length || 0) > 2"
                    type="button"
                    class="more-models"
                    :class="gpuType ? 'text-black-40' : 'text-b-main'"
                    :aria-label="'Show all GPU types for ' + item.name"
                    :aria-describedby="tooltip?.kind === 'models' && tooltip.pool === item.name ? tooltipId : undefined"
                    @mouseenter="showTooltip($event, item.name, 'models')"
                    @focus="showTooltip($event, item.name, 'models')"
                    @click="showTooltip($event, item.name, 'models')"
                    @mouseleave="tooltip = undefined"
                    @blur="tooltip = undefined"
                  >
                    +{{ details.get(item.name)!.models.length - 2 }} more
                  </button>
                  <span v-if="!details.get(item.name)?.models.length">—</span>
                </div>
              </td>
              <td>{{ details.get(item.name)?.devices ?? "—" }}</td>
              <td class="status-cell" :class="details.get(item.name)?.statusClass">
                {{ details.get(item.name)?.status || "—" }}
              </td>
              <td v-if="canRemove" class="remove-cell">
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
              </td>
            </tr>
          </vue-draggable>
        </table>
      </div>
    </div>
    <div v-if="$slots.footer" class="row items-center b-pt-m"><slot name="footer" /></div>
    <q-menu
      v-if="tooltip"
      :key="tooltip.kind + tooltip.pool"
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
      <ul v-if="tooltip.kind === 'models'" class="pool-models-tooltip">
        <li
          v-for="model in details.get(tooltip.pool)?.models"
          :key="model"
          :class="{ 'text-black-40': gpuType && model !== gpuType }"
        >
          {{ badgeLabel(model) }}
        </li>
      </ul>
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
  inventory: NodepoolMinimal[];
  gpuType?: string;
  resetTooltipText: string;
  disabled: boolean;
}>();
const emit = defineEmits<{ change: [rows: INodePoolsRow[]]; reset: []; remove: [row: INodePoolsRow] }>();
const canRemove = computed(() => !props.disabled && props.list.length > 1);
const isReordering = shallowRef(false);
const dragPriorities = shallowRef<HTMLElement | null>(null);
const reorderDuration = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ? 0 : 120;
const tooltipId = useId();
const tooltip = shallowRef<{ anchor: HTMLElement; pool: string; kind: "models" | "name" }>();
const details = computed(
  () =>
    new Map(
      props.inventory.map((pool) => {
        const phase = pool.phase && NodePoolPhaseMap[pool.phase];
        const models = [...new Set(pool.gpuTypes?.map((gpu) => gpu.type))].sort();
        const selectedIndex = props.gpuType ? models.indexOf(props.gpuType) : -1;
        if (selectedIndex > 0) models.unshift(...models.splice(selectedIndex, 1));
        return [
          pool.name,
          {
            models,
            devices: pool.gpuTypes?.reduce((total, gpu) => total + gpu.totalDevices, 0),
            status: phase?.status === "Missing Prerequisites" ? "Missing prerequisites" : phase?.status,
            statusClass: phase?.color && "pool-status-" + phase.color,
          },
        ];
      }),
    ),
);
function badgeLabel(model: string) {
  return model.startsWith("NVIDIA-") ? model.slice("NVIDIA-".length).replace(/-/g, " ") : model;
}
function showTooltip(event: Event, pool: string, kind: "models" | "name") {
  const anchor = event.currentTarget as HTMLElement;
  if (kind === "name" && event.type !== "click" && anchor.scrollWidth <= anchor.clientWidth) return;
  tooltip.value = { anchor, pool, kind };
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
  border-collapse: separate;
  border-spacing: 0;
  table-layout: fixed;
  min-width: 635px;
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
    color: var(--border-subtle);
    --horizontal-dashes: repeating-linear-gradient(to right, currentColor 0 7px, transparent 7px 13px);
    --vertical-dashes: repeating-linear-gradient(to bottom, currentColor 0 7px, transparent 7px 13px);
    background:
      var(--horizontal-dashes) top / 100% 1px no-repeat,
      var(--horizontal-dashes) bottom / 100% 1px no-repeat,
      var(--vertical-dashes) left / 1px 100% no-repeat,
      var(--vertical-dashes) right / 1px 100% no-repeat;
    pointer-events: none;
  }
}
.pool-drag-preview {
  display: table;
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
th,
td {
  text-align: left;
  height: $pool-row-height;
  padding: 0 var(--space-s);
}
th {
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
.pool-models-tooltip {
  list-style: none;
  padding: 0;
  margin: 0;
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
  border: 0;
  background: transparent;
  font: inherit;
  padding: 0;
}
.pool-name {
  color: inherit;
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
  padding: 0 var(--space-xs);
  white-space: nowrap;
  cursor: pointer;
}
</style>
