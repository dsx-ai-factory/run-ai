/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import type { Nodepool, SchedulingCapabilitiesNullable } from "@/swagger-models/cluster-service-client/index";
import { NODE_POOL_RESOURCES_PATCH_BATCH_SIZE, type SchedulingDraft } from "@/models/node-pool-scheduling.model";
import { buildSchedulingSave } from "@/utils/node-pool-scheduling.util/node-pool-scheduling-save.util";
export function switchingToCustomWeights(saved?: SchedulingCapabilitiesNullable, next?: SchedulingCapabilitiesNullable) {
  return !saved?.adjustableWeights && next?.quota === true && next.adjustableWeights === true;
}

export function useNodePoolSchedulingSave(getPool: () => Nodepool) {
  let busy = false;
  let poolKey = "";
  let savedPool: Nodepool | undefined;
  let poolSettingsSaved = false;
  const completed = new Map<string, string>();
  return {
    get savedPool() {
      return savedPool;
    },
    get poolSettingsSaved() {
      return poolSettingsSaved;
    },
    clearSaveProgress() {
      poolKey = "";
      savedPool = undefined;
      poolSettingsSaved = false;
      completed.clear();
    },
    async save(draft: SchedulingDraft): Promise<Nodepool> {
      if (busy) throw new Error("A save is already in progress.");
      busy = true;
      poolSettingsSaved = false;
      try {
        const pool = getPool();
        const latest = savedPool ?? pool;
        const plan = buildSchedulingSave(latest, draft);
        const settings = { ...draft, departments: undefined };
        const key = JSON.stringify([pool.id, settings]);
        if (poolKey !== key) {
          poolKey = "";
          const updated = await clusterService.patchNodepool(pool.id, plan.pool);
          if (
            Object.entries(plan.pool.schedulingCapabilities ?? {}).some(
              ([name, value]) =>
                updated.schedulingCapabilities?.[name as keyof NonNullable<typeof updated.schedulingCapabilities>] !==
                value,
            )
          )
            throw new Error(
              "The backend did not apply the requested scheduling capabilities. Department changes were not sent.",
            );
          savedPool = updated;
          poolKey = key;
          completed.clear();
        }
        poolSettingsSaved = true;
        const pending = plan.departments.filter((row) => completed.get(row.orgUnitId) !== JSON.stringify(row));
        for (let start = 0; start < pending.length; start += NODE_POOL_RESOURCES_PATCH_BATCH_SIZE) {
          const batch = pending.slice(start, start + NODE_POOL_RESOURCES_PATCH_BATCH_SIZE);
          const result = await orgUnitService.batchPatchDepartmentNodePoolResources(
            { patchRequests: batch },
            { resolveRowFailures: true },
          );
          const succeeded = new Set(
            (result.succeeded ?? []).filter((row) => row.nodePoolId === pool.id).map((row) => row.orgUnitId),
          );
          for (const row of batch) if (succeeded.has(row.orgUnitId)) completed.set(row.orgUnitId, JSON.stringify(row));
          if (result.totalFailed || batch.some((row) => !succeeded.has(row.orgUnitId)))
            throw new Error(
              result.failed
                ?.map((row) => row.message)
                .filter(Boolean)
                .join("; ") || "Some department changes were not confirmed. Retry to save the remaining changes.",
            );
        }
        if (!savedPool) throw new Error("The pool update was not confirmed.");
        return savedPool;
      } finally {
        busy = false;
      }
    },
  };
}
