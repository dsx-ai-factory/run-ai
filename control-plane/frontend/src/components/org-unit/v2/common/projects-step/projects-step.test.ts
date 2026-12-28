/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { Notify, Quasar } from "quasar";
import { computed, defineComponent, h, ref } from "vue";
import ProjectsStep from "./projects-step.vue";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import type { ProjectNodePoolResources } from "@/swagger-models/org-unit-service-client";
import { EOrgUnitSchedulingEntity } from "@/models/node-pool-scheduling.model";

const DEPARTMENT_ID = "dep-1";
const POOL = {
  id: "pool-1",
  name: "default",
  clusterId: "cluster-1",
  schedulingCapabilities: { quota: true, ranks: true, adjustableWeights: false, limits: true, cpuQuota: false },
};

const row = (orgUnitId: string, deserved = 0): ProjectNodePoolResources =>
  ({
    orgUnitId,
    orgUnitName: orgUnitId,
    parentId: DEPARTMENT_ID,
    nodePoolId: POOL.id,
    rank: "MEDIUM_LOW",
    resources: { gpu: { deserved, overQuotaWeight: 2, limit: -1 } },
  }) as unknown as ProjectNodePoolResources;

const data = vi.hoisted(() => ({
  state: {} as Record<string, unknown>,
  options: undefined as unknown,
}));

vi.mock("@/composables/node-pool/use-node-pool-scheduling-data.composable", () => ({
  useNodePoolSchedulingData: (_pool: unknown, options: unknown) => {
    data.options = options;
    return data.state;
  },
}));
vi.mock("@/services/control-plane/org-unit.service/org-unit.service", () => ({
  orgUnitService: {
    getDepartmentNodePoolResources: vi.fn(),
    sumDepartmentNodePoolResources: vi.fn(),
    batchPatchProjectNodePoolResources: vi.fn(),
    getProjectNodePoolResources: vi.fn(),
    nodePoolResourcesWritesSettled: vi.fn(() => Promise.resolve()),
  },
}));
vi.mock("@/stores/permissions.store/index", () => ({
  usePermissionStore: () => ({ hasPermission: () => true }),
}));

const TableStub = defineComponent({
  name: "NodePoolDepartmentTable",
  emits: ["edit", "discard", "new-org-unit"],
  props: {
    rows: { type: Array, default: () => [] },
    entity: String,
    parentId: String,
    quotaCeiling: Number,
    showErrorState: Boolean,
    capacity: Number,
    hideNewDepartment: Boolean,
    currentDepartmentId: String,
    readonly: Boolean,
    draft: Object,
    savedCapabilities: Object,
    loadQuotaContext: Function,
  },
  setup: () => () => h("div", { class: "table-stub" }),
});
const DialogStub = defineComponent({
  name: "NodePoolNewProjectDialog",
  emits: ["created", "close"],
  props: { clusterId: String, departmentId: String, clusterName: String, canCreate: Boolean },
  setup: () => () => h("div", { class: "new-project-dialog-stub" }),
});

let wrapper: VueWrapper;
const refresh = vi.fn();

const setData = (overrides: Record<string, unknown> = {}) => {
  data.state = {
    snapshot: ref(POOL),
    baselineRows: ref([row("p-1", 2), row("p-2", 1)]),
    departmentPages: ref(undefined),
    aggregates: ref({}),
    rankCounts: ref({}),
    resources: ref({ gpus: 144 }),
    permissions: computed(() => ({ view: true, edit: true })),
    totalsComplete: ref(true),
    departmentTotalsComplete: ref(true),
    canEditDepartment: (id: string) => id !== "p-locked",
    loadError: ref(""),
    loading: ref(false),
    search: ref(""),
    rank: ref(undefined),
    refresh,
    loadQuotaContext: vi.fn(),
    canCreateProject: computed(() => true),
    quotaPolicy: ref(false),
    ...overrides,
  };
};

const mountStep = async (props: Record<string, unknown> = {}) => {
  wrapper = mount(ProjectsStep, {
    props: { departmentId: DEPARTMENT_ID, nodePoolId: POOL.id, nodePoolName: POOL.name, ...props },
    global: {
      plugins: [[Quasar, { plugins: { Notify } }]],
      stubs: {
        NodePoolDepartmentTable: TableStub,
        NodePoolSchedulingSettings: true,
        NodePoolNewProjectDialog: DialogStub,
      },
    },
  });
  await flushPromises();
};

// Unless a test says otherwise, a project's row as saved now is the one the table loaded.
const savedRowPage = async (filterBy: string[] = []) => {
  const id = filterBy.find((filter) => filter.startsWith("orgUnitId=="))?.slice("orgUnitId==".length);
  const loaded = (data.state.baselineRows as { value: ProjectNodePoolResources[] }).value;
  const saved = loaded.find((candidate) => candidate.orgUnitId === id);
  return { nodePoolResources: saved ? [saved] : [] };
};

const table = () => wrapper.findComponent(TableStub);
const step = () => wrapper.vm as unknown as { save: () => Promise<void>; isDirty: boolean; savesInFooter: boolean };

describe("ProjectsStep", () => {
  beforeEach(() => {
    setData();
    refresh.mockReset().mockResolvedValue(undefined);
    vi.mocked(orgUnitService.batchPatchProjectNodePoolResources)
      .mockReset()
      .mockResolvedValue({ failed: [], totalFailed: 0 } as never);
    vi.mocked(orgUnitService.getDepartmentNodePoolResources)
      .mockReset()
      .mockResolvedValue({ nodePoolResources: [{ resources: { gpu: { deserved: 30 } } }] } as never);
    vi.mocked(orgUnitService.getProjectNodePoolResources)
      .mockReset()
      .mockImplementation(savedRowPage as never);
    vi.mocked(orgUnitService.sumDepartmentNodePoolResources)
      .mockReset()
      .mockResolvedValue({ ranks: [{ weightsSum: 4 }, { weightsSum: 8 }] } as never);
  });

  afterEach(() => wrapper?.unmount());

  it("keeps Save available without writing unchanged allocations", async () => {
    await mountStep();
    const save = wrapper.get('[aid="save-projects"]');
    expect(save.attributes("disabled")).toBeUndefined();
    await save.trigger("click");
    expect(orgUnitService.batchPatchProjectNodePoolResources).not.toHaveBeenCalled();
  });

  it("loads the department's projects and shows them in the projects table", async () => {
    await mountStep();

    expect(data.options).toMatchObject({ entity: EOrgUnitSchedulingEntity.Project, parentId: DEPARTMENT_ID });
    expect(table().props()).toMatchObject({
      entity: EOrgUnitSchedulingEntity.Project,
      parentId: DEPARTMENT_ID,
      capacity: 144,
      hideNewDepartment: false,
    });
    expect(wrapper.text()).toContain("Set how GPU capacity is split between projects in this node pool");
  });

  it("shows the department's quota over the pool's capacity, and limits the projects to it", async () => {
    await mountStep();

    expect(wrapper.text()).toContain("Department / Node pool capacity");
    expect(wrapper.get('[aid="projects-gpu-capacity"]').text()).toContain("30/144");
    expect(table().props("quotaCeiling")).toBe(30);
  });

  it("keeps the department quota visible when pool capacity is unavailable", async () => {
    setData({ resources: ref(undefined) });
    await mountStep();

    expect(wrapper.get('[aid="projects-gpu-capacity"]').text()).toContain("30/Unknown");
  });

  it("keeps the capacity loading until the department's quota arrives, instead of showing it as unknown", async () => {
    let resolveQuota: (value: unknown) => void = () => undefined;
    vi.mocked(orgUnitService.getDepartmentNodePoolResources).mockReturnValue(
      new Promise((resolve) => (resolveQuota = resolve)) as never,
    );
    await mountStep();

    expect(wrapper.find('[aid="projects-gpu-capacity-loading"]').exists()).toBe(true);
    expect(wrapper.get('[aid="projects-gpu-capacity"]').text()).not.toContain("Unknown");

    resolveQuota({ nodePoolResources: [{ resources: { gpu: { deserved: 30 } } }] });
    await flushPromises();

    expect(wrapper.find('[aid="projects-gpu-capacity-loading"]').exists()).toBe(false);
    expect(wrapper.get('[aid="projects-gpu-capacity"]').text()).toContain("30/144");
  });

  it("shows the department's quota as unknown, and sets no ceiling, when it fails to load", async () => {
    vi.mocked(orgUnitService.getDepartmentNodePoolResources).mockRejectedValueOnce(new Error("boom"));
    await mountStep();

    expect(wrapper.get('[aid="projects-gpu-capacity"]').text()).toContain("Unknown/144");
    expect(table().props("quotaCeiling")).toBeUndefined();
    expect(wrapper.find('[role="alert"]').exists()).toBe(false);
  });

  it("stops loading the capacity and shows the table's error state when the node pool fails to load", async () => {
    setData({ snapshot: ref(undefined), resources: ref(undefined), loadError: ref("Couldn't load the node pool.") });
    await mountStep({ minimalNodePool: POOL });

    expect(wrapper.find('[aid="projects-gpu-capacity-loading"]').exists()).toBe(false);
    expect(table().props("showErrorState")).toBe(true);
    expect(wrapper.find('[role="alert"]').exists()).toBe(false);
  });

  it.each([
    { isOnlyNodePool: false, readOnly: false, savesInFooter: false },
    { isOnlyNodePool: true, readOnly: false, savesInFooter: true },
    { isOnlyNodePool: true, readOnly: true, savesInFooter: false },
  ])(
    "saves from the footer only for a single editable node pool: $isOnlyNodePool pool, read-only $readOnly",
    async ({ isOnlyNodePool, readOnly, savesInFooter }) => {
      await mountStep({ isOnlyNodePool, readOnly });

      expect(step().savesInFooter).toBe(savesInFooter);
      expect(wrapper.find('[aid="save-projects"]').exists()).toBe(!isOnlyNodePool && !readOnly);
    },
  );

  it("sets no ceiling for a department with unlimited quota", async () => {
    vi.mocked(orgUnitService.getDepartmentNodePoolResources).mockResolvedValue({
      nodePoolResources: [{ resources: { gpu: { deserved: -1 } } }],
    } as never);
    await mountStep();

    expect(wrapper.get('[aid="projects-gpu-capacity"]').text()).toContain("Unlimited/144");
    expect(table().props("quotaCeiling")).toBeUndefined();
  });

  it("shows only the pool's capacity, with no ceiling, when the pool is ranked without quota", async () => {
    setData({
      snapshot: ref({ ...POOL, schedulingCapabilities: { quota: false, ranks: true, adjustableWeights: true } }),
    });
    await mountStep();

    expect(wrapper.text()).toContain("Total node pool capacity");
    expect(wrapper.get('[aid="projects-gpu-capacity"]').text()).toContain("144");
    expect(wrapper.get('[aid="projects-gpu-capacity"]').text()).not.toContain("/");
    expect(wrapper.find('[aid="projects-gpu-capacity-help"]').exists()).toBe(false);
    expect(table().props("quotaCeiling")).toBeUndefined();
  });

  describe("in a proportional pool", () => {
    const proportionalPool = {
      ...POOL,
      schedulingCapabilities: { quota: false, ranks: false, adjustableWeights: true },
    };
    beforeEach(() => {
      vi.mocked(orgUnitService.getDepartmentNodePoolResources).mockResolvedValue({
        nodePoolResources: [{ resources: { gpu: { deserved: 0, overQuotaWeight: 3 } } }],
      } as never);
    });

    it("shows the department's approximate share of the pool from its weight", async () => {
      setData({ snapshot: ref(proportionalPool) });
      await mountStep();

      expect(wrapper.text()).toContain("Department / Node pool capacity");
      expect(wrapper.get('[aid="projects-gpu-capacity"]').text()).toContain("~36/144");
      expect(wrapper.find('[aid="projects-gpu-capacity-help"]').exists()).toBe(true);
      expect(table().props("quotaCeiling")).toBeUndefined();
    });

    it("shows only the pool's capacity when the user can't read every department's weight", async () => {
      setData({ snapshot: ref(proportionalPool), departmentTotalsComplete: ref(false) });
      await mountStep();

      expect(wrapper.text()).toContain("Total node pool capacity");
      expect(wrapper.get('[aid="projects-gpu-capacity"]').text()).not.toContain("/");
    });

    it("shows only the pool's capacity when the department totals fail to load", async () => {
      vi.mocked(orgUnitService.sumDepartmentNodePoolResources).mockRejectedValue(new Error("boom"));
      setData({ snapshot: ref(proportionalPool) });
      await mountStep();

      expect(wrapper.text()).toContain("Total node pool capacity");
    });
  });

  it("completes a save from the edited project's row as saved now", async () => {
    await mountStep();
    vi.mocked(orgUnitService.getProjectNodePoolResources).mockResolvedValue({
      nodePoolResources: [{ ...row("p-1", 2), resources: { gpu: { deserved: 2, limit: 6 } } }],
    } as never);
    table().vm.$emit("edit", { id: "p-1", quota: 4 });
    await flushPromises();

    await step().save();

    expect(orgUnitService.nodePoolResourcesWritesSettled).toHaveBeenCalled();
    expect(vi.mocked(orgUnitService.getProjectNodePoolResources).mock.calls.at(-1)?.[0]).toContain("orgUnitId==p-1");
    const [[request]] = vi.mocked(orgUnitService.batchPatchProjectNodePoolResources).mock.calls;
    expect(request.patchRequests?.[0].resources?.gpu).toEqual({ deserved: 4, limit: 6 });
  });

  it("saves nothing and shows why when a project's saved row comes back empty", async () => {
    await mountStep();
    vi.mocked(orgUnitService.getProjectNodePoolResources).mockResolvedValue({ nodePoolResources: [] } as never);
    table().vm.$emit("edit", { id: "p-1", quota: 4 });
    await flushPromises();

    await expect(step().save()).rejects.toThrow();
    await flushPromises();

    expect(orgUnitService.batchPatchProjectNodePoolResources).not.toHaveBeenCalled();
    expect(wrapper.text()).toContain("The project's saved allocation in this node pool couldn't be loaded.");
    expect(step().isDirty).toBe(true);
  });

  it("saves a changed pool order from the card without patching unedited rows", async () => {
    const saveOrder = vi.fn();
    await mountStep({ currentProjectId: "p-1", isOrderDirty: true, saveOrder });
    await wrapper.get('[aid="save-projects"]').trigger("click");
    await flushPromises();

    expect(saveOrder).toHaveBeenCalledOnce();
    expect(orgUnitService.batchPatchProjectNodePoolResources).not.toHaveBeenCalled();
  });

  it("saves project rows with their saved GPU fields through the projects API, then clears the draft", async () => {
    await mountStep();
    table().vm.$emit("edit", { id: "p-1", quota: 4 });
    await flushPromises();
    expect(step().isDirty).toBe(true);

    await wrapper.get('[aid="save-projects"]').trigger("click");
    await flushPromises();

    expect(orgUnitService.batchPatchProjectNodePoolResources).toHaveBeenCalledWith(
      { patchRequests: [{ orgUnitId: "p-1", nodePoolId: POOL.id, resources: { gpu: { deserved: 4, limit: -1 } } }] },
      { resolveRowFailures: true },
    );
    expect(wrapper.emitted("saved")).toHaveLength(1);
    expect(step().isDirty).toBe(false);
  });

  describe("when projects' quota may not exceed the department's quota", () => {
    beforeEach(() =>
      setData({
        quotaPolicy: ref(true),
        aggregates: ref({ all: { weightsSum: 4, deservedSum: 3, finiteQuotaSum: 3, unlimitedQuotaCount: 0 } }),
      }),
    );

    it("blocks the save while the projects' total is above the department's quota", async () => {
      await mountStep();
      table().vm.$emit("edit", { id: "p-1", quota: 30 });
      await flushPromises();

      expect(wrapper.get('[role="alert"]').text()).toBe(
        "Projects' quota totals 31 GPUs, above the department's quota of 30 GPUs. Reduce projects' quota to save.",
      );
      expect(wrapper.get('[aid="save-projects"]').attributes("disabled")).toBeDefined();
    });

    it.each([
      { quota: 0.2, saves: true },
      { quota: 0.201, saves: false },
    ])("checks a $quota GPU project against a 0.3 GPU department to three decimals", async ({ quota, saves }) => {
      setData({
        quotaPolicy: ref(true),
        baselineRows: ref([row("p-1", 0.1), row("p-2", 0)]),
        aggregates: ref({ all: { weightsSum: 4, deservedSum: 0.1, finiteQuotaSum: 0.1, unlimitedQuotaCount: 0 } }),
      });
      vi.mocked(orgUnitService.getDepartmentNodePoolResources).mockResolvedValue({
        nodePoolResources: [{ resources: { gpu: { deserved: 0.3 } } }],
      } as never);
      await mountStep();
      table().vm.$emit("edit", { id: "p-2", quota });
      await flushPromises();

      expect(wrapper.findAll('[role="alert"]')).toHaveLength(saves ? 0 : 1);
      expect(wrapper.get('[aid="save-projects"]').attributes("disabled") === undefined).toBe(saves);
      if (!saves) return;
      await step().save();
      expect(orgUnitService.batchPatchProjectNodePoolResources).toHaveBeenCalledOnce();
    });

    it("saves a transfer between projects, sending the reduction first", async () => {
      setData({
        quotaPolicy: ref(true),
        baselineRows: ref([row("p-1", 26), row("p-2", 4)]),
        aggregates: ref({ all: { weightsSum: 4, deservedSum: 30, finiteQuotaSum: 30, unlimitedQuotaCount: 0 } }),
      });
      await mountStep();
      table().vm.$emit("edit", { id: "p-2", quota: 8 });
      await flushPromises();
      expect(wrapper.get('[aid="save-projects"]').attributes("disabled")).toBeDefined();

      table().vm.$emit("edit", { id: "p-1", quota: 22 });
      await flushPromises();
      expect(wrapper.findAll('[role="alert"]')).toHaveLength(0);
      await step().save();

      const [[request]] = vi.mocked(orgUnitService.batchPatchProjectNodePoolResources).mock.calls;
      expect(request.patchRequests?.map((patch) => patch.orgUnitId)).toEqual(["p-1", "p-2"]);
    });
  });

  it("sends quota reductions in the first batch when a save spans several", async () => {
    const rows = Array.from({ length: 101 }, (_, index) => row(`p-${index}`, 5));
    setData({ baselineRows: ref(rows) });
    await mountStep();
    for (let index = 0; index < 100; index++) table().vm.$emit("edit", { id: `p-${index}`, quota: 6 });
    table().vm.$emit("edit", { id: "p-100", quota: 1 });
    await flushPromises();

    await step().save();

    const batches = vi.mocked(orgUnitService.batchPatchProjectNodePoolResources).mock.calls.map(([request]) => request);
    expect(batches.map((batch) => batch.patchRequests?.length)).toEqual([100, 1]);
    expect(batches[0].patchRequests?.[0].orgUnitId).toBe("p-100");
  });

  it("stops sending batches once a whole batch is rejected", async () => {
    const rows = Array.from({ length: 101 }, (_, index) => row(`p-${index}`, 5));
    setData({ baselineRows: ref(rows) });
    vi.mocked(orgUnitService.batchPatchProjectNodePoolResources).mockImplementation(
      async (request) =>
        ({
          totalFailed: request.patchRequests?.length,
          failed: request.patchRequests?.map((payload) => ({ payload, message: "quota exceeded" })),
        }) as never,
    );
    await mountStep();
    for (let index = 0; index < 101; index++) table().vm.$emit("edit", { id: `p-${index}`, quota: 6 });
    await flushPromises();

    await expect(step().save()).rejects.toThrow("quota exceeded");

    expect(orgUnitService.batchPatchProjectNodePoolResources).toHaveBeenCalledTimes(1);
    expect(step().isDirty).toBe(true);
  });

  it("follows the pool's saved capabilities, so a ranked pool without adjustable weights saves no weight", async () => {
    const ranksOnly = { quota: false, ranks: true, adjustableWeights: false, limits: false };
    setData({ snapshot: ref({ ...POOL, schedulingCapabilities: ranksOnly }) });
    await mountStep();
    expect(table().props("savedCapabilities")).toEqual(ranksOnly);

    table().vm.$emit("edit", { id: "p-1", weight: 5, rank: "High" });
    await flushPromises();
    await step().save();

    const [[request]] = vi.mocked(orgUnitService.batchPatchProjectNodePoolResources).mock.calls;
    expect(request.patchRequests).toEqual([
      { orgUnitId: "p-1", nodePoolId: POOL.id, rank: "High", resources: { gpu: {} } },
    ]);
  });

  it("hides New project when the user can't create projects under this department", async () => {
    setData({ canCreateProject: computed(() => false) });
    await mountStep();

    expect(table().props("hideNewDepartment")).toBe(true);
  });

  it("shows the pool's capacity as unknown until GPU telemetry arrives", async () => {
    setData({ resources: ref(undefined) });
    await mountStep();

    expect(wrapper.get('[aid="projects-gpu-capacity"]').text()).toContain("Unknown");
    expect(wrapper.get('[aid="projects-gpu-capacity"]').text()).not.toContain("Unlimited");
  });

  it("shows a rejection that covers the whole department once", async () => {
    const message = "projects' quota exceeds the department's quota";
    vi.mocked(orgUnitService.batchPatchProjectNodePoolResources).mockResolvedValue({
      totalFailed: 2,
      failed: [
        { payload: { orgUnitId: "p-1" }, message },
        { payload: { orgUnitId: "p-2" }, message },
      ],
    } as never);
    await mountStep();
    table().vm.$emit("edit", { id: "p-1", quota: 40 });
    table().vm.$emit("edit", { id: "p-2", quota: 40 });
    await flushPromises();

    await expect(step().save()).rejects.toThrow(message);
    await flushPromises();

    expect(wrapper.get('[role="alert"]').text()).toBe(`Some projects weren't saved: ${message}`);
    expect(Array.from(document.querySelectorAll(".q-notification__message"), (el) => el.textContent)).toContain(
      `Some projects weren't saved: ${message}`,
    );
    expect(step().isDirty).toBe(true);
  });

  it("blocks a save that edits a project the user can't update", async () => {
    setData({ baselineRows: ref([row("p-locked", 1)]) });
    await mountStep();
    table().vm.$emit("edit", { id: "p-locked", quota: 4 });
    await flushPromises();

    expect(wrapper.get('[role="alert"]').text()).toBe(
      "You do not have permission to update one of the edited projects.",
    );
    expect(wrapper.get('[aid="save-projects"]').attributes("disabled")).toBeDefined();
  });

  it("creates a project under the department and reloads the table", async () => {
    await mountStep({ clusterName: "tokyo" });
    const notify = vi.spyOn(wrapper.vm.$q, "notify");
    table().vm.$emit("new-org-unit");
    await flushPromises();

    const dialog = wrapper.findComponent(DialogStub);
    expect(dialog.props()).toMatchObject({
      clusterId: POOL.clusterId,
      departmentId: DEPARTMENT_ID,
      clusterName: "tokyo",
    });
    dialog.vm.$emit("created", { id: "p-3", name: "vision" });
    await flushPromises();

    expect(notify).toHaveBeenCalledWith(expect.objectContaining({ message: "Project vision created" }));
    expect(wrapper.emitted("project-created")?.[0]).toEqual([{ id: "p-3", name: "vision" }]);
    expect(refresh).toHaveBeenCalled();
  });

  it("has nothing to save and no New project action in view mode", async () => {
    await mountStep({ readOnly: true });

    expect(wrapper.find('[aid="save-projects"]').exists()).toBe(false);
    expect(table().props("hideNewDepartment")).toBe(true);
  });

  describe("in the project form", () => {
    beforeEach(() => {
      vi.mocked(orgUnitService.getProjectNodePoolResources)
        .mockReset()
        .mockResolvedValue({ nodePoolResources: [row("p-9", 5)] } as never);
    });

    const currentValues = () => wrapper.emitted("update:current-values")?.at(-1);

    it("marks the project's row as the current one and offers no New project action", async () => {
      await mountStep({ currentProjectId: "p-1" });

      expect(table().props()).toMatchObject({ currentDepartmentId: "p-1", hideNewDepartment: true });
      expect(wrapper.find('[aid="project-gpu-allocation-default"]').exists()).toBe(true);
      expect(orgUnitService.getProjectNodePoolResources).not.toHaveBeenCalled();
    });

    it("loads the project's row first when it isn't among the loaded projects", async () => {
      await mountStep({ currentProjectId: "p-9" });

      expect(orgUnitService.getProjectNodePoolResources).toHaveBeenCalledWith(
        [`clusterId==${POOL.clusterId}`, `nodePoolId==${POOL.id}`, "orgUnitId==p-9"],
        "orgUnitId",
        "asc",
        0,
        1,
      );
      expect((table().props("rows") as ProjectNodePoolResources[]).map((item) => item.orgUnitId)).toEqual([
        "p-9",
        "p-1",
        "p-2",
      ]);
    });

    it("shows the table's error state when the project's own row fails to load", async () => {
      vi.mocked(orgUnitService.getProjectNodePoolResources).mockRejectedValue(new Error("Unavailable"));
      await mountStep({ currentProjectId: "p-9" });

      expect(table().props("showErrorState")).toBe(true);
    });

    it("shows the table's error state when the project's own row comes back empty", async () => {
      vi.mocked(orgUnitService.getProjectNodePoolResources).mockResolvedValue({ nodePoolResources: [] } as never);
      await mountStep({ currentProjectId: "p-9" });

      expect(table().props("showErrorState")).toBe(true);
      expect((table().props("rows") as ProjectNodePoolResources[]).map((item) => item.orgUnitId)).not.toContain("p-9");
    });

    it("shows the projects once the project's row loads", async () => {
      await mountStep({ currentProjectId: "p-9" });

      expect(table().props("showErrorState")).toBe(false);
    });

    it("checks the non-preemptible usage of a project row loaded beyond the pages", async () => {
      vi.mocked(orgUnitService.getProjectNodePoolResources).mockResolvedValue({
        nodePoolResources: [
          { ...row("p-9", 5), quotaStatus: { allocatedNonPreemptible: { gpu: 4 } } } as ProjectNodePoolResources,
        ],
      } as never);
      setData({
        loadQuotaContext: vi.fn().mockResolvedValue({ entity: "project", enforceQuotaLimit: false }),
      });
      await mountStep({ currentProjectId: "p-9" });

      const loadQuotaContext = table().props("loadQuotaContext") as (id: string) => Promise<unknown>;

      await expect(loadQuotaContext("p-9")).resolves.toMatchObject({ nonPreemptibleUsage: 4 });
    });

    it("reports the project's values as they're edited, for the form's summary", async () => {
      await mountStep({ currentProjectId: "p-1" });
      expect(currentValues()).toEqual([POOL.name, { quota: 2, rank: "MEDIUM_LOW", weight: 2, limit: -1 }]);

      table().vm.$emit("edit", { id: "p-1", quota: 4 });
      await flushPromises();

      expect(currentValues()).toEqual([POOL.name, expect.objectContaining({ quota: 4 })]);
    });

    it("reports nothing about a current project in the department form", async () => {
      await mountStep();

      expect(wrapper.emitted("update:current-values")).toBeUndefined();
    });
  });
});
