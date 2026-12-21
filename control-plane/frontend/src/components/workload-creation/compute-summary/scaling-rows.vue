<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <div class="scaling-rows">
    <div v-for="(count, bound) in { min: group.min, max: group.max }" :key="bound" class="summary-row">
      <span>{{ bound }} ({{ count }}×)</span>
      <span>{{ deviceCount(count) }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { formatRange, multiply, type TGroupEstimate } from "./compute-estimate";
const props = defineProps<{ group: TGroupEstimate; precision: number }>();
function deviceCount(count: number) {
  const value = formatRange(multiply(props.group.perPod, count), 1, props.precision);
  return `${value} ${value === "1" ? "device" : "devices"}`;
}
</script>

<style scoped>
.scaling-rows {
  display: grid;
  gap: var(--space-s);
}
</style>
