<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <span :class="{ 'status-with-details': options.issueDetails?.messages.length || options.tooltipLines?.length }">
    <span class="status-label">
      <span :class="getStatusClass"
        >{{ options.status }} <span v-if="displayUpdateTime" aid="status-update-time">({{ updateTime }})</span></span
      >
      <q-spinner-hourglass v-if="options.displayAnimation" class="on-left" />
    </span>
    <template v-if="options.issueDetails?.messages.length">
      <q-btn
        class="status-info info-btn runai-icon-btn--default"
        icon="ph-bold ph-info"
        size="sm"
        flat
        round
        aria-label="Show policy issues"
        aria-haspopup="dialog"
        @click.stop="isIssuesDialogOpen = true"
      />
      <runai-base-dialog
        :model-value="isIssuesDialogOpen"
        size="width-md"
        body-max-height="min(400px, max(160px, calc(100dvh - 220px)))"
        no-padding
        @close="isIssuesDialogOpen = false"
      >
        <template #header>Policy issues</template>
        <template #subheader>
          {{ options.issueDetails.messages.length }}
          {{ options.issueDetails.messages.length === 1 ? "issue" : "issues" }}
          <span v-if="options.issueDetails.subject" class="issue-details-subject">
            · {{ options.issueDetails.subject }}</span
          >
        </template>
        <template #body>
          <ul class="issue-details-list">
            <li v-for="(message, index) in options.issueDetails.messages" :key="index">{{ message }}</li>
          </ul>
        </template>
        <template #footer>
          <q-btn color="primary" label="Close" @click="isIssuesDialogOpen = false" />
        </template>
      </runai-base-dialog>
    </template>
    <runai-tooltip
      v-else-if="options.tooltipLines?.length"
      class="status-info"
      icon="ph-bold ph-info"
      aria-label="Show status information"
      :tooltip-text="options.tooltipLines.join('. ')"
      tooltip-position="right"
      width="300px"
      size="sm"
      popup-class="status-detail-tooltip"
      interactive
      @click.stop
    >
      <template #content>
        <div v-for="(line, index) in options.tooltipLines" :key="index">{{ line }}</div>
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
import { RunaiBaseDialog } from "@/components/common/runai-base-dialog";
import { RunaiTooltip } from "@/components/common/runai-tooltip";

//utils
import { dateUtil } from "@/utils/date.util";

// models
import type { IStatusColOptions } from "@/models/table.model";

export default defineComponent({
  name: "runai-status",
  components: { RunaiBaseDialog, RunaiTooltip },
  emits: ["tooltip-clicked"],
  props: {
    options: {
      type: Object as PropType<IStatusColOptions>,
      required: true,
    },
  },
  data() {
    return { isIssuesDialogOpen: false };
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

.issue-details-subject,
.issue-details-list {
  overflow-wrap: anywhere;
}

.issue-details-list {
  list-style: none;
  margin: 0;
  padding: 0;
  user-select: text;

  li {
    padding: 12px 16px;
  }

  li + li {
    border-top: 1px solid var(--border-subtle, #dedede);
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
