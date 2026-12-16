/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { ref, reactive, watch, onBeforeUnmount, type Ref } from "vue";
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRouter } from "vue-router";
import type { Nodepool } from "@/swagger-models/cluster-service-client";
import type { NodePoolWizardStepName } from "@/models/node-pool.model";
import { NODE_POOL_ROUTE_NAMES } from "@/router/node-pool.routes/node-pool.routes.names";
import { useAppStore } from "@/stores/app.store";
import { requestToLeave } from "@/services/infra/router.service/router.service";

// Each step is its own route view, so the steps saved in this visit outlive any one step's component.
const completedSteps = reactive(new Map<string, NodePoolWizardStepName[]>());

export function markNodePoolStepComplete(poolId: string, step: NodePoolWizardStepName): void {
  const steps = completedSteps.get(poolId) ?? [];
  if (!steps.includes(step)) completedSteps.set(poolId, [...steps, step]);
}

export function completedNodePoolSteps(poolId?: string): NodePoolWizardStepName[] {
  return (poolId && completedSteps.get(poolId)) || [];
}

export function clearNodePoolStepsComplete(poolId?: string): void {
  if (poolId) completedSteps.delete(poolId);
}

export function useNodePoolWizardNavigation(pool: Ref<Nodepool | undefined>) {
  const app = useAppStore();
  const router = useRouter();
  const saving = ref(false);
  const leaveApproved = ref(false);

  watch(
    pool,
    (value) => {
      app.setPageLoading(false);
      app.setPageTitleOverride(value ? `Edit node pool: ${value.name}` : null);
    },
    { immediate: true },
  );
  watch(
    () => pool.value?.id,
    () => {
      leaveApproved.value = false;
    },
    { flush: "sync" },
  );
  onBeforeUnmount(() => app.setPageTitleOverride(null));

  function canLeave() {
    return !saving.value && (leaveApproved.value || !pool.value || requestToLeave());
  }
  onBeforeRouteLeave(() => {
    const allowed = canLeave();
    if (allowed) clearNodePoolStepsComplete(pool.value?.id);
    return allowed;
  });
  onBeforeRouteUpdate(canLeave);

  async function openStep(stepName: NodePoolWizardStepName, id = pool.value?.id) {
    if (id && !saving.value)
      await router.push({ name: NODE_POOL_ROUTE_NAMES.NODE_POOL_EDIT, params: { id }, query: { stepName } });
  }
  async function finish(saved: Nodepool, destination: "close" | "continue" = "close") {
    leaveApproved.value = true;
    if (destination === "continue") await openStep("topology", saved.id);
    else await router.push({ name: NODE_POOL_ROUTE_NAMES.NODE_POOL_INDEX });
  }
  return { saving, leaveApproved, openStep, finish };
}
