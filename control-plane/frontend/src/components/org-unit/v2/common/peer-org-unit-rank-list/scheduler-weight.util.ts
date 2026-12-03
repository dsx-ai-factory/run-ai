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
// adjustable weight, without adjustable weights the weight follows the quota, and a negative weight counts as 0.
export function schedulerWeight(gpu: IGpuWeightFields | null | undefined, adjustableWeights: boolean): number {
  const weight = adjustableWeights ? (gpu?.overQuotaWeight ?? 1) : automaticWeightFromQuota(gpu?.deserved ?? undefined);
  return Math.max(0, weight);
}
