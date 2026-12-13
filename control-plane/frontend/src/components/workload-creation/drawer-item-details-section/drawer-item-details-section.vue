<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <overlay-drawer-section-wrapper @close="$emit('close')" :header-style="{ background: '#EEEEEE' }">
    <template #header-title>
      <span class="row items-center">
        <q-icon
          v-if="displayedItem.recommendation"
          name="ph-bold ph-sparkle"
          size="24px"
          class="recommendation-icon"
          aria-hidden="true"
        />
        <item-icon-with-counter v-else :icons="displayedItem.icons || []" />
        <span>{{ displayedItem.name }}</span>
        <gpu-recommendation-help
          v-if="displayedItem.recommendation"
          :estimated="displayedItem.recommendation.estimated"
        />
      </span>
    </template>

    <template #main>
      <section class="item-details">
        <item-details :item="displayedItem" :entity="entity" />
      </section>
    </template>
  </overlay-drawer-section-wrapper>
</template>

<script lang="ts">
import type { IDrawerListItem, WorkloadCreationDrawerEntities } from "@/models/workload-creation-drawer-model";
import { OverlayDrawerSectionWrapper } from "@/components/workload-creation/overlay-drawer-section-wrapper";
import { defineComponent } from "vue";
import type { PropType } from "vue";
import { ItemIconWithCounter } from "../item-icon-with-counter";
import GpuRecommendationHelp from "../workload-drawer-item/gpu-recommendation-help.vue";
import { ItemDetails } from "../item-details";
export default defineComponent({
  name: "drawer-item-details-section",
  components: {
    OverlayDrawerSectionWrapper,
    ItemIconWithCounter,
    ItemDetails,
    GpuRecommendationHelp,
  },
  emits: ["close"],
  props: {
    displayedItem: {
      type: Object as PropType<IDrawerListItem>,
      required: true,
    },
    entity: {
      type: [String, null] as PropType<WorkloadCreationDrawerEntities | null>,
      required: true,
    },
  },
});
</script>

<style lang="scss" scoped>
.recommendation-icon {
  margin-inline-end: var(--space-xs);
  color: var(--text-brand);
}
</style>
