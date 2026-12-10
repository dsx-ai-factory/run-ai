<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <span :class="{ 'status-with-details': options.tooltipLines?.length }">
    <span class="status-label">
      <span :class="getStatusClass"
        >{{ options.status }} <span v-if="displayUpdateTime" aid="status-update-time">({{ updateTime }})</span></span
      >
      <q-spinner-hourglass v-if="options.displayAnimation" class="on-left" />
    </span>
    <runai-tooltip
      v-if="options.tooltipLines?.length"
      class="status-info"
      icon="ph-bold ph-info"
      aria-label="Show status information"
      :tooltip-text="options.tooltipLines.join('. ')"
      tooltip-position="right"
      :width="options.tooltipMaxWidth || '300px'"
      size="sm"
      :popup-class="
        options.tooltipLineDividers ? 'status-detail-tooltip divided-status-tooltip' : 'status-detail-tooltip'
      "
      interactive
      @click.stop
    >
      <template #content>
        <ul v-if="options.tooltipLineDividers" class="status-tooltip-list" aria-label="Policy issues" tabindex="0">
          <li v-for="(line, index) in options.tooltipLines" :key="index">{{ line }}</li>
        </ul>
        <template v-else>
          <div v-for="(line, index) in options.tooltipLines" :key="index">{{ line }}</div>
        </template>
      </template>
    </runai-tooltip>
    <template v-else-if="options.tooltipText">
      <q-btn
        @click.stop
        class="q-ml-sm q-pa-none info-btn runai-icon-btn--default"
        icon="ph-bold ph-info"
        flat
        round
        aria-label="Show status information"
      >
        <q-menu class="q-pa-sm" v-if="options.tooltipText" anchor="center right"
          ><!-- eslint-disable-next-line vuejs-accessibility/click-events-have-key-events, vuejs-accessibility/no-static-element-interactions -->
          <div
            class="tooltip"
            :style="tooltipStyle"
            v-dompurify-html="options.tooltipText"
            @click="handleToolTipClick"
          ></div
        ></q-menu>
      </q-btn>
    </template>
  </span>
</template>

<script lang="ts">
import { defineComponent } from "vue";
import type { PropType } from "vue";
import { RunaiTooltip } from "@/components/common/runai-tooltip";

//utils
import { dateUtil } from "@/utils/date.util";

// models
import type { IStatusColOptions } from "@/models/table.model";

export default defineComponent({
  name: "runai-status",
  components: { RunaiTooltip },
  emits: ["tooltip-clicked"],
  props: {
    options: {
      type: Object as PropType<IStatusColOptions>,
      required: true,
    },
  },
  computed: {
    displayUpdateTime(): boolean {
      if (!this.updateTime) return false;
      return !this.options.displayAnimation;
    },
    updateTime(): string {
      if (this.options.statusUpdatedTimeInMs === undefined || this.options.statusUpdatedTimeInMs === null) return "";

      const timeAgo = dateUtil.timeAgo(this.options.statusUpdatedTimeInMs);

      if (timeAgo.startsWith("-")) {
        return "";
      }

      return timeAgo;
    },
    getStatusClass(): string {
      if (this.options.color) {
        return this.options.color.toLowerCase() + "-color";
      }
      return "";
    },
    tooltipStyle(): { maxWidth?: string } {
      return this.options.tooltipMaxWidth ? { maxWidth: this.options.tooltipMaxWidth } : {};
    },
  },
  methods: {
    handleToolTipClick(event: Event) {
      this.$emit("tooltip-clicked", event);
    },
  },
});
</script>
<style lang="scss" scoped>
.status-with-details,
.status-with-details .status-label {
  display: flex;
  align-items: center;
  gap: var(--space-3xs);
}

.status-with-details {
  justify-content: space-between;
}

.status-with-details .q-spinner {
  margin: 0;
}

.status-info {
  --icon-size-default: 14px;
  min-width: 24px;
  min-height: 24px;
  padding: 0;
}

:global(.q-tooltip.status-detail-tooltip) {
  padding: 10px;
  border-radius: 3px;
  box-shadow: var(--shadow-s, 0 1px 6px rgb(0 0 0 / 15%));
  line-height: 1.4;
  overflow-wrap: anywhere;
}

:global(.q-tooltip.divided-status-tooltip) {
  width: calc(100vw - 32px);
  padding: 0;
  overflow: hidden;
}

.status-tooltip-list {
  max-height: min(336px, calc(100dvh - 52px));
  overflow-y: auto;
  scrollbar-gutter: stable;
  scrollbar-width: thin;
  user-select: text;
  list-style: none;
  margin: 0;
  padding: 0;

  li {
    padding: 12px 10px;
  }

  li + li {
    border-top: 1px solid var(--border-subtle, #e0e0e0);
  }
}

.tooltip {
  font-size: 12px;
}
.success-color {
  color: $success;
}
.negative-color {
  color: $negative;
}
.warning-color {
  color: $warning;
}
.info-btn {
  color: var(--icon-default);
}
</style>
