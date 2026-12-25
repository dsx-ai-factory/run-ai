<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <q-item
    class="workload-drawer-item q-pa-md"
    :clickable="!item.disabled"
    :focused="focused"
    :class="{
      selected,
      focused: focused && !selected,
      'workload-drawer-item--compute': isCompute,
      'workload-drawer-item--recommendation': item.recommendation,
    }"
    @click.stop="$emit('item-clicked', { id: item.id, name: item.name, kind: item.kind })"
  >
    <section class="icons-section row items-center" :class="[disabledClass, { 'q-mr-md': !isCompute }]">
      <q-icon
        v-if="item.recommendation"
        name="ph-bold ph-sparkle"
        size="24px"
        class="recommendation-icon"
        aria-hidden="true"
      />
      <item-icon-with-counter v-else :icons="icons" />
    </section>
    <q-item-section class="text-section row justify-center" :class="disabledClass">
      <template v-if="isCompute">
        <template v-if="item.recommendation">
          <q-badge class="recommendation-badge text-b-body1-md self-start" label="Recommended" />
          <div class="recommendation-title row no-wrap justify-center items-center full-width">
            <span class="item-label text-b-h6-md col-shrink">{{ item.name }}</span>
            <gpu-recommendation-help class="recommendation-help col-auto" />
          </div>
        </template>
        <span v-else class="item-label text-b-h6-md ellipsis">{{ item.name }}</span>
        <span v-if="item.description" class="item-description text-b-body1 text-b-sub">{{ item.description }}</span>
      </template>
      <template v-else>
        <q-item-label class="item-label" lines="1">{{ item.name }}</q-item-label>
        <q-item-label class="item-description" lines="2">{{ item.description || "" }}</q-item-label>
      </template>
    </q-item-section>
    <section class="actions-section row">
      <q-btn
        aid="workload-drawer-item-policy-button"
        v-if="showPolicyInfoButton"
        @click.stop="onPolicyClicked"
        class="btn-icon-md"
        icon="ph-bold ph-clipboard-text"
        flat
        round
        size="12px"
        color="icon-default"
      >
        <q-tooltip>Policy is applied</q-tooltip>
      </q-btn>
      <q-btn
        v-if="item.details.length"
        aid="workload-drawer-item-details-button"
        @click="onDetailsClicked"
        :aria-label="`More information about ${item.name}`"
        icon="ph-bold ph-info"
        class="btn-icon-md"
        flat
        round
        size="12px"
        color="icon-default"
      >
        <q-tooltip anchor="bottom left" :offset="[-10, 14]">More info</q-tooltip>
      </q-btn>
    </section>
    <q-tooltip v-if="item.disabled && item.disabledInfo" anchor="bottom middle" :offset="[0, -10]">{{
      item.disabledInfo
    }}</q-tooltip>
  </q-item>
</template>

<script lang="ts">
import type { IDrawerListItem, IDrawerListItemIcon } from "@/models/workload-creation-drawer-model";
import { AssetKind } from "@/swagger-models/assets-service-client";
import { ItemIconWithCounter } from "../item-icon-with-counter";
import GpuRecommendationHelp from "./gpu-recommendation-help.vue";
import { defineComponent } from "vue";
import type { PropType } from "vue";

export default defineComponent({
  name: "workload-drawer-item",
  components: {
    ItemIconWithCounter,
    GpuRecommendationHelp,
  },
  emits: ["item-clicked", "policy-clicked", "details-clicked"],
  props: {
    item: {
      type: Object as PropType<IDrawerListItem>,
      required: true,
    },
    focused: {
      type: Boolean as PropType<boolean>,
      default: false,
    },
    selected: {
      type: Boolean as PropType<boolean>,
      default: false,
    },
  },
  computed: {
    isCompute(): boolean {
      return !!this.item.recommendation || this.item.kind === AssetKind.Compute;
    },
    icons(): IDrawerListItemIcon[] {
      return this.item.icons || [];
    },
    showPolicyInfoButton(): boolean {
      return !!this.item.policy?.reason?.[0]?.field;
    },
    disabledClass(): string {
      if (this.item.disabled) return "disabled";
      return "";
    },
  },
  methods: {
    onPolicyClicked(ev: Event): void {
      ev.stopPropagation();
      this.$emit("policy-clicked", this.item.id);
    },
    onDetailsClicked(ev: Event): void {
      ev.stopPropagation();
      this.$emit("details-clicked", this.item.id);
    },
  },
});
</script>
<style lang="scss">
.q-item.workload-drawer-item {
  max-width: 372px;
  min-height: 79px;
  &.selected {
    background-color: rgba(6, 84, 254, 0.1);
  }
  &.focused {
    background-color: rgba(238, 238, 238, 0.9);
  }
  &.workload-drawer-item--compute {
    min-height: 80px;
    column-gap: 8px;

    .text-section {
      gap: var(--space-3xs);
    }
    .item-label,
    .item-description {
      max-width: 245px;
      min-width: 0;
      overflow-wrap: anywhere;
    }
  }
  &.workload-drawer-item--recommendation {
    padding: var(--space-m);
    gap: 24px;

    .recommendation-help {
      min-width: 20px;
      min-height: 20px;
      margin-left: var(--space-xs);
    }

    &.focused {
      background-color: var(--bg-primary-hover);
    }

    &:not(.disabled):hover {
      background-color: var(--interactive-secondary-pressed-bg);

      // Keep Quasar's overlay from tinting the badge and text.
      > .q-focus-helper {
        display: none;
      }
    }
  }
  .recommendation-icon {
    color: var(--text-brand);
  }
  .recommendation-badge {
    line-height: 18px;
    border-radius: var(--b-border-radius-radius-xs);
    padding: var(--space-3xs) var(--space-2xs);
    background-color: var(--bg-primary-pressed);
    color: var(--text-brand);
  }
  &:not(.workload-drawer-item--compute) .text-section {
    .item-label {
      font-size: 16px;
      font-weight: 700;
    }
    .item-description {
      font-size: 12px;
      font-weight: 400;
    }
  }
  .actions-section {
    align-items: center;
  }
  .icons-section {
    position: relative;
    .additionals-counter {
      background-color: $body-background-color;
      position: absolute;
      top: 0;
      left: 0;
      transform: translate(50%, 50%);
    }
  }
}
</style>
