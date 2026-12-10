<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <q-td :style="statusOptions.colStyle">
    <div v-if="statusOptions.tooltipLines?.length" class="status-cell">
      <runai-status :options="statusOptions">
        <template #tooltip>
          <runai-tooltip
            class="status-cell-info"
            icon="ph-bold ph-info"
            aria-label="Show status information"
            :tooltip-text="statusOptions.tooltipLines.join('. ')"
            tooltip-position="right"
            :width="statusOptions.tooltipMaxWidth || '300px'"
            :popup-class="
              statusOptions.tooltipLineDividers
                ? 'status-cell-tooltip status-cell-issues-tooltip'
                : 'status-cell-tooltip'
            "
            interactive
            @click.stop
          >
            <template #content>
              <q-list
                v-if="statusOptions.tooltipLineDividers"
                tag="ul"
                separator
                class="status-cell-issues-list"
                aria-label="Status details"
                tabindex="0"
              >
                <q-item v-for="(line, index) in statusOptions.tooltipLines" :key="index" tag="li">
                  <q-item-section>{{ line }}</q-item-section>
                </q-item>
              </q-list>
              <div v-else v-for="(line, index) in statusOptions.tooltipLines" :key="index">{{ line }}</div>
            </template>
          </runai-tooltip>
        </template>
      </runai-status>
    </div>
    <runai-status v-else :options="statusOptions" @tooltip-clicked="handleToolTipClick" />
  </q-td>
</template>

<script lang="ts">
import { defineComponent } from "vue";
import type { PropType } from "vue";

// utils
import { getFieldContent } from "@/utils/table-format.util";
// models
import type { IStatusColOptions } from "@/models/table.model";
import type { ITableColumn } from "@/models/table.model";
import { RunaiStatus } from "@/components/common/runai-status/";
import { RunaiTooltip } from "@/components/common/runai-tooltip";

export default defineComponent({
  components: { RunaiStatus, RunaiTooltip },
  emits: ["custom-cell-event"],
  props: {
    row: {
      type: Object as PropType<any>, // eslint-disable-line @typescript-eslint/no-explicit-any
      required: true,
    },
    column: {
      type: Object as PropType<ITableColumn>,
      required: true,
    },
  },
  computed: {
    statusOptions(): IStatusColOptions {
      return getFieldContent(this.column, this.row);
    },
  },
  methods: {
    handleToolTipClick(event: Event) {
      const target = event.target as HTMLInputElement;
      // emit event only if the specific element was clicked (id starts with "status-col-emit")
      if (target.id?.startsWith("status-col-emit")) {
        this.$emit("custom-cell-event");
      }
    },
  },
});
</script>
<style lang="scss" scoped>
.status-cell {
  display: flex;
  align-items: center;
  gap: var(--space-3xs);

  :deep(.q-spinner) {
    margin: 0;
  }
}

.status-cell-info {
  min-width: 24px;
  min-height: 24px;
  margin-inline-start: auto;
  padding: 0;
}

:global(.q-tooltip.status-cell-tooltip) {
  padding: 10px;
  border-radius: 3px;
  box-shadow: var(--shadow-s, 0 1px 6px rgb(0 0 0 / 15%));
  line-height: 1.4;
  overflow-wrap: anywhere;
}

:global(.q-tooltip.status-cell-tooltip.status-cell-issues-tooltip) {
  width: calc(100vw - 32px);
  padding: 0;
  overflow: hidden;
}

.status-cell-issues-list {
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
