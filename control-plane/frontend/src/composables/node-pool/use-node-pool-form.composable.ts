/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { reactive, ref, watch, onScopeDispose } from "vue";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { ErrorAlert } from "@/utils/error-alert.util/error-alert.util";
import { ConflictError, ForbiddenError, UnauthorizedError } from "@/models/http-response.model";
import { deepCopy } from "@/utils/common.util";
import { filterUtil } from "@/utils/filter.util/filter.util";
import { NodepoolSortFilterFields, type Nodepool } from "@/swagger-models/cluster-service-client";
import { nodePoolUtil } from "@/utils/node-pool.util/node-pool.util";

const DISCOVERY_INTERVAL_MS = 2000;
const DISCOVERY_TIMEOUT_MS = 30000;

function hasDiscoveredNodes(pool: Nodepool) {
  if (pool.phase === "Creating" || pool.phase === "Updating") return false;
  if (pool.phase === "Empty") return true;
  // An explicit zero during reconciliation is not confirmation of an empty pool.
  return (pool.status?.nodes?.length ?? pool.gpuTypes?.length ?? 0) > 0;
}

export function useNodePoolForm(clusterId: string) {
  const draft = reactive(nodePoolUtil.createNodePoolDraft(clusterId));
  const pools = ref<Nodepool[]>([]);
  const loading = ref(false);
  const poolLookupFailed = ref(false);
  const submitError = ref("");
  const submitting = ref(false);
  const nameConflict = ref(false);
  watch(
    () => draft.name,
    () => {
      nameConflict.value = false;
    },
  );
  const created = ref<Nodepool>();
  let requestId = 0;
  let disposed = false;
  let cancelDiscovery: (() => void) | undefined;
  onScopeDispose(() => {
    disposed = true;
    cancelDiscovery?.();
    requestId++;
  });
  async function loadPools() {
    const currentRequest = ++requestId;
    pools.value = [];
    poolLookupFailed.value = false;
    if (!draft.clusterId) {
      loading.value = false;
      return;
    }
    loading.value = true;
    try {
      const result = await clusterService.getNodepools([
        filterUtil.getEqualsFilterString(NodepoolSortFilterFields.ClusterId, draft.clusterId),
      ]);
      if (currentRequest !== requestId) return false;
      pools.value = result;
      return true;
    } catch {
      if (currentRequest === requestId) poolLookupFailed.value = true;
      return false;
    } finally {
      if (currentRequest === requestId) loading.value = false;
    }
  }
  watch(
    () => draft.clusterId,
    () => {
      draft.labelKey = "";
      draft.labelValue = "";
      submitError.value = "";
      nameConflict.value = false;
      void loadPools();
    },
    { immediate: true },
  );
  watch(
    () => draft.labelKey,
    () => {
      draft.labelValue = "";
    },
  );
  function waitForNodes(pool: Nodepool): Promise<Nodepool | undefined> {
    if (hasDiscoveredNodes(pool)) return Promise.resolve(pool);

    return new Promise((resolve) => {
      let retry: ReturnType<typeof setTimeout>;
      // Creation already succeeded. Continue with the saved pool if discovery cannot confirm its nodes.
      const deadline = setTimeout(() => finish(pool), DISCOVERY_TIMEOUT_MS);
      function finish(result?: Nodepool) {
        clearTimeout(deadline);
        clearTimeout(retry);
        cancelDiscovery = undefined;
        resolve(result);
      }
      const cancel = () => finish();
      cancelDiscovery = cancel;
      async function check() {
        try {
          const latest = await clusterService.getNodepool(pool.id);
          if (cancelDiscovery !== cancel) return;
          if (latest.phase === "Deleted" || latest.phase === "Deleting" || latest.phase === "MissingPrerequisites")
            return finish(pool);
          if (hasDiscoveredNodes(latest)) return finish(latest);
        } catch (error) {
          if (cancelDiscovery !== cancel) return;
          if (error instanceof ForbiddenError || error instanceof UnauthorizedError) return finish(pool);
        }
        retry = setTimeout(check, DISCOVERY_INTERVAL_MS);
      }
      void check();
    });
  }
  async function create({ waitForDiscovery = false } = {}) {
    if (submitting.value || loading.value || poolLookupFailed.value || !draft.clusterId || disposed) return;
    submitting.value = true;
    submitError.value = "";
    try {
      if (!created.value) await submitPool();
      if (disposed || !created.value) return;
      if (!waitForDiscovery) return created.value;
      const ready = await waitForNodes(created.value);
      if (disposed || !ready) return;
      created.value = ready;
      return ready;
    } finally {
      submitting.value = false;
    }
  }
  async function submitPool() {
    const payload = deepCopy(draft);
    try {
      const result = await clusterService.createNodepool(payload);
      if (!disposed) created.value = result;
    } catch (error) {
      if (disposed) return;
      // Duplicate names currently arrive as a generic server error. Refresh the
      // cluster snapshot after failure so the field can show a name conflict.
      await loadPools();
      nameConflict.value =
        pools.value.some((pool) => pool.name === payload.name) ||
        (error instanceof ConflictError && /name/i.test(error.message));
      const context = ErrorAlert.failedCreateMessage(`node pool ${payload.name}`);
      const { message } = new ErrorAlert({ generalMessage: context }).getNotification(error);
      submitError.value = typeof message === "string" && message !== context ? `${context} ${message}` : context;
    }
  }
  return {
    draft,
    pools,
    loading,
    poolLookupFailed,
    submitError,
    submitting,
    created,
    nameConflict,
    loadPools,
    create,
    cancelDiscovery: () => cancelDiscovery?.(),
  };
}
