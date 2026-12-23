<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <div class="node-pools-priority-list row no-wrap">
    <runai-priority-list
      v-if="showList"
      aid="node-pools-priority-list"
      title="Node pools"
      subtitle="Priority order"
      :tooltip="
        reorderHidden ? EOrgUnitFormTooltip.NodePoolsPriorityOrderReadOnly : EOrgUnitFormTooltip.NodePoolsPriorityOrder
      "
      :items="nodePools"
      :disabled-items="disabledNodePools"
      :disabled-item-tooltip="disabledNodePoolTooltip"
      :model-value="modelValue"
      :disable-reorder="disableReorder"
      :disable-reorder-tooltip="disableReorderTooltip"
      :hide-reorder="reorderHidden"
      @update:model-value="emit('update:model-value', $event)"
      @update:items="emit('update:node-pools', $event)"
    />
    <div class="node-pools-priority-list-content col">
      <slot />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from "vue";
import { RunaiPriorityList } from "@/components/common/runai-priority-list";
import { EOrgUnitFormTooltip } from "@/models/org-unit-forms.model";
import { usePermissionStore } from "@/stores/permissions.store";
import { Action, ResourceType } from "@/swagger-models/authorization-client";

export interface Props {
  nodePools: string[];
  disabledNodePools?: string[];
  disabledNodePoolTooltip?: string;
  modelValue: string;
  disableReorder?: boolean;
  disableReorderTooltip?: string;
  hideReorder?: boolean;
  alwaysShow?: boolean;
}

const props = withDefaults(defineProps<Props>(), {
  disabledNodePools: () => [],
  disableReorder: false,
  hideReorder: false,
  alwaysShow: false,
});

const emit = defineEmits<{
  "update:model-value": [nodePool: string];
  "update:node-pools": [nodePools: string[]];
}>();

const permissionStore = usePermissionStore();
const reorderHidden = computed(
  () => props.hideReorder || !permissionStore.hasPermission(ResourceType.Nodepools, Action.Update),
);
const showList = computed(() => props.alwaysShow || props.nodePools.length > 1);
</script>

<style scoped lang="scss">
.node-pools-priority-list {
  width: 100%;

  // Scoped to the title so the reorder arrows, which read the same variable, keep their size.
  :deep(.priority-list-title) {
    --icon-size-default: var(--icon-size-small);
  }
}

.node-pools-priority-list-content {
  min-width: 0;
}
</style>
