/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { afterEach, assert, describe, expect, it, vi } from "vitest";
import { flushPromises, shallowMount } from "@vue/test-utils";
import { createTestingPinia } from "@pinia/testing";
import { Quasar } from "quasar";
import { createMemoryHistory, createRouter, type RouteRecordRaw } from "vue-router";
import { EWorkloadAction, EWorkloadType } from "@/models/workload.model";
import { INFERENCE_ROUTE_NAMES } from "@/router/inference.routes/inference.routes.names";
import { TRAINING_ROUTE_NAMES } from "@/router/training.routes/training.routes.names";
import { WORKSPACE_ROUTE_NAMES } from "@/router/workspace.routes/workspace.routes.names";
import { Phase, Source, SourceApi, type Workload } from "@/swagger-models/workloads-client";
import { Action, ResourceType } from "@/swagger-models/authorization-client";
import { WorkloadUpdateState, type WorkloadV2GetResponse } from "@/swagger-models/workloads-manager-client";
import { workloadService } from "@/services/cluster/workload.service/workload.service";
import { workloadRoutes } from "@/router/workloads.routes/workloads.routes";
import { EWorkloadViewType, WORKLOAD_ROUTE_NAMES } from "@/router/workloads.routes/workloads.routes.names";
import { workloadIndexMock } from "./workload-index.mock";
import WorkloadIndex from "./workload-index.vue";

const assetBasedWorkload = workloadIndexMock.workloads[0];

describe("YAML editor routes", () => {
  it.each(["/workloads/new/yaml", "/workloads/update/yaml/a"])("keeps %s while settings are loading", async (path) => {
    createTestingPinia({ createSpy: vi.fn });
    const router = createRouter({ history: createMemoryHistory(), routes: [workloadRoutes] as RouteRecordRaw[] });
    await router.push(path);
    expect(router.currentRoute.value.path).toBe(path);
  });
});

describe("Update selection", () => {
  const a = { ...assetBasedWorkload, id: "a", sourceApi: SourceApi.WorkloadsV2, phase: Phase.Running };
  const b = { ...a, id: "b" };
  const inference = {
    ...assetBasedWorkload,
    id: "inference",
    type: EWorkloadType.Inference,
    environments: [],
    phase: Phase.Running,
  };
  const nativeInferenceV2 = { ...inference, id: "native-v2", sourceApi: SourceApi.WorkloadsV2 };
  const yamlService = { ...a, id: "yaml-service", type: "Service" };
  const result = (state: WorkloadUpdateState) =>
    ({ updateInfo: { updateStatus: { state, updateCount: 130 } } }) as WorkloadV2GetResponse;

  function mountGrid(actions = [Action.Read, Action.Update]) {
    const cluster = { uuid: a.clusterId, version: "3.1.0" };
    const pinia = createTestingPinia({
      createSpy: vi.fn,
      stubActions: false,
      initialState: {
        Cluster: { clusters: [cluster], selectedCluster: cluster },
        Setting: { yamlSubmissionSetting: { enabled: true } },
        Auth: { orgUnits: [{ type: ResourceType.Project, id: a.projectId }] },
        Permission: { resourceTypeMap: { [ResourceType.Workloads]: { actions } } },
        WorkloadStore: { workloads: [a, b, assetBasedWorkload, inference, nativeInferenceV2, yamlService] },
      },
    });
    const router = createRouter({ history: createMemoryHistory(), routes: [workloadRoutes] as RouteRecordRaw[] });
    // Drive the list refresh directly instead of starting the page timers.
    const grid = Object.assign({}, WorkloadIndex, { created: vi.fn() });
    const wrapper = shallowMount(grid, {
      props: { viewType: EWorkloadViewType.Active },
      global: { plugins: [Quasar, router, pinia] },
    });
    const select = async (...selectedWorkloads: Workload[]) => {
      await wrapper.setData({ selectedWorkloads });
      await flushPromises();
    };
    return { page: wrapper.vm, select };
  }

  afterEach(() => vi.restoreAllMocks());

  it("refreshes selected workflow objects and excludes completed workflows from Stop", async () => {
    vi.spyOn(workloadService, "getWorkloadV2ById").mockResolvedValue(result(WorkloadUpdateState.Accepted));
    const { page, select } = mountGrid();
    const creating: Workload = {
      ...a,
      type: "Workflow",
      phase: Phase.Creating,
      kubernetesRef: { group: "argoproj.io" },
      additionalFields: { nativeWorkflow: true },
      actionsSupport: { suspend: true },
    };
    await select(creating, { ...b, id: "removed" });
    const completed = { ...creating, phase: Phase.Completed };
    page.workloadStore.workloads = [completed];
    page.validateSelectedWorkloads();
    expect(page.selectedWorkloads).toEqual([completed]);
    expect(page.selectedStoppableWorkloads).toEqual([]);
  });

  it("keeps a refreshed Stopped workload stopped when a slower workflow batch completes", async () => {
    vi.spyOn(workloadService, "getWorkloadV2ById").mockResolvedValue(result(WorkloadUpdateState.Accepted));
    const { page, select } = mountGrid();
    let finish: ((value: { succeeded: string[] }) => void) | undefined;
    vi.spyOn(workloadService, "stopMultipleWorkloads").mockImplementation(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );
    vi.spyOn(page.workloadStore, "loadWorkloads").mockResolvedValue([]);
    const setPhase = vi.spyOn(page.workloadStore, "setWorkloadPhase");
    const native: Workload = {
      ...b,
      type: "Workflow",
      phase: Phase.Running,
      kubernetesRef: { group: "argoproj.io" },
      additionalFields: { nativeWorkflow: true },
      actionsSupport: { suspend: true },
    };
    await select({ ...a, phase: Phase.Running }, native);
    page.$q.notify = vi.fn();
    const stopping = page.stopMultipleWorkloads();
    page.workloadStore.workloads = [{ ...a, phase: Phase.Stopped }, native];
    finish?.({ succeeded: [a.id, native.id] });
    await stopping;
    expect(setPhase).toHaveBeenCalledExactlyOnceWith(native, Phase.Stopping);
  });

  it.each([a, yamlService])("opens the YAML editor for the selected tracked workload ($id)", async (workload) => {
    vi.spyOn(workloadService, "getWorkloadV2ById").mockResolvedValueOnce(result(WorkloadUpdateState.Accepted));
    const { page, select } = mountGrid();
    const push = vi.spyOn(page.$router, "push").mockResolvedValue(undefined);
    await select(workload);
    page.handleWorkloadAction(EWorkloadAction.update);
    expect(push).toHaveBeenCalledExactlyOnceWith({
      name: WORKLOAD_ROUTE_NAMES.WORKLOAD_YAML_UPDATE,
      params: { id: workload.id },
    });
    expect(page.$router.resolve(push.mock.calls[0][0]).path).toBe(`/workloads/update/yaml/${workload.id}`);
  });

  it.each([inference, nativeInferenceV2])("opens native inference without a YAML lookup ($id)", async (workload) => {
    const get = vi.spyOn(workloadService, "getWorkloadV2ById").mockResolvedValue({} as WorkloadV2GetResponse);
    const { page, select } = mountGrid();
    const push = vi.spyOn(page.$router, "push").mockResolvedValue(undefined);
    await select(workload);
    expect(get).not.toHaveBeenCalled();
    page.handleWorkloadAction(EWorkloadAction.update);
    expect(push).toHaveBeenCalledExactlyOnceWith({
      name: INFERENCE_ROUTE_NAMES.INFERENCE_FLAT_UPDATE,
      query: { updateWorkloadId: workload.id },
    });
  });

  it("doesn't open either editor for a v2 workload without update tracking", async () => {
    vi.spyOn(workloadService, "getWorkloadV2ById").mockResolvedValueOnce({} as WorkloadV2GetResponse);
    const { page, select } = mountGrid();
    const push = vi.spyOn(page.$router, "push").mockResolvedValue(undefined);
    await select(a);
    page.handleWorkloadAction(EWorkloadAction.update);
    expect(push).not.toHaveBeenCalled();
  });

  it("checks only a single v2 selection and reuses the result for each ID, including native workloads", async () => {
    const get = vi
      .spyOn(workloadService, "getWorkloadV2ById")
      .mockResolvedValueOnce(result(WorkloadUpdateState.Accepted))
      .mockResolvedValueOnce({} as WorkloadV2GetResponse);
    const { page, select } = mountGrid();
    await select(assetBasedWorkload);
    await select(a, b);
    expect(get).not.toHaveBeenCalled();
    await select(a);
    expect(page.selectedYamlUpdateState).toBe(WorkloadUpdateState.Accepted);
    await select(b);
    expect(page.selectedYamlUpdateState).toBeNull();
    await select(a);
    expect(page.selectedYamlUpdateState).toBe(WorkloadUpdateState.Accepted);
    await select(b);
    expect(get.mock.calls).toEqual([["a"], ["b"]]);
  });

  it.each([Action.Read, Action.Update])("does not fetch a manifest with only %s permission", async (action) => {
    const get = vi.spyOn(workloadService, "getWorkloadV2ById");
    const { select } = mountGrid([action]);
    await select(a);
    expect(get).not.toHaveBeenCalled();
  });

  it("keeps the current workload disabled when the previously selected workload responds late", async () => {
    let resolveA!: (value: WorkloadV2GetResponse) => void;
    const first = new Promise<WorkloadV2GetResponse>((resolve) => (resolveA = resolve));
    vi.spyOn(workloadService, "getWorkloadV2ById")
      .mockReturnValueOnce(first)
      .mockResolvedValueOnce(result(WorkloadUpdateState.Pending));
    const { page, select } = mountGrid();
    await select(a);
    expect(page.selectedYamlUpdateState).toBeNull();
    await select(b);
    resolveA(result(WorkloadUpdateState.Accepted));
    await flushPromises();
    expect(page.selectedYamlUpdateState).toBe(WorkloadUpdateState.Pending);
  });

  it("avoids overlapping GETs for the same workload on reselection and refresh", async () => {
    let resolveA!: (value: WorkloadV2GetResponse) => void;
    const first = new Promise<WorkloadV2GetResponse>((resolve) => (resolveA = resolve));
    const get = vi.spyOn(workloadService, "getWorkloadV2ById").mockReturnValue(first);
    const { page, select } = mountGrid();
    vi.spyOn(page.workloadStore, "loadWorkloads").mockResolvedValue([a, b]);
    await select(a);
    await select();
    await select(a);
    await page.loadWorkloads();
    expect(get).toHaveBeenCalledTimes(1);

    resolveA(result(WorkloadUpdateState.Pending));
    await flushPromises();
    expect(page.selectedYamlUpdateState).toBe(WorkloadUpdateState.Pending);
  });

  it.each(["reselection", "refresh"])("keeps Update disabled after a failed GET and retries on %s", async (retry) => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.spyOn(workloadService, "getWorkloadV2ById")
      .mockRejectedValueOnce(new Error("unavailable"))
      .mockResolvedValueOnce(result(WorkloadUpdateState.Delivered));
    const { page, select } = mountGrid();
    await select(a);
    expect(page.selectedYamlUpdateState).toBeNull();
    if (retry === "refresh") {
      vi.spyOn(page.workloadStore, "loadWorkloads").mockResolvedValue([a, b]);
      await page.loadWorkloads();
      await flushPromises();
    } else {
      await select();
      await select(a);
    }
    expect(page.selectedYamlUpdateState).toBe(WorkloadUpdateState.Delivered);
  });

  it("doesn't retry a successful GET without update tracking on refresh", async () => {
    const get = vi.spyOn(workloadService, "getWorkloadV2ById").mockResolvedValue({} as WorkloadV2GetResponse);
    const { page, select } = mountGrid();
    vi.spyOn(page.workloadStore, "loadWorkloads").mockResolvedValue([a, b]);
    await select(a);
    await page.loadWorkloads();
    expect(get).toHaveBeenCalledTimes(1);
    expect(page.selectedYamlUpdateState).toBeNull();
  });

  it("stops refreshing a selected Pending workload once its result arrives", async () => {
    const get = vi
      .spyOn(workloadService, "getWorkloadV2ById")
      .mockResolvedValueOnce(result(WorkloadUpdateState.Pending))
      .mockResolvedValueOnce(result(WorkloadUpdateState.Failed));
    const { page, select } = mountGrid();
    vi.spyOn(page.workloadStore, "loadWorkloads").mockResolvedValue([a, b]);
    await select(a);
    expect(page.selectedYamlUpdateState).toBe(WorkloadUpdateState.Pending);
    await page.loadWorkloads();
    await flushPromises();
    expect(page.selectedYamlUpdateState).toBe(WorkloadUpdateState.Failed);
    await page.loadWorkloads();
    expect(get).toHaveBeenCalledTimes(2);
  });
});

function copyWorkload(type: EWorkloadType, overrides: Partial<Workload> = {}) {
  const methods = WorkloadIndex.methods;
  assert.isDefined(methods);
  const page = {
    ...methods,
    selectedWorkload: { ...assetBasedWorkload, type, ...overrides },
    isCopyCliModalOpen: false,
    $router: { push: vi.fn() },
  };
  page.cloneWorkload();
  return page;
}

describe("Copy a workload", () => {
  it.each([
    [EWorkloadType.Inference, INFERENCE_ROUTE_NAMES.INFERENCE_FLAT_HYBRID],
    [EWorkloadType.Workspace, WORKSPACE_ROUTE_NAMES.WORKSPACE_HYBRID],
    [EWorkloadType.Training, TRAINING_ROUTE_NAMES.TRAINING_HYBRID],
    [EWorkloadType.Distributed, TRAINING_ROUTE_NAMES.DISTRIBUTED_HYBRID],
  ] as const)("opens the flexible form for an asset-based %s", (type, route) => {
    const page = copyWorkload(type);

    expect(page.$router.push).toHaveBeenCalledExactlyOnceWith({
      name: route,
      query: {
        fromCopyId: assetBasedWorkload.id,
        projectId: assetBasedWorkload.projectId,
        clusterId: assetBasedWorkload.clusterId,
      },
    });
  });

  it("opens the distributed inference editor for a flat workload", () => {
    const page = copyWorkload(EWorkloadType.DistributedInference, { environments: [] });

    expect(page.$router.push).toHaveBeenCalledExactlyOnceWith({
      name: INFERENCE_ROUTE_NAMES.INFERENCE_DISTRIBUTED_EDIT,
      query: {
        fromCopyId: assetBasedWorkload.id,
        projectId: assetBasedWorkload.projectId,
        clusterId: assetBasedWorkload.clusterId,
      },
    });
  });

  it("does not route asset-based distributed inference to the flat editor", () => {
    const page = copyWorkload(EWorkloadType.DistributedInference);

    expect(page.$router.push).not.toHaveBeenCalled();
  });

  it("opens the CLI command dialog for a CLI workload", () => {
    const page = copyWorkload(EWorkloadType.Workspace, { source: Source.Cli });

    expect(page.isCopyCliModalOpen).toBe(true);
    expect(page.$router.push).not.toHaveBeenCalled();
  });
});
