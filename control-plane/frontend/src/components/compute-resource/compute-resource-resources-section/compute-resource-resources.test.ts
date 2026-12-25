/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { VueWrapper } from "@vue/test-utils";
import { flushPromises, mount } from "@vue/test-utils";
import ComputeResourceResources from "./compute-resource-resources-section.vue";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { Quasar } from "quasar";
import type { DefineComponent } from "vue";
import { createTestingPinia } from "@pinia/testing";
import { setActivePinia } from "pinia";
import { GpuRequestType, type ExtendedResource } from "@/swagger-models/assets-service-client";
import type { IResourcesSectionModel } from "@/models/compute-resource.model";
import type { RunaiSelect } from "@/components/common/runai-select";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import type { Project } from "@/swagger-models/org-unit-service-client";

const pinia = createTestingPinia({ createSpy: vi.fn });

setActivePinia(pinia);

describe("compute-resource-resources-section.vue", () => {
  let computeResourceCmp: VueWrapper<InstanceType<typeof ComputeResourceResources>>;

  beforeEach(() => {
    const resourcesModel: IResourcesSectionModel = {
      gpuDevicesRequest: 1,
      gpuRequestType: GpuRequestType.Portion,
      gpuPortionRequest: 0,
      cpuCore: { request: 0, limit: 0 },
      cpuMemory: { request: "0M", limit: null },
    };
    const largeShmRequest = false;
    const extendedResources: ExtendedResource[] = [];

    computeResourceCmp = mount(ComputeResourceResources, {
      global: {
        plugins: [Quasar, pinia],
      },
      props: {
        resourcesModel,
        largeShmRequest,
        extendedResources,
      },
    });
  });
  afterEach(() => {
    computeResourceCmp.unmount();
    vi.restoreAllMocks();
    vi.clearAllMocks();
    vi.resetAllMocks();
  });

  test("component is loading properly", () => {
    expect(computeResourceCmp.html()).toContain("Resources");
    expect(computeResourceCmp.classes()).toContain("compute-resource-resources-section");
  });

  test("offers Any without a cluster and retains a saved GPU type even when unavailable", async () => {
    const select = computeResourceCmp.getComponent<typeof RunaiSelect>(".gpu-model-select");
    expect(select.props("options")).toEqual([{ label: "Any", value: "any" }]);
    await computeResourceCmp.setProps({
      resourcesModel: { ...computeResourceCmp.props("resourcesModel"), gpuType: "A100" },
    });
    expect(select.props("modelValue")).toBe("A100");
    expect(select.props("options")).toContainEqual({ label: "A100", value: "A100", disable: true });
    expect(computeResourceCmp.emitted("update-resources-model")).toBeUndefined();
  });

  test("lists cluster GPU types and narrows them to the selected project", async () => {
    vi.spyOn(clusterService, "getNodepoolsMinimal").mockResolvedValue([
      { id: "1", name: "gpu-a", clusterId: "cluster", gpuTypes: [{ type: "A100", totalDevices: 4 }] },
      { id: "2", name: "gpu-b", clusterId: "cluster", gpuTypes: [{ type: "H100", totalDevices: 1 }] },
    ]);
    vi.spyOn(orgUnitService, "getProject").mockResolvedValue({
      id: "project",
      clusterId: "cluster",
      resources: [{ nodePool: { id: "2" } }],
    } as Project);
    await computeResourceCmp.setProps({ clusterId: "cluster" });
    await flushPromises();
    const select = computeResourceCmp.getComponent<typeof RunaiSelect>(".gpu-model-select");
    const options = () => select.props("options").map((option) => (typeof option === "object" ? option.value : option));
    expect(options()).toEqual(["any", "A100", "H100"]);
    await computeResourceCmp.setProps({ projectId: "project" });
    await flushPromises();
    expect(options()).toEqual(["any", "H100"]);
  });

  test("validates an asset against all pools in its selected scope", async () => {
    vi.spyOn(clusterService, "getNodepoolsMinimal").mockResolvedValue([
      {
        id: "1",
        name: "small",
        clusterId: "cluster",
        gpuTypes: [{ type: "A100", totalDevices: 4, gpuMemoryBytes: 40e9 }],
      },
      {
        id: "2",
        name: "large",
        clusterId: "cluster",
        gpuTypes: [{ type: "H100", totalDevices: 4, gpuMemoryBytes: 80e9 }],
      },
    ]);
    vi.spyOn(orgUnitService, "getProject").mockResolvedValue({
      id: "project",
      clusterId: "cluster",
      resources: [{ nodePool: { id: "1" } }],
    } as Project);
    const resourcesModel = {
      ...computeResourceCmp.props("resourcesModel"),
      gpuRequestType: GpuRequestType.Memory,
      gpuMemoryRequest: "60G",
    };
    await computeResourceCmp.setProps({ clusterId: "cluster", resourcesModel });
    await flushPromises();
    const request = computeResourceCmp.get(".gpu-memory-section .policy-quantity-input");
    expect(request.get("input").attributes("max")).toBe("80");
    await computeResourceCmp.setProps({ projectId: "project" });
    await flushPromises();
    expect(request.text()).toContain("Enter a value over 0, up to 40");
  });

  test("component will emit the correct data when receiving new data from the shm-toggle component", async () => {
    const shmToggleCmp = computeResourceCmp.findComponent<DefineComponent>("[aid=shm-toggle]");
    shmToggleCmp.trigger("click");
    await computeResourceCmp.vm.$nextTick();
    expect(computeResourceCmp.emitted("update-shm-request")).toBeTruthy();
    const expectedEmit: boolean[][] = [[true]];
    expect(computeResourceCmp.emitted("update-shm-request")).toEqual(expectedEmit);
  });
});
