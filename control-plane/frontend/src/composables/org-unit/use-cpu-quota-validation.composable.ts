/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { computed, type Ref } from "vue";
import type { AggregatedResources, QuotaStatusNodePool, Resources } from "@/swagger-models/org-unit-service-client";
import { Units } from "@/swagger-models/org-unit-service-client";
import { CPU_VALUE_FACTOR, EQuotaEntity } from "@/models/resource.model";
import { cpuMemoryUnitLabel, EQuotaInputState } from "@/models/org-unit.model";
import type { INodePoolTotals } from "@/models/org-unit-forms.model";
import { useSettingStore } from "@/stores/setting.store";
import { useQuotaValidation } from "@/composables/org-unit/use-quota-validation.composable";
import { orgUnitUtil } from "@/utils/org-unit.util";

const MEMORY_ALLOCATED_NON_PREEMPTIBLE_UNITS = Units.Mb;
const BYTES_PER_MB = 1_000_000;
export const FRACTIONAL_GB_MESSAGE = "Enter a whole number of GB, or switch to MB";

export interface IUseCpuQuotaValidationOptions {
  entityType: EQuotaEntity;
  nodePoolName: Ref<string>;
  cpuQuota: Ref<number | null>;
  memoryQuota: Ref<number | null>;
  memoryUnit: Ref<Units>;
  // Projects are limited by their department's quota.
  parentResources: () => Resources[] | null | undefined;
  nodePoolQuotaStatuses: () => QuotaStatusNodePool[] | null | undefined;
  // Departments only: what their projects are assigned.
  subordinateResources: () => AggregatedResources[] | null | undefined;
  // Departments only: limited by the node pool's total from cluster telemetry.
  nodePoolTotals: () => INodePoolTotals | null | undefined;
}

export function useCpuQuotaValidation(options: IUseCpuQuotaValidationOptions) {
  const { entityType, nodePoolName, cpuQuota, memoryQuota, memoryUnit } = options;
  const settingStore = useSettingStore();
  const isLimitQuotaOverSubscriptionEnabled = computed(() => settingStore.isLimitQuotaOverSubscriptionEnabled);

  const parentResource = computed(
    () => options.parentResources()?.find((r) => (r.nodePool?.name || "") === nodePoolName.value) || null,
  );
  const quotaStatus = computed(() =>
    options.nodePoolQuotaStatuses()?.find((s) => (s.nodePoolName || "") === nodePoolName.value),
  );
  // Undefined means there's nothing to check against; null means the projects are unlimited.
  const subordinate = computed(() => {
    const resources = options.subordinateResources();
    if (!resources || resources.length === 0) return undefined;
    return resources.find((r) => (r.nodePool?.name || "") === nodePoolName.value);
  });

  const parentCpuLimit = computed(() => {
    if (entityType === EQuotaEntity.department) {
      const totals = options.nodePoolTotals();
      if (!totals) return null;
      // A pool without CPU telemetry reports 0 cores; that's an unknown total, not an empty pool.
      return totals[nodePoolName.value]?.cpuCores || null;
    }
    if (!options.parentResources()) return null;
    const deserved = parentResource.value?.cpu?.deserved;
    if (deserved === undefined || deserved === null) return null;
    return deserved / CPU_VALUE_FACTOR;
  });

  const allocatedNonPreemptibleCpu = computed(
    () => (quotaStatus.value?.allocatedNonPreemptible?.cpu || 0) / CPU_VALUE_FACTOR,
  );

  const subordinateCpuQuota = computed(() => {
    const deserved = subordinate.value?.cpu?.deserved;
    if (deserved === undefined) return undefined;
    if (deserved === null || deserved === -1) return null;
    return deserved / CPU_VALUE_FACTOR;
  });

  const { quotaState: cpuQuotaState, quotaMessage: cpuQuotaMessage } = useQuotaValidation({
    quotaValue: cpuQuota,
    parentLimit: parentCpuLimit,
    allocatedNonPreemptible: allocatedNonPreemptibleCpu,
    isLimitQuotaOverSubscriptionEnabled,
    resourceName: "CPU",
    resourceUnit: "cores",
    entityType,
    subordinateQuota: subordinateCpuQuota,
    availabilityTotal: parentCpuLimit,
  });

  const parentMemoryQuota = computed(() => {
    if (entityType === EQuotaEntity.department) {
      const totals = options.nodePoolTotals();
      if (!totals) return null;
      const total = totals[nodePoolName.value];
      if (!total?.memoryBytes) return null;
      return orgUnitUtil.convertMemoryValue(total.memoryBytes / BYTES_PER_MB, Units.Mb, memoryUnit.value) ?? null;
    }
    const rawValue = parentResource.value?.memory?.deserved ?? null;
    const rawUnit = parentResource.value?.memory?.units ?? Units.Mib;
    return orgUnitUtil.convertMemoryValue(rawValue, rawUnit, memoryUnit.value) ?? rawValue;
  });

  const allocatedNonPreemptibleMemory = computed(() => {
    const rawValue = quotaStatus.value?.allocatedNonPreemptible?.memory || 0;
    return (
      orgUnitUtil.convertMemoryValue(rawValue, MEMORY_ALLOCATED_NON_PREEMPTIBLE_UNITS, memoryUnit.value) ?? rawValue ?? 0
    );
  });

  const subordinateMemoryQuota = computed(() => {
    const deserved = subordinate.value?.memory?.deserved;
    if (deserved === undefined) return undefined;
    if (deserved === null || deserved === -1) return null;
    const rawUnit = subordinate.value?.memory?.units ?? Units.Mb;
    return orgUnitUtil.convertMemoryValue(deserved, rawUnit, memoryUnit.value) ?? deserved;
  });

  const { quotaState: memoryRangeState, quotaMessage: memoryRangeMessage } = useQuotaValidation({
    quotaValue: memoryQuota,
    parentLimit: parentMemoryQuota,
    allocatedNonPreemptible: allocatedNonPreemptibleMemory,
    isLimitQuotaOverSubscriptionEnabled,
    resourceName: "CPU memory",
    resourceUnit: computed(() => cpuMemoryUnitLabel(memoryUnit.value)),
    entityType,
    subordinateQuota: subordinateMemoryQuota,
    availabilityTotal: parentMemoryQuota,
  });

  // The server truncates fractional GB, so 1.5 GB would silently be saved as 1 GB.
  const showsFractionalGbError = computed(
    () =>
      memoryUnit.value === Units.Gb &&
      memoryQuota.value !== null &&
      memoryQuota.value >= 0 &&
      !Number.isInteger(memoryQuota.value) &&
      memoryRangeState.value !== EQuotaInputState.Error,
  );
  const memoryQuotaState = computed(() =>
    showsFractionalGbError.value ? EQuotaInputState.Error : memoryRangeState.value,
  );
  const memoryQuotaMessage = computed(() =>
    showsFractionalGbError.value ? FRACTIONAL_GB_MESSAGE : memoryRangeMessage.value,
  );

  return { cpuQuotaState, cpuQuotaMessage, memoryQuotaState, memoryQuotaMessage };
}
