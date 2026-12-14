/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { computed, ref, watch } from "vue";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import type { NodepoolMinimal } from "@/swagger-models/cluster-service-client";
import type { StringOption } from "@/swagger-models/policy-service-client";
import type { UnifiedPolicyInfoPerReplicaType } from "@/swagger-models/workloads-client";
import { gpuTypesForPools, loadGpuPools } from "@/utils/gpu-inventory.util/gpu-inventory.util";

export function useProjectGpuInventory(
  cluster: () => string | undefined,
  project: () => string | undefined,
  policyOptions: () => StringOption[] | null | undefined,
  poolResources: () => StringOption[] | undefined,
) {
  const allowedNames = () => {
    // Template forms without policy can pass an empty resource list.
    const options = policyOptions();
    const resources = poolResources() ?? [];
    if (options == null && !resources.length) return undefined;
    return (options ?? resources).map((pool) => pool.value);
  };
  const inventory = ref<NodepoolMinimal[]>();
  const projectResourceNames = ref<string[]>();
  const loading = ref(false);
  const failed = ref(false);
  const attempt = ref(0);
  watch(
    [cluster, project, attempt, () => !!project() || !!allowedNames()?.length],
    async ([clusterId, projectId, , hasPools], _, onCleanup) => {
      let current = true;
      onCleanup(() => {
        current = false;
      });
      inventory.value = undefined;
      projectResourceNames.value = undefined;
      failed.value = false;
      loading.value = !!clusterId && hasPools;
      if (!clusterId || !hasPools) return;
      try {
        const resources = projectId ? (await orgUnitService.getProject(projectId)).resources || [] : undefined;
        if (!current) return;
        if (resources) {
          // Project membership also applies to CPU-only pools and survives a GPU inventory read failure.
          projectResourceNames.value = resources.flatMap(({ nodePool }) => (nodePool?.name ? [nodePool.name] : []));
        }
        const pools = await loadGpuPools(clusterId, resources, () => current);
        if (current) inventory.value = pools;
      } catch {
        if (current) failed.value = true;
      } finally {
        if (current) loading.value = false;
      }
    },
    { immediate: true },
  );
  const unrestrictedProject = computed(() => !!project() && allowedNames() === undefined);
  const projectPools = computed(() => {
    if (!inventory.value) return [];
    if (unrestrictedProject.value) return inventory.value;
    const allowed = new Set(allowedNames());
    return inventory.value.filter((pool) => allowed.has(pool.name));
  });
  const gpuTypes = computed(() => gpuTypesForPools(projectPools.value));
  const addablePoolNames = computed(() => {
    const allowed = allowedNames() ?? [];
    if (!project()) return allowed;
    if (!projectResourceNames.value) return null;
    // The inventory supplies names for project resources that identify a pool only by ID.
    const members = new Set([...projectResourceNames.value, ...(inventory.value ?? []).map((pool) => pool.name)]);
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
    addablePoolNames,
    gpuTypes,
    inventoryLoading: loading,
    inventoryReady: computed(() => inventory.value !== undefined),
    inventoryFailed: failed,
    retryInventory: () => attempt.value++,
  };
}
