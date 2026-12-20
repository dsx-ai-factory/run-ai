/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { getCurrentScope, hasInjectionContext, inject, onScopeDispose, ref, watch, type Ref } from "vue";
import { createNodePoolWizardState, nodePoolWizardStateKey } from "./node-pool-wizard-state";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { ForbiddenError, NotFoundError } from "@/models/http-response.model";
import type { Nodepool } from "@/swagger-models/cluster-service-client";
import { extractErrorMessages } from "@/utils/error-alert.util";
import { loadSchedulingResources } from "./node-pool-scheduling-data.util";

interface IWizardDataOptions {
  retryCapacity?: boolean;
  // Used when the full pool is forbidden, so users with minimal node pool access still get the step's data.
  fallbackPool?: () => Nodepool | undefined;
  resetStep?: (poolChanged: boolean) => void;
  loadStep?: (pool: Nodepool) => Promise<void>;
}

export function useNodePoolWizardData(poolId: Ref<string>, options: IWizardDataOptions = {}) {
  // Department and Project forms have no wizard provider and keep independent pool data.
  const wizard = hasInjectionContext() ? inject(nodePoolWizardStateKey, undefined) : undefined;
  const { pool, resources } = wizard ?? createNodePoolWizardState();
  const loading = ref(false);
  const loadError = ref("");
  const telemetryError = ref("");
  let version = 0;
  let disposed = false;
  let retry: ReturnType<typeof setTimeout> | undefined;
  const retryCapacity = options.retryCapacity && !!getCurrentScope();

  async function refreshCapacity(snapshot: Nodepool, request: number, reloadInventory = false) {
    try {
      // A telemetry retry can fetch new inventory without replacing the user's editing snapshot.
      const latest = reloadInventory ? await clusterService.getNodepool(snapshot.id) : snapshot;
      if (request !== version) return;
      const capacity = await loadSchedulingResources(latest);
      if (request !== version) return;
      resources.value = capacity;
      telemetryError.value = "";
    } catch (error) {
      if (request !== version) return;
      resources.value = undefined;
      telemetryError.value = extractErrorMessages(error, "Node pool capacity is unavailable.").join(" ");
    }
    if (retryCapacity && resources.value?.gpus == null)
      retry = setTimeout(() => void refreshCapacity(snapshot, request, true), 5000);
  }

  async function loadPool(id: string): Promise<Nodepool> {
    try {
      return await clusterService.getNodepool(id);
    } catch (error) {
      const fallback = error instanceof ForbiddenError ? options.fallbackPool?.() : undefined;
      if (!fallback || fallback.id !== id) throw error;
      return fallback;
    }
  }

  async function load(cached?: Nodepool) {
    if (disposed) return;
    clearTimeout(retry);
    const request = ++version;
    const id = poolId.value;
    const poolChanged = pool.value?.id !== id;
    if (poolChanged) {
      pool.value = undefined;
      resources.value = undefined;
    }
    loadError.value = "";
    telemetryError.value = "";
    options.resetStep?.(poolChanged);
    loading.value = !!id;
    if (!id) return;
    try {
      // Yield even for a reused snapshot so the scheduling callbacks have their refs.
      const snapshot = await (cached ?? loadPool(id));
      if (request !== version) return;
      pool.value = snapshot;
      await Promise.all([refreshCapacity(snapshot, request), options.loadStep?.(snapshot)]);
    } catch (error) {
      if (request === version) {
        resources.value = undefined;
        if (error instanceof ForbiddenError || error instanceof NotFoundError) pool.value = undefined;
        loadError.value = extractErrorMessages(error, "Failed to load node pool.").join(" ");
      }
    } finally {
      if (request === version) loading.value = false;
    }
  }

  // Only entering another step may reuse a snapshot. Explicit refresh always reads the server.
  const refresh = () => load();
  watch(poolId, (id) => load(pool.value?.id === id ? pool.value : undefined), { immediate: true, flush: "sync" });
  if (getCurrentScope())
    onScopeDispose(() => {
      disposed = true;
      version++;
      clearTimeout(retry);
    });
  return { pool, resources, loading, loadError, telemetryError, refresh };
}
