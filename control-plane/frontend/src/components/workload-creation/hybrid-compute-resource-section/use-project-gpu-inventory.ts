/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { computed, inject } from "vue";
import { submissionInventoryKey, useSubmissionInventory } from "../use-submission-inventory.composable";

export function useProjectGpuInventory(
  cluster: () => string | undefined,
  project: () => string | undefined,
  allowedNames?: () => string[] | undefined,
) {
  const shared = inject(submissionInventoryKey, null);
  const matches = computed(
    () => shared && shared.clusterId.value === cluster() && shared.projectId.value === (project() || undefined),
  );
  const enabled = computed(() => !!cluster() && (!!project() || !allowedNames || !!allowedNames()?.length));
  const standalone = computed(() => enabled.value && !matches.value);
  const local = useSubmissionInventory({
    getClusterId: () => (standalone.value ? cluster() : undefined),
    getProjectId: () => (standalone.value ? project() : undefined),
  });
  const source = computed(() => (matches.value && shared ? shared : local));
  const resources = computed(() => (project() ? source.value.project.value?.resources : undefined));
  const inventory = computed(() => {
    if (!enabled.value) return undefined;
    const pools = source.value.inventory.value;
    if (!project()) return pools;
    if (!resources.value) return undefined;
    const ids = new Set(resources.value.map(({ nodePool }) => nodePool?.id));
    return pools?.filter((pool) => ids.has(pool.id));
  });
  const unrestrictedProject = computed(() => allowedNames?.() === undefined && (!!project() || !allowedNames));
  const projectPools = computed(() => {
    if (!inventory.value) return [];
    if (unrestrictedProject.value) return inventory.value;
    const allowed = new Set(allowedNames?.());
    return inventory.value.filter((pool) => allowed.has(pool.name));
  });
  const gpuTypes = computed(() =>
    [...new Set(projectPools.value.flatMap((pool) => pool.gpuTypes?.map((gpu) => gpu.type) || []))].sort(),
  );
  const addablePoolNames = computed(() => {
    const allowed = allowedNames?.() ?? [];
    if (!project()) return allowed;
    if (!resources.value) return null;
    // A failed inventory request must still leave named project pools addable.
    const projectResourceNames = resources.value.flatMap(({ nodePool }) => (nodePool?.name ? [nodePool.name] : []));
    // The inventory supplies names for project resources that identify a pool only by ID.
    const members = new Set([...projectResourceNames, ...(inventory.value ?? []).map((pool) => pool.name)]);
    return unrestrictedProject.value ? [...members] : allowed.filter((name) => members.has(name));
  });
  return {
    unrestrictedProject,
    projectPools,
    addablePoolNames,
    gpuTypes,
    inventoryLoading: computed(() => enabled.value && source.value.loading.value),
    inventoryReady: computed(() => inventory.value !== undefined),
    // A partial response can populate the picker but cannot rule out an existing selection.
    inventoryComplete: computed(() => {
      const pools = inventory.value;
      if (!pools || pools.some((pool) => !pool.gpuTypes)) return false;
      if (!project()) return true;
      const ids = new Set(pools.map((pool) => pool.id));
      return resources.value?.every(({ nodePool }) => nodePool?.id && ids.has(nodePool.id)) ?? false;
    }),
    inventoryFailed: computed(() => enabled.value && source.value.error.value),
    retryInventory: () => source.value.retry(),
  };
}
