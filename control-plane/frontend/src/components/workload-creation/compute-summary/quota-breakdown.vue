<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <div class="quota-breakdown">
    <button
      type="button"
      aid="quota-breakdown"
      class="quota-bar"
      @click="focused = true"
      :aria-label="description"
      @focus="focused = true"
      @blur="focused = false"
      @mouseenter="hovered = true"
      @mouseleave="hovered = false"
      @keydown.esc="focused = hovered = false"
    >
      <span
        v-for="segment in segments"
        :key="segment.label"
        class="segment"
        :style="{ backgroundColor: segment.dotColor, flexGrow: (segment.amount / scale) * 100 }"
      >
        <span v-if="segment.amount && (segment.amount / scale) * 318 > segment.value.length * 7 + 3" class="amount">{{
          segment.value
        }}</span>
      </span>
      <q-tooltip no-parent-event :model-value="focused || hovered" class="no-padding bg-transparent shadow-0">
        <runai-data-tooltip class="quota-tooltip" heading="GPU memory" :rows="rows" />
      </q-tooltip>
    </button>
    <div class="legend">
      <span v-for="segment in segments" :key="segment.label">
        <i :style="{ backgroundColor: segment.dotColor }" aria-hidden="true" />{{ segment.label }}
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";
import { RunaiDataTooltip } from "@/components/common/runai-data-tooltip";
import { CHART_COLOR_PALETTE } from "@/models/chart.model";
import { formatGpu } from "./compute-estimate";

const props = defineProps<{
  guaranteed: number;
  precision: number;
  inUse: number;
  request: number;
  minimum?: number;
}>();

const focused = ref(false);
const hovered = ref(false);
const scale = computed(() => Math.max(props.guaranteed, props.inUse + props.request));

function segment(label: string, amount: number, dotColor: string) {
  return { label, amount, value: formatGpu(amount, props.precision), dotColor };
}

const segments = computed(() => {
  const { guaranteed, inUse, request, minimum } = props;
  const workload =
    minimum == null
      ? [segment("This workload", request, "#90caf9")]
      : [
          segment("Min replicas", minimum, "#42a5f5"),
          segment("Max replicas", Math.max(0, request - minimum), "#90caf9"),
        ];
  return [
    segment("In use", inUse, CHART_COLOR_PALETTE.PURPLE),
    ...workload,
    segment("Free", Math.max(0, +(guaranteed - (inUse + request)).toFixed(9)), "var(--bg-primary-hover)"),
  ];
});

const rows = computed(() => [
  { label: "Quota", value: formatGpu(props.guaranteed, props.precision) },
  ...segments.value,
]);
const description = computed(() => rows.value.map((row) => `${row.label} ${row.value}`).join(", "));
</script>

<style scoped lang="scss">
.quota-tooltip.runai-data-tooltip {
  background: var(--bg-primary-tooltip, #000000de);
  border-radius: var(--b-border-radius-radius-xs);
  :deep(.runai-data-tooltip__legend) {
    gap: var(--space-s);
  }
  :deep(.runai-data-tooltip__dot) {
    width: 12px;
    height: 12px;
    border-radius: var(--b-border-radius-radius-xs);
  }
}

.quota-breakdown {
  margin-top: var(--space-l);
}
.quota-bar {
  display: flex;
  height: 18px;
  width: 100%;
  padding: 0;
  color: inherit;
  font: inherit;
  cursor: help;
  border: 1px solid var(--border-default);
  border-radius: var(--b-border-radius-radius-xs);
  overflow: hidden;
}
.segment {
  display: grid;
  place-items: center;
  min-width: 0;
  flex-basis: 0;
  overflow: hidden;
}
.amount {
  line-height: 16px;
  -webkit-text-stroke: 1.5px var(--text-inverse);
  paint-order: stroke fill;
}

.legend {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-m);
  margin-top: var(--space-m);
  span {
    display: inline-flex;
    align-items: center;
    gap: var(--space-xs);
  }
  i {
    width: 12px;
    height: 12px;
    border-radius: var(--b-border-radius-radius-xs);
  }
}
</style>
