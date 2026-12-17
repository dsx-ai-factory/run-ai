/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createTestingPinia } from "@pinia/testing";
import { DepartmentResourceEditor } from "@/components/node-pools/department-resource-editor";
import { Notify, Quasar } from "quasar";
import { computed, defineComponent, h, ref } from "vue";
import GpuAllocationStep from "./gpu-allocation-step.vue";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import type { DepartmentNodePoolResources } from "@/swagger-models/org-unit-service-client";
import type { SchedulingDraft } from "@/models/node-pool-scheduling.model";

const DEPARTMENT_ID = "dep-1";
const POOL = {
  id: "pool-1",
  name: "default",
  clusterId: "cluster-1",
  schedulingCapabilities: { quota: true, ranks: true, adjustableWeights: false, limits: true, cpuQuota: false },
};

const row = (orgUnitId: string, deserved = 0): DepartmentNodePoolResources =>
  ({
    orgUnitId,
    orgUnitName: orgUnitId,
    nodePoolId: POOL.id,
    rank: "MEDIUM_LOW",
    resources: { gpu: { deserved, overQuotaWeight: 2, limit: -1 } },
  }) as unknown as DepartmentNodePoolResources;

const data = vi.hoisted(() => ({
  state: {} as Record<string, unknown>,
}));

vi.mock("@/composables/node-pool/use-node-pool-scheduling-data.composable", () => ({
  useNodePoolSchedulingData: () => data.state,
}));
vi.mock("@/services/control-plane/org-unit.service/org-unit.service", () => ({
  orgUnitService: {
    getDepartmentNodePoolResources: vi.fn(),
    batchPatchDepartmentNodePoolResources: vi.fn(),
  },
}));

const TableStub = defineComponent({
  name: "NodePoolDepartmentTable",
  emits: ["edit", "discard"],
  props: {
    rows: { type: Array, default: () => [] },
    currentDepartmentId: String,
    hideNewDepartment: Boolean,
    ownRowOnly: Boolean,
    readonly: Boolean,
    draft: Object,
    savedCapabilities: Object,
  },
  setup: () => () => h("div", { class: "table-stub" }),
});

let wrapper: VueWrapper;

const setData = (overrides: Record<string, unknown> = {}) => {
  data.state = {
    snapshot: ref(POOL),
    baselineRows: ref([row(DEPARTMENT_ID, 5), row("dep-2", 2)]),
    departmentPages: ref(undefined),
    aggregates: ref({}),
    rankCounts: ref({}),
    resources: ref({ gpus: 16 }),
    permissions: computed(() => ({ view: true, edit: true })),
    totalsComplete: ref(true),
    canEditDepartment: (id: string) => id === DEPARTMENT_ID,
    loadError: ref(""),
    loading: ref(false),
    search: ref(""),
    rank: ref(undefined),
    refresh: vi.fn().mockResolvedValue(undefined),
    loadQuotaContext: vi.fn().mockResolvedValue({ enforceChildQuota: false }),
    ...overrides,
  };
};

const mountStep = async (props: Record<string, unknown> = {}, realTable = false) => {
  wrapper = mount(GpuAllocationStep, {
    props: { departmentId: DEPARTMENT_ID, nodePoolId: POOL.id, nodePoolName: POOL.name, ...props },
    global: {
      plugins: [[Quasar, { plugins: { Notify } }], createTestingPinia({ createSpy: vi.fn })],
      stubs: { NodePoolDepartmentTable: realTable ? false : TableStub, NodePoolSchedulingSettings: true },
      directives: { permission: {}, "click-outside": {} },
    },
  });
  await flushPromises();
};

const table = () => wrapper.findComponent(TableStub);
const step = () => wrapper.vm as unknown as { save: () => Promise<void>; isDirty: boolean; savesInFooter: boolean };

describe("GpuAllocationStep", () => {
  beforeEach(() => {
    setData();
    vi.mocked(orgUnitService.batchPatchDepartmentNodePoolResources)
      .mockReset()
      .mockResolvedValue({ failed: [], totalFailed: 0 } as never);
    vi.mocked(orgUnitService.getDepartmentNodePoolResources)
      .mockReset()
      .mockResolvedValue({ nodePoolResources: [row(DEPARTMENT_ID, 7)] } as never);
  });

  afterEach(() => wrapper?.unmount());

  it.each([
    { source: "kubernetes", phase: "synced" },
    { source: "runai", phase: "pending" },
  ])("locks numeric edits but permits rank changes for $source/$phase", async ({ source, phase }) => {
    setData({
      baselineRows: ref([
        {
          ...row(DEPARTMENT_ID, 5),
          quotaManagement: {
            source,
            requestedSource: source,
            revision: 4,
            canEditQuotas: false,
            syncStatus: { phase },
          },
        },
      ]),
    });
    await mountStep();
    table().vm.$emit("edit", { id: DEPARTMENT_ID, quota: 9 });
    await flushPromises();
    expect(step().isDirty).toBe(false);
    table().vm.$emit("edit", { id: DEPARTMENT_ID, rank: "High" });
    await step().save();
    expect(orgUnitService.batchPatchDepartmentNodePoolResources).toHaveBeenCalledWith(
      { patchRequests: [expect.objectContaining({ rank: "High", quotaManagementRevision: 4 })] },
      { resolveRowFailures: true },
    );
  });

  it.each([
    { source: "kubernetes", phase: "synced" },
    { source: "runai", phase: "pending" },
  ])("disables real table numeric editors, not rank selection, for $source/$phase", async ({ source, phase }) => {
    setData({
      baselineRows: ref([
        {
          ...row(DEPARTMENT_ID, 5),
          quotaManagement: {
            source,
            requestedSource: source,
            revision: 4,
            canEditQuotas: false,
            syncStatus: { phase },
          },
        },
      ]),
    });
    await mountStep({}, true);
    const editors = wrapper.findAllComponents(DepartmentResourceEditor);
    expect(editors.length).toBeGreaterThan(0);
    expect(editors.every((editor) => editor.props("disabled"))).toBe(true);
    expect(editors[0].props("disabledTooltip")).toContain("Kubernetes");
    expect(wrapper.findComponent({ name: "QCheckbox" }).props("disable")).toBe(false);
  });

  it("fences numeric writes with the revision returned after ownership comes back to Run:ai", async () => {
    setData({
      baselineRows: ref([
        {
          ...row(DEPARTMENT_ID, 5),
          quotaManagement: {
            source: "runai",
            requestedSource: "runai",
            revision: 8,
            canEditQuotas: true,
            syncStatus: { phase: "synced" },
          },
        },
      ]),
    });
    await mountStep();
    table().vm.$emit("edit", { id: DEPARTMENT_ID, quota: 9 });
    await step().save();
    expect(orgUnitService.batchPatchDepartmentNodePoolResources).toHaveBeenCalledWith(
      { patchRequests: [expect.objectContaining({ quotaManagementRevision: 8, resources: { gpu: { deserved: 9 } } })] },
      { resolveRowFailures: true },
    );
  });

  it("keeps the draft's original revision if rows refresh while already dirty", async () => {
    const management = {
      source: "runai",
      requestedSource: "runai",
      revision: 8,
      canEditQuotas: true,
      syncStatus: { phase: "synced" },
    };
    const rows = ref([{ ...row(DEPARTMENT_ID, 5), quotaManagement: management }]);
    setData({ baselineRows: rows });
    await mountStep();
    const editState = () => (wrapper.vm as unknown as { getEditState: () => string }).getEditState();
    table().vm.$emit("edit", { id: DEPARTMENT_ID, quota: 9 });
    const previous = editState();
    rows.value = [{ ...row(DEPARTMENT_ID, 5), quotaManagement: { ...management, revision: 10 } }];
    table().vm.$emit("edit", { id: DEPARTMENT_ID, quota: 10 });
    expect(editState()).not.toBe(previous);
    await step().save();
    expect(orgUnitService.batchPatchDepartmentNodePoolResources).toHaveBeenCalledWith(
      { patchRequests: [expect.objectContaining({ quotaManagementRevision: 8 })] },
      { resolveRowFailures: true },
    );
  });

  it("pins the department being edited and hides the New department action", async () => {
    await mountStep();

    expect(table().props("currentDepartmentId")).toBe(DEPARTMENT_ID);
    expect(table().props("hideNewDepartment")).toBe(true);
    expect(wrapper.find('[aid="pool-gpu-capacity"]').text()).toContain("16");
  });

  describe("capacity header", () => {
    const poolWith = (schedulingCapabilities: Record<string, boolean>) => ref({ ...POOL, schedulingCapabilities });
    const header = () => wrapper.get('[aid="pool-gpu-capacity"]').text();
    const title = () => wrapper.get('[aid="pool-gpu-capacity-title"]').text();

    it("shows the department's quota over the pool's capacity in a quota pool", async () => {
      await mountStep();

      expect(title()).toBe("Department / Node pool capacity");
      expect(header()).toContain("5/16");
      expect(wrapper.find('[aid="pool-gpu-capacity-help"]').exists()).toBe(false);
    });

    it("shows only the pool's total in a ranked pool without quota", async () => {
      setData({ snapshot: poolWith({ quota: false, ranks: true, adjustableWeights: true }) });
      await mountStep();

      expect(title()).toBe("Total node pool capacity");
      expect(header()).not.toContain("/");
    });

    it("shows the department's approximate share from its weight in a proportional pool", async () => {
      setData({
        snapshot: poolWith({ quota: false, ranks: false, adjustableWeights: true }),
        aggregates: ref({ all: { weightsSum: 8, rawWeightsSum: 8, deservedSum: 7 } }),
      });
      await mountStep();

      expect(title()).toBe("Department / Node pool capacity");
      expect(header()).toContain("~4/16");
      expect(wrapper.find('[aid="pool-gpu-capacity-help"]').exists()).toBe(true);

      table().vm.$emit("edit", { id: DEPARTMENT_ID, weight: 6 });
      await flushPromises();
      expect(header()).toContain("~8/16");
    });

    it("falls back to the pool's total when the user can't read every department's weight", async () => {
      setData({
        snapshot: poolWith({ quota: false, ranks: false, adjustableWeights: true }),
        aggregates: ref({ all: { weightsSum: 2, rawWeightsSum: 2, deservedSum: 5 } }),
        totalsComplete: ref(false),
      });
      await mountStep();

      expect(title()).toBe("Total node pool capacity");
    });
  });

  it("fetches the department's row when it isn't on the loaded pages", async () => {
    setData({ baselineRows: ref([row("dep-2", 2)]) });
    await mountStep();

    expect(table().props("rows")?.[0]).toMatchObject({ orgUnitId: DEPARTMENT_ID });
  });

  it("shows Unlimited when the pool's total is unknown, and drops 'in this node pool' for the only pool", async () => {
    setData({ resources: ref(undefined) });
    await mountStep({ isOnlyNodePool: true });

    expect(wrapper.find('[aid="pool-gpu-capacity"]').text()).toContain("Unlimited");
    expect(wrapper.text()).toContain("Set how GPU capacity is split between departments");
    expect(wrapper.text()).not.toContain("in this node pool");
  });

  it("shows the table with the pool's columns before the pool itself loads", async () => {
    setData({ snapshot: ref(undefined), baselineRows: ref([]), loading: ref(true) });
    await mountStep({ minimalNodePool: POOL });

    expect(table().exists()).toBe(true);
    expect(table().props("draft")).toMatchObject({ mode: "Guaranteed quota", maxAllocation: true });
  });

  it("shows the pool's saved fairshare and minimum runtime in its settings", async () => {
    setData({
      snapshot: ref({
        ...POOL,
        schedulingConfiguration: {
          timeBasedFairShare: { enabled: true, historicalUsageWeight: 3, windowDuration: "7d" },
          minGuaranteedRuntime: "15m",
        },
      }),
    });
    await mountStep();

    expect(table().props("draft")).toMatchObject({
      timeFairshare: true,
      historicalWeight: 3,
      minimumRuntime: { Minutes: 15 },
    });
  });

  it("shows a placeholder, not Unlimited, while the pool's capacity loads", async () => {
    setData({ resources: ref(undefined), loading: ref(true) });
    await mountStep();

    expect(wrapper.find('[aid="pool-gpu-capacity-loading"]').exists()).toBe(true);
    expect(wrapper.find('[aid="pool-gpu-capacity"]').text()).not.toContain("Unlimited");
  });

  it("reports the department's values as they're edited", async () => {
    await mountStep();
    table().vm.$emit("edit", { id: DEPARTMENT_ID, quota: 9, rank: "High" });
    await flushPromises();

    expect(wrapper.emitted("update:department-values")?.at(-1)).toEqual([
      POOL.name,
      { quota: 9, rank: "High", weight: 2, limit: -1 },
    ]);
  });

  it("saves only department rows, then clears the draft", async () => {
    await mountStep();
    table().vm.$emit("edit", { id: DEPARTMENT_ID, quota: 9 });
    await flushPromises();
    expect(step().isDirty).toBe(true);

    await wrapper.get('[aid="save-gpu-allocation"]').trigger("click");
    await flushPromises();

    expect(orgUnitService.batchPatchDepartmentNodePoolResources).toHaveBeenCalledWith(
      {
        patchRequests: [{ orgUnitId: DEPARTMENT_ID, nodePoolId: POOL.id, resources: { gpu: { deserved: 9 } } }],
      },
      { resolveRowFailures: true },
    );
    expect(step().isDirty).toBe(false);
  });

  it("follows the pool's saved capabilities, so a ranked pool without adjustable weights saves no weight", async () => {
    const ranksOnly = { quota: false, ranks: true, adjustableWeights: false, limits: false };
    setData({ snapshot: ref({ ...POOL, schedulingCapabilities: ranksOnly }) });
    await mountStep();
    expect(table().props("savedCapabilities")).toEqual(ranksOnly);

    table().vm.$emit("edit", { id: DEPARTMENT_ID, weight: 5, rank: "High" });
    await flushPromises();
    await wrapper.get('[aid="save-gpu-allocation"]').trigger("click");
    await flushPromises();

    expect(orgUnitService.batchPatchDepartmentNodePoolResources).toHaveBeenCalledWith(
      {
        patchRequests: [{ orgUnitId: DEPARTMENT_ID, nodePoolId: POOL.id, rank: "High", resources: { gpu: {} } }],
      },
      { resolveRowFailures: true },
    );
  });

  it("saves a changed pool order from its Save, even with no table edits", async () => {
    const saveOrder = vi.fn().mockResolvedValue(undefined);
    await mountStep({ isOrderDirty: true, saveOrder });

    const button = wrapper.get('[aid="save-gpu-allocation"]');
    expect(button.attributes("disabled")).toBeUndefined();
    await button.trigger("click");
    await flushPromises();

    expect(saveOrder).toHaveBeenCalledOnce();
    expect(orgUnitService.batchPatchDepartmentNodePoolResources).not.toHaveBeenCalled();
  });

  it("keeps only the failed rows unsaved and shows why", async () => {
    vi.mocked(orgUnitService.batchPatchDepartmentNodePoolResources).mockResolvedValue({
      totalFailed: 1,
      failed: [{ payload: { orgUnitId: DEPARTMENT_ID }, message: "quota too low" }],
    } as never);
    await mountStep();
    table().vm.$emit("edit", { id: DEPARTMENT_ID, quota: 9 });
    await flushPromises();

    await expect(step().save()).rejects.toThrow("quota too low");
    await flushPromises();

    expect(step().isDirty).toBe(true);
    expect(wrapper.get('[role="alert"]').text()).toContain("quota too low");
    expect(document.querySelector(".q-notification__message")?.textContent).toContain("quota too low");
  });

  it("doesn't count the department twice when the list arrives after its own row", async () => {
    const baselineRows = ref([row("dep-2", 2)]);
    setData({ baselineRows });
    await mountStep();

    baselineRows.value = [row(DEPARTMENT_ID, 5), row("dep-2", 2)];
    await flushPromises();

    const ids = (table().props("rows") as DepartmentNodePoolResources[]).map((value) => value.orgUnitId);
    expect(ids).toEqual([DEPARTMENT_ID, "dep-2"]);
  });

  it("fetches the department's own row once while more pages arrive", async () => {
    const baselineRows = ref([row("dep-2", 2)]);
    setData({ baselineRows });
    await mountStep();

    baselineRows.value = [row("dep-2", 2), row("dep-3", 1)];
    await flushPromises();
    baselineRows.value = [row("dep-2", 2), row("dep-3", 1), row("dep-4", 1)];
    await flushPromises();

    expect(orgUnitService.getDepartmentNodePoolResources).toHaveBeenCalledOnce();
  });

  it("keeps a failed row's edit after the reload that follows a partial save", async () => {
    const snapshot = ref({ ...POOL });
    setData({ snapshot, refresh: vi.fn(async () => (snapshot.value = { ...POOL })) });
    vi.mocked(orgUnitService.batchPatchDepartmentNodePoolResources).mockResolvedValue({
      totalFailed: 1,
      failed: [{ payload: { orgUnitId: DEPARTMENT_ID }, message: "quota too low" }],
    } as never);
    await mountStep();
    table().vm.$emit("edit", { id: DEPARTMENT_ID, quota: 9 });
    await flushPromises();

    await expect(step().save()).rejects.toThrow(`${DEPARTMENT_ID}: quota too low`);
    await flushPromises();

    expect((table().props("draft") as SchedulingDraft).departments[DEPARTMENT_ID]).toMatchObject({ quota: 9 });
    expect(step().isDirty).toBe(true);
  });

  it("keeps a failed row's edit when the reload brings changed pool settings", async () => {
    const snapshot = ref<Record<string, unknown>>({ ...POOL });
    const refresh = vi.fn(
      async () => (snapshot.value = { ...POOL, schedulingConfiguration: { minGuaranteedRuntime: "10m" } }),
    );
    setData({ snapshot, refresh });
    vi.mocked(orgUnitService.batchPatchDepartmentNodePoolResources).mockResolvedValue({
      totalFailed: 1,
      failed: [{ payload: { orgUnitId: DEPARTMENT_ID }, message: "quota too low" }],
    } as never);
    await mountStep();
    table().vm.$emit("edit", { id: DEPARTMENT_ID, quota: 9 });
    await flushPromises();

    await expect(step().save()).rejects.toThrow("quota too low");
    await flushPromises();

    const draft = table().props("draft") as SchedulingDraft;
    expect(draft.departments[DEPARTMENT_ID]).toMatchObject({ quota: 9 });
    expect(draft.minimumRuntime).toMatchObject({ Minutes: 10 });
  });

  it("saves a quota edit when the saved pool leaves quota unset", async () => {
    const pool = { ...POOL, schedulingCapabilities: { quota: null, ranks: true, adjustableWeights: false } };
    setData({ snapshot: ref(pool) });
    await mountStep();
    table().vm.$emit("edit", { id: DEPARTMENT_ID, quota: 7 });
    await flushPromises();

    await step().save();

    expect(orgUnitService.batchPatchDepartmentNodePoolResources).toHaveBeenCalledWith(
      {
        patchRequests: [{ orgUnitId: DEPARTMENT_ID, nodePoolId: POOL.id, resources: { gpu: { deserved: 7 } } }],
      },
      { resolveRowFailures: true },
    );
  });

  it("fetches the department's row when the reloaded pages no longer include it", async () => {
    const snapshot = ref({ ...POOL });
    const loading = ref(false);
    const baselineRows = ref([row(DEPARTMENT_ID, 5), row("dep-2", 2)]);
    setData({ snapshot, loading, baselineRows });
    await mountStep();
    expect(orgUnitService.getDepartmentNodePoolResources).not.toHaveBeenCalled();

    loading.value = true;
    snapshot.value = { ...POOL };
    await flushPromises();
    baselineRows.value = [row("dep-2", 2), row("dep-3", 1)];
    loading.value = false;
    await flushPromises();

    expect((table().props("rows") as DepartmentNodePoolResources[])[0]).toMatchObject({ orgUnitId: DEPARTMENT_ID });
  });

  it("shows the department's saved value after a save when the pool object is reused", async () => {
    const loading = ref(false);
    const refresh = vi.fn(async () => {
      loading.value = true;
      await flushPromises();
      loading.value = false;
    });
    setData({ baselineRows: ref([row("dep-2", 2)]), loading, refresh });
    await mountStep();
    expect((table().props("rows") as DepartmentNodePoolResources[])[0].resources.gpu?.deserved).toBe(7);

    table().vm.$emit("edit", { id: DEPARTMENT_ID, quota: 9 });
    vi.mocked(orgUnitService.getDepartmentNodePoolResources).mockResolvedValue({
      nodePoolResources: [row(DEPARTMENT_ID, 9)],
    } as never);
    await step().save();
    await flushPromises();

    expect((table().props("rows") as DepartmentNodePoolResources[])[0].resources.gpu?.deserved).toBe(9);
  });

  it("saves more than 100 rows in batches and keeps the rows of a failed batch for a retry", async () => {
    const many = Array.from({ length: 101 }, (_, i) => row(`dep-${i + 10}`, 1));
    setData({ baselineRows: ref([row(DEPARTMENT_ID, 5), ...many]), canEditDepartment: () => true });
    vi.mocked(orgUnitService.batchPatchDepartmentNodePoolResources)
      .mockResolvedValueOnce({ failed: [], totalFailed: 0 } as never)
      .mockRejectedValueOnce(new Error("network"));
    await mountStep();
    for (const edit of many) table().vm.$emit("edit", { id: edit.orgUnitId, rank: "High" });
    await flushPromises();

    await expect(step().save()).rejects.toThrow("network");
    await flushPromises();

    const calls = vi.mocked(orgUnitService.batchPatchDepartmentNodePoolResources).mock.calls;
    expect(calls.map(([request]) => request.patchRequests.length)).toEqual([100, 1]);
    const left = Object.keys((table().props("draft") as SchedulingDraft).departments);
    expect(left).toEqual([many[100].orgUnitId]);
    expect(step().isDirty).toBe(true);
  });

  it("shares one request between saves that overlap", async () => {
    let finish: (value: unknown) => void = () => undefined;
    vi.mocked(orgUnitService.batchPatchDepartmentNodePoolResources).mockReturnValue(
      new Promise((resolve) => (finish = resolve)) as never,
    );
    await mountStep();
    table().vm.$emit("edit", { id: DEPARTMENT_ID, quota: 9 });
    await flushPromises();

    const first = step().save();
    const second = step().save();
    finish({ failed: [], totalFailed: 0 });
    await Promise.all([first, second]);

    expect(orgUnitService.batchPatchDepartmentNodePoolResources).toHaveBeenCalledOnce();
  });

  it("blocks a save that edits a department the user can't update", async () => {
    await mountStep();
    table().vm.$emit("edit", { id: "dep-2", quota: 4 });
    await flushPromises();

    await expect(step().save()).rejects.toThrow("permission");
    expect(orgUnitService.batchPatchDepartmentNodePoolResources).not.toHaveBeenCalled();
  });

  it("shows only the department's row and saves from the footer when the user can read only it", async () => {
    setData({ totalsComplete: ref(false), baselineRows: ref([row(DEPARTMENT_ID, 5)]) });
    await mountStep();

    expect(table().props("ownRowOnly")).toBe(true);
    expect(wrapper.find('[aid="save-gpu-allocation"]').exists()).toBe(false);
    expect(step().savesInFooter).toBe(true);
  });

  it("saves from the footer, with no Save button of its own, when the department has a single node pool", async () => {
    await mountStep({ isOnlyNodePool: true });

    expect(wrapper.find('[aid="save-gpu-allocation"]').exists()).toBe(false);
    expect(step().savesInFooter).toBe(true);
  });

  it("keeps the full table when the user can read other departments, even without the whole cluster", async () => {
    setData({ totalsComplete: ref(false) });
    await mountStep();

    expect(table().props("ownRowOnly")).toBe(false);
    expect(step().savesInFooter).toBe(false);
  });

  it("has nothing to save in view mode", async () => {
    await mountStep({ readOnly: true });
    table().vm.$emit("edit", { id: DEPARTMENT_ID, quota: 9 });
    await flushPromises();

    expect(table().props("readonly")).toBe(true);
    expect(step().isDirty).toBe(false);
    expect(wrapper.find('[aid="save-gpu-allocation"]').exists()).toBe(false);
  });
});
