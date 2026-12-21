/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { computed, inject } from "vue";
import type { StringOption } from "@/swagger-models/policy-service-client";
import type { UnifiedPolicyInfoPerReplicaType } from "@/swagger-models/workloads-client";
import { gpuTypesForPools } from "@/utils/gpu-inventory.util/gpu-inventory.util";
import {
  projectDefaultPoolNames,
  submissionInventoryKey,
  useSubmissionInventory,
} from "../use-submission-inventory.composable";

export function allowedGpuPoolNames(
  policyOptions: StringOption[] | null | undefined,
  poolResources: StringOption[] | undefined,
) {
  // Template forms without policy can pass an empty resource list.
  if (policyOptions == null && !poolResources?.length) return undefined;
  return (policyOptions ?? poolResources ?? []).map((pool) => pool.value);
}

export function useProjectGpuInventory(
  cluster: () => string | undefined,
  project: () => string | undefined,
  allowedNames?: () => string[] | undefined,
  shared = inject(submissionInventoryKey, null),
) {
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
  const gpuTypes = computed(() => gpuTypesForPools(projectPools.value));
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
  function nodePoolsForGpuType(
    gpuType: string | undefined,
    current: string[] | null | undefined,
    policy?: UnifiedPolicyInfoPerReplicaType | null,
    capacityBytes?: number,
  ) {
    const allowed = addablePoolNames.value;
    if (!allowed || !inventory.value || policy?.rules?.nodePools?.canEdit === false) return current;
    const allowedSet = new Set(allowed);
    const initialOrder =
      unrestrictedProject.value && current?.length ? current : (policy?.defaults?.nodePools ?? allowed);
    const priorities = new Set(initialOrder.filter((name) => allowedSet.has(name)));
    if (gpuType) {
      const matching = new Set(
        projectPools.value
          .filter((pool) =>
            pool.gpuTypes?.some(
              (gpu) => gpu.type === gpuType && (capacityBytes === undefined || gpu.gpuMemoryBytes === capacityBytes),
            ),
          )
          .map((pool) => pool.name),
      );
      for (const name of allowed) {
        if (matching.has(name)) priorities.add(name);
      }
      // A capacity-specific recommendation must also exclude incompatible saved priorities.
      if (capacityBytes !== undefined) return [...priorities].filter((name) => matching.has(name));
    }
    return [...priorities];
  }
  return {
    nodePoolsForGpuType,
    projectPools,
    projectDefaultPools: computed(() => {
      const scope = source.value.project.value;
      return scope ? projectDefaultPoolNames(scope) : [];
    }),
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
