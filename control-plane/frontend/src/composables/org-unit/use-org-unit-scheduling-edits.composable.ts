/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { useQuasar } from "quasar";
import { alertUtil } from "@/utils/alert.util";
import { computed, nextTick, ref, watch, type Ref } from "vue";
import {
  createSchedulingDraft,
  EOrgUnitSchedulingEntity,
  ESchedulingValidationMessage,
  isDepartmentLimitBelowQuota,
  NODE_POOL_RESOURCES_PATCH_BATCH_SIZE,
  toSchedulingCapabilities,
  type IDepartmentSchedulingEdit,
  type SchedulingDraft,
} from "@/models/node-pool-scheduling.model";
import { getGpuSchedulingFields } from "@/models/scheduling-mode.model";
import type { Nodepool } from "@/swagger-models/cluster-service-client";
import type {
  BatchPatchNodePoolResourcesRequest,
  FailedNodePoolResourcesPatchRequest,
  NodePoolResourcesPatchRequest,
} from "@/swagger-models/org-unit-service-client";
import type { SchedulingRow } from "@/composables/node-pool/use-node-pool-scheduling-data.composable";
import { buildDepartmentSchedulingPatches } from "@/utils/node-pool-scheduling.util/node-pool-scheduling-save.util";
import { extractErrorMessages } from "@/utils/error-alert.util";
import { useNodePoolErrorNotification } from "@/composables/node-pool/use-node-pool-error-notification.composable";

export interface IOrgUnitSchedulingEditsOptions {
  entity: EOrgUnitSchedulingEntity;
  pool: Readonly<Ref<Nodepool | undefined>>;
  savedDraft: Readonly<Ref<SchedulingDraft>>;
  rows: Readonly<Ref<SchedulingRow[]>>;
  readOnly: () => boolean;
  canEdit: (id: string) => boolean;
  refresh: () => Promise<void>;
  // The rows as saved now, read right before a save completes its patches from them.
  loadLatestRows?: (ids: string[]) => Promise<SchedulingRow[]>;
  batchPatch: (
    request: BatchPatchNodePoolResourcesRequest,
  ) => Promise<{ failed?: FailedNodePoolResourcesPatchRequest[] }>;
  // Checks that need the server, run once before anything is sent.
  validateBeforeSave?: (draft: SchedulingDraft) => Promise<void>;
  // Checks across rows, for constraints a single row's editor can't see.
  validateDraft?: (draft: SchedulingDraft) => string | undefined;
  onSaved: () => void;
  order?: { isOrderDirty?: boolean; saveOrder?: () => Promise<void> };
}

export function useOrgUnitSchedulingEdits(options: IOrgUnitSchedulingEditsOptions) {
  const $q = useQuasar();
  const entityName = options.entity === EOrgUnitSchedulingEntity.Project ? "project" : "department";
  const saving = ref(false);
  const saveError = ref("");
  const draft = ref<SchedulingDraft>(options.savedDraft.value);
  // Reloading the same pool after a save returns a new object; new settings refresh the draft's settings, and only
  // a different pool drops the row edits, so rejected and unsent ones stay for a retry.
  watch(
    () => JSON.stringify([options.pool.value?.id, options.savedDraft.value]),
    (_, previous) => {
      const samePool = JSON.parse(previous ?? "[]")[0] === options.pool.value?.id;
      const departments = samePool ? draft.value.departments : {};
      draft.value = { ...createSchedulingDraft(options.savedDraft.value), departments };
    },
  );

  const isDirty = computed(() => Object.keys(draft.value.departments).length > 0);

  function applyEdit(edit: IDepartmentSchedulingEdit): void {
    if (saving.value || options.readOnly()) return;
    const next = { ...draft.value.departments[edit.id], ...edit };
    if (edit.weight !== undefined) delete next.weightFromQuota;
    const saved = options.rows.value.find((row) => row.orgUnitId === edit.id);
    if (saved) {
      if (next.rank === saved.rank) delete next.rank;
      if (next.quota === saved.resources.gpu?.deserved) delete next.quota;
      if (
        options.pool.value?.schedulingCapabilities?.adjustableWeights &&
        next.weight === saved.resources.gpu?.overQuotaWeight
      )
        delete next.weight;
      if ((next.limit ?? -1) === (saved.resources.gpu?.limit ?? -1)) delete next.limit;
    }
    if (Object.keys(next).length === 1) delete draft.value.departments[edit.id];
    else draft.value.departments[edit.id] = next;
  }

  // These editors can't change the pool's settings, and the server rejects a field whose saved capability is off.
  function savedCapabilities(pool: Nodepool) {
    return pool.schedulingCapabilities ?? toSchedulingCapabilities(draft.value);
  }

  function buildPatches(pool: Nodepool, latestRows: SchedulingRow[] = []): NodePoolResourcesPatchRequest[] {
    return buildDepartmentSchedulingPatches(
      pool,
      draft.value,
      savedCapabilities(pool),
      options.entity === EOrgUnitSchedulingEntity.Project ? [...latestRows, ...options.rows.value] : undefined,
    );
  }

  const validationError = computed(() => {
    const pool = options.pool.value;
    if (!pool || !isDirty.value) return "";
    try {
      buildDepartmentSchedulingPatches(pool, draft.value, savedCapabilities(pool));
    } catch (error) {
      return extractErrorMessages(error).join("; ");
    }
    const fields = getGpuSchedulingFields(savedCapabilities(pool));
    for (const edit of Object.values(draft.value.departments)) {
      if (!options.canEdit(edit.id)) return `You do not have permission to update one of the edited ${entityName}s.`;
      const original = options.rows.value.find((row) => row.orgUnitId === edit.id)?.resources.gpu;
      const quota = edit.quota ?? original?.deserved;
      const limit = edit.limit === undefined ? original?.limit : edit.limit;
      if (fields.guaranteedGpus && fields.maxGpuAllocation && isDepartmentLimitBelowQuota(limit, quota))
        return ESchedulingValidationMessage.LimitBelowQuota;
    }
    return options.validateDraft?.(draft.value) ?? "";
  });

  const message = computed(() => saveError.value || (isDirty.value ? validationError.value : ""));
  watch(draft, () => (saveError.value = ""), { deep: true });
  // The inline message sits under the table, often far below the fold, so a failed save also notifies.
  useNodePoolErrorNotification(() => saveError.value);

  function rowName(id?: string): string {
    return options.rows.value.find((row) => row.orgUnitId === id)?.orgUnitName ?? id ?? `Unknown ${entityName}`;
  }

  // The card's Save and the unsaved-changes dialog can both ask to save; they share one request.
  let pendingSave: Promise<void> | undefined;
  function save(): Promise<void> {
    if (!pendingSave) {
      saving.value = true;
      pendingSave = runSave().finally(() => {
        saving.value = false;
        pendingSave = undefined;
      });
    }
    return pendingSave;
  }

  async function runSave(): Promise<void> {
    const savedRows = await saveRows();
    if (options.order?.isOrderDirty && options.order.saveOrder) {
      try {
        await options.order.saveOrder();
      } catch (error) {
        if (savedRows) $q.notify(alertUtil.getSuccess("GPU allocation saved", { group: false }));
        throw error;
      }
    } else if (savedRows) {
      $q.notify(alertUtil.getSuccess(savedRows, { group: false }));
    }
  }

  // Rejects with the reason when anything stays unsaved. Saved rows leave the draft batch by batch, so failed
  // rows and rows a failed request never sent stay for a retry.
  async function saveRows(): Promise<string | undefined> {
    const pool = options.pool.value;
    if (!pool || !isDirty.value) return;
    if (validationError.value) {
      const reason = validationError.value;
      // Clearing first lets a repeated reason notify again after the user dismissed it.
      saveError.value = "";
      await nextTick();
      saveError.value = reason;
      throw new Error(reason);
    }
    saveError.value = "";
    const failed: FailedNodePoolResourcesPatchRequest[] = [];
    let anySaved = false;
    try {
      await options.validateBeforeSave?.(draft.value);
      const latestRows = await options.loadLatestRows?.(Object.keys(draft.value.departments));
      const patchRequests = buildPatches(pool, latestRows);
      if (options.entity === EOrgUnitSchedulingEntity.Project) patchRequests.sort(byQuotaChange);
      try {
        for (let start = 0; start < patchRequests.length; start += NODE_POOL_RESOURCES_PATCH_BATCH_SIZE) {
          const batch = patchRequests.slice(start, start + NODE_POOL_RESOURCES_PATCH_BATCH_SIZE);
          const result = await options.batchPatch({ patchRequests: batch });
          const failedIds = new Set((result.failed ?? []).map((failure) => failure.payload?.orgUnitId));
          for (const row of batch) if (!failedIds.has(row.orgUnitId)) delete draft.value.departments[row.orgUnitId];
          failed.push(...(result.failed ?? []));
          if (!batch.some((row) => !failedIds.has(row.orgUnitId))) break;
          // The refresh can outlive the step that started the save, so the parent hears of it before awaiting.
          if (!anySaved) options.onSaved();
          anySaved = true;
        }
      } finally {
        await options.refresh();
      }
      if (failed.length) throw new Error(failedRowsMessage(failed));
      if (anySaved) {
        const label = options.entity === EOrgUnitSchedulingEntity.Project ? "Project" : "Department";
        const subject = patchRequests.length === 1 ? `${label} ${rowName(patchRequests[0].orgUnitId)}` : `${label}s`;
        return `${subject} saved`;
      }
    } catch (error) {
      saveError.value = extractErrorMessages(error, "Could not save GPU allocation.").join("; ");
      throw error;
    }
  }

  // The server checks each request's end state against the department's quota, so a batch that raises one project
  // before a later batch lowers another is rejected even when the final allocation fits.
  function byQuotaChange(a: NodePoolResourcesPatchRequest, b: NodePoolResourcesPatchRequest): number {
    return quotaChange(a) - quotaChange(b);
  }
  function quotaChange(request: NodePoolResourcesPatchRequest): number {
    const next = request.resources?.gpu?.deserved;
    if (next == null) return 0;
    if (next === -1) return Infinity;
    const saved = options.rows.value.find((row) => row.orgUnitId === request.orgUnitId)?.resources.gpu?.deserved;
    if (saved == null) return 0;
    return saved === -1 ? -Infinity : next - saved;
  }

  // A rejection that covers a whole department comes back once per row with the same message; show it once.
  function failedRowsMessage(failed: FailedNodePoolResourcesPatchRequest[]): string {
    const messages = new Set(failed.map((failure) => failure.message || "unknown error"));
    if (failed.length > 1 && messages.size === 1) return `Some ${entityName}s weren't saved: ${[...messages][0]}`;
    return `Some ${entityName}s weren't saved: ${failed
      .map((failure) => `${rowName(failure.payload?.orgUnitId)}: ${failure.message || "unknown error"}`)
      .join("; ")}`;
  }

  async function saveFromCard(): Promise<void> {
    try {
      await save();
    } catch {
      // The step or the form already says why the save failed.
    }
  }

  function discard(): void {
    draft.value = createSchedulingDraft(options.savedDraft.value);
    saveError.value = "";
  }

  return { draft, saving, isDirty, applyEdit, validationError, message, save, saveFromCard, discard };
}
