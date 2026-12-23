/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { computed, ref, type Ref } from "vue";
import { useQuasar } from "quasar";
import { EOrgUnitSchedulingEntity } from "@/models/node-pool-scheduling.model";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import type { Project, Resources, ResourcesNullable } from "@/swagger-models/org-unit-service-client";
import { alertUtil } from "@/utils/alert.util/alert.util";

// Allocation steps save independently. A later whole-form update sends every pool and could undo those saves.
export function useOrgUnitResourcesSync(
  entity: EOrgUnitSchedulingEntity,
  orgUnit: Ref<{ id?: string; resources: ResourcesNullable[] }>,
) {
  const $q = useQuasar();
  const resourcesSavedVersion = ref(0);
  const resourcesSyncedVersion = ref(0);
  // The CPU step derives CPU and memory limits from the last saved GPU maximum.
  const savedResourcesStale = computed(() => resourcesSyncedVersion.value < resourcesSavedVersion.value);
  const savedResourcesLoadFailed = ref(false);

  function applySavedResources(saved: { resources: Resources[] }, id: string, version: number) {
    if (version < resourcesSyncedVersion.value || orgUnit.value.id !== id) return;
    const savedByPool = new Map(saved.resources.map((resource) => [resource.nodePool?.id, resource]));
    const merge = (resource: ResourcesNullable) => {
      const savedResource = savedByPool.get(resource.nodePool?.id);
      return savedResource
        ? {
            ...resource,
            gpu: savedResource.gpu,
            rank: savedResource.rank,
            cpu: savedResource.cpu,
            memory: savedResource.memory,
          }
        : resource;
    };
    const { resources } = orgUnit.value;
    orgUnit.value.resources = entity === EOrgUnitSchedulingEntity.Project ? resources.map(merge) : resources?.map(merge);
    resourcesSyncedVersion.value = version;
    savedResourcesLoadFailed.value = false;
  }

  // Only the project form watches the saved version while also refreshing on CPU save.
  let pendingProject: { id: string; version: number; request: Promise<Project> } | null = null;

  function loadProject(id: string, version: number) {
    if (pendingProject?.id !== id || pendingProject.version !== version) {
      pendingProject = { id, version, request: orgUnitService.getProject(id) };
    }
    return pendingProject.request;
  }

  async function syncSavedResources({ notifyFailure = true, latest = false } = {}) {
    // A different tab may have edited a pool even when this form has no pending changes.
    if (latest) await orgUnitService.nodePoolResourcesWritesSettled();
    const version = resourcesSavedVersion.value;
    const id = orgUnit.value.id;
    if (!id || (!latest && resourcesSyncedVersion.value >= version)) return;

    const request =
      entity === EOrgUnitSchedulingEntity.Project ? loadProject(id, version) : orgUnitService.getDepartment(id);
    try {
      applySavedResources(await request, id, version);
    } catch (error) {
      savedResourcesLoadFailed.value = true;
      if (notifyFailure)
        $q.notify(alertUtil.getError(`The ${entity} wasn't saved: its saved node pool allocation couldn't be loaded`));
      throw error;
    } finally {
      if (pendingProject?.request === request) pendingProject = null;
    }
  }

  async function handleCpuAllocationSaved() {
    resourcesSavedVersion.value++;
    await syncSavedResources({ notifyFailure: false }).catch(() => undefined);
  }

  return {
    resourcesSavedVersion,
    savedResourcesStale,
    savedResourcesLoadFailed,
    applySavedResources,
    syncSavedResources,
    handleCpuAllocationSaved,
  };
}
