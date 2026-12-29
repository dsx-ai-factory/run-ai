<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <section class="node-pools-resource-section">
    <div :class="inventory ? 'scheduling-title row no-wrap items-center b-gap-m b-mt-s b-mb-m' : 'q-my-md'">
      {{ inventory ? "Node pool scheduling priority" : title }}
      <runai-tooltip :tooltip-text="nodePoolsHeaderInfoText" width="542px" class="node-pools-tooltip-text" />
    </div>
    <component
      :is="inventory ? 'workload-node-pool-table' : 'runai-draggable-list-order'"
      v-bind="inventory ? { inventory, gpuType, priorityByName } : {}"
      @remove="onRemove"
      :list="visiblePools"
      row-key="name"
      main-list-title="Node pool"
      :reset-tooltip-text="resetTooltipText"
      @change="onReorder"
      @reset="onNodePoolsOrderReset"
      :disabled="!editable"
      :disabled-tooltip="disabledTooltip"
    >
      <template #list-item="item">
        <workload-node-pool-list-item
          :node-pool="item.name"
          @remove="onRemove(item)"
          :removeable="list.length > 1"
          :disabled="item.disabled"
        />
      </template>

      <template #footer v-if="moreNodePoolsOptions && (inventory || editable)">
        <runai-dropdown
          :color="inventory ? undefined : 'primary'"
          :custom-classes="inventory ? 'add-workload-pool text-b-subtitle1-caps' : undefined"
          :aria-label="inventory ? 'Add node pool' : undefined"
          :is-disabled="isAddNodePoolDisabled"
          :disabled-tooltip="addNodePoolDisabledToolTip"
          :options="moreNodePoolsOptions"
          @on-selected="addNodePoolSelected"
        >
          <template #btn>
            <q-icon
              name="ph-bold ph-plus"
              :size="inventory ? 'var(--icon-size-default)' : 'var(--icon-size-small)'"
              :class="{ 'q-mr-sm': !inventory }"
            />
            <span>NODE POOL</span>
          </template>

          <template #option="option">
            <div>{{ option.name }}</div>
          </template>
        </runai-dropdown>
      </template>
    </component>
  </section>
</template>

<script lang="ts">
import { defineComponent, inject, reactive, type PropType } from "vue";

// Components
import { errorMessages } from "@/common/error-message.constant";
import { RunaiDraggableListOrder, RunaiDropdown } from "@/components/common";
import { WorkloadNodePoolListItem } from "@/components/section/compute-resource-section/workload-node-pool-list-item";
import WorkloadNodePoolTable from "./workload-node-pool-table.vue";
import type { NodepoolMinimal } from "@/swagger-models/cluster-service-client";
import { RunaiTooltip } from "@/components/common/runai-tooltip";

// models
import { ENodePoolsListOrigin, manuallyAddedGpuPoolsKey } from "./node-pools-resource-section.models";
import type { IComputeSectionNodePoolsPolicy } from "./node-pools-resource-section.models";

export interface INodePoolsOption {
  id: string;
  name: string;
}

export interface INodePoolsRow {
  name: string;
}

export default defineComponent({
  name: "node-pools-resource-section",
  components: {
    WorkloadNodePoolTable,
    RunaiDraggableListOrder,
    WorkloadNodePoolListItem,
    RunaiDropdown,
    RunaiTooltip,
  },
  emits: ["list-changed", "item-removed"],
  props: {
    inventory: Array as PropType<NodepoolMinimal[]>,
    inventoryReady: {
      type: Boolean,
      default: true,
    },
    gpuType: String,
    selectedNodePools: {
      type: Array as PropType<Array<string>>,
      required: true,
    },
    allNodePools: {
      type: [Array, null] as PropType<Array<string> | null>,
      required: true,
    },
    nodePoolsListOrigin: {
      type: String as PropType<ENodePoolsListOrigin>,
      required: true,
    },
    policy: {
      type: [Object, null] as PropType<IComputeSectionNodePoolsPolicy | null>,
      required: false,
    },
    applyPolicyDefaults: {
      type: Boolean as PropType<boolean>,
      required: false,
      default: true,
    },
    disabled: {
      type: Boolean as PropType<boolean>,
      required: false,
      default: false,
    },
    disabledTooltip: {
      type: String as PropType<string>,
      required: false,
      default: "",
    },
  },
  data() {
    return {
      list: [] as Array<INodePoolsRow>,
      originList: [] as string[],
    };
  },
  setup() {
    const manuallyAddedPools = inject(manuallyAddedGpuPoolsKey, () => reactive(new Set<string>()), true);
    return { manuallyAddedPools };
  },
  created() {
    const defaults = this.policy?.defaults;
    const useDefaults = !!defaults && (this.applyPolicyDefaults || this.policy?.rules?.canEdit === false);
    this.originList = [...(useDefaults ? defaults : this.selectedNodePools)];
    this.applyPoolNames(this.originList, useDefaults);
  },
  computed: {
    priorityByName(): Map<string, number> {
      return new Map(this.list.map((pool, index) => [pool.name, index + 1]));
    },
    visiblePools(): INodePoolsRow[] {
      if (!this.gpuType || !this.inventory || !this.inventoryReady) return this.list;
      const matching = new Set(
        this.inventory
          .filter((pool) => pool.gpuTypes?.some((gpu) => gpu.type === this.gpuType))
          .map((pool) => pool.name),
      );
      return this.list.filter((pool) => matching.has(pool.name) || this.manuallyAddedPools.has(pool.name));
    },
    moreNodePoolsOptions(): Array<INodePoolsOption> | null {
      if (!this.allNodePools) return null;
      const visibleNames = new Set(this.visiblePools.map((pool) => pool.name));
      return this.allNodePools.filter((name) => !visibleNames.has(name)).map((name) => ({ id: name, name }));
    },
    title(): string {
      return this.editable
        ? "Drag to set the order of priority of the node pools on which the scheduler try to run the workload"
        : "The order of priority of the node pools on which the scheduler try to run the workload";
    },
    resetTooltipText(): string {
      return this.policy?.defaults ? `Reset to policy's default` : `Reset to ${this.nodePoolsListOrigin}'s default`;
    },
    nodePoolsHeaderInfoText(): string {
      const projectInfo = `When a workload is created, the scheduler will try to run it on the first node pool on the list. If the
      node pool doesn't have free resources, the scheduler will move on to the next one until it finds one that's available.
      Drag and drop them to change the order, remove unwanted ones, or reset to the default order defined in the project.`;

      const tempInfo = `When a workload is created, the scheduler will try to run it on the first node pool on the list. If the
      node pool doesn't have free resources, the scheduler will move on to the next one until it finds one that's available.
      Drag and drop them to change the order, remove unwanted ones, or reset to the default order defined in the template.`;

      const lockedAndListFromPolicy = `When a workload is created, the scheduler will try to run it on the first node pool on the list. If the node pool
      doesn't have free resources, the scheduler will move on to the next one until it finds one that's available.
      Based on the policy set by your admin, the list can't be modified.`;

      const listFromPolicy = `When a workload is created, the scheduler will try to run it on the first node pool on the list. If
      the node pool doesn't have free resources, the scheduler will move on to the next one until it finds one that's available.
      Drag and drop them to change the order, remove unwanted ones, or reset to the default order defined in the policy set by your admin.`;

      if (!this.editable && this.policy?.defaults) {
        return lockedAndListFromPolicy;
      } else if (this.policy?.defaults) {
        return listFromPolicy;
      } else if (this.nodePoolsListOrigin === ENodePoolsListOrigin.Template) {
        return tempInfo;
      }

      // default case: this.nodePoolsListOrigin === ENodePoolsListOrigin.Project
      return projectInfo;
    },
    editable(): boolean {
      if (this.disabled) return false;
      if (this.policy?.rules?.canEdit !== undefined && this.policy?.rules?.canEdit !== null) {
        return this.policy.rules.canEdit;
      }
      return !this.disabled;
    },
    isAddNodePoolDisabled(): boolean {
      return !this.editable || !this.moreNodePoolsOptions?.length;
    },
    addNodePoolDisabledToolTip(): string {
      if (this.editable) {
        return "No more node pools to add";
      }
      return this.disabledTooltip || errorMessages.CANT_BE_MODIFIED_POLICY;
    },
  },
  methods: {
    applyPoolNames(names: string[], emitDefaults = false): void {
      // The scheduling table uses pool names as row keys. Keep the first priority for each pool.
      const priorities = this.inventory ? [...new Set(names)] : names;
      this.list = priorities.map((name) => ({ name }));
      if (emitDefaults || (this.editable && priorities.length !== names.length)) {
        // Locked defaults are compared verbatim by policy validation.
        this.$emit("list-changed", this.editable ? [...priorities] : [...names]);
      }
    },
    addNodePoolSelected(nodePoolSelected: INodePoolsOption): void {
      const { name } = nodePoolSelected;
      if (this.gpuType) this.manuallyAddedPools.add(name);
      if (!this.priorityByName.has(name)) this.onNodePoolsOrderChanged([...this.list, { name }]);
    },
    onReorder(orderedPools: INodePoolsRow[]): void {
      if (orderedPools.length === this.list.length) {
        this.onNodePoolsOrderChanged(orderedPools);
        return;
      }
      // A filtered drag changes the visible priorities while preserving the other pools' positions.
      const reordered = new Set(orderedPools.map((pool) => pool.name));
      let index = 0;
      this.onNodePoolsOrderChanged(this.list.map((pool) => (reordered.has(pool.name) ? orderedPools[index++] : pool)));
    },
    onNodePoolsOrderChanged(nodePools: Array<INodePoolsRow>): void {
      this.list = nodePools;
      this.$emit(
        "list-changed",
        nodePools.map((nodePool: INodePoolsRow) => nodePool.name),
      );
    },
    onNodePoolsOrderReset(): void {
      this.manuallyAddedPools.clear();
      this.applyPoolNames(this.policy?.defaults ?? this.originList, true);
    },
    onRemove(nodePool: INodePoolsRow): void {
      this.manuallyAddedPools.delete(nodePool.name);
      this.onNodePoolsOrderChanged(this.list.filter((item: INodePoolsRow) => nodePool.name !== item.name));
    },
  },
  watch: {
    selectedNodePools(names: string[]) {
      this.applyPoolNames(names);
      for (const name of this.manuallyAddedPools) {
        if (!names.includes(name)) this.manuallyAddedPools.delete(name);
      }
    },
    gpuType() {
      this.manuallyAddedPools.clear();
    },
  },
});
</script>

<style scoped lang="scss">
.scheduling-title .node-pools-tooltip-text {
  min-width: var(--button-size-small);
  min-height: var(--button-size-small);
}
:deep(.add-workload-pool) {
  color: var(--interactive-secondary-default-text);
  min-height: var(--button-size-default);
  padding-inline: var(--space-s);
  .btn-container {
    gap: var(--space-s);
  }
  .q-icon {
    color: var(--interactive-secondary-default-icon);
  }
}
</style>
