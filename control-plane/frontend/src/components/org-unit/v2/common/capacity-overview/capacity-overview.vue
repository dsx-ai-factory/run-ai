<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <div class="capacity-overview">
    <div class="capacity-label text-b-subtitle1" :aid="`${aid}-title`">{{ title }}</div>
    <div class="capacity" :aid="aid">
      <q-skeleton
        v-if="loading"
        type="text"
        width="72px"
        height="32px"
        :aid="`${aid}-loading`"
        :aria-label="loadingLabel"
      />
      <template v-else>
        <span class="capacity-number">{{ value }}</span> <span class="capacity-unit">GPUs</span>
        <q-icon
          v-if="tooltip"
          class="capacity-help"
          name="ph-bold ph-question"
          size="16px"
          tabindex="0"
          role="img"
          :aria-label="`About ${title}`"
          :aid="`${aid}-help`"
          ><q-tooltip max-width="340px">{{ tooltip }}</q-tooltip></q-icon
        >
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
export interface Props {
  title: string;
  value: string;
  aid: string;
  loading?: boolean;
  loadingLabel?: string;
  tooltip?: string;
}

withDefaults(defineProps<Props>(), { loading: false, loadingLabel: "Loading capacity", tooltip: undefined });
</script>

<style scoped lang="scss">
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

.capacity-help {
  align-self: center;
  color: var(--b-text-sub);
  cursor: help;
}
</style>
