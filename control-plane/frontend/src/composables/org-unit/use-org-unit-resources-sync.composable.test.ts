/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { Quasar } from "quasar";
import { ref } from "vue";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useOrgUnitResourcesSync } from "./use-org-unit-resources-sync.composable";
import { EOrgUnitSchedulingEntity } from "@/models/node-pool-scheduling.model";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import {
  mockDepartment,
  mockProject,
} from "@/components/org-unit/v2/project/project-edit-form-v3/project-edit-form.mock";

const allocation = (id: string, deserved: number) => ({ nodePool: { id }, gpu: { deserved } });
let wrapper: VueWrapper;

function setup(entity: EOrgUnitSchedulingEntity) {
  const orgUnit = ref({ id: "unit", resources: [allocation("first", 1), allocation("second", 2)] });
  let sync!: ReturnType<typeof useOrgUnitResourcesSync>;
  wrapper = mount(
    {
      setup() {
        sync = useOrgUnitResourcesSync(entity, orgUnit);
        return () => null;
      },
    },
    { global: { plugins: [Quasar] } },
  );
  return { orgUnit, ...sync };
}

describe("useOrgUnitResourcesSync", () => {
  afterEach(() => {
    wrapper.unmount();
    vi.restoreAllMocks();
  });

  it("updates only matching allocations and ignores older responses and other units", () => {
    const { orgUnit, applySavedResources } = setup(EOrgUnitSchedulingEntity.Department);
    const saved = { ...allocation("second", 5), rank: "HIGH", cpu: { deserved: 2 }, memory: { deserved: 4 } };
    applySavedResources({ resources: [saved, allocation("third", 3)] }, "unit", 2);
    applySavedResources({ resources: [allocation("second", 1)] }, "unit", 1);
    applySavedResources({ resources: [allocation("second", 0)] }, "other", 3);
    expect(orgUnit.value.resources).toEqual([allocation("first", 1), saved]);
  });

  it("shares the CPU save and watcher request, then waits for pending writes before reloading the project", async () => {
    const { handleCpuAllocationSaved, syncSavedResources, savedResourcesStale } = setup(
      EOrgUnitSchedulingEntity.Project,
    );
    const load = vi.spyOn(orgUnitService, "getProject").mockResolvedValue(mockProject);
    await Promise.all([handleCpuAllocationSaved(), syncSavedResources()]);
    expect(load).toHaveBeenCalledTimes(1);
    expect(savedResourcesStale.value).toBe(false);

    let finishWrite!: () => void;
    const pendingWrite = new Promise<void>((resolve) => {
      finishWrite = resolve;
    });
    const writes = vi.spyOn(orgUnitService, "nodePoolResourcesWritesSettled").mockReturnValue(pendingWrite);
    const refresh = syncSavedResources({ latest: true });
    await flushPromises();
    expect(writes).toHaveBeenCalledOnce();
    expect(load).toHaveBeenCalledTimes(1);

    finishWrite();
    await refresh;
    expect(load).toHaveBeenCalledTimes(2);
  });

  it("keeps a failed CPU refresh stale and retries on the next department sync", async () => {
    const { handleCpuAllocationSaved, syncSavedResources, savedResourcesStale, savedResourcesLoadFailed } = setup(
      EOrgUnitSchedulingEntity.Department,
    );
    const load = vi
      .spyOn(orgUnitService, "getDepartment")
      .mockRejectedValueOnce(new Error("offline"))
      .mockResolvedValueOnce(mockDepartment);
    await handleCpuAllocationSaved();
    expect(savedResourcesStale.value).toBe(true);
    expect(savedResourcesLoadFailed.value).toBe(true);
    await syncSavedResources();
    expect(load).toHaveBeenCalledTimes(2);
    expect(savedResourcesStale.value).toBe(false);
    expect(savedResourcesLoadFailed.value).toBe(false);
  });
});
