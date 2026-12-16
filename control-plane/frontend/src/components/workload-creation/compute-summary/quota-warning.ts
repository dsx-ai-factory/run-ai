/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { PreemptibilityRules } from "@/swagger-models/policy-service-client";
import { Preemptibility } from "@/swagger-models/workloads-client";
import { exceedsGpu, formatGpu, GPU_TOLERANCE, type IGpuRange, type TComputeEstimate } from "./compute-estimate";

export function canSetPreemptible(supported?: boolean, rule?: PreemptibilityRules | null): boolean {
  if (!supported || rule?.blocked || rule?.canEdit === false) return false;
  // As in the policy-aware select, only a nonempty closed list restricts the options.
  return !rule?.options?.length || rule.options.some(({ value }) => value === Preemptibility.Preemptible);
}

function roleLimitWarning(groups: TComputeEstimate["groups"], projectLimit = Infinity, minimum = 0): string | undefined {
  let scalingWarning: string | undefined;
  // A role cannot use the limit of a pool that cannot run it. Only warn if even the
  // cheapest matching card exceeds a known ceiling, regardless of current usage.
  for (const { role, limit, perPod, min, max, elastic } of groups) {
    if (!role || limit == null || limit >= projectLimit || !perPod || !exceedsGpu(max * perPod.low, limit)) continue;
    const maximumOnly = elastic && !exceedsGpu(min * perPod.low, limit);
    const subject = maximumOnly ? "Maximum workers" : elastic ? "Minimum workers" : "Requested GPUs";
    const target = role === "worker" ? "workers" : role;
    const warning = `${subject} exceed the project GPU limit in the node pools that can run the ${target}. Reduce the GPU request or select other node pools.`;
    // A master that cannot start takes precedence over a ceiling on later scaling.
    if (!maximumOnly) return warning;
    scalingWarning = warning;
  }
  // Even when each role fits separately, the combined minimum can be too large.
  return exceedsGpu(minimum, projectLimit) ? undefined : scalingWarning;
}

function dependsOnGpuModel(range: IGpuRange, threshold: number) {
  return !exceedsGpu(range.low, threshold) && exceedsGpu(range.high, threshold);
}

export function quotaWarning(estimate: TComputeEstimate, allowPreemptible: boolean): string | undefined {
  const { quota, min, max, groups, scaling, preemptibility } = estimate;
  // A known role limit still applies when another role prevents a complete estimate.
  if (!quota || !max || !min) return roleLimitWarning(groups);
  if (!max.high) return;

  const roleWarning = roleLimitWarning(groups, quota.limit, min.low);
  if (roleWarning) return roleWarning;
  // Starting from zero still requires capacity for one replica.
  const startup = scaling && !min.high ? (groups[0].perPod ?? max) : min;
  if (quota.inUse == null) {
    // Even an empty project cannot fit a request whose cheapest placement exceeds its limit.
    if (exceedsGpu(startup.low, quota.limit))
      return "Requested GPUs exceed the project GPU limit. Reduce the GPU request or select other node pools.";
    if (exceedsGpu(max.low, quota.limit)) return "The project GPU limit prevents scaling to the maximum.";
  }
  const available = quota.guaranteed - (quota.inUse ?? 0);
  if (!exceedsGpu(max.high, available)) return;
  const nonPreemptible = preemptibility === Preemptibility.NonPreemptible;
  // Only the high end may exceed the guarantee. A cheaper matching card can still fit.
  if (quota.inUse == null || nonPreemptible || !quota.overQuotaAllowed) {
    if (scaling && exceedsGpu(max.low, available) && dependsOnGpuModel(min, available))
      return `Maximum ${scaling} exceed the project GPU quota. Whether the minimum fits depends on the GPU model and current usage.`;
    if (dependsOnGpuModel(max, available)) {
      const note = quota.inUse == null ? " Current GPU usage is unavailable." : "";
      return `Depending on the GPU model, the request may exceed the project quota.${note}`;
    }
  }
  const distributedInference = groups[0].role === "leader";
  const distributedTraining = groups[0].role === "worker";
  // Switching priority cannot free capacity already in use. Only the absolute limit
  // can prevent scaling permanently, even after other workloads release their GPUs.
  const maximumRemaining = quota.limit - quota.knownAllocated;
  if (
    !nonPreemptible &&
    quota.overQuotaAllowed &&
    (dependsOnGpuModel(startup, maximumRemaining) || dependsOnGpuModel(max, maximumRemaining))
  )
    return "Whether the GPU request fits within the project GPU limit depends on the GPU model and current usage.";
  const canStartOverQuota = quota.overQuotaAllowed && !exceedsGpu(startup.high, maximumRemaining);
  const canScaleOverQuota = quota.overQuotaAllowed && !exceedsGpu(max.high, maximumRemaining);
  const scaleLimit =
    canStartOverQuota && exceedsGpu(max.low, quota.limit)
      ? "The project GPU limit prevents scaling to the maximum."
      : undefined;
  const startupNote = scaleLimit ? ` ${scaleLimit}` : "";

  if (!quota.guaranteed) {
    const reason = "The project has no guaranteed quota in the selected node pools.";
    if (!canStartOverQuota || (nonPreemptible && !allowPreemptible))
      return `${reason} The workload will remain pending. Select node pools with guaranteed quota.`;
    if (nonPreemptible) {
      const pending = distributedInference ? "stay pending" : "remain pending";
      return `${reason} The workload will ${pending}. Select node pools with guaranteed quota or set the workload as preemptible.${startupNote}`;
    }
    if (distributedInference && preemptibility !== Preemptibility.Preemptible)
      return `${reason} Each replica starts only when all its pods fit. Replicas may be pending or preempted.`;
    return `${reason} ${scaling === "replicas" ? "Replicas" : "The workload"} may be pending or preempted.${startupNote}`;
  }

  const minimumExceeded = min.high > 0 && exceedsGpu(min.high, available);
  const canBurst = minimumExceeded ? canStartOverQuota : canScaleOverQuota;
  const restrictedByPreemptibility = nonPreemptible && canBurst;
  const canSwitch = restrictedByPreemptibility && allowPreemptible;
  const outcome = canBurst ? "may be pending or preempted" : "will remain pending";
  const restriction = "Non-preemptible workloads can't use over-quota GPUs";
  // A suggested upper bound must fit. Rounding 0.499989 to 0.5 would repeat the warning.
  // With unknown usage, the guarantee is an upper bound, not a safe budget.
  const maxSuggested = quota.inUse == null ? 0 : Math.floor((available + GPU_TOLERANCE) * 1e6) / 1e6;
  const amount = formatGpu(Math.max(0, maxSuggested), 6);
  const budget = `${amount} ${amount === "1" ? "GPU" : "GPUs"}`;
  const unit = scaling === "workers" ? "pod" : "replica";

  // The capped inference copy has its own guidance, independent of whether changing priority can help.
  const cappedInference = nonPreemptible && !quota.overQuotaAllowed && groups[0].unit === "replica" && !groups[0].role;
  if (cappedInference && quota.inUse != null && exceedsGpu(quota.inUse, quota.guaranteed))
    return `Requested GPUs exceed the project quota. ${restriction} and will remain pending. To stay within quota, enter up to ${budget}.`;

  function recommendation(remedy: string, suggestPreemptible = canSwitch) {
    if (maxSuggested <= 0) return canSwitch ? " Set the workload as preemptible." : "";
    return ` To stay within quota, ${remedy}${suggestPreemptible ? " or set the workload as preemptible" : ""}.`;
  }

  if (scaling) {
    const explainRestriction = restrictedByPreemptibility || cappedInference;
    if (minimumExceeded) {
      const start = scaling === "workers" && nonPreemptible && !quota.overQuotaAllowed ? "starts" : "will start";
      const reason = explainRestriction
        ? `${restriction}, so the workload will remain pending.`
        : `The workload ${start} only when all minimum ${scaling} fit, and ${outcome}.`;
      const remedy = `reduce minimum ${scaling} or GPUs per ${unit} (up to ${budget} in total)`;
      return `Minimum ${scaling} exceed the project GPU quota. ${reason}${recommendation(remedy)}${startupNote}`;
    }
    const perPod = groups[0].perPod?.high;
    if (perPod) {
      const fixed = min.high - groups[0].min * perPod;
      const count = Math.floor((available - fixed) / perPod + GPU_TOLERANCE);
      const reason = explainRestriction
        ? `${restriction}, so additional ${scaling} will remain pending.`
        : `Additional ${scaling} ${outcome}.`;
      const remedy =
        count > 0
          ? `enter up to ${count} ${count === 1 ? scaling.slice(0, -1) : scaling}`
          : `reduce GPUs per ${unit} (up to ${budget} in total)`;
      return `Maximum ${scaling} exceed the project GPU quota. ${scaleLimit ?? reason}${recommendation(remedy, canSwitch || (cappedInference && count > 0))}`;
    }
  }

  let reason = `The workload ${outcome}.`;
  let remedy = `enter up to ${budget}`;
  if (distributedTraining) {
    const scheduling = !quota.overQuotaAllowed && maxSuggested > 0 ? "is scheduled" : "will be scheduled";
    reason = `The workload ${scheduling} only when all its pods fit, and ${outcome}.`;
    remedy = `reduce workers or GPUs per pod (up to ${budget} in total)`;
  } else if (distributedInference) {
    // An exhausted pool keeps the per-replica wording even for non-preemptible workloads.
    if (!nonPreemptible || quota.overQuotaAllowed || maxSuggested <= 0)
      reason = `A replica is scheduled only when all its pods fit. Replicas over quota ${outcome}.`;
    remedy = `reduce replicas, workers or GPUs per pod (up to ${budget} in total)`;
  }

  if (restrictedByPreemptibility) {
    if (distributedInference) reason = `${restriction}, so replicas over quota will remain pending.`;
    else if (distributedTraining) reason = `${restriction}, so the workload will remain pending.`;
    else reason = `${restriction} and will remain pending.`;
  }
  return `Requested GPUs exceed the project quota. ${reason}${recommendation(remedy)}`;
}
