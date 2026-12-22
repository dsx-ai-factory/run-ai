<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <div class="compute-group">
    <div v-if="group.role" :class="{ master: group.role === 'master' }" class="summary-row role">
      <span class="text-b-body1-md">{{ roleLabels[group.role] }}</span>
      <span v-if="group.role === 'worker'">{{ group.workersPerReplica ?? group.count }}</span>
    </div>
    <div class="summary-row">
      <span>GPU Type</span>
      <span class="gpu-badge">{{ group.gpuType || "Any" }}</span>
    </div>
    <div class="summary-row">
      <span>GPU Devices</span><span>{{ group.devices }}</span>
    </div>
    <div class="summary-row memory">
      <span>Memory / device</span>
      <span v-if="group.devices && group.bytes" aid="compute-memory-per-device">
        <template v-if="group.exceededCapacity">
          <span class="exceeded">{{ formatMemory(group.bytes) }}</span>
          / {{ capacityLabel }}
        </template>
        <template v-else>
          {{ formatMemory(group.bytes) }}
          <span v-if="group.fraction && group.memory.type !== 'whole'" class="suffix">({{ percent }})</span>
        </template>
      </span>
      <span v-else-if="!group.devices || group.role" class="suffix">({{ percent }})</span>
      <span v-else>{{ percent }}</span>
    </div>
    <div v-if="showCpu" class="cpu">
      <div class="summary-row">
        <span>CPU Compute</span>
        <span>{{ cores }}</span>
      </div>
      <div class="summary-row">
        <span>CPU Memory</span>
        <span>{{ formatMemory({ low: group.cpuMemoryBytes, high: group.cpuMemoryBytes }) }}</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from "vue";
import { formatGpu, formatMemory, formatRange, type TGroupEstimate } from "./compute-estimate";

const props = defineProps<{ group: TGroupEstimate; precision: number }>();
const roleLabels = { worker: "Workers", leader: "Leader", master: "Master" };
const percent = computed(() => `${formatRange(props.group.fraction, 100, props.precision)}%`);
const capacityLabel = computed(() => {
  const { bytes, exceededCapacity } = props.group;
  if (!bytes || !exceededCapacity) return;
  const capacity = { low: exceededCapacity, high: exceededCapacity };
  const label = formatMemory(capacity);
  // A device can be just short of a whole MB. Keep the shortfall visible.
  return label === formatMemory(bytes) ? formatMemory(capacity, 9) : label;
});
const showCpu = computed(() => {
  const { devices, role, cpuCores, cpuMemoryBytes, higherCpuLimit } = props.group;
  return !devices || role || cpuCores || cpuMemoryBytes || higherCpuLimit;
});
const cores = computed(() => {
  const { cpuCores, role } = props.group;
  if (cpuCores < 1 && (cpuCores || !role)) return `${formatGpu(cpuCores * 1000)} millicores`;
  return `${formatGpu(cpuCores)} ${cpuCores === 1 ? "core" : "cores"}`;
});
</script>

<style scoped lang="scss">
.compute-group,
.cpu {
  display: grid;
  gap: var(--space-s);
}
.cpu {
  margin-top: var(--space-s);
}
.role {
  height: 32px;
  margin-bottom: calc(var(--space-2xs) - var(--space-s));
  &.master {
    height: 27px;
  }
  & ~ .cpu {
    margin-top: var(--space-m);
  }
}
.gpu-badge {
  padding-inline: var(--space-xs);
  background: var(--b-bg-secondary-default);
  border-radius: var(--b-border-radius-radius-xs);
}
.memory {
  margin-block: 2px;
  padding-left: calc(var(--space-m) - 1px);
  border-left: 1px solid var(--border-subtle);
}
.suffix {
  color: var(--b-text-sub);
  font-size: 14px;
}
</style>
