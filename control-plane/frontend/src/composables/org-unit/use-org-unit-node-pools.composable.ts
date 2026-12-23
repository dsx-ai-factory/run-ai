/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { computed, ref, watch, type Ref } from "vue";
import { ESaveOrgUnitAction, EStepNames } from "@/models/org-unit-forms.model";
import type { NodepoolMinimal } from "@/swagger-models/cluster-service-client";
import { resourceUtil } from "@/utils/resource.util/resource.util";

interface IOrgUnitNodePoolsOptions {
  orgUnit: Ref<{ defaultNodePools?: string[] | null }>;
  nodePools: () => NodepoolMinimal[];
  stepName: () => string | undefined;
  syncSavedResources: (options: { latest: true }) => Promise<void>;
  onSave: (payload: { action: ESaveOrgUnitAction; onComplete: () => void; onError: () => void }) => void;
}

export function useOrgUnitNodePools(options: IOrgUnitNodePoolsOptions) {
  const { orgUnit, nodePools, stepName } = options;
  const initialOrder = ref([...(orgUnit.value.defaultNodePools ?? [])]);

  function resetNodePoolOrder() {
    initialOrder.value = [...(orgUnit.value.defaultNodePools ?? [])];
  }

  // Pools added to the cluster since the last save follow the saved list, without becoming part of it.
  function withClusterPools(saved: string[]) {
    const savedNames = new Set(saved);
    const added = nodePools()
      .map(({ name }) => name)
      .filter((name) => name && !savedNames.has(name));
    return [...saved, ...resourceUtil.sortNodePoolNames(added)];
  }

  const orderedNodePools = computed(() => withClusterPools(orgUnit.value.defaultNodePools ?? []));
  const initialDisplayOrder = computed(() => withClusterPools(initialOrder.value));
  const isNodePoolOrderDirty = computed(() => orderedNodePools.value.join() !== initialDisplayOrder.value.join());

  function handleNodePoolsReorder(reordered: string[]) {
    // Dragging back to the original order must restore the stored list, including any omissions.
    const isInitialOrder = reordered.join() === initialDisplayOrder.value.join();
    orgUnit.value.defaultNodePools = isInitialOrder ? [...initialOrder.value] : [...reordered];
  }

  function discardNodePoolOrder() {
    orgUnit.value.defaultNodePools = [...initialOrder.value];
  }

  async function saveNodePoolOrder() {
    const savedOrder = [...(orgUnit.value.defaultNodePools ?? [])];
    await options.syncSavedResources({ latest: true });
    return new Promise<void>((resolve, reject) => {
      options.onSave({
        action: ESaveOrgUnitAction.Save,
        onComplete: () => {
          initialOrder.value = savedOrder;
          resolve();
        },
        onError: () => reject(new Error("The node pool order wasn't saved")),
      });
    });
  }

  // CPU allocation keeps the GPU priority order but only pools with CPU quota can be opened.
  const disabledNodePools = computed(() => {
    if (stepName() !== EStepNames.CPUQuota) return [];
    const enabled = new Set(
      nodePools()
        .filter((pool) => pool.schedulingCapabilities?.cpuQuota)
        .map((pool) => pool.name),
    );
    return orderedNodePools.value.filter((name) => !enabled.has(name));
  });
  const selectableNodePools = computed(() =>
    orderedNodePools.value.filter((name) => !disabledNodePools.value.includes(name)),
  );
  const selectedNodePool = ref("");
  const selectedNodePoolMinimal = computed(() => nodePools().find((pool) => pool.name === selectedNodePool.value));
  const selectedNodePoolId = computed(() => selectedNodePoolMinimal.value?.id ?? "");

  watch(
    selectableNodePools,
    (names) => {
      if (!names.includes(selectedNodePool.value)) selectedNodePool.value = names[0] ?? "";
    },
    { immediate: true },
  );

  return {
    orderedNodePools,
    disabledNodePools,
    selectedNodePool,
    selectedNodePoolMinimal,
    selectedNodePoolId,
    isNodePoolOrderDirty,
    handleNodePoolsReorder,
    saveNodePoolOrder,
    discardNodePoolOrder,
    resetNodePoolOrder,
  };
}
