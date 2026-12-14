/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { computed, ref, watch } from "vue";
import { catalogService } from "@/services/control-plane/catalog.service/catalog.service";
import type { RecommendationRequest, RecommendationResponse } from "@/swagger-models/catalog-service-client";
import type { useProjectGpuInventory } from "@/components/workload-creation/hybrid-compute-resource-section/use-project-gpu-inventory";
import { getGpuRecommendations } from "./nim-gpu-recommendations";
import { isRecommendationAllowed, type IRecommendationContext } from "./nim-gpu-recommendation-policy";

export function useNimGpuRecommendations(
  inventory: ReturnType<typeof useProjectGpuInventory>,
  project: () => string,
  request: () => RecommendationRequest | undefined,
  context: () => IRecommendationContext,
) {
  const results = ref<RecommendationResponse["results"]>([]);
  const recommendationLoading = ref(false);
  const recommendationFailed = ref(false);

  watch(
    [request, project],
    async ([model, projectId], _, onCleanup) => {
      const controller = new AbortController();
      onCleanup(() => controller.abort());
      results.value = [];
      recommendationFailed.value = false;
      recommendationLoading.value = !!model && !!projectId;
      if (!model || !projectId) return;

      try {
        const response = await catalogService.recommendInferenceResources(model, controller.signal);
        if (!controller.signal.aborted) results.value = response.results;
      } catch {
        if (!controller.signal.aborted) recommendationFailed.value = true;
      } finally {
        if (!controller.signal.aborted) recommendationLoading.value = false;
      }
    },
    { immediate: true },
  );

  return {
    gpuRecommendations: computed(() => {
      const options = context();
      const { policy, spec } = options;
      const lockedPools =
        policy?.rules?.nodePools?.canEdit === false ? (spec.nodePools ?? policy.defaults?.nodePools) : undefined;
      const projectGpus = inventory.projectPools.value
        .filter((pool) => !lockedPools?.length || lockedPools.includes(pool.name))
        .flatMap((pool) => pool.gpuTypes ?? []);
      return getGpuRecommendations(results.value, projectGpus, (candidate) =>
        isRecommendationAllowed(candidate, options),
      );
    }),
    recommendationsLoading: computed(
      () => !!request() && (inventory.inventoryLoading.value || recommendationLoading.value),
    ),
    recommendationsFailed: computed(() => !!request() && recommendationFailed.value),
  };
}
