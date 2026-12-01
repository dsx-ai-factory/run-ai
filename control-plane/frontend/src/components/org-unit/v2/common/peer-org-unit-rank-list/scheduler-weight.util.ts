/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { automaticWeightFromQuota } from "@/models/node-pool-scheduling.model";

interface IGpuWeightFields {
  deserved?: number | null;
  overQuotaWeight?: number | null;
}

// The weight the scheduler uses, as the server's rank weightsSum counts it: the cluster agent sends 1 for a missing
// adjustable weight, and without adjustable weights the weight follows the quota.
export function schedulerWeight(gpu: IGpuWeightFields | null | undefined, adjustableWeights: boolean): number {
  if (adjustableWeights) return Math.max(0, gpu?.overQuotaWeight ?? 1);
  return automaticWeightFromQuota(gpu?.deserved ?? undefined);
}
