<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <div v-if="hoverTooltip" class="status-with-tooltip row items-center no-wrap">
    <span :class="getStatusClass"
      >{{ options.status }} <span v-if="displayUpdateTime" aid="status-update-time">({{ updateTime }})</span></span
    >
    <q-spinner-hourglass class="on-left" v-if="options.displayAnimation" />
    <runai-tooltip
      class="q-ml-auto q-pa-none"
      icon="ph-bold ph-info"
      aria-label="Show status information"
      :tooltip-text="hoverTooltip.kind === 'hoverText' ? hoverTooltip.text : ''"
      tooltip-position="right"
      :width="options.tooltipMaxWidth || '300px'"
      :popup-class="hoverTooltip.kind === 'dividerList' ? 'status-issues-tooltip' : undefined"
      interactive
      @click.stop
    >
      <template v-if="hoverTooltip.kind === 'dividerList'" #content>
        <q-list
          tag="ul"
          separator
          class="status-issues-list q-ma-none q-pa-none"
          aria-label="Status details"
          tabindex="0"
        >
          <q-item v-for="(item, index) in hoverTooltip.items" :key="index" tag="li">
            <q-item-section>{{ item }}</q-item-section>
          </q-item>
        </q-list>
      </template>
    </runai-tooltip>
  </div>
  <template v-else>
    <span :class="getStatusClass"
      >{{ options.status }} <span v-if="displayUpdateTime" aid="status-update-time">({{ updateTime }})</span></span
    >
    <q-spinner-hourglass class="on-left" v-if="options.displayAnimation" />
    <template v-if="options.tooltipText">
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
  </template>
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
    hoverTooltip(): IStatusColOptions["tooltip"] {
      const tooltip = this.options.tooltip;
      if (tooltip?.kind === "dividerList" && tooltip.items.length) return tooltip;
      if (tooltip?.kind === "hoverText" && tooltip.text.trim()) return tooltip;
      return undefined;
    },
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

.status-with-tooltip {
  gap: var(--space-3xs);

  :deep(.q-spinner) {
    margin: 0;
  }
}

:global(.q-tooltip.status-issues-tooltip) {
  width: calc(100vw - 32px);
  padding: 0;
  overflow: hidden;
}

.status-issues-list {
  max-height: min(336px, calc(100dvh - 52px));
  overflow-y: auto;
  overflow-wrap: anywhere;
  user-select: text;
  list-style: none;
}
</style>
