/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { computed, ref, shallowRef, watch, type InjectionKey } from "vue";
import { DEFAULT_NODE_POOL_NAME } from "@/models/resource.model";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { NodepoolMinimalSortFields, type NodepoolMinimal } from "@/swagger-models/cluster-service-client";
import type { Project } from "@/swagger-models/org-unit-service-client";
import { filterUtil } from "@/utils/filter.util/filter.util";

export const submissionInventoryKey: InjectionKey<ReturnType<typeof useSubmissionInventory>> =
  Symbol("submission-inventory");

const PAGE_SIZE = 500;

async function loadClusterPools(clusterId: string, current: () => boolean): Promise<NodepoolMinimal[]> {
  const filter = [filterUtil.getEqualsFilterString(NodepoolMinimalSortFields.ClusterId, clusterId)];
  const pools: NodepoolMinimal[] = [];
  let page: NodepoolMinimal[];
  do {
    page = await clusterService.getNodepoolsMinimal(filter, undefined, undefined, pools.length, PAGE_SIZE);
    pools.push(...page);
  } while (current() && page.length === PAGE_SIZE);
  // Filter after pagination so every consumer sees the same cluster and offsets count all returned rows.
  return pools.filter((pool) => pool.clusterId === clusterId);
}

export function useScopedData<T>(
  source: () => string | undefined,
  load: (id: string, current: () => boolean) => Promise<T>,
) {
  const result = shallowRef<{ id: string; value: T }>();
  const loading = ref(false);
  const error = ref(false);
  const attempt = ref(0);
  watch(
    [source, attempt],
    async ([id], _, onCleanup) => {
      result.value = undefined;
      error.value = false;
      loading.value = !!id;
      if (!id) return;

      let current = true;
      onCleanup(() => {
        current = false;
      });
      try {
        const value = await load(id, () => current);
        if (current) result.value = { id, value };
      } catch {
        if (current) error.value = true;
      } finally {
        if (current) loading.value = false;
      }
    },
    { immediate: true },
  );
  return {
    data: computed(() => (result.value?.id === source() ? result.value?.value : undefined)),
    loading,
    error,
    refresh() {
      attempt.value++;
    },
  };
}

export function projectDefaultPoolNames(project: Project): string[] {
  const defaults = project.effective?.defaultNodePools ?? project.defaultNodePools;
  return defaults?.length ? defaults : [DEFAULT_NODE_POOL_NAME];
}

export interface ISubmissionInventoryScope {
  getClusterId?: () => string | null | undefined;
  getProjectId?: () => string | number | null | undefined;
  getProject?: () => Project | null | undefined;
}

// One source per form. Selection, policy and GPU model filtering belong to its consumers.
export function useSubmissionInventory({ getClusterId, getProjectId, getProject }: ISubmissionInventoryScope) {
  const projectId = computed(() => getProjectId?.()?.toString() || getProject?.()?.id);
  const fallback = useScopedData(
    () => (projectId.value !== getProject?.()?.id ? projectId.value : undefined),
    async (id) => {
      const project = await orgUnitService.getProject(id);
      if (project.id !== id) throw new Error("Unexpected submission project");
      return project;
    },
  );
  const selected = computed(() => {
    const supplied = getProject?.();
    return supplied?.id === projectId.value ? supplied : fallback.data.value;
  });
  const clusterId = computed(() => getClusterId?.() || selected.value?.clusterId);
  const project = computed(() => (selected.value?.clusterId === clusterId.value ? selected.value : undefined));
  const pools = useScopedData(() => clusterId.value, loadClusterPools);

  return {
    clusterId,
    projectId,
    project,
    inventory: pools.data,
    loading: computed(() => pools.loading.value || fallback.loading.value),
    error: computed(() => pools.error.value || fallback.error.value),
    refreshInventory: pools.refresh,
    retry() {
      if (fallback.error.value) fallback.refresh();
      if (pools.error.value) pools.refresh();
    },
  };
}
