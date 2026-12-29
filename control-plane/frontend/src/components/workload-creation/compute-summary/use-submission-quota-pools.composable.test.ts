/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { flushPromises, mount } from "@vue/test-utils";
import { defineComponent, h, nextTick, ref } from "vue";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ESchedulingMode as Mode } from "@/models/scheduling-mode.model";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import type { NodepoolMinimal } from "@/swagger-models/cluster-service-client";
import type { Project } from "@/swagger-models/org-unit-service-client";
import { maxDeviceMemoryBytes } from "@/utils/gpu-inventory.util/gpu-capacity.util";
import { useProjectGpuInventory } from "../hybrid-compute-resource-section/use-project-gpu-inventory";
import { estimateCompute } from "./compute-estimate";
import { computeSummaryInput } from "./compute-summary-input";
import { quotaWarning } from "./quota-warning";
import { provideSubmissionQuotaPools } from "./use-submission-quota-pools.composable";

vi.mock("@/services/control-plane/cluster.service/cluster.service", () => ({
  clusterService: { getNodepoolsMinimal: vi.fn() },
}));
vi.mock("@/services/control-plane/org-unit.service/org-unit.service", () => ({
  orgUnitService: { getProject: vi.fn() },
}));

const inventory = [
  { type: "A100", totalDevices: 8, gpuMemoryBytes: 40e9, maxDevicesPerNode: 4 },
  { type: "A100", totalDevices: 2, gpuMemoryBytes: 80e9, maxDevicesPerNode: 1 },
];

function pool(name: string, mode = Mode.Guaranteed, clusterId = "cluster"): NodepoolMinimal {
  return {
    name,
    id: "id-" + name,
    clusterId,
    gpuTypes: inventory,
    schedulingCapabilities: {
      quota: mode === Mode.Guaranteed,
      adjustableWeights: true,
      cpuQuota: false,
      ranks: mode === Mode.Ranked,
      limits: true,
    },
  };
}

const project = {
  id: "123",
  clusterId: "cluster",
  effective: { defaultNodePools: ["ranked", "guaranteed"] },
  resources: [
    { nodePool: { id: "id-guaranteed" }, gpu: { deserved: 1.5, limit: 4 } },
    { nodePool: { id: "id-ranked" }, gpu: { deserved: 10, limit: -1 }, rank: "High" },
    { nodePool: { id: "id-proportional" }, gpu: { deserved: 5, limit: null } },
  ],
  status: {
    nodePoolQuotaStatuses: [
      { nodePoolId: "id-ranked", nodePoolName: "ranked", allocated: {} },
      {
        nodePoolId: "id-guaranteed",
        nodePoolName: "guaranteed",
        allocated: { gpu: 1 },
        allocatedNonPreemptible: { gpu: 0.5 },
      },
    ],
  },
} as Project;

const wrappers: { unmount(): void }[] = [];

function setup(current?: Project) {
  const supplied = ref(current);
  const asset = ref(false);
  const names = ref<string[]>();
  const clusterId = ref<string>();
  const projectId = ref<string>();
  let state!: ReturnType<typeof provideSubmissionQuotaPools>;
  let worker!: ReturnType<typeof useProjectGpuInventory>;
  let master!: ReturnType<typeof useProjectGpuInventory>;
  const fields = defineComponent({
    setup() {
      const cluster = () => clusterId.value ?? supplied.value?.clusterId;
      const id = () => projectId.value ?? supplied.value?.id;
      worker = useProjectGpuInventory(cluster, id);
      master = useProjectGpuInventory(cluster, id, () => ["ranked"]);
      return () => null;
    },
  });
  wrappers.push(
    mount(
      defineComponent({
        setup() {
          state = provideSubmissionQuotaPools({
            getProject: () => supplied.value,
            getNames: () => names.value,
            getClusterId: () => clusterId.value,
            getProjectId: () => projectId.value,
            isAsset: () => asset.value,
          });
          return () => h(fields);
        },
      }),
    ),
  );
  return { ...state, asset, supplied, names, clusterId, projectId, worker, master };
}

afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount());
  vi.resetAllMocks();
});

describe("submission quota pools", () => {
  it("matches project resources and usage by pool ID, counts only guaranteed quotas and follows selection order", async () => {
    vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([
      pool("guaranteed"),
      pool("proportional", Mode.Proportional),
      pool("ranked", Mode.Ranked),
    ]);
    const state = setup(project);
    state.projectId.value = project.id;
    expect(state.loading.value).toBe(true);
    await flushPromises();
    expect(state.pools.value.map((pool) => pool.name)).toEqual(["ranked", "guaranteed"]);
    expect(state.pools.value[0]).toMatchObject({ mode: Mode.Ranked, guaranteed: 0, allocated: 0 });
    expect(state.pools.value[0].limit).toBeUndefined();
    expect(state.pools.value[1]).toMatchObject({
      mode: Mode.Guaranteed,
      guaranteed: 1.5,
      allocated: 1,
      limit: 4,
      gpuTypes: inventory,
    });

    state.names.value = ["proportional", "guaranteed", "guaranteed", "ranked"];
    expect(state.pools.value.map((pool) => pool.guaranteed)).toEqual([0, 1.5, 0]);
    expect(state.pools.value[0].allocated).toBeUndefined();
    state.names.value = ["proportional"];
    expect(state.pools.value.map((pool) => pool.mode)).toEqual([Mode.Proportional]);
    expect(clusterService.getNodepoolsMinimal).toHaveBeenCalledTimes(1);
    expect(orgUnitService.getProject).not.toHaveBeenCalled();
  });

  it.each([{ defaults: undefined }, { defaults: [] }])(
    "matches the submission fallback for %j",
    async ({ defaults }) => {
      vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([pool("guaranteed"), pool("default")]);
      const state = setup({
        ...project,
        effective: { ...project.effective, defaultNodePools: defaults },
        defaultNodePools: defaults,
      });
      await flushPromises();
      expect(state.pools.value.map((entry) => entry.name)).toEqual(["default"]);
      state.names.value = ["guaranteed"];
      expect(state.pools.value.map((entry) => entry.name)).toEqual(["guaranteed"]);
    },
  );

  it("distinguishes unavailable metadata, a CPU-only pool and an unknown scheduling mode", async () => {
    const cpuOnly = pool("cpu-only");
    cpuOnly.phase = "Ready";
    delete cpuOnly.gpuTypes;
    vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([
      { ...pool("guaranteed"), schedulingCapabilities: undefined },
      cpuOnly,
    ]);
    const state = setup({
      ...project,
      resources: [...project.resources, { nodePool: { id: cpuOnly.id }, gpu: { deserved: 0 } }],
    } as Project);
    state.names.value = ["guaranteed", cpuOnly.name, "missing"];
    await flushPromises();
    expect(state.pools.value[0].guaranteed).toBeUndefined();
    expect(state.pools.value[1]).toMatchObject({ guaranteed: 0, gpuTypes: [] });
    expect(state.pools.value[2].gpuTypes).toBeUndefined();
    expect(state.pools.value[2].guaranteed).toBeUndefined();
  });

  it.each([
    { phase: undefined, expectedMax: undefined },
    { phase: "Empty", expectedMax: 80e9 },
    { phase: "Ready", expectedMax: 80e9 },
  ] as const)(
    "keeps Any validation and the summary aligned with omitted GPU inventory (phase=$phase)",
    async ({ phase, expectedMax }) => {
      const other = { ...pool("ranked"), phase, gpuTypes: undefined };
      vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([pool("guaranteed"), other]);
      const state = setup(project);
      await flushPromises();
      const compute = { gpuDevicesRequest: 1, gpuMemoryRequest: "90G", gpuRequestType: "memory" as const };
      const input = computeSummaryInput({ compute });
      expect(maxDeviceMemoryBytes(state.worker.projectPools.value, compute)).toBe(expectedMax);
      expect(estimateCompute(input, state.pools.value).groups[0].exceededCapacity).toBe(expectedMax);
    },
  );

  it("skips unscoped compute assets and paginates cluster inventory without fabricating project quota", async () => {
    const state = setup();
    state.asset.value = true;
    expect(clusterService.getNodepoolsMinimal).not.toHaveBeenCalled();
    vi.mocked(clusterService.getNodepoolsMinimal)
      .mockResolvedValueOnce(Array.from({ length: 500 }, (_, i) => pool(String(i))))
      .mockResolvedValueOnce([pool("last", Mode.Ranked)]);
    state.clusterId.value = "cluster";
    await flushPromises();
    expect(clusterService.getNodepoolsMinimal).toHaveBeenLastCalledWith(
      ["clusterId==cluster"],
      undefined,
      undefined,
      500,
      500,
    );
    expect(state.pools.value).toHaveLength(501);
    expect(state.worker.projectPools.value).toHaveLength(501);
    expect(state.pools.value.at(-1)?.guaranteed).toBeUndefined();
    expect(orgUnitService.getProject).not.toHaveBeenCalled();
  });

  it("excludes foreign pools from both the asset summary and the GPU selector without shifting pagination", async () => {
    const foreign = {
      ...pool("default", Mode.Guaranteed, "other"),
      id: "foreign-default",
      gpuTypes: [{ type: "H100", totalDevices: 8, gpuMemoryBytes: 80e9 }],
    };
    vi.mocked(clusterService.getNodepoolsMinimal)
      .mockResolvedValueOnce([foreign, ...Array.from({ length: 499 }, (_, i) => pool(String(i)))])
      .mockResolvedValueOnce([pool("default")]);
    const state = setup();
    state.asset.value = true;
    state.clusterId.value = "cluster";
    await flushPromises();

    expect(clusterService.getNodepoolsMinimal).toHaveBeenLastCalledWith(
      ["clusterId==cluster"],
      undefined,
      undefined,
      500,
      500,
    );
    expect(state.pools.value).toHaveLength(500);
    expect(state.worker.gpuTypes.value).toEqual(["A100"]);
    expect(state.worker.projectPools.value).toHaveLength(500);
  });

  it("ignores a different cluster even if its pool has the same ID as a project resource", async () => {
    vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([
      pool("guaranteed"),
      {
        ...pool("guaranteed", Mode.Guaranteed, "other"),
        gpuTypes: [{ type: "H100", totalDevices: 4, gpuMemoryBytes: 80e9 }],
      },
    ]);
    const state = setup(project);
    state.names.value = ["guaranteed"];
    await flushPromises();

    expect(state.pools.value[0].gpuTypes).toEqual(inventory);
    expect(state.worker.gpuTypes.value).toEqual(["A100"]);
    expect(state.worker.projectPools.value).toHaveLength(1);
  });

  it("uses the same hardware as the asset selector, including non-default pools, without quota data", async () => {
    const h100 = [{ type: "H100", totalDevices: 2, gpuMemoryBytes: 80e9 }];
    vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([
      pool("guaranteed"),
      { ...pool("proportional", Mode.Proportional), gpuTypes: h100 },
      pool("outside"),
    ]);
    vi.mocked(orgUnitService.getProject).mockResolvedValueOnce(project).mockRejectedValueOnce(new Error("Forbidden"));
    const state = setup();
    state.asset.value = true;
    state.clusterId.value = "cluster";
    state.projectId.value = project.id;
    await flushPromises();

    expect(state.worker.gpuTypes.value).toEqual(["A100", "H100"]);
    expect(state.pools.value.map((pool) => pool.name)).toEqual(["guaranteed", "proportional"]);
    expect(state.pools.value[1].gpuTypes).toEqual(h100);
    expect(state.pools.value[0].guaranteed).toBeUndefined();
    expect(state.pools.value[0].allocated).toBeUndefined();

    state.projectId.value = "unavailable";
    expect(state.pools.value).toEqual([]);
    await flushPromises();
    expect(state.error.value).toBe(true);
    expect(state.pools.value).toEqual([]);

    state.projectId.value = undefined;
    await flushPromises();
    expect(state.pools.value.map((pool) => pool.name)).toEqual(["guaranteed", "proportional", "outside"]);
    expect(clusterService.getNodepoolsMinimal).toHaveBeenCalledTimes(1);
  });

  it("rejects a mismatched project lookup for both quota and GPU choices and retries automatically", async ({
    onTestFinished,
  }) => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    onTestFinished(() => {
      vi.useRealTimers();
    });
    vi.mocked(orgUnitService.getProject)
      .mockResolvedValueOnce({ ...project, id: "other" })
      .mockResolvedValueOnce(project);
    vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([pool("guaranteed")]);
    const state = setup();
    state.projectId.value = project.id;
    state.clusterId.value = "cluster";
    await flushPromises();
    expect(state.error.value).toBe(true);
    expect(state.pools.value).toEqual([]);
    expect(state.worker.gpuTypes.value).toEqual([]);
    await vi.advanceTimersByTimeAsync(30_000);
    await flushPromises();
    expect(state.error.value).toBe(false);
    expect(state.worker.gpuTypes.value).toEqual(["A100"]);
    expect(state.pools.value[1].guaranteed).toBe(1.5);
  });

  it("loads an inference project by ID when the form provides only metadata", async () => {
    vi.mocked(orgUnitService.getProject).mockResolvedValue(project);
    vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([pool("guaranteed")]);
    const state = setup();
    state.projectId.value = project.id;
    state.names.value = ["guaranteed"];
    await flushPromises();
    expect(orgUnitService.getProject).toHaveBeenCalledWith(project.id);
    expect(state.pools.value[0].guaranteed).toBe(1.5);
    expect(state.loading.value).toBe(false);
  });

  it("clears a previous project's guarantee immediately and preserves available hardware if project access fails", async () => {
    vi.mocked(orgUnitService.getProject).mockResolvedValueOnce(project).mockRejectedValueOnce(new Error("Forbidden"));
    vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([pool("guaranteed")]);
    const state = setup();
    state.clusterId.value = "cluster";
    state.projectId.value = project.id;
    state.names.value = ["guaranteed"];
    await flushPromises();
    expect(state.pools.value[0].guaranteed).toBe(1.5);
    state.projectId.value = "other";
    expect(state.pools.value[0].guaranteed).toBeUndefined();
    await flushPromises();
    expect(state.error.value).toBe(true);
    expect(state.pools.value[0].gpuTypes).toEqual(inventory);
    expect(clusterService.getNodepoolsMinimal).toHaveBeenCalledTimes(1);
  });

  it("shares one project and inventory across the summary and role selectors while retaining separate filters and retries", async () => {
    vi.mocked(orgUnitService.getProject).mockResolvedValue(project);
    vi.mocked(clusterService.getNodepoolsMinimal)
      .mockRejectedValueOnce(new Error("Unavailable"))
      .mockResolvedValue([pool("guaranteed"), pool("ranked", Mode.Ranked), pool("outside")]);
    const state = setup();
    state.names.value = ["guaranteed"];
    state.clusterId.value = "cluster";
    state.projectId.value = project.id;
    await flushPromises();
    expect(state.error.value).toBe(true);
    expect(state.master.inventoryFailed.value).toBe(true);
    state.worker.retryInventory();
    await flushPromises();
    expect(state.error.value).toBe(false);
    expect(state.master.inventoryFailed.value).toBe(false);
    expect(state.master.projectPools.value.map((pool) => pool.name)).toEqual(["ranked"]);
    expect(state.worker.projectPools.value.map((pool) => pool.name)).toEqual(["guaranteed", "ranked"]);
    expect(state.pools.value.map((pool) => pool.name)).toEqual(["guaranteed"]);
    expect(orgUnitService.getProject).toHaveBeenCalledTimes(1);
    expect(clusterService.getNodepoolsMinimal).toHaveBeenCalledTimes(2);
  });

  it("does not share inventory across separate submission forms", async () => {
    vi.mocked(clusterService.getNodepoolsMinimal)
      .mockResolvedValueOnce([pool("guaranteed")])
      .mockResolvedValueOnce([pool("ranked")]);
    const first = setup(project);
    const second = setup(project);
    await flushPromises();
    expect(first.worker.projectPools.value.map((pool) => pool.name)).toEqual(["guaranteed"]);
    expect(second.worker.projectPools.value.map((pool) => pool.name)).toEqual(["ranked"]);
    expect(clusterService.getNodepoolsMinimal).toHaveBeenCalledTimes(2);
  });

  it("does not apply stale pool data after changing cluster or losing read access", async () => {
    let resolve!: (pools: NodepoolMinimal[]) => void;
    vi.mocked(clusterService.getNodepoolsMinimal)
      .mockImplementationOnce(() => new Promise((r) => (resolve = r)))
      .mockRejectedValueOnce(new Error("Forbidden"))
      .mockResolvedValueOnce([pool("current", Mode.Guaranteed, "current")]);
    const state = setup();
    state.clusterId.value = "first";
    await nextTick();
    state.clusterId.value = "second";
    await flushPromises();
    resolve([pool("stale", Mode.Guaranteed, "first")]);
    await flushPromises();
    expect(state.error.value).toBeTruthy();
    expect(state.loading.value).toBe(false);
    expect(state.pools.value).toEqual([]);
    state.clusterId.value = "current";
    await flushPromises();
    expect(state.error.value).toBeFalsy();
    expect(state.pools.value.map((pool) => pool.name)).toEqual(["current"]);
  });
});

describe("quota changes while a submission is open", () => {
  const allocation = (gpu: number) =>
    ({
      ...project,
      status: { nodePoolQuotaStatuses: [{ nodePoolId: "id-guaranteed", allocated: { gpu } }] },
    }) as Project;

  beforeEach(() => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([pool("guaranteed")]);
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("reads usage once per form, updates on allocation and release, and leaves hardware and edits intact", async () => {
    vi.mocked(orgUnitService.getProject).mockResolvedValueOnce(allocation(1.5)).mockResolvedValueOnce(allocation(0));
    const form = setup(project);
    form.names.value = ["guaranteed"];
    await flushPromises();
    expect(form.pools.value[0].allocated).toBe(1);
    expect(orgUnitService.getProject).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(30_000);
    expect(form.pools.value[0].allocated).toBe(1.5);
    expect(form.loading.value).toBe(false);
    expect(form.worker.inventoryFailed.value).toBe(false);
    await vi.advanceTimersByTimeAsync(30_000);
    expect(form.pools.value[0].allocated).toBe(0);
    expect(orgUnitService.getProject).toHaveBeenCalledTimes(2);
    expect(clusterService.getNodepoolsMinimal).toHaveBeenCalledTimes(1);
    expect(form.names.value).toEqual(["guaranteed"]);
    expect(form.supplied.value?.status?.nodePoolQuotaStatuses?.[1].allocated?.gpu).toBe(1);
  });

  it("skips hidden tabs and assets, refreshes on return, and releases timers and listeners", async () => {
    const visibility = vi.spyOn(document, "hidden", "get").mockReturnValue(true);
    vi.mocked(orgUnitService.getProject).mockResolvedValue(allocation(0));
    const form = setup(project);
    form.names.value = ["guaranteed"];
    const asset = setup(project);
    asset.asset.value = true;
    await vi.advanceTimersByTimeAsync(60_000);
    expect(orgUnitService.getProject).not.toHaveBeenCalled();
    visibility.mockReturnValue(false);
    document.dispatchEvent(new Event("visibilitychange"));
    await flushPromises();
    expect(orgUnitService.getProject).toHaveBeenCalledTimes(1);
    expect(form.pools.value[0].allocated).toBe(0);
    wrappers.splice(0).forEach((wrapper) => wrapper.unmount());
    document.dispatchEvent(new Event("visibilitychange"));
    await vi.advanceTimersByTimeAsync(60_000);
    expect(orgUnitService.getProject).toHaveBeenCalledTimes(1);
  });

  it("ignores an old project response and never overlaps requests", async () => {
    let finish!: (result: Project) => void;
    vi.mocked(orgUnitService.getProject).mockImplementationOnce(() => new Promise((resolve) => (finish = resolve)));
    const form = setup(project);
    form.names.value = ["guaranteed"];
    await vi.advanceTimersByTimeAsync(60_000);
    window.dispatchEvent(new Event("online"));
    expect(orgUnitService.getProject).toHaveBeenCalledTimes(1);
    expect(form.pools.value[0].allocated).toBe(1);
    form.supplied.value = { ...allocation(0.25), id: "different" };
    await nextTick();
    finish(allocation(1.5));
    await flushPromises();
    expect(form.pools.value[0].allocated).toBe(0.25);
    expect(form.error.value).toBe(false);
  });

  it("reloads missing inventory once when a new project pool becomes the default", async () => {
    const added = { ...pool("added"), gpuTypes: [{ type: "H100", totalDevices: 4 }] };
    const updated = {
      ...project,
      resources: [...project.resources, { nodePool: { id: added.id }, gpu: { deserved: 4 } }],
      effective: { ...project.effective, defaultNodePools: [added.name] },
    } as Project;
    vi.mocked(clusterService.getNodepoolsMinimal)
      .mockResolvedValueOnce([pool("guaranteed")])
      .mockResolvedValue([pool("guaranteed"), added]);
    vi.mocked(orgUnitService.getProject)
      .mockResolvedValueOnce(updated)
      .mockResolvedValue({ ...updated, resources: [...updated.resources] });
    const form = setup(project);
    await flushPromises();

    await vi.advanceTimersByTimeAsync(30_000);
    expect(form.pools.value).toMatchObject([{ name: added.name, guaranteed: 4, gpuTypes: added.gpuTypes }]);
    expect(form.worker.gpuTypes.value).toEqual(["A100", "H100"]);
    expect(form.master.gpuTypes.value).toEqual([]);
    expect(form.supplied.value?.resources).toEqual(project.resources);

    await vi.advanceTimersByTimeAsync(30_000);
    expect(clusterService.getNodepoolsMinimal).toHaveBeenCalledTimes(2);
  });

  it("does not keep refetching when the inventory still lacks a new member", async () => {
    const resources = [...project.resources, { nodePool: { id: "id-added" }, gpu: { deserved: 4 } }];
    vi.mocked(orgUnitService.getProject).mockImplementation(
      async () => ({ ...project, resources: [...resources] }) as Project,
    );
    const form = setup(project);
    form.names.value = ["added"];
    await flushPromises();
    await vi.advanceTimersByTimeAsync(90_000);

    expect(orgUnitService.getProject).toHaveBeenCalledTimes(3);
    expect(clusterService.getNodepoolsMinimal).toHaveBeenCalledTimes(2);
    expect(form.pools.value[0].gpuTypes).toBeUndefined();
    expect(form.pools.value[0].guaranteed).toBeUndefined();
  });

  it("reuses cached hardware when project pools change to other known members", async () => {
    const extra = {
      ...pool("new"),
      gpuTypes: [{ type: "H100", totalDevices: 4, gpuMemoryBytes: 80e9 }],
    };
    vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([
      pool("ranked"),
      pool("guaranteed"),
      pool("proportional", Mode.Proportional),
      extra,
    ]);
    const updated = {
      ...project,
      resources: [{ nodePool: { id: extra.id }, gpu: { deserved: 1 } }],
      effective: { ...project.effective, defaultNodePools: ["new"] },
    } as Project;
    vi.mocked(orgUnitService.getProject)
      .mockResolvedValueOnce(updated)
      .mockRejectedValueOnce(new Error("Unavailable"))
      .mockResolvedValueOnce(project);
    const form = setup(project);
    await flushPromises();
    expect(form.worker.gpuTypes.value).toEqual(["A100"]);
    expect(form.master.gpuTypes.value).toEqual(["A100"]);
    await vi.advanceTimersByTimeAsync(30_000);
    expect(form.pools.value.map(({ name }) => name)).toEqual(["new"]);
    expect(form.worker.gpuTypes.value).toEqual(["H100"]);
    expect(form.master.gpuTypes.value).toEqual([]);
    await vi.advanceTimersByTimeAsync(30_000);
    expect(form.error.value).toBe(true);
    expect(form.pools.value[0].guaranteed).toBeUndefined();
    expect(form.worker.gpuTypes.value).toEqual(["H100"]);
    await vi.advanceTimersByTimeAsync(30_000);
    expect(form.worker.gpuTypes.value).toEqual(["A100"]);
    expect(form.master.gpuTypes.value).toEqual(["A100"]);
    expect(clusterService.getNodepoolsMinimal).toHaveBeenCalledTimes(1);
  });

  it("excludes a selected pool only after a successful refresh confirms its removal", async () => {
    const removed = {
      ...project,
      resources: project.resources.filter(({ nodePool }) => nodePool?.id !== "id-guaranteed"),
      effective: { ...project.effective, defaultNodePools: ["ranked"] },
    };
    vi.mocked(orgUnitService.getProject)
      .mockRejectedValueOnce(new Error("Unavailable"))
      .mockResolvedValueOnce(removed)
      .mockResolvedValueOnce(project);
    const form = setup(project);
    form.names.value = ["guaranteed"];
    const input = computeSummaryInput({
      compute: { gpuDevicesRequest: 1 },
      gpuType: "A100",
      nodePools: form.names.value,
    });
    const estimate = () => estimateCompute(input, form.pools.value);
    await flushPromises();
    expect(estimate().groups[0].eligible).toEqual(["guaranteed"]);

    await vi.advanceTimersByTimeAsync(30_000);
    expect(form.error.value).toBe(true);
    expect(estimate().groups[0].eligible).toEqual(["guaranteed"]);
    expect(estimate().quota).toBeUndefined();

    await vi.advanceTimersByTimeAsync(30_000);
    expect(form.error.value).toBe(false);
    expect(form.worker.gpuTypes.value).toEqual([]);
    expect(estimate().groups[0].eligible).toEqual([]);
    expect(estimate().quota).toBeUndefined();
    expect(quotaWarning(estimate())).toBeUndefined();
    expect(form.names.value).toEqual(["guaranteed"]);

    await vi.advanceTimersByTimeAsync(30_000);
    expect(form.worker.gpuTypes.value).toEqual(["A100"]);
    expect(estimate().groups[0].eligible).toEqual(["guaranteed"]);
    expect(estimate().quota?.guaranteed).toBe(1.5);
    expect(clusterService.getNodepoolsMinimal).toHaveBeenCalledTimes(1);
  });

  it("retains the last project defaults when a quota refresh fails", async () => {
    vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([pool("guaranteed"), pool("outside")]);
    vi.mocked(orgUnitService.getProject)
      .mockResolvedValueOnce({ ...project, effective: { ...project.effective, defaultNodePools: ["guaranteed"] } })
      .mockRejectedValueOnce(new Error("Project unavailable"));
    const form = setup(project);
    await flushPromises();
    await vi.advanceTimersByTimeAsync(30_000);
    expect(form.pools.value.map(({ name }) => name)).toEqual(["guaranteed"]);
    await vi.advanceTimersByTimeAsync(30_000);
    expect(form.error.value).toBe(true);
    expect(form.pools.value.map(({ name }) => name)).toEqual(["guaranteed"]);
    expect(form.pools.value[0].guaranteed).toBeUndefined();
    expect(form.pools.value[0].allocated).toBeUndefined();
  });

  it("hides outdated quota on refresh failure and recovers without clearing the GPU selection", async () => {
    vi.mocked(orgUnitService.getProject)
      .mockResolvedValueOnce(project)
      .mockRejectedValueOnce(new Error("Project unavailable"))
      .mockResolvedValueOnce(allocation(0.5));
    const form = setup();
    form.clusterId.value = "cluster";
    form.projectId.value = project.id;
    form.names.value = ["guaranteed"];
    await flushPromises();
    expect(form.pools.value[0].allocated).toBe(1);
    await vi.advanceTimersByTimeAsync(30_000);
    expect(form.error.value).toBe(true);
    expect(form.pools.value[0].allocated).toBeUndefined();
    expect(form.worker.gpuTypes.value).toEqual(["A100"]);
    await vi.advanceTimersByTimeAsync(30_000);
    await flushPromises();
    expect(form.error.value).toBe(false);
    expect(form.pools.value[0].allocated).toBe(0.5);
    expect(clusterService.getNodepoolsMinimal).toHaveBeenCalledTimes(1);
  });
});
