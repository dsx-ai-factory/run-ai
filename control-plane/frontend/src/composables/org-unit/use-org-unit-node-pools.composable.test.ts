/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { effectScope, nextTick, ref } from "vue";
import { assert, describe, expect, it, onTestFinished, vi } from "vitest";
import { ESaveOrgUnitAction, EStepNames } from "@/models/org-unit-forms.model";
import { useOrgUnitNodePools } from "./use-org-unit-node-pools.composable";

function setup() {
  const orgUnit = ref({ defaultNodePools: ["gpu"] });
  const step = ref(EStepNames.GpuQuota);
  const pools = ref(
    ["gpu", "new", "default"].map((name) => ({
      name,
      id: name + "-id",
      clusterId: "cluster",
      schedulingCapabilities: {
        quota: true,
        adjustableWeights: true,
        ranks: true,
        limits: true,
        cpuQuota: name === "new",
      },
    })),
  );
  const syncSavedResources = vi.fn().mockResolvedValue(undefined);
  const onSave = vi.fn();
  const scope = effectScope();
  onTestFinished(() => scope.stop());
  const state = scope.run(() =>
    useOrgUnitNodePools({
      orgUnit,
      nodePools: () => pools.value,
      stepName: () => step.value,
      syncSavedResources,
      onSave,
    }),
  );
  assert.isDefined(state);
  return { ...state, orgUnit, pools, step, syncSavedResources, onSave };
}

describe("useOrgUnitNodePools", () => {
  it("appends new pools in display order without persisting them on a drag back to the start", () => {
    const { orderedNodePools, handleNodePoolsReorder, isNodePoolOrderDirty, orgUnit } = setup();
    expect(orderedNodePools.value).toEqual(["gpu", "default", "new"]);
    handleNodePoolsReorder(["default", "new", "gpu"]);
    expect(isNodePoolOrderDirty.value).toBe(true);
    handleNodePoolsReorder(["gpu", "default", "new"]);
    expect(isNodePoolOrderDirty.value).toBe(false);
    expect(orgUnit.value.defaultNodePools).toEqual(["gpu"]);
  });

  it("keeps the priority list but selects only CPU quota pools on the CPU step", async () => {
    const { step, pools, selectedNodePoolId, disabledNodePools, orderedNodePools } = setup();
    expect(selectedNodePoolId.value).toBe("gpu-id");
    step.value = EStepNames.CPUQuota;
    await nextTick();
    expect(orderedNodePools.value).toEqual(["gpu", "default", "new"]);
    expect(disabledNodePools.value).toEqual(["gpu", "default"]);
    expect(selectedNodePoolId.value).toBe("new-id");
    pools.value = pools.value.filter(({ name }) => name !== "new");
    await nextTick();
    expect(selectedNodePoolId.value).toBe("");
  });

  it("only commits a reordered list after a successful save", async () => {
    const { handleNodePoolsReorder, saveNodePoolOrder, isNodePoolOrderDirty, onSave, syncSavedResources } = setup();
    handleNodePoolsReorder(["new", "gpu", "default"]);
    onSave.mockImplementationOnce(({ onError }) => onError()).mockImplementationOnce(({ onComplete }) => onComplete());
    await expect(saveNodePoolOrder()).rejects.toThrow("The node pool order wasn't saved");
    expect(isNodePoolOrderDirty.value).toBe(true);
    expect(syncSavedResources).toHaveBeenCalledWith({ latest: true });
    expect(onSave).toHaveBeenCalledWith(expect.objectContaining({ action: ESaveOrgUnitAction.Save }));
    await saveNodePoolOrder();
    expect(isNodePoolOrderDirty.value).toBe(false);
  });

  it("discards edits against the replacement unit's saved order", () => {
    const { orgUnit, resetNodePoolOrder, handleNodePoolsReorder, discardNodePoolOrder } = setup();
    orgUnit.value = { defaultNodePools: ["new"] };
    resetNodePoolOrder();
    handleNodePoolsReorder(["default", "new", "gpu"]);
    discardNodePoolOrder();
    expect(orgUnit.value.defaultNodePools).toEqual(["new"]);
  });
});
