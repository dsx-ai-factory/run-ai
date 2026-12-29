/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { Notify, Quasar } from "quasar";
import { computed, defineComponent, h, ref } from "vue";
import {
  useOrgUnitSchedulingEdits,
  type IOrgUnitSchedulingEditsOptions,
} from "@/composables/org-unit/use-org-unit-scheduling-edits.composable";
import { EOrgUnitSchedulingEntity, NODE_POOL_RESOURCES_PATCH_BATCH_SIZE } from "@/models/node-pool-scheduling.model";
import { savedSchedulingDraft } from "@/utils/node-pool-scheduling.util/saved-scheduling-draft.util";
import type { SchedulingRow } from "@/composables/node-pool/use-node-pool-scheduling-data.composable";
import type { Nodepool } from "@/swagger-models/cluster-service-client";
import type { BatchPatchNodePoolResourcesRequest } from "@/swagger-models/org-unit-service-client";

const pool = {
  id: "pool-1",
  name: "default",
  clusterId: "cluster-1",
  schedulingCapabilities: { quota: true, ranks: true, adjustableWeights: false, limits: true, cpuQuota: false },
} as Nodepool;

const row = (orgUnitId: string): SchedulingRow =>
  ({
    orgUnitId,
    orgUnitName: `Name ${orgUnitId}`,
    nodePoolId: pool.id,
    rank: "MEDIUM_LOW",
    resources: { gpu: { deserved: 1, overQuotaWeight: 2, limit: -1 } },
  }) as unknown as SchedulingRow;

type TEdits = ReturnType<typeof useOrgUnitSchedulingEdits>;

let wrapper: VueWrapper | undefined;

function setup(overrides: Partial<IOrgUnitSchedulingEditsOptions> = {}, rows = [row("a"), row("b")]) {
  let edits!: TEdits;
  const options: IOrgUnitSchedulingEditsOptions = {
    entity: EOrgUnitSchedulingEntity.Department,
    pool: ref(pool),
    savedDraft: computed(() => savedSchedulingDraft(pool.schedulingCapabilities, pool.schedulingConfiguration)),
    rows: ref(rows),
    readOnly: () => false,
    canEdit: () => true,
    refresh: vi.fn().mockResolvedValue(undefined),
    batchPatch: vi.fn().mockResolvedValue({ failed: [] }),
    onSaved: vi.fn(),
    ...overrides,
  };
  wrapper = mount(
    defineComponent({
      setup() {
        edits = useOrgUnitSchedulingEdits(options);
        return () => h("div");
      },
    }),
    { global: { plugins: [[Quasar, { plugins: { Notify } }]] } },
  );
  return { edits, options };
}

function notifications(): string[] {
  return Array.from(document.querySelectorAll(".q-notification__message"), (element) => element.textContent ?? "");
}

describe("useOrgUnitSchedulingEdits", () => {
  beforeEach(() => document.querySelectorAll(".q-notification").forEach((element) => element.remove()));
  afterEach(() => {
    wrapper?.unmount();
    wrapper = undefined;
  });

  it("sends at most one batch size of rows per request and clears the saved rows", async () => {
    const rows = Array.from({ length: NODE_POOL_RESOURCES_PATCH_BATCH_SIZE * 2 + 5 }, (_, i) => row(String(i)));
    const { edits, options } = setup({}, rows);
    for (const saved of rows) edits.applyEdit({ id: saved.orgUnitId, quota: 3 });

    await edits.save();

    const requests = vi.mocked(options.batchPatch).mock.calls.map(([request]) => request.patchRequests?.length);
    expect(requests).toEqual([NODE_POOL_RESOURCES_PATCH_BATCH_SIZE, NODE_POOL_RESOURCES_PATCH_BATCH_SIZE, 5]);
    expect(edits.isDirty.value).toBe(false);
    expect(options.refresh).toHaveBeenCalledOnce();
    expect(options.onSaved).toHaveBeenCalledOnce();
  });

  it.each([false, true])("shares one save through the order update (edited rows: %s)", async (edited) => {
    let finish!: () => void;
    const saveOrder = vi.fn(() => new Promise<void>((resolve) => (finish = resolve)));
    const { edits, options } = setup({ order: { isOrderDirty: true, saveOrder } });
    if (edited) edits.applyEdit({ id: "a", quota: 3 });
    const first = edits.saveFromCard();
    await flushPromises();
    expect(edits.saving.value).toBe(true);
    const second = edits.saveFromCard();
    await flushPromises();
    expect(saveOrder).toHaveBeenCalledOnce();
    finish();
    await Promise.all([first, second]);
    expect(edits.saving.value).toBe(false);
    expect(options.batchPatch).toHaveBeenCalledTimes(edited ? 1 : 0);
  });

  it("retries only the order and confirms the already saved GPU allocation", async () => {
    const saveOrder = vi.fn().mockRejectedValueOnce(new Error("Order failed")).mockResolvedValue(undefined);
    const { edits, options } = setup({
      order: { isOrderDirty: true, saveOrder },
      validateDraft: (draft) => (Object.keys(draft.departments).length ? "" : "Invalid rows"),
    });
    edits.applyEdit({ id: "a", quota: 3 });
    await edits.saveFromCard();
    await flushPromises();
    expect(notifications()).toEqual(["GPU allocation saved"]);
    expect(edits.validationError.value).toBe("");
    expect(edits.saving.value).toBe(false);
    await edits.saveFromCard();
    expect(saveOrder).toHaveBeenCalledTimes(2);
    expect(options.batchPatch).toHaveBeenCalledOnce();
  });

  it.each([
    [EOrgUnitSchedulingEntity.Project, false, "Project Name a saved"],
    [EOrgUnitSchedulingEntity.Project, true, "Projects saved"],
    [EOrgUnitSchedulingEntity.Department, true, "Departments saved"],
  ] as const)("confirms %s rows (multiple: %s)", async (entity, multiple, expected) => {
    const { edits } = setup({ entity });
    edits.applyEdit({ id: "a", quota: 3 });
    if (multiple) edits.applyEdit({ id: "b", quota: 4 });
    await edits.saveFromCard();
    await flushPromises();
    expect(notifications()).toEqual([expected]);
  });

  it("leaves confirmation to the form when saving the node pool order too", async () => {
    const saveOrder = vi.fn();
    const { edits } = setup({ order: { isOrderDirty: true, saveOrder } });
    edits.applyEdit({ id: "a", quota: 3 });
    await edits.saveFromCard();
    expect(saveOrder).toHaveBeenCalledOnce();
    await flushPromises();
    expect(notifications()).toEqual([]);
  });

  it("reports the save before the refresh settles", async () => {
    let finishRefresh!: () => void;
    const refresh = vi.fn(() => new Promise<void>((resolve) => (finishRefresh = resolve)));
    const { edits, options } = setup({ refresh });
    edits.applyEdit({ id: "a", quota: 3 });

    const saving = edits.save();
    await flushPromises();

    expect(refresh).toHaveBeenCalledOnce();
    expect(options.onSaved).toHaveBeenCalledOnce();
    finishRefresh();
    await saving;
    expect(options.onSaved).toHaveBeenCalledOnce();
  });

  it("keeps only the rejected rows in the draft and notifies why", async () => {
    const batchPatch = vi
      .fn()
      .mockResolvedValue({ failed: [{ payload: { orgUnitId: "b" }, message: "quota too low" }] });
    const { edits, options } = setup({ batchPatch });
    edits.applyEdit({ id: "a", quota: 3 });
    edits.applyEdit({ id: "b", quota: 4 });

    await expect(edits.save()).rejects.toThrow("Some departments weren't saved: Name b: quota too low");
    await flushPromises();

    expect(Object.keys(edits.draft.value.departments)).toEqual(["b"]);
    expect(options.onSaved).toHaveBeenCalledOnce();
    expect(edits.message.value).toBe("Some departments weren't saved: Name b: quota too low");
    expect(notifications()).toEqual(["Some departments weren't saved: Name b: quota too low"]);
  });

  it("stops after a fully rejected batch and keeps the unsent rows for a retry", async () => {
    const rows = Array.from({ length: NODE_POOL_RESOURCES_PATCH_BATCH_SIZE + 1 }, (_, i) => row(String(i)));
    const batchPatch = vi.fn(async (request: BatchPatchNodePoolResourcesRequest) => ({
      failed: (request.patchRequests ?? []).map((payload) => ({ payload, message: "denied" })),
    }));
    const { edits, options } = setup({ batchPatch }, rows);
    for (const saved of rows) edits.applyEdit({ id: saved.orgUnitId, quota: 3 });

    await expect(edits.save()).rejects.toThrow("Some departments weren't saved: denied");
    await flushPromises();

    expect(batchPatch).toHaveBeenCalledOnce();
    expect(Object.keys(edits.draft.value.departments)).toHaveLength(rows.length);
    expect(options.onSaved).not.toHaveBeenCalled();
    expect(notifications()).toEqual(["Some departments weren't saved: denied"]);
  });

  it("shares one request between overlapping saves", async () => {
    let finish!: (value: { failed: [] }) => void;
    const batchPatch = vi.fn(() => new Promise<{ failed: [] }>((resolve) => (finish = resolve)));
    const { edits } = setup({ batchPatch });
    edits.applyEdit({ id: "a", quota: 3 });

    const first = edits.save();
    const second = edits.save();
    expect(second).toBe(first);
    await flushPromises();
    finish({ failed: [] });
    await Promise.all([first, second]);
    await flushPromises();
    expect(notifications()).toEqual(["Department Name a saved"]);

    expect(batchPatch).toHaveBeenCalledOnce();
    expect(edits.isDirty.value).toBe(false);
  });

  it("notifies when the request fails and again on a retry that fails the same way", async () => {
    const batchPatch = vi.fn().mockRejectedValue(new Error("Service unavailable"));
    const { edits } = setup({ batchPatch });
    edits.applyEdit({ id: "a", quota: 3 });

    await expect(edits.save()).rejects.toThrow("Service unavailable");
    await flushPromises();
    expect(notifications()).toEqual(["Service unavailable"]);
    (document.querySelector(".q-notification button") as HTMLButtonElement).click();
    await vi.waitFor(() => expect(document.querySelector(".q-notification")).toBeNull());

    await expect(edits.save()).rejects.toThrow("Service unavailable");
    await flushPromises();
    expect(notifications()).toEqual(["Service unavailable"]);
    expect(edits.draft.value.departments.a?.quota).toBe(3);
  });

  it("notifies why a save is blocked without sending anything", async () => {
    const { edits, options } = setup({ canEdit: (id) => id !== "b" });
    edits.applyEdit({ id: "b", quota: 3 });

    await expect(edits.save()).rejects.toThrow("You do not have permission to update one of the edited departments.");
    await flushPromises();

    expect(options.batchPatch).not.toHaveBeenCalled();
    expect(notifications()).toEqual(["You do not have permission to update one of the edited departments."]);
  });

  it("dismisses the notification once the draft changes", async () => {
    const { edits } = setup({ batchPatch: vi.fn().mockRejectedValue(new Error("Service unavailable")) });
    edits.applyEdit({ id: "a", quota: 3 });
    await expect(edits.save()).rejects.toThrow();
    await flushPromises();
    expect(notifications()).toHaveLength(1);

    edits.applyEdit({ id: "a", quota: 2 });
    await vi.waitFor(() => expect(document.querySelector(".q-notification")).toBeNull());
    expect(edits.message.value).toBe("");
  });

  it("sends a project's saved GPU fields with the edited one", async () => {
    const { edits, options } = setup({ entity: EOrgUnitSchedulingEntity.Project });
    edits.applyEdit({ id: "a", quota: 3 });

    await edits.save();

    expect(options.batchPatch).toHaveBeenCalledWith({
      patchRequests: [{ orgUnitId: "a", nodePoolId: pool.id, resources: { gpu: { deserved: 3, limit: -1 } } }],
    });
  });

  describe("a project whose CPU quota changed after the rows loaded", () => {
    const cpuPool = { ...pool, schedulingCapabilities: { ...pool.schedulingCapabilities, cpuQuota: true } } as Nodepool;
    const rowWithCpu = (cores: number, memory: number): SchedulingRow =>
      ({
        ...row("a"),
        resources: {
          gpu: { deserved: 0, overQuotaWeight: 2, limit: -1 },
          cpu: { deserved: cores, limit: -1 },
          memory: { deserved: memory, limit: -1, units: "MB" },
        },
      }) as unknown as SchedulingRow;
    const sentResources = (options: IOrgUnitSchedulingEditsOptions) =>
      vi.mocked(options.batchPatch).mock.calls[0][0].patchRequests?.[0].resources;

    it("sends the CPU and memory quotas as saved now with a GPU edit", async () => {
      const loadLatestRows = vi.fn().mockResolvedValue([rowWithCpu(6000, 12288)]);
      const { edits, options } = setup(
        { entity: EOrgUnitSchedulingEntity.Project, pool: ref(cpuPool), loadLatestRows },
        [rowWithCpu(4000, 8192)],
      );
      edits.applyEdit({ id: "a", limit: 0 });

      await edits.save();

      expect(loadLatestRows).toHaveBeenCalledWith(["a"]);
      expect(sentResources(options)?.cpu?.deserved).toBe(6000);
      expect(sentResources(options)?.memory?.deserved).toBe(12288);
    });

    it("sends nothing when the latest rows can't be read", async () => {
      const loadLatestRows = vi.fn().mockRejectedValue(new Error("unavailable"));
      const { edits, options } = setup(
        { entity: EOrgUnitSchedulingEntity.Project, pool: ref(cpuPool), loadLatestRows },
        [rowWithCpu(4000, 8192)],
      );
      edits.applyEdit({ id: "a", limit: 0 });

      await expect(edits.save()).rejects.toThrow("unavailable");

      expect(options.batchPatch).not.toHaveBeenCalled();
      expect(edits.isDirty.value).toBe(true);
    });
  });

  it("sends only the edited fields of a department", async () => {
    const { edits, options } = setup();
    edits.applyEdit({ id: "a", quota: 3 });

    await edits.save();

    expect(options.batchPatch).toHaveBeenCalledWith({
      patchRequests: [{ orgUnitId: "a", nodePoolId: pool.id, resources: { gpu: { deserved: 3 } } }],
    });
  });
});
