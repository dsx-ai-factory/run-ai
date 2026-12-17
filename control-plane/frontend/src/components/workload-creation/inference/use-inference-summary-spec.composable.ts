/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { computed, ref, watch } from "vue";
import { MIN_CLUSTER_VERSION_FOR_PREEMPTIBILITY } from "@/common/version.constant";
import { EWorkloadName, type IUISuperWorkloadSpec } from "@/models/workload.model";
import { workloadService } from "@/services/cluster/workload.service/workload.service";
import { useClusterStore } from "@/stores/cluster.store";
import type { Preemptibility } from "@/swagger-models/workloads-client";

interface InferenceFormProps {
  modelValue: { clusterId?: string; spec: IUISuperWorkloadSpec };
  uiState: { isWorkloadTemplate?: boolean };
}

export function useInferenceSummarySpec(props: InferenceFormProps) {
  const clusterStore = useClusterStore();
  const defaultPreemptibility = ref<Preemptibility>();
  const needsDefault = computed(() => {
    const { clusterId, spec } = props.modelValue;
    return (
      !props.uiState.isWorkloadTemplate &&
      !spec.preemptibility &&
      !spec.priorityClass &&
      !!clusterId &&
      clusterStore.isClusterVersionSufficient(clusterId, MIN_CLUSTER_VERSION_FOR_PREEMPTIBILITY)
    );
  });

  // Model-based inference leaves scheduling to the service. Look up the tenant default
  // once per form without copying it into the submitted workload or a saved template.
  let requested = false;
  watch(
    needsDefault,
    async (needed) => {
      if (!needed || requested) return;
      requested = true;
      try {
        const settings = await workloadService.getDefaultWorkloadPriorityByType(EWorkloadName.Inference);
        defaultPreemptibility.value = settings?.preemptibility;
      } catch {
        // Keep the generic warning when the effective setting is unknown.
        requested = false;
      }
    },
    { immediate: true },
  );

  return computed(() => {
    const { spec } = props.modelValue;
    return needsDefault.value && defaultPreemptibility.value
      ? { ...spec, preemptibility: defaultPreemptibility.value }
      : spec;
  });
}
