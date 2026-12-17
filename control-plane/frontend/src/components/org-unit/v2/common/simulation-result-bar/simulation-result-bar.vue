<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->
<template>
  <div class="simulation-values" role="img" :aria-label="`Allocated ${display.allocated}, unmet ${display.unmet}`">
    <q-resize-observer @resize="measure" />
    <div class="simulation-segments" @transitionend="measure">
      <span
        ref="allocatedSegment"
        class="allocated"
        :style="{ width: `${width(allocated)}%`, '--guaranteed-share': `${guaranteedShare}%` }"
      >
        <span ref="allocatedLabel" class="segment-value" :class="{ invisible: !showAllocated }">{{
          display.allocated
        }}</span>
      </span>
      <span v-if="!hideAllocationMarker" class="allocation-marker" aria-hidden="true" />
      <span ref="unmetSegment" class="unmet" :style="{ width: `${width(unmet)}%` }">
        <span ref="unmetLabel" class="segment-value" :class="{ invisible: !showUnmet }">{{ display.unmet }}</span>
      </span>
    </div>
  </div>
</template>
<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from "vue";
import { integerSimulationValues } from "@/utils/node-pool-scheduling.util/node-pool-simulation-display.util";
const props = defineProps<{
  allocated: number;
  guaranteed: number;
  unmet: number;
  demand: number;
  capacity: number;
  hideAllocationMarker?: boolean;
  independentLabels?: boolean;
}>();
const allocatedSegment = ref<HTMLElement>();
const unmetSegment = ref<HTMLElement>();
const allocatedLabel = ref<HTMLElement>();
const unmetLabel = ref<HTMLElement>();
const showAllocated = ref(true);
const showUnmet = ref(true);
const display = computed(() => integerSimulationValues(props));
const guaranteedShare = computed(() =>
  props.allocated > 0 ? Math.min(100, Math.max(0, (props.guaranteed / props.allocated) * 100)) : 100,
);
const width = (value: number) => Math.min(100, Math.max(0, (value / (props.capacity || 1)) * 100));
function measure() {
  if (!allocatedSegment.value || !unmetSegment.value || !allocatedLabel.value || !unmetLabel.value) return;
  const barWidth = allocatedSegment.value.parentElement?.clientWidth;
  if (!barWidth) return;
  // Check both the rendered width during a transition and the final share of the bar.
  const fits = (segment: HTMLElement, label: HTMLElement, value: number) =>
    label.getBoundingClientRect().width + 8 <= Math.min(segment.clientWidth, (barWidth * width(value)) / 100);
  const allocatedFits = fits(allocatedSegment.value, allocatedLabel.value, props.allocated);
  const unmetFits = fits(unmetSegment.value, unmetLabel.value, props.unmet);
  showAllocated.value = allocatedFits && (props.independentLabels || unmetFits);
  showUnmet.value = unmetFits && (props.independentLabels || allocatedFits);
}
watch(
  () => [props.allocated, props.unmet, props.demand, props.capacity, props.independentLabels],
  () => void nextTick(measure),
  { flush: "post" },
);
onMounted(() => {
  measure();
  void document.fonts?.ready.then(measure);
});
</script>
<style scoped lang="scss">
.simulation-values {
  position: relative;
  width: 100%;
  height: 100%;
}
.simulation-segments {
  position: relative;
  display: flex;
  width: 100%;
  height: 100%;
  overflow: hidden;
  border-radius: 2px;
}
.allocated,
.unmet {
  height: 100%;
  text-align: center;
  -webkit-text-stroke: 1.4px var(--text-inverse);
  paint-order: stroke fill;
  transition: width 180ms ease-out;
}
.allocated {
  flex: 0 0 auto;
  max-width: var(--max-allocation, 100%);
  background: linear-gradient(to right, $blue-5 var(--guaranteed-share), $blue-3 var(--guaranteed-share));
  overflow: hidden;
}
.unmet {
  flex: 0 1 auto;
  min-width: 0;
  background: $amber-3;
}
.segment-value {
  display: inline-block;
  white-space: nowrap;
}
.allocation-marker {
  position: relative;
  align-self: center;
  flex: 0 0 4px;
  margin-right: -4px;
  height: 38px;
  border-inline: 1px solid var(--text-inverse);
  background: repeating-linear-gradient(to bottom, var(--b-text-main) 0 3px, var(--text-inverse) 3px 6px);
  transform: translateX(-3px);
}
@media (prefers-reduced-motion: reduce) {
  .allocated,
  .unmet {
    transition: none;
  }
}
</style>
