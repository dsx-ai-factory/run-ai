<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <q-td :style="options.colStyle">
    <div v-if="options.tooltipLines?.length" class="policy-status">
      <div class="policy-status-label"><runai-status :options="options" /></div>
      <runai-tooltip
        class="policy-status-info"
        icon="ph-bold ph-info"
        aria-label="Show status information"
        :tooltip-text="options.tooltipLines.join('. ')"
        tooltip-position="right"
        :width="options.tooltipMaxWidth || '300px'"
        :popup-class="
          options.tooltipLineDividers ? 'policy-status-tooltip policy-issues-tooltip' : 'policy-status-tooltip'
        "
        interactive
        @click.stop
      >
        <template #content>
          <q-list
            v-if="options.tooltipLineDividers"
            tag="ul"
            separator
            class="policy-issues-list"
            aria-label="Policy issues"
            tabindex="0"
          >
            <q-item v-for="(line, index) in options.tooltipLines" :key="index" tag="li">
              <q-item-section>{{ line }}</q-item-section>
            </q-item>
          </q-list>
          <div v-else v-for="(line, index) in options.tooltipLines" :key="index">{{ line }}</div>
        </template>
      </runai-tooltip>
    </div>
    <runai-status v-else :options="options" />
  </q-td>
</template>

<script setup lang="ts">
import { computed } from "vue";
import { RunaiStatus } from "@/components/common/runai-status";
import { RunaiTooltip } from "@/components/common/runai-tooltip";
import type { ITableColumn } from "@/models/table.model";
import type { PolicyListEntry } from "@/swagger-models/policy-service-client";
import { getFieldContent } from "@/utils/table-format.util";
import type { IPolicyListStatusOptions } from "@/utils/policy.util/policy.util";

const props = defineProps<{ row: PolicyListEntry; column: ITableColumn }>();
const options = computed<IPolicyListStatusOptions>(() => getFieldContent(props.column, props.row));
</script>

<style lang="scss" scoped>
.policy-status,
.policy-status-label {
  display: flex;
  align-items: center;
  gap: var(--space-3xs);
}

.policy-status {
  justify-content: space-between;
}

.policy-status-label :deep(.q-spinner) {
  margin: 0;
}

.policy-status-info {
  --icon-size-default: 14px;
  min-width: 24px;
  min-height: 24px;
  padding: 0;
}

:global(.q-tooltip.policy-status-tooltip) {
  padding: 10px;
  border-radius: 3px;
  box-shadow: var(--shadow-s, 0 1px 6px rgb(0 0 0 / 15%));
  line-height: 1.4;
  overflow-wrap: anywhere;
}

:global(.q-tooltip.policy-status-tooltip.policy-issues-tooltip) {
  width: calc(100vw - 32px);
  padding: 0;
  overflow: hidden;
}

.policy-issues-list {
  max-height: min(336px, calc(100dvh - 52px));
  overflow-y: auto;
  scrollbar-gutter: stable;
  scrollbar-width: thin;
  user-select: text;
  list-style: none;
  margin: 0;
  padding: 0;

  .q-item {
    min-height: 0;
    padding: 12px 10px;
  }
}
</style>
