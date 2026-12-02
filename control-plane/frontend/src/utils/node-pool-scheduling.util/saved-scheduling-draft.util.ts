/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { createSchedulingDraft, type SchedulingDraft } from "@/models/node-pool-scheduling.model";
import { ESchedulingMode, getSchedulingMode, isSupportedSchedulingMode } from "@/models/scheduling-mode.model";
import type { SchedulingCapabilitiesNullable, SchedulingConfiguration } from "@/swagger-models/cluster-service-client";
import { schedulingDurationToFields } from "@/utils/node-pool-scheduling.util/scheduling-duration.util";

export function savedSchedulingDraft(
  capabilities?: SchedulingCapabilitiesNullable,
  configuration?: SchedulingConfiguration | null,
): SchedulingDraft {
  const savedMode = getSchedulingMode(capabilities);
  const mode = isSupportedSchedulingMode(savedMode) ? savedMode : undefined;
  return createSchedulingDraft({
    mode,
    automaticWeights: mode === ESchedulingMode.Guaranteed ? capabilities?.adjustableWeights === false : true,
    cpuQuota: capabilities?.cpuQuota === true,
    maxAllocation: capabilities?.limits === true,
    timeFairshare: configuration?.timeBasedFairShare?.enabled === true,
    historicalWeight: configuration?.timeBasedFairShare?.historicalUsageWeight ?? 1,
    historicalWindow: schedulingDurationToFields(configuration?.timeBasedFairShare?.windowDuration ?? "7d", false),
    minimumRuntime: schedulingDurationToFields(configuration?.minGuaranteedRuntime),
    capabilities,
    departments: {},
  });
}
