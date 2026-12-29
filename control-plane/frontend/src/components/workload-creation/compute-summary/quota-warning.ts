/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { Preemptibility } from "@/swagger-models/workloads-client";
import {
  exceedsGpu,
  formatGpu,
  GPU_TOLERANCE,
  type IGpuRange,
  type TComputeEstimate,
  type TGroupEstimate,
} from "./compute-estimate";

const restriction = "Non-preemptible workloads can't use over-quota GPUs";
const gpuPrecision = 6;
const gpuScale = 10 ** gpuPrecision;
const pending = "will remain pending";
const switchPriority = " or set the workload as preemptible";
const mayBePreempted = "may be pending or preempted";

function noGuaranteeWarning(nonPreemptible: boolean, distributedInference: boolean) {
  const reason = "The project has no guaranteed quota in the selected node pools.";
  if (!nonPreemptible) return `${reason} The workload ${mayBePreempted}.`;
  const outcome = distributedInference ? "will stay pending" : pending;
  return `${reason} The workload ${outcome}. Select node pools with guaranteed quota or set the workload as preemptible.`;
}

// A count recommendation must work for every matching GPU model, including a fixed training master.
function scalingCount(group: TGroupEstimate, minimum: IGpuRange, available: number) {
  const { perPod, min } = group;
  if (!perPod?.low) return;
  const count = (total: number, cost: number) => min + Math.floor((available - total) / cost + GPU_TOLERANCE);
  const highCostCount = count(minimum.high, perPod.high);
  if (highCostCount > 0 && highCostCount === count(minimum.low, perPod.low)) return highCostCount;
}

function gpuBudget(available: number) {
  // Round down so the recommendation cannot itself exceed the guarantee.
  const amount = formatGpu(Math.floor((Math.max(available, 0) + GPU_TOLERANCE) * gpuScale) / gpuScale, gpuPrecision);
  return `${amount} ${amount === "1" ? "GPU" : "GPUs"}`;
}

function scalingWarning(
  first: TGroupEstimate,
  min: IGpuRange,
  scaling: "replicas" | "workers",
  available: number,
  overQuotaAllowed: boolean,
  nonPreemptible: boolean,
) {
  const distributedTraining = scaling === "workers";
  const outcome = overQuotaAllowed ? mayBePreempted : pending;
  // The capped replica and worker templates use different non-preemptible wording.
  const limitedByPriority = nonPreemptible && (!distributedTraining || overQuotaAllowed);
  if (exceedsGpu(min.low, available)) {
    const start = distributedTraining && nonPreemptible && !overQuotaAllowed ? "starts" : "will start";
    const reason = limitedByPriority
      ? `${restriction}, so the workload will remain pending.`
      : `The workload ${start} only when all minimum ${scaling} fit, and ${outcome}.`;
    const unit = distributedTraining ? "pod" : "replica";
    return `Minimum ${scaling} exceed the project GPU quota. ${reason} To stay within quota, reduce minimum ${scaling} or GPUs per ${unit} (up to ${gpuBudget(available)} in total)${nonPreemptible && overQuotaAllowed ? switchPriority : ""}.`;
  }
  if (exceedsGpu(min.high, available)) return;
  const count = scalingCount(first, min, available);
  if (!count) return;
  const reason = limitedByPriority
    ? `${restriction}, so additional ${scaling} will remain pending.`
    : `Additional ${scaling} ${outcome}.`;
  const unit = count === 1 ? scaling.slice(0, -1) : scaling;
  return `Maximum ${scaling} exceed the project GPU quota. ${reason} To stay within quota, enter up to ${count} ${unit}${limitedByPriority ? switchPriority : ""}.`;
}

export function quotaWarning(estimate: TComputeEstimate): string | undefined {
  const { quota, min, max, groups, scaling, preemptibility } = estimate;
  if (groups.some((group) => group.devices > 0 && group.max > 0 && group.gpuTypeMissing)) {
    return "None of the selected node pools have the selected GPU type. The workload will remain pending. Change the node pools or the GPU type.";
  }
  if (!quota || !max?.high || !min) return;
  // If only some roles match, the quota covers only part of the workload.
  const gpuGroups = groups.filter((group) => group.devices > 0);
  if (gpuGroups.some((group) => group.eligible.length) && gpuGroups.some((group) => !group.eligible.length)) return;

  const first = groups[0];
  const distributedInference = first.role === "leader";
  const distributedTraining = first.role === "worker";
  const inference = first.unit === "replica" && !first.role;
  const nonPreemptible = preemptibility === Preemptibility.NonPreemptible;
  const { guaranteed, inUse, overQuotaAllowed } = quota;
  if (!guaranteed) return noGuaranteeWarning(nonPreemptible, distributedInference);
  if (inUse == null) return;

  const available = guaranteed - inUse;
  // Only select an alert when every matching model agrees on the quota scenario.
  if (!exceedsGpu(max.low, available)) return;
  const overused = exceedsGpu(inUse, guaranteed);
  const full = Math.abs(available) <= GPU_TOLERANCE;
  const restricted = nonPreemptible && overQuotaAllowed;
  const outcome = overQuotaAllowed ? mayBePreempted : pending;

  if (overused) {
    // The over-quota, preemptible in-use message is defined only with autoscaling off.
    if (scaling === "replicas" && overQuotaAllowed && !nonPreemptible) return;
    if (inference && nonPreemptible && !overQuotaAllowed)
      return `Requested GPUs exceed the project quota. ${restriction} and will remain pending. To stay within quota, enter up to ${gpuBudget(available)}.`;
  } else if (!full) {
    // A positive remainder smaller than the display precision cannot provide a usable budget.
    if (available + GPU_TOLERANCE < 1 / gpuScale) return;
    if (scaling) return scalingWarning(first, min, scaling, available, overQuotaAllowed, nonPreemptible);
  }

  const subject = "Requested GPUs exceed the project quota.";
  let reason = restricted ? `${restriction} and will remain pending.` : `The workload ${outcome}.`;
  if (distributedTraining) {
    const schedule = !overused && !overQuotaAllowed ? "is scheduled" : "will be scheduled";
    reason = restricted
      ? `${restriction}, so the workload will remain pending.`
      : `The workload ${schedule} only when all its pods fit, and ${outcome}.`;
  } else if (distributedInference) {
    if (restricted) reason = `${restriction}, so replicas over quota will remain pending.`;
    else if (overused || !nonPreemptible)
      reason = `A replica is scheduled only when all its pods fit. Replicas over quota ${outcome}.`;
    else if (!full) reason = "The workload will remain pending/Initializing.";
  }
  if (full || overused) return `${subject} ${reason}${restricted ? " Set the workload as preemptible." : ""}`;

  const budget = gpuBudget(available);
  const remedy = distributedTraining
    ? `reduce workers or GPUs per pod (up to ${budget} in total)`
    : distributedInference
      ? `reduce replicas, workers or GPUs per pod (up to ${budget} in total)`
      : `enter up to ${budget}`;
  return `${subject} ${reason} To stay within quota, ${remedy}${restricted ? switchPriority : ""}.`;
}
