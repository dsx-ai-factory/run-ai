/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { ESchedulingMode, getGpuSchedulingFields, isSupportedSchedulingMode } from "@/models/scheduling-mode.model";
import type {
  Nodepool,
  NodepoolUpdateFields,
  SchedulingCapabilitiesNullable,
} from "@/swagger-models/cluster-service-client/index";
import type {
  NodePoolResourcesPatchRequest,
  ProjectNodePoolResources,
  Resources,
} from "@/swagger-models/org-unit-service-client/index";
import { ENTITY_PRIORITY_SELECT_OPTIONS } from "@/models/org-unit.model";
import { orgUnitUtil } from "@/utils/org-unit.util";
import {
  toSchedulingCapabilities,
  validateDepartmentValues,
  type SchedulingDraft,
} from "@/models/node-pool-scheduling.model";
import {
  schedulingDurationSeconds,
  serializeSchedulingDuration,
} from "@/utils/node-pool-scheduling.util/scheduling-duration.util";

export function buildSchedulingSave(pool: Nodepool, draft: SchedulingDraft) {
  if (!isSupportedSchedulingMode(draft.mode)) throw new Error("Select a supported scheduling mode.");
  if (pool.schedulingCapabilities?.quota && draft.mode !== ESchedulingMode.Guaranteed)
    throw new Error("A saved Guaranteed quota pool cannot downgrade.");
  const capabilities = toSchedulingCapabilities(draft);
  const minimum = serializeSchedulingDuration(draft.minimumRuntime);
  const window = draft.timeFairshare ? serializeSchedulingDuration(draft.historicalWindow, false) : undefined;
  const savedWindow = pool.schedulingConfiguration?.timeBasedFairShare?.windowDuration;
  if (
    draft.timeFairshare &&
    draft.historicalWeight != null &&
    (!Number.isFinite(draft.historicalWeight) || draft.historicalWeight < 0)
  )
    throw new Error("Historical usage weight must be 0 or greater.");
  const poolUpdate: NodepoolUpdateFields = {
    schedulingCapabilities: capabilities,
    schedulingConfiguration: {
      ...(minimum !== undefined &&
      schedulingDurationSeconds(minimum) !==
        schedulingDurationSeconds(pool.schedulingConfiguration?.minGuaranteedRuntime)
        ? { minGuaranteedRuntime: minimum }
        : {}),
      ...(draft.timeFairshare !== undefined
        ? {
            timeBasedFairShare: {
              ...(draft.timeFairshare ? pool.schedulingConfiguration?.timeBasedFairShare : {}),
              enabled: draft.timeFairshare,
              ...(window !== undefined &&
              (savedWindow == null || schedulingDurationSeconds(window) !== schedulingDurationSeconds(savedWindow))
                ? { windowDuration: window }
                : {}),
              ...(draft.timeFairshare && draft.historicalWeight != null
                ? { historicalUsageWeight: draft.historicalWeight }
                : {}),
            },
          }
        : {}),
    },
  };
  return { pool: poolUpdate, departments: buildDepartmentSchedulingPatches(pool, draft) };
}

// Department rows only, so callers without permission to update the pool can still save them. The node pool form
// sends the capabilities its draft saves with the rows; org-unit editors pass the pool's saved ones, since the server
// rejects a field whose capability is off. The server replaces a project's whole gpu, cpu and memory blocks with the
// ones in its patch, where a department's are patched field by field, so project editors pass their saved rows to
// complete the blocks.
export function buildDepartmentSchedulingPatches(
  pool: Nodepool,
  draft: SchedulingDraft,
  capabilities: SchedulingCapabilitiesNullable = toSchedulingCapabilities(draft),
  savedProjectRows?: TSavedProjectRow[],
): NodePoolResourcesPatchRequest[] {
  // The same fields the table edits: a saved pool can leave a capability unset, which still shows its column.
  const fields = getGpuSchedulingFields(capabilities);
  const departments: NodePoolResourcesPatchRequest[] = [];
  for (const edit of Object.values(draft.departments)) {
    const gpu: TGpuPatch = {};
    const active = {
      id: edit.id,
      ...(fields.weight && !fields.automaticWeight ? { weight: edit.weight } : {}),
      ...(fields.guaranteedGpus ? { quota: edit.quota } : {}),
      ...(fields.maxGpuAllocation ? { limit: edit.limit } : {}),
    };
    // The editor limits manual weights; an inherited quota can be fractional or exceed 20.
    const errors = validateDepartmentValues(edit.weightFromQuota ? { ...active, weight: undefined } : active);
    if (errors.length) throw new Error(errors[0]);
    if (active.weight !== undefined) gpu.overQuotaWeight = active.weight;
    if (active.quota !== undefined) gpu.deserved = active.quota;
    // Use the explicit unlimited sentinel. Null is omitted by the Go patch model.
    if (active.limit !== undefined) gpu.limit = active.limit ?? UNLIMITED;
    const rank = fields.rank ? edit.rank : undefined;
    if (rank !== undefined && !ENTITY_PRIORITY_SELECT_OPTIONS.some((option) => option.value === rank))
      throw new Error("Select a valid rank.");
    if (!Object.keys(gpu).length && rank === undefined) continue;
    const saved = savedProjectRows?.find((row) => row.orgUnitId === edit.id)?.resources;
    if (saved) fillSavedProjectGpu(gpu, saved.gpu, fields, capabilities);
    departments.push({
      orgUnitId: edit.id,
      nodePoolId: pool.id,
      ...(rank !== undefined ? { rank } : {}),
      resources: { gpu, ...(saved ? cpuAndMemoryAlignedToGpu(gpu, saved, fields) : {}) },
    });
  }
  return departments;
}

type TPatchResources = NonNullable<NodePoolResourcesPatchRequest["resources"]>;
type TGpuPatch = NonNullable<TPatchResources["gpu"]>;
type TSavedProjectRow = Pick<ProjectNodePoolResources, "orgUnitId" | "resources">;
type TGpuSchedulingFields = ReturnType<typeof getGpuSchedulingFields>;

const UNLIMITED = -1;

function fillSavedProjectGpu(
  gpu: TGpuPatch,
  saved: TSavedProjectRow["resources"]["gpu"],
  fields: TGpuSchedulingFields,
  capabilities: SchedulingCapabilitiesNullable,
): void {
  if (fields.guaranteedGpus && gpu.deserved === undefined && saved?.deserved != null) gpu.deserved = saved.deserved;
  if (fields.weight && !fields.automaticWeight && gpu.overQuotaWeight === undefined && saved?.overQuotaWeight != null)
    gpu.overQuotaWeight = saved.overQuotaWeight;
  if (gpu.limit !== undefined) return;
  const savedLimit = saved?.limit ?? UNLIMITED;
  // The server rejects a finite limit when the capability is off, and treats a pool that reports none as on.
  if (fields.maxGpuAllocation || (capabilities.limits == null && savedLimit !== UNLIMITED)) gpu.limit = savedLimit;
}

// The limits follow the GPU values being saved, so a GPU change doesn't leave them stale until the next full save.
// Without the quota capability the server accepts no CPU or memory limit, and none can be stored.
function cpuAndMemoryAlignedToGpu(
  gpu: TGpuPatch,
  saved: TSavedProjectRow["resources"],
  fields: TGpuSchedulingFields,
): Pick<TPatchResources, "cpu" | "memory"> {
  if (!fields.cpuQuota || !fields.guaranteedGpus) return {};
  const [aligned] = orgUnitUtil.alignCpuAndMemoryLimitsByGpu([
    {
      gpu: { deserved: gpu.deserved ?? saved.gpu?.deserved ?? 0, limit: gpu.limit },
      cpu: saved.cpu?.deserved != null ? saved.cpu : undefined,
      memory: saved.memory?.deserved != null ? saved.memory : undefined,
    },
  ]);
  const adjustableWeights = fields.weight && !fields.automaticWeight;
  // Unlimited goes out as -1 like the GPU limit: the Go patch model omits null.
  const block = <T extends NonNullable<Resources["cpu"]>>({ overQuotaWeight, ...resource }: T) => ({
    ...resource,
    limit: resource.limit ?? UNLIMITED,
    ...(adjustableWeights && overQuotaWeight != null ? { overQuotaWeight } : {}),
  });
  return {
    ...(aligned?.cpu ? { cpu: block(aligned.cpu) } : {}),
    ...(aligned?.memory ? { memory: block(aligned.memory) } : {}),
  };
}
