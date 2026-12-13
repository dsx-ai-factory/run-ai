/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { computed, provide, ref, shallowRef, watch } from "vue";
import { EIntervalTime } from "@/models/interval.model";
import { ENodePoolSchedulingMode, getSchedulingMode } from "@/models/node-pool.model";
import { DEFAULT_NODE_POOL_NAME } from "@/models/resource.model";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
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

// The wizard owns the selected project and all form edits. Only the summary needs a
// fresh quota snapshot when another workload starts or stops in the same project.
function useQuotaSnapshot(source: () => Project | undefined) {
  const project = shallowRef<Project>();
  const error = ref(false);
  let retry: (() => void) | undefined;

  watch(
    source,
    (initial, _, onCleanup) => {
      project.value = initial;
      error.value = false;
      if (!initial?.id) return;
      const { id, clusterId } = initial;

      let active = true;
      let pending = false;
      // Keep timers local to the form and schedule from completion to avoid overlapping reads.
      let timer = window.setTimeout(refresh, EIntervalTime.ThirtySeconds);
      async function refresh() {
        if (pending || document.hidden || !navigator.onLine) return;
        window.clearTimeout(timer);
        pending = true;
        try {
          const latest = await orgUnitService.getProject(id);
          if (!active) return;
          if (latest.id !== id || latest.clusterId !== clusterId) {
            throw new Error("Unexpected quota project");
          }
          project.value = latest;
          error.value = false;
        } catch {
          if (!active) return;
          project.value = undefined;
          error.value = true;
        } finally {
          pending = false;
          if (active) timer = window.setTimeout(refresh, EIntervalTime.ThirtySeconds);
        }
      }
      retry = refresh;
      document.addEventListener("visibilitychange", refresh);
      window.addEventListener("online", refresh);
      onCleanup(() => {
        active = false;
        retry = undefined;
        window.clearTimeout(timer);
        document.removeEventListener("visibilitychange", refresh);
        window.removeEventListener("online", refresh);
      });
    },
    { immediate: true, flush: "sync" },
  );

  return { project, error, retry: () => error.value && retry?.() };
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
  const selected = computed(() => {
    const project = source.project.value;
    return project && project.clusterId === source.clusterId.value ? project : undefined;
  });
  const quota = useQuotaSnapshot(() => (isAsset?.() ? undefined : selected.value));

  // Form edits can replace the selection array on every keystroke. Only reindex when the data changes.
  const indexes = computed(() => {
    const id = source.clusterId.value;
    const current = isAsset?.() ? selected.value : quota.project.value;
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

  return {
    pools,
    loading: source.loading,
    error: computed(() => source.error.value || quota.error.value),
    retry() {
      source.retry();
      quota.retry();
    },
  };
}
