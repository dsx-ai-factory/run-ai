/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { VueWrapper } from "@vue/test-utils";
import { mount } from "@vue/test-utils";
import WorkloadCreationDrawer from "./workload-creation-drawer.vue";
import { WorkloadCreationDrawerEntities, ExtendedSections } from "@/models/workload-creation-drawer-model";
import { describe, expect, it, afterEach, vi, afterAll, beforeEach } from "vitest";
import { Quasar } from "quasar";
import { setActivePinia } from "pinia";
import { createTestingPinia } from "@pinia/testing";

import { computeResourceService } from "@/services/control-plane/compute-resource.service/compute-resource.service";
import { workloadCreationDrawerMock } from "./workload-creation-drawer.mock";
import { dataSourceService } from "@/services/control-plane/data-source.service/data-source.service";
import { AssetKind, type ComputeAssetSpec } from "@/swagger-models/assets-service-client";
import { workloadHybridUtil } from "@/utils/workload-hybrid.util/workload-hybrid.util";

vi.mock("@/services/control-plane/compute-resource.service/compute-resource.service");

const pinia = createTestingPinia({ createSpy: vi.fn });
setActivePinia(pinia);

describe("workload-creation-drawer.vue", () => {
  let wrapper: VueWrapper<InstanceType<typeof WorkloadCreationDrawer>>;

  const computeListSpy = vi
    .spyOn(computeResourceService, "list")
    .mockResolvedValue(workloadCreationDrawerMock.computeList);
  const dataListSpy = vi.spyOn(dataSourceService, "list").mockResolvedValue(workloadCreationDrawerMock.dataSourceList);

  const createComponent = (propsData = {}) => {
    wrapper = mount(WorkloadCreationDrawer, {
      plugins: [Quasar],
      props: {
        isOpen: true,
        complyTo: {},
        entity: WorkloadCreationDrawerEntities.Compute,
        ...propsData,
      },
      global: {
        stubs: {
          QDrawer: true,
        },
      },
    });
  };

  beforeEach(() => {
    createComponent();
  });

  afterEach(() => {
    wrapper.unmount();
  });

  afterAll(() => {
    computeListSpy.mockClear();
    dataListSpy.mockClear();
  });

  it("emits close event when closeDrawer is called", async () => {
    wrapper.vm.closeDrawer();
    expect(wrapper.emitted().close).toBeTruthy();
  });

  it("opens policy section correctly", async () => {
    wrapper.vm.openPolicySection("item1");
    expect(wrapper.vm.itemId).toBe("item1");
    expect(wrapper.vm.displayedSection).toBe(ExtendedSections.POLICY);
  });

  it("opens details section correctly", async () => {
    wrapper.vm.openDetailsSection("item2");
    expect(wrapper.vm.itemId).toBe("item2");
    expect(wrapper.vm.displayedSection).toBe(ExtendedSections.DETAILS);
  });

  it("resets selected items when resetSelectedItems is called", async () => {
    wrapper.vm.selectedItems = [{ id: "item1", name: "Item 1", kind: AssetKind.Git }];
    wrapper.vm.resetSelectedItems();
    expect(wrapper.vm.selectedItems).toEqual([]);
  });

  it("loads entities correctly", async () => {
    await wrapper.vm.loadEntities();
    expect(wrapper.vm.loadedItems[WorkloadCreationDrawerEntities.Compute]).toEqual(
      workloadCreationDrawerMock.computesItems,
    );
  });

  it("handles selection correctly", async () => {
    wrapper.vm.onSelection({ id: "item1", name: "Item 1", kind: AssetKind.Git });
    expect(wrapper.emitted().select).toBeTruthy();
  });

  it("handles multi-selection correctly", async () => {
    createComponent({ entity: WorkloadCreationDrawerEntities.DataSource });
    wrapper.vm.onSelection({ id: "item1", name: "Item 1", kind: AssetKind.Git });
    wrapper.vm.onSelection({ id: "item2", name: "Item 2", kind: AssetKind.Git });
    wrapper.vm.onMultiSelection();
    expect(wrapper.emitted()["select-multiple"]).toBeTruthy();
  });
});

describe("saved compute resource subtitles", () => {
  const asset = workloadCreationDrawerMock.computeList[1];
  it("shows a concise GPU model under the name and keeps the full type and description in details", () => {
    const gpuType = "NVIDIA-A100-SXM4-40GB";
    const [typed, untyped] = workloadHybridUtil.computeListToDrawerItems([
      { ...asset, meta: { ...asset.meta, description: "Training" }, spec: { ...asset.spec, gpuType } },
      asset,
    ]);
    expect(typed.description).toBe("2 A100 GPUs, 0.2 cores, 200 MB");
    expect(typed.details).toContainEqual({ title: "GPU type", content: [gpuType] });
    expect(typed.details).toContainEqual({ title: "Description", content: ["Training"] });
    expect(untyped.details.some((detail) => detail.title === "GPU type")).toBe(false);
  });

  it.each<[ComputeAssetSpec, string]>([
    [{ gpuDevicesRequest: 0, gpuType: "L4", cpuCoreRequest: 0.1, cpuMemoryRequest: "100M" }, "L4, 0.1 cores, 100 MB"],
    [{ gpuDevicesRequest: 1, gpuType: "any" }, "1 GPU"],
    [{ gpuDevicesRequest: 2, gpuType: null }, "2 GPUs"],
    [{ gpuDevicesRequest: 1, gpuRequestType: "portion", gpuPortionRequest: 0.2 }, "1 GPU 20% per device"],
    [
      {
        gpuDevicesRequest: 2,
        gpuType: "H100",
        gpuRequestType: "portion",
        gpuMemoryPortionRequest: 0.5,
        cpuMemoryRequest: "0.1G",
      },
      "2 H100 GPUs 50% per device, 100 MB",
    ],
    [
      {
        gpuDevicesRequest: 1,
        gpuRequestType: "memory",
        gpuMemoryRequest: "500M",
        cpuCoreRequest: 1,
        cpuMemoryRequest: "1000M",
      },
      "1 GPU 500 MB per device, 1 core, 1 GB",
    ],
    [
      { gpuDevicesRequest: 2, gpuType: "A100", cpuCoreRequest: 4, cpuMemoryRequest: "16G" },
      "2 A100 GPUs, 4 cores, 16 GB",
    ],
    [{ gpuDevicesRequest: 0, gpuPortionRequest: 0.5, cpuCoreRequest: 0, cpuMemoryRequest: "0M" }, ""],
    [{ cpuCoreRequest: 1, cpuMemoryRequest: "unknown" }, "1 core"],
  ])("formats the requested resources in %j", (spec, expected) => {
    const [item] = workloadHybridUtil.computeListToDrawerItems([{ ...asset, spec }]);
    expect(item.description).toBe(expected);
    expect(item.recommendation).toBeFalsy();
  });
});
