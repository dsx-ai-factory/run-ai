/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { computed, provide } from "vue";
import { ENodePoolSchedulingMode, getSchedulingMode } from "@/models/node-pool.model";
import { DEFAULT_NODE_POOL_NAME } from "@/models/resource.model";
import type { NodepoolGpuTypeDetails } from "@/swagger-models/cluster-service-client";
import type { Project } from "@/swagger-models/org-unit-service-client";
import { submissionInventoryKey, useSubmissionInventory } from "../use-submission-inventory.composable";

export interface ISubmissionQuotaPool {
  name: string;
  mode: ENodePoolSchedulingMode;
  gpuTypes?: NodepoolGpuTypeDetails[];
  guaranteed?: number;
  allocated?: number;
  limit?: number;
}

function nonNegative(value?: number | null) {
  return value != null && Number.isFinite(value) && value >= 0 ? value : undefined;
}

export function provideSubmissionQuotaPools(
  getProject: () => Project | null | undefined,
  getNames: () => readonly string[] | null | undefined,
  getClusterId?: () => string | null | undefined,
  getProjectId?: () => string | number | null | undefined,
  isAsset?: () => boolean | undefined,
) {
  const source = useSubmissionInventory(getClusterId, getProjectId, getProject);
  provide(submissionInventoryKey, source);

  // Form edits can replace the selection array on every keystroke. Only reindex when the data changes.
  const indexes = computed(() => {
    const id = source.clusterId.value;
    const current = source.project.value?.clusterId === id ? source.project.value : undefined;
    const byName = new Map(
      source.inventory.value?.filter((pool) => pool.clusterId === id).map((pool) => [pool.name, pool]),
    );
    const resources = new Map(current?.resources?.map((resource) => [resource.nodePool?.id, resource.gpu]));
    const statuses = new Map(current?.status?.nodePoolQuotaStatuses?.map((status) => [status.nodePoolId, status]));
    const defaults = current?.effective?.defaultNodePools ?? current?.defaultNodePools;
    return { current, byName, resources, statuses, defaults };
  });

  const pools = computed<ISubmissionQuotaPool[]>(() => {
    const { current, byName, resources, statuses, defaults } = indexes.value;
    if (isAsset?.()) {
      // Assets can use every model in scope, including pools outside the workload defaults.
      const projectId = source.projectId.value;
      return [...byName.values()]
        .filter((pool) => !projectId || resources.has(pool.id))
        .map((pool) => ({
          name: pool.name,
          mode: getSchedulingMode(pool.schedulingCapabilities),
          gpuTypes: pool.gpuTypes ?? [],
        }));
    }

    const selected = getNames();
    // Match the workload service when both the form and project omit scheduling priorities.
    const fallback = current ? [DEFAULT_NODE_POOL_NAME] : byName.keys();
    const names = selected?.length ? selected : defaults?.length ? defaults : fallback;

    return [...new Set(names)].map((name) => {
      const pool = byName.get(name);
      const mode = getSchedulingMode(pool?.schedulingCapabilities);
      if (!pool) return { name, mode };

      const gpu = resources.get(pool.id);
      const status = statuses.get(pool.id);
      const guaranteed = mode === ENodePoolSchedulingMode.Guaranteed ? nonNegative(gpu?.deserved) : 0;
      return {
        name,
        mode,
        gpuTypes: pool.gpuTypes ?? [],
        guaranteed: current && mode !== ENodePoolSchedulingMode.Unknown ? guaranteed : undefined,
        limit: pool.schedulingCapabilities?.limits ? nonNegative(gpu?.limit) : undefined,
        // A reported allocation omits zero GPU values. An absent allocation is unknown.
        allocated: status?.allocated ? nonNegative(status.allocated.gpu ?? 0) : undefined,
      };
    });
  });

  return { pools, loading: source.loading, error: source.error, retry: source.retry };
}
