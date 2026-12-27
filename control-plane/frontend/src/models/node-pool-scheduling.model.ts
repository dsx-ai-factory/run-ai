/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { ESchedulingMode, isSupportedSchedulingMode } from "@/models/scheduling-mode.model";
import type { SchedulingCapabilitiesNullable } from "@/swagger-models/cluster-service-client/index";

export const DEFAULT_DEPARTMENT_SCHEDULING_WEIGHT = 2;

export function weightFromGuaranteedQuota(quota: number): number {
  if (quota === -1) return DEFAULT_DEPARTMENT_SCHEDULING_WEIGHT;
  // The scheduler assigns a minimum over-quota weight to an explicit zero quota.
  return quota === 0 ? 0.01 : quota;
}

// The weight the cluster agent sends for a department whose adjustable weight isn't set.
export const UNSET_ADJUSTABLE_WEIGHT = 1;

export function automaticWeightFromQuota(quota: number | undefined): number {
  if (quota == null) return UNSET_ADJUSTABLE_WEIGHT;
  return quota < 0 ? 0 : weightFromGuaranteedQuota(quota);
}

// Matches the org-unit sums, so a rank's rows add up to the server's total.
export function adjustableSchedulerWeight(weight: number | null | undefined): number {
  return weight == null ? UNSET_ADJUSTABLE_WEIGHT : Math.max(0, weight);
}

export interface IDepartmentSchedulingEdit {
  id: string;
  weight?: number;
  weightFromQuota?: boolean;
  quota?: number;
  limit?: number | null;
  rank?: string;
}
export function effectiveDepartmentEdit(
  baseline: Record<string, IDepartmentSchedulingEdit>,
  edits: Record<string, IDepartmentSchedulingEdit>,
  id: string,
): IDepartmentSchedulingEdit {
  return { ...baseline[id], ...edits[id], id };
}
export interface ISchedulingSnapshot {
  mode?: ESchedulingMode;
  automaticWeights: boolean;
  cpuQuota: boolean;
  maxAllocation?: boolean;
  timeFairshare?: boolean;
  historicalWeight?: number | null;
  historicalWindow?: Record<string, number | null>;
  minimumRuntime?: Record<string, number | null>;
  departments: Record<string, IDepartmentSchedulingEdit>;
  capabilities?: SchedulingCapabilitiesNullable;
}
export type SchedulingDraft = ISchedulingSnapshot;
export function createSchedulingDraft(snapshot: ISchedulingSnapshot): SchedulingDraft {
  return JSON.parse(JSON.stringify(snapshot));
}
export function toSchedulingCapabilities(draft: SchedulingDraft): SchedulingCapabilitiesNullable {
  if (!isSupportedSchedulingMode(draft.mode)) return { ...draft.capabilities };
  return {
    adjustableWeights: draft.mode !== ESchedulingMode.Guaranteed || !draft.automaticWeights,
    quota: draft.mode === ESchedulingMode.Guaranteed,
    ranks:
      draft.mode === ESchedulingMode.Guaranteed && draft.capabilities?.quota
        ? (draft.capabilities.ranks ?? true)
        : draft.mode !== ESchedulingMode.Proportional,
    limits: !!draft.maxAllocation,
    cpuQuota: draft.mode === ESchedulingMode.Guaranteed && draft.cpuQuota,
  };
}

export enum EOrgUnitSchedulingEntity {
  Department = "department",
  Project = "project",
}

export interface IDepartmentValidationContext {
  entity?: EOrgUnitSchedulingEntity;
  // With the over-subscription setting on, the server rejects what is otherwise only a warning.
  enforceQuotaLimit?: boolean;
  totalsComplete?: boolean;
  childQuotaSum?: number;
  nonPreemptibleUsage?: number;
  enforceChildQuota?: boolean;
  capacity?: number;
  totalQuota?: number;
  // A project's quota going down is never blocked, so a transfer between projects can be staged one row at a time.
  reducesQuota?: boolean;
  finiteQuotaSum?: number;
  unlimitedQuotaCount?: number;
}
export function recommendedDepartmentQuotaMinimum(context: IDepartmentValidationContext) {
  const known = [context.childQuotaSum, context.nonPreemptibleUsage].filter(
    (value): value is number => value != null && Number.isFinite(value) && value >= 0,
  );
  return known.length ? Math.max(...known) : undefined;
}

export function gpuUnit(count: number): string {
  return count === 1 ? "GPU" : "GPUs";
}

export function formatGpuCount(count: number | null | undefined): string {
  return count == null ? "Unknown" : `${count} ${gpuUnit(count)}`;
}

// The API keeps GPU quotas to three decimals; float sums like 0.1 + 0.2 must not read as over a limit.
export function roundGpuQuota(value: number): number {
  return Math.round(value * 1000) / 1000;
}
export function departmentQuotaBudget(
  originalQuota: number | undefined,
  context: IDepartmentValidationContext,
  { allowUnlimitedPeers = false } = {},
) {
  const { capacity, finiteQuotaSum, unlimitedQuotaCount } = context;
  if (
    context.totalsComplete === false ||
    capacity == null ||
    !Number.isFinite(capacity) ||
    capacity < 0 ||
    finiteQuotaSum == null ||
    !Number.isFinite(finiteQuotaSum) ||
    finiteQuotaSum < 0 ||
    unlimitedQuotaCount == null ||
    !Number.isInteger(unlimitedQuotaCount) ||
    unlimitedQuotaCount < 0 ||
    originalQuota == null ||
    !Number.isFinite(originalQuota) ||
    (originalQuota < 0 && originalQuota !== -1)
  )
    return undefined;
  const otherUnlimited = unlimitedQuotaCount - (originalQuota === -1 ? 1 : 0);
  const otherFiniteQuota = roundGpuQuota(finiteQuotaSum - (originalQuota >= 0 ? originalQuota : 0));
  if (otherUnlimited < 0 || (otherUnlimited > 0 && !allowUnlimitedPeers) || otherFiniteQuota < 0) return undefined;
  return { available: Math.max(0, roundGpuQuota(capacity - otherFiniteQuota)), otherFiniteQuota };
}
export function weightPercentage(weight: number, total: number | undefined): number | undefined {
  if (total == null || !Number.isFinite(total) || total < 0 || !Number.isFinite(weight)) return undefined;
  return total === 0 ? 0 : (weight / total) * 100;
}
export enum ECapacityHeaderTitle {
  Department = "Department / Node pool capacity",
  Pool = "Total node pool capacity",
}
export const WEIGHT_SHARE_CAPACITY_TOOLTIP =
  "Capacity is allocated by department weight and isn't guaranteed. The department can use more when other departments leave capacity unused.";
export function weightShareOfCapacity(
  weight: number | null | undefined,
  weightsSum: number | null | undefined,
  capacity: number | null | undefined,
): number | undefined {
  if (weight == null || capacity == null || !Number.isFinite(capacity) || capacity < 0) return undefined;
  const percentage = weightPercentage(weight, weightsSum ?? undefined);
  return percentage == null ? undefined : Math.round((percentage / 100) * capacity);
}
export function isValidSchedulingWeight(value: unknown): value is number {
  return typeof value === "number" && Number.isInteger(value) && value >= 0 && value <= 20;
}
export function isFiniteSchedulingAllocation(value: unknown): value is number {
  return typeof value === "number" && Number.isFinite(value) && value >= 0;
}
export function isDepartmentLimitBelowQuota(
  limit: number | null | undefined,
  quota: number | null | undefined,
): boolean {
  return limit != null && limit !== -1 && quota != null && limit < quota;
}
export enum ESchedulingValidationMessage {
  InvalidWeight = "Weight must be a whole number from 0 to 20.",
  NegativeQuota = "Guaranteed GPUs must be 0 or greater.",
  InvalidLimit = "Maximum allocation must be unlimited or 0 or greater.",
  LimitBelowQuota = "Maximum allocation must be at least guaranteed GPUs.",
  ChildQuotaUnavailable = "Project quota totals are unavailable.",
  BelowChildQuota = "Guaranteed GPUs are below the child project quota sum.",
  BelowNonPreemptibleUsage = "Guaranteed GPUs are below non-preemptible usage.",
  ExceedsPoolCapacity = "Assigned quota exceeds node pool capacity.",
  ExceedsDepartmentQuota = "Assigned quota exceeds the department's quota.",
}
// Primitive field checks are shared by editors, saves and simulation. Project
// context is requested separately, only when the quota itself is being edited.
export function validateDepartmentValues(edit: IDepartmentSchedulingEdit) {
  const errors: string[] = [];
  if (edit.weight !== undefined && !isValidSchedulingWeight(edit.weight))
    errors.push(ESchedulingValidationMessage.InvalidWeight);
  if (edit.quota !== undefined && !isFiniteSchedulingAllocation(edit.quota))
    errors.push(ESchedulingValidationMessage.NegativeQuota);
  const finiteLimit = edit.limit === -1 ? undefined : edit.limit;
  if (finiteLimit != null && !isFiniteSchedulingAllocation(finiteLimit))
    errors.push(ESchedulingValidationMessage.InvalidLimit);
  if (isDepartmentLimitBelowQuota(edit.limit, edit.quota)) errors.push(ESchedulingValidationMessage.LimitBelowQuota);
  return errors;
}
export function validateDepartmentEdit(edit: IDepartmentSchedulingEdit, context: IDepartmentValidationContext) {
  const errors = validateDepartmentValues(edit);
  const warnings: string[] = [];
  const isProject = context.entity === EOrgUnitSchedulingEntity.Project;
  if (edit.quota !== undefined && isProject) {
    if (context.nonPreemptibleUsage != null && edit.quota < context.nonPreemptibleUsage)
      (context.enforceQuotaLimit ? errors : warnings).push(ESchedulingValidationMessage.BelowNonPreemptibleUsage);
  } else if (edit.quota !== undefined) {
    if (context.childQuotaSum === undefined) errors.push(ESchedulingValidationMessage.ChildQuotaUnavailable);
    else if (edit.quota < context.childQuotaSum)
      (context.enforceChildQuota ? errors : warnings).push(ESchedulingValidationMessage.BelowChildQuota);
  }
  if (
    context.capacity != null &&
    ((context.totalsComplete !== false &&
      context.totalQuota != null &&
      roundGpuQuota(context.totalQuota) > roundGpuQuota(context.capacity)) ||
      (edit.quota != null && roundGpuQuota(edit.quota) > roundGpuQuota(context.capacity)))
  )
    if (isProject)
      (context.enforceQuotaLimit && !context.reducesQuota ? errors : warnings).push(
        ESchedulingValidationMessage.ExceedsDepartmentQuota,
      );
    else warnings.push(ESchedulingValidationMessage.ExceedsPoolCapacity);
  return { errors, warnings };
}
export interface ISchedulingTotals {
  rawWeightsSum?: number;
  automaticWeightsSum?: number;
  weightsSum: number;
  deservedSum: number;
  finiteQuotaSum?: number;
  unlimitedQuotaCount?: number;
}
export function schedulingTotalsWithEdits(
  server: Record<string, ISchedulingTotals>,
  baseline: Record<string, IDepartmentSchedulingEdit>,
  edits: Record<string, IDepartmentSchedulingEdit>,
  automatic: boolean,
) {
  const totals = Object.fromEntries(
    Object.entries(server).map(([key, value]) => [
      key,
      {
        ...value,
        weightsSum: automatic
          ? (value.automaticWeightsSum ?? value.deservedSum)
          : "rawWeightsSum" in value
            ? value.rawWeightsSum
            : value.weightsSum,
      },
    ]),
  );
  for (const id of Object.keys(edits)) {
    const original = baseline[id];
    if (!original) continue;
    const merged = effectiveDepartmentEdit(baseline, edits, id);
    const beforeWeight = automatic ? automaticWeightFromQuota(original.quota) : original.weight;
    const afterWeight = automatic ? automaticWeightFromQuota(merged.quota) : merged.weight;
    for (const [key, total] of Object.entries(totals)) {
      const before = key === "all" || key === original.rank;
      const after = key === "all" || key === merged.rank;
      if (beforeWeight != null && afterWeight != null && total.weightsSum != null)
        total.weightsSum += (after ? afterWeight : 0) - (before ? beforeWeight : 0);
      if (total.finiteQuotaSum != null && total.unlimitedQuotaCount != null) {
        const beforeFinite = original.quota != null && original.quota >= 0;
        const afterFinite = merged.quota != null && merged.quota >= 0;
        total.finiteQuotaSum = roundGpuQuota(
          total.finiteQuotaSum +
            (after && afterFinite ? (merged.quota ?? 0) : 0) -
            (before && beforeFinite ? (original.quota ?? 0) : 0),
        );
        total.unlimitedQuotaCount += (after && !afterFinite ? 1 : 0) - (before && !beforeFinite ? 1 : 0);
        total.deservedSum = total.unlimitedQuotaCount > 0 ? -1 : total.finiteQuotaSum;
      } else if (
        total.deservedSum >= 0 &&
        original.quota != null &&
        original.quota >= 0 &&
        merged.quota != null &&
        merged.quota >= 0
      ) {
        total.deservedSum = roundGpuQuota(
          total.deservedSum + (after ? merged.quota : 0) - (before ? original.quota : 0),
        );
      }
    }
  }
  return totals;
}

export enum EResourceEditorKind {
  Weight = "weight",
  Quota = "quota",
  Limit = "limit",
}

export const DEPARTMENT_PAGE_SIZE = 50;
export const DEPARTMENT_LOAD_ALL_PAGE_SIZE = 500;
// The batch patch API accepts at most this many rows per request.
export const NODE_POOL_RESOURCES_PATCH_BATCH_SIZE = 100;
export interface IDepartmentPages {
  nextOffset?: number;
  loadingAll: boolean;
  // Ranks whose own pages are all loaded; their counts can still exceed their rows when rows change server-side.
  exhaustedRanks?: ReadonlySet<string>;
  // With a rank, loads that rank's next page; without one, the next page across all ranks.
  loadNext: (rank?: string) => Promise<boolean>;
  loadAll: () => Promise<boolean>;
}

export interface ISchedulingScope {
  poolId: string;
  clusterId: string;
  rank?: string;
  parentId?: string;
}
export enum ENodePoolResourcesGroupBy {
  Rank = "rank",
}
