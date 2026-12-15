/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { computed, getCurrentScope, onScopeDispose, ref, type Ref } from "vue";
import { permissionService } from "@/services/authorization/permission.service/permission.service";
import { useAuthStore } from "@/stores/auth.store/index";
import type { PermittedScopes } from "@/swagger-models/authorization-client/index";
import {
  DEPARTMENT_LOAD_ALL_PAGE_SIZE,
  EOrgUnitSchedulingEntity,
  type IDepartmentPages,
  type IDepartmentValidationContext,
  type ISchedulingScope,
  type ISchedulingTotals,
} from "@/models/node-pool-scheduling.model";
import { usePermissionStore } from "@/stores/permissions.store/index";
import { useSettingStore } from "@/stores/setting.store/index";
import { orgUnitSettingsService } from "@/services/control-plane/org-unit-settings.service/org-unit-settings.service";
import { Action, ResourceType } from "@/swagger-models/authorization-client/index";
import type { Nodepool } from "@/swagger-models/cluster-service-client/index";
import type {
  DepartmentNodePoolResources,
  ProjectNodePoolResources,
} from "@/swagger-models/org-unit-service-client/index";
import { ENTITY_PRIORITY_SELECT_OPTIONS } from "@/models/org-unit.model";
import { useNodePoolWizardData } from "./use-node-pool-wizard-data.composable";
import { isDepartmentInScopes, isProjectInScopes } from "@/composables/org-unit/use-department-edit-access.composable";
import {
  loadDepartmentQuota,
  loadNodePoolGpuLimits,
  loadSchedulingPage,
  projectNonPreemptibleUsage,
  schedulingSnapshotTotals,
  loadSchedulingTotals,
} from "@/composables/node-pool/node-pool-scheduling-data.util";
import { extractErrorMessages } from "@/utils/error-alert.util/index";

export type SchedulingRow = DepartmentNodePoolResources | ProjectNodePoolResources;

export interface INodePoolSchedulingDataOptions {
  fallbackPool?: () => Nodepool | undefined;
  entity?: EOrgUnitSchedulingEntity;
  // Required for projects: the table lists only this department's projects.
  parentId?: string;
}

export function useNodePoolSchedulingData(poolId: Ref<string>, options: INodePoolSchedulingDataOptions = {}) {
  const entity = options.entity ?? EOrgUnitSchedulingEntity.Department;
  const isProject = entity === EOrgUnitSchedulingEntity.Project;
  const resourceType = isProject ? ResourceType.Project : ResourceType.Department;
  const loadFailedMessage = isProject ? "Failed to load projects." : "Failed to load departments.";
  const permissionStore = usePermissionStore();
  const settingStore = useSettingStore();
  const authStore = useAuthStore();
  const projectScopes = ref<Partial<Record<Action, PermittedScopes>>>({});
  const canResetResources = computed(
    () => coversCluster(departmentScopes.value[Action.Update]) && coversCluster(projectScopes.value[Action.Update]),
  );
  const departmentScopes = ref<Partial<Record<Action, PermittedScopes>>>({});
  function coversCluster(scopes?: PermittedScopes): boolean {
    return !!(
      scopes?.system ||
      (authStore.currentUser.tenantId != null && scopes?.tenants?.includes(String(authStore.currentUser.tenantId))) ||
      (snapshot.value && scopes?.clusters?.includes(snapshot.value.clusterId))
    );
  }
  const totalsComplete = computed(() =>
    isProject
      ? isProjectInScopes(
          projectScopes.value[Action.Read],
          { parentId: options.parentId, clusterId: snapshot.value?.clusterId },
          authStore.currentUser.tenantId,
        )
      : coversCluster(departmentScopes.value[Action.Read]),
  );
  const departmentTotalsComplete = computed(() => coversCluster(departmentScopes.value[Action.Read]));
  const canCreateProject = computed(
    () =>
      isProject &&
      permissionStore.hasPermission(ResourceType.Project, Action.Create) &&
      isProjectInScopes(
        projectScopes.value[Action.Create],
        { parentId: options.parentId, clusterId: snapshot.value?.clusterId },
        authStore.currentUser.tenantId,
      ),
  );
  function canEditDepartment(id: string): boolean {
    const clusterId = snapshot.value?.clusterId;
    const tenantId = authStore.currentUser.tenantId;
    return (
      permissions.value.edit &&
      (isProject
        ? isProjectInScopes(projectScopes.value[Action.Update], { id, parentId: options.parentId, clusterId }, tenantId)
        : isDepartmentInScopes(departmentScopes.value[Action.Update], { id, clusterId }, tenantId))
    );
  }
  const permissions = computed(() => ({
    view: permissionStore.hasPermission(resourceType, Action.Read),
    edit: permissionStore.hasPermission(resourceType, Action.Update),
  }));
  function schedulingScope(pool: Nodepool, rank?: string): ISchedulingScope {
    return { poolId: pool.id, clusterId: pool.clusterId, rank, parentId: isProject ? options.parentId : undefined };
  }
  const baselineRows = ref<SchedulingRow[]>([]);
  const aggregates = ref<Record<string, ISchedulingTotals>>({});
  const rankCounts = ref<Record<string, number>>({});
  const quotaPolicy = ref<boolean>();
  const policyError = ref("");
  const search = ref("");
  const rank = ref<string>();
  const nextOffset = ref<number>();
  const loadingAll = ref(false);
  let pendingPage: Promise<boolean> | undefined;
  const pendingRanks = new Map<string, Promise<boolean>>();
  // The next offset of each rank's own pages; undefined once a rank is fully loaded.
  const rankNextOffsets = new Map<string, number | undefined>();
  const exhaustedRanks = ref<ReadonlySet<string>>(new Set());
  let pendingAll: Promise<boolean> | undefined;
  let scopeVersion = 0;
  let reloading = false;
  // A failed pool load never reaches loadScheduling, so the kept offsets become usable again once loading ends.
  const reloadPending = () => reloading && loading.value;
  function applySnapshotTotals(pool: Nodepool) {
    if (!totalsComplete.value) return;
    const totals = schedulingSnapshotTotals(baselineRows.value, pool.schedulingCapabilities?.adjustableWeights === true);
    const empty = schedulingSnapshotTotals([], pool.schedulingCapabilities?.adjustableWeights === true).all;
    for (const [rank, aggregate] of Object.entries(aggregates.value)) {
      Object.assign(aggregate, totals[rank] ?? empty);
    }
  }
  // Rows arrive from pages across all ranks and from per-rank pages, so they can overlap.
  function mergeRows(rows: SchedulingRow[]): number {
    const byId = new Map(baselineRows.value.map((row) => [row.orgUnitId, row]));
    const before = byId.size;
    for (const row of rows) byId.set(row.orgUnitId, row);
    baselineRows.value = [...byId.values()];
    return byId.size - before;
  }
  function completeIfAllLoaded(pool: Nodepool) {
    const total = Object.values(rankCounts.value).reduce((sum, count) => sum + count, 0);
    if (nextOffset.value == null || !total || baselineRows.value.length < total) return;
    nextOffset.value = undefined;
    applySnapshotTotals(pool);
  }
  function loadPage(offset: number, limit?: number): Promise<boolean> {
    if (pendingPage) return pendingPage;
    const pool = snapshot.value;
    if (!pool) return Promise.resolve(true);
    const current = scopeVersion;
    pendingPage = loadSchedulingPage(schedulingScope(pool), offset, limit, entity)
      .then((page) => {
        if (current !== scopeVersion) return false;
        mergeRows(page.nodePoolResources);
        if (nextOffset.value != null) nextOffset.value = page.next;
        if (page.next == null) applySnapshotTotals(pool);
        else completeIfAllLoaded(pool);
        return true;
      })
      .catch((error) => {
        if (current === scopeVersion) loadError.value = extractErrorMessages(error, loadFailedMessage).join(" ");
        return false;
      })
      .finally(() => {
        if (current === scopeVersion) pendingPage = undefined;
      });
    return pendingPage;
  }
  // Paging by rank fills the rank the user is looking at, where pages by name spread across every rank.
  function loadRankPage(rank: string): Promise<boolean> {
    const pending = pendingRanks.get(rank);
    if (pending) return pending;
    const pool = snapshot.value;
    const offset = rankNextOffsets.has(rank) ? rankNextOffsets.get(rank) : 0;
    if (!pool || offset == null || nextOffset.value == null) return Promise.resolve(true);
    const current = scopeVersion;
    // The pages across all ranks may already hold this rank's first rows; a page of only those
    // adds nothing to scroll to, so keep going until one does.
    const loadUntilNewRows = async (from: number): Promise<boolean> => {
      let next: number | undefined = from;
      while (next != null) {
        const page = await loadSchedulingPage(schedulingScope(pool, rank), next, undefined, entity);
        if (current !== scopeVersion) return false;
        const added = mergeRows(page.nodePoolResources);
        next = page.next;
        rankNextOffsets.set(rank, next);
        if (added) break;
      }
      if (next == null) exhaustedRanks.value = new Set([...exhaustedRanks.value, rank]);
      completeIfAllLoaded(pool);
      return true;
    };
    const request = loadUntilNewRows(offset)
      .catch((error) => {
        if (current === scopeVersion) loadError.value = extractErrorMessages(error, loadFailedMessage).join(" ");
        return false;
      })
      .finally(() => {
        if (current === scopeVersion) pendingRanks.delete(rank);
      });
    pendingRanks.set(rank, request);
    return request;
  }
  function loadNext(rank?: string): Promise<boolean> {
    if (reloadPending()) return Promise.resolve(true);
    if (rank && rank !== "all") return loadRankPage(rank);
    const offset = nextOffset.value;
    return offset == null ? Promise.resolve(true) : loadPage(offset);
  }
  function loadAll(): Promise<boolean> {
    if (pendingAll) return pendingAll;
    if (reloadPending() || nextOffset.value == null) return Promise.resolve(true);
    const current = scopeVersion;
    loadingAll.value = true;
    pendingAll = (async () => {
      while (current === scopeVersion && nextOffset.value != null) {
        if (!(await loadPage(nextOffset.value, DEPARTMENT_LOAD_ALL_PAGE_SIZE))) return false;
      }
      return current === scopeVersion;
    })().finally(() => {
      if (current === scopeVersion) {
        loadingAll.value = false;
        pendingAll = undefined;
      }
    });
    return pendingAll;
  }
  const departmentPages = computed<IDepartmentPages>(() => ({
    nextOffset: nextOffset.value,
    loadingAll: loadingAll.value,
    exhaustedRanks: exhaustedRanks.value,
    loadNext,
    loadAll,
  }));
  function clearRows() {
    baselineRows.value = [];
    aggregates.value = {};
    rankCounts.value = {};
  }
  function clearScopes() {
    departmentScopes.value = {};
    projectScopes.value = {};
  }
  // Reloading the same pool, e.g. after a save, keeps the shown rows, paging, scopes and policy until their
  // replacements arrive: clearing them would read as missing permissions and recompute totals from a partial page.
  function resetScheduling(poolChanged: boolean) {
    scopeVersion++;
    reloading = true;
    pendingPage = undefined;
    pendingAll = undefined;
    pendingRanks.clear();
    rankNextOffsets.clear();
    exhaustedRanks.value = new Set();
    loadingAll.value = false;
    if (poolChanged) {
      nextOffset.value = undefined;
      search.value = "";
      rank.value = undefined;
      clearRows();
      quotaPolicy.value = undefined;
      clearScopes();
    }
    policyError.value = "";
  }
  async function loadScheduling(pool: Nodepool) {
    const current = scopeVersion;
    const scope = schedulingScope(pool);
    const policy = async () => {
      try {
        const result = await orgUnitSettingsService.getLimitQuotaOverSubscription();
        if (scopeVersion === current) {
          settingStore.limitQuotaOverSubscription = result;
          quotaPolicy.value = settingStore.isLimitQuotaOverSubscriptionEnabled;
        }
      } catch (error) {
        if (scopeVersion === current) {
          quotaPolicy.value = undefined;
          policyError.value = extractErrorMessages(error, "Quota policy is unavailable.").join(" ");
        }
      }
    };
    const departments = async () => {
      if (!permissions.value.view) {
        clearRows();
        clearScopes();
        nextOffset.value = undefined;
        return;
      }
      // Keep already visible pages mounted until their replacement is ready.
      const previousRowCount = baselineRows.value.length;
      // Only the listed kind's scopes decide what is shown; the other kind's only gates resets.
      const [firstPage, scopes, otherScopes] = await Promise.all([
        loadSchedulingPage(scope, 0, undefined, entity),
        permissionService.getPermittedScopesForAction(resourceType),
        permissionService
          .getPermittedScopesForAction(isProject ? ResourceType.Department : ResourceType.Project)
          .catch(() => ({})),
      ]);
      if (scopeVersion !== current) return;
      departmentScopes.value = isProject ? otherScopes : scopes;
      projectScopes.value = isProject ? scopes : otherScopes;
      const rows = [...firstPage.nodePoolResources];
      let next = firstPage.next;
      while (next != null && rows.length < previousRowCount) {
        const page = await loadSchedulingPage(scope, next, undefined, entity);
        if (scopeVersion !== current) return;
        rows.push(...page.nodePoolResources);
        next = page.next;
      }
      const rawWeightsAvailable = pool.schedulingCapabilities?.adjustableWeights === true;
      const ranks = ENTITY_PRIORITY_SELECT_OPTIONS.map((option) => option.value);
      const rowsComplete = next == null && totalsComplete.value;
      const snapshotTotals = rowsComplete ? schedulingSnapshotTotals(rows, rawWeightsAvailable) : undefined;
      const visibleCounts: Record<string, number> = {};
      for (const row of rows) visibleCounts[row.rank] = (visibleCounts[row.rank] ?? 0) + 1;
      const serverRanks = snapshotTotals ? undefined : (await loadSchedulingTotals(scope, entity)).ranks;
      if (scopeVersion !== current) return;
      const perRank = ranks.map((rank) => {
        if (snapshotTotals) {
          const totals = snapshotTotals[rank];
          return {
            count: visibleCounts[rank] ?? 0,
            totals: {
              deservedSum: totals?.deservedSum ?? 0,
              weightsSum: (rawWeightsAvailable ? totals?.rawWeightsSum : totals?.automaticWeightsSum) ?? 0,
            },
          };
        }
        const sums = serverRanks?.find((entry) => entry.rank === rank);
        return {
          count: sums?.count ?? 0,
          totals: { weightsSum: sums?.weightsSum ?? 0, deservedSum: sums?.deservedSum ?? 0 },
        };
      });
      // Every row has one of these ranks, so their sums make up the pool's total.
      const total = perRank.reduce(
        (sum, { totals }) => ({
          weightsSum: sum.weightsSum + totals.weightsSum,
          deservedSum: sum.deservedSum < 0 || totals.deservedSum < 0 ? -1 : sum.deservedSum + totals.deservedSum,
        }),
        { weightsSum: 0, deservedSum: 0 },
      );
      // The server sums weights using the saved capability. Keep the other denominator unknown
      // until a complete peer snapshot or a finite quota sum supplies it.
      function serverTotals(value: { weightsSum: number; deservedSum: number }): ISchedulingTotals {
        return {
          ...value,
          rawWeightsSum: rawWeightsAvailable ? value.weightsSum : undefined,
          automaticWeightsSum: rawWeightsAvailable
            ? value.deservedSum >= 0
              ? value.deservedSum
              : undefined
            : value.weightsSum,
          finiteQuotaSum: value.deservedSum >= 0 ? value.deservedSum : undefined,
          unlimitedQuotaCount: value.deservedSum >= 0 ? 0 : undefined,
        };
      }
      baselineRows.value = rows;
      aggregates.value = Object.fromEntries([
        ["all", serverTotals(total)],
        ...ranks.map((rank, i) => [rank, serverTotals(perRank[i].totals)]),
      ]);
      rankCounts.value = Object.fromEntries(ranks.map((rank, i) => [rank, perRank[i].count]));
      if (next == null) applySnapshotTotals(pool);
      nextOffset.value = next;
    };
    try {
      await Promise.all([policy(), departments()]);
    } catch (error) {
      if (scopeVersion === current) {
        clearRows();
        clearScopes();
        nextOffset.value = undefined;
        loadError.value = extractErrorMessages(error, "Failed to load scheduling data.").join(" ");
      }
    } finally {
      if (scopeVersion === current) reloading = false;
    }
  }
  const {
    pool: snapshot,
    resources,
    loading,
    loadError,
    refresh,
  } = useNodePoolWizardData(poolId, {
    retryCapacity: true,
    resetStep: resetScheduling,
    loadStep: loadScheduling,
    fallbackPool: options.fallbackPool,
  });
  if (getCurrentScope())
    onScopeDispose(() => {
      scopeVersion++;
    });
  return {
    snapshot,
    loadHasGpuLimits: async () => {
      const pool = snapshot.value;
      const version = scopeVersion;
      if (!pool) throw new Error("Node pool is unavailable.");
      const hasLimits = await loadNodePoolGpuLimits({ poolId: pool.id, clusterId: pool.clusterId });
      if (version !== scopeVersion) throw new Error("Node pool changed. Try again.");
      return hasLimits;
    },
    loadQuotaContext: async (id: string): Promise<IDepartmentValidationContext> => {
      const pool = snapshot.value;
      const version = scopeVersion;
      if (!pool || quotaPolicy.value === undefined) throw new Error(policyError.value || "Quota policy is unavailable.");
      if (isProject) {
        const row = baselineRows.value.find((candidate) => candidate.orgUnitId === id);
        return {
          entity,
          enforceQuotaLimit: quotaPolicy.value,
          nonPreemptibleUsage: projectNonPreemptibleUsage(row as ProjectNodePoolResources | undefined),
        };
      }
      const quota = await loadDepartmentQuota({ poolId: pool.id, clusterId: pool.clusterId }, id);
      if (version !== scopeVersion) throw new Error("Node pool changed. Try again.");
      return { ...quota, enforceChildQuota: quotaPolicy.value };
    },
    baselineRows,
    departmentPages,
    aggregates,
    rankCounts,
    resources,
    permissions,
    totalsComplete,
    departmentTotalsComplete,
    canEditDepartment,
    canCreateProject,
    canResetResources,
    quotaPolicy,
    policyError,
    loadError,
    loading,
    search,
    rank,
    refresh,
  };
}
