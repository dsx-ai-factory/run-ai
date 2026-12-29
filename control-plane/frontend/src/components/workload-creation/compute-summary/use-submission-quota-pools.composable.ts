/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { computed, provide, ref, shallowRef, watch } from "vue";
import { EIntervalTime } from "@/models/interval.model";
import { ESchedulingMode, getSchedulingMode } from "@/models/scheduling-mode.model";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import type { NodepoolMinimal } from "@/swagger-models/cluster-service-client";
import type { Project } from "@/swagger-models/org-unit-service-client";
import { poolGpuTypes } from "@/utils/gpu-inventory.util/gpu-capacity.util";
import {
  type ISubmissionInventoryScope,
  projectDefaultPoolNames,
  submissionInventoryKey,
  useSubmissionInventory,
} from "../use-submission-inventory.composable";
import type { ISubmissionQuotaPool } from "./compute-estimate";

function nonNegative(value?: number | null) {
  return value != null && Number.isFinite(value) && value >= 0 ? value : undefined;
}

// The wizard owns the selected project and all form edits. Only the summary needs a
// fresh quota snapshot when another workload starts or stops in the same project.
function useQuotaSnapshot(source: () => Project | undefined) {
  const project = shallowRef<Project>();
  const error = ref(false);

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
          // Keep the last pool selection for hardware estimates, but hide stale quota data.
          error.value = true;
        } finally {
          pending = false;
          if (active) timer = window.setTimeout(refresh, EIntervalTime.ThirtySeconds);
        }
      }
      document.addEventListener("visibilitychange", refresh);
      window.addEventListener("online", refresh);
      onCleanup(() => {
        active = false;
        window.clearTimeout(timer);
        document.removeEventListener("visibilitychange", refresh);
        window.removeEventListener("online", refresh);
      });
    },
    { immediate: true, flush: "sync" },
  );

  return { project, error };
}

interface ISubmissionQuotaOptions extends ISubmissionInventoryScope {
  getNames: () => readonly string[] | null | undefined;
  isAsset: () => boolean | undefined;
  getAssetPools?: () => NodepoolMinimal[] | undefined;
}

export function provideSubmissionQuotaPools(options: ISubmissionQuotaOptions) {
  const source = useSubmissionInventory(options);
  // A failed initial lookup has no project snapshot to refresh yet.
  watch(source.error, (failed, _, onCleanup) => {
    if (!failed || options.isAsset()) return;
    const timer = window.setInterval(() => {
      if (!document.hidden && navigator.onLine) source.retry();
    }, EIntervalTime.ThirtySeconds);
    onCleanup(() => window.clearInterval(timer));
  });
  const quota = useQuotaSnapshot(() => (options.isAsset() ? undefined : (source.project.value ?? undefined)));

  // Pool membership can change along with usage. Selectors and estimates need the same
  // last successful project without writing back to the editable wizard model.
  const project = computed(() => (options.isAsset() ? source.project.value : quota.project.value));
  const inventory = { ...source, project };
  provide(submissionInventoryKey, inventory);

  // Check newly granted pools only. A missing pool must not trigger a reload on every usage poll.
  const inventoryIds = computed(() => new Set(source.inventory.value?.map(({ id }) => id)));
  watch(
    () => quota.project.value?.resources,
    (resources, previous) => {
      if (!previous || !resources || !source.inventory.value) return;
      const previousIds = new Set(previous.map(({ nodePool }) => nodePool?.id));
      const needsInventory = resources.some(
        ({ nodePool }) => nodePool?.id && !previousIds.has(nodePool.id) && !inventoryIds.value.has(nodePool.id),
      );
      if (needsInventory) source.refreshInventory();
    },
  );

  // Form edits can replace the selection array on every keystroke. Only reindex when the data changes.
  const byName = computed(() => new Map(source.inventory.value?.map((pool) => [pool.name, pool])));
  const indexes = computed(() => {
    const scope = project.value;
    const current = quota.error.value ? undefined : scope;
    const resources = new Map(current?.resources?.map((resource) => [resource.nodePool?.id, resource.gpu]));
    const statuses = new Map(current?.status?.nodePoolQuotaStatuses?.map((status) => [status.nodePoolId, status]));
    const defaults = scope ? projectDefaultPoolNames(scope) : source.projectId.value ? [] : [...byName.value.keys()];
    return { current, resources, statuses, defaults };
  });

  const pools = computed<ISubmissionQuotaPool[]>(() => {
    const { current, resources, statuses, defaults } = indexes.value;
    if (options.isAsset()) {
      // Assets can use every model in scope, including pools outside the workload defaults.
      const projectId = source.projectId.value;
      // The asset picker also resolves department grants and tenant pools with duplicate names across clusters.
      const scoped =
        options.getAssetPools?.() ?? [...byName.value.values()].filter((pool) => !projectId || resources.has(pool.id));
      return scoped.map((pool) => ({
        name: pool.name,
        mode: getSchedulingMode(pool.schedulingCapabilities),
        gpuTypes: poolGpuTypes(pool),
      }));
    }

    const selected = options.getNames();
    const names = selected?.length ? selected : defaults;

    return [...new Set(names)].map((name) => {
      const pool = byName.value.get(name);
      const mode = getSchedulingMode(pool?.schedulingCapabilities);
      if (!pool) return { name, mode };
      // A revoked pool is outside the project. An empty GPU list would imply a hardware mismatch.
      if (current?.resources && !resources.has(pool.id)) return { name, mode, outsideProject: true };

      const gpu = resources.get(pool.id);
      const status = statuses.get(pool.id);
      const guaranteed = mode === ESchedulingMode.Guaranteed ? nonNegative(gpu?.deserved) : 0;
      return {
        name,
        mode,
        gpuTypes: poolGpuTypes(pool),
        guaranteed: current && mode !== ESchedulingMode.Unknown ? guaranteed : undefined,
        limit: pool.schedulingCapabilities?.limits ? nonNegative(gpu?.limit) : undefined,
        // A reported allocation omits zero GPU values. An absent allocation is unknown.
        allocated: status?.allocated ? nonNegative(status.allocated.gpu ?? 0) : undefined,
      };
    });
  });

  return {
    inventory,
    pools,
    loading: source.loading,
    error: computed(() => source.error.value || quota.error.value),
  };
}
