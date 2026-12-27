/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { flushPromises, mount } from "@vue/test-utils";
import { describe, it, expect, vi } from "vitest";
import HybridComputeResourceSection from "./hybrid-compute-resource-section.vue";
import { QSelect, Quasar } from "quasar";
import { createTestingPinia } from "@pinia/testing";
import { setActivePinia } from "pinia";
import { DistributedFramework, type Toleration } from "@/swagger-models/assets-service-client";

import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import type { Project } from "@/swagger-models/org-unit-service-client";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { useClusterStore } from "@/stores/cluster.store";
import { isNewerVersion } from "@/utils/version.util";
import { GpuComputeMode } from "@/swagger-models/workloads-client";
import type { RunaiSelect } from "@/components/common/runai-select";
import { RunaiRadioOptions } from "@/components/common/runai-radio-options";
import { errorMessages } from "@/common/error-message.constant";
import { RunaiDropdown } from "@/components/common/runai-dropdown";
import { NodePoolsResourceSection } from "@/components/section/compute-resource-section/node-pools-resource-section";

const pinia = createTestingPinia({ createSpy: vi.fn });
setActivePinia(pinia);

describe("hybrid-compute-resource-section.vue", () => {
  const factory = (props = {}) =>
    mount(HybridComputeResourceSection, {
      global: {
        plugins: [Quasar],
      },
      props: {
        selectedName: "",
        workloadSpec: {},
        sectionDisabled: false,
        policy: {},
        nodePoolsResources: [],
        supportMultiFractionGpu: false,
        ...props,
      },
    });

  it("orders the visible compute subsections for inference and training", async () => {
    const wrapper = factory({ workloadSpec: { autoscaling: { minReplicas: 1 } }, supportTolerations: true });
    const labels = () => wrapper.findAll(".compute-subsection-header [aria-expanded]").map((head) => head.text());
    expect(labels()).toEqual([
      "Replica autoscaling",
      "CPU resources",
      "Extended resources",
      "Node affinity",
      "Tolerations",
    ]);
    await wrapper.setProps({ workloadSpec: {}, supportTolerations: false });
    expect(labels()).toEqual(["CPU resources", "Extended resources", "Node affinity"]);
  });

  it("opens CPU resources when a compute preset is applied and lets the user collapse it", async () => {
    const wrapper = factory({});
    const cpu = () => wrapper.get('[aria-label="CPU resources"]');
    const extended = () => wrapper.get('[aria-label="Extended resources"]');
    expect(cpu().attributes("aria-expanded")).toBe("false");
    await wrapper.setProps({
      selectedName: "Four cores",
      renderKey: "1",
      workloadSpec: { compute: { cpuCoreRequest: 4 } },
    });
    expect(cpu().attributes("aria-expanded")).toBe("true");
    expect(extended().attributes("aria-expanded")).toBe("false");
    await cpu().trigger("click");
    await wrapper.setProps({ workloadSpec: { compute: { cpuCoreRequest: 6 } } });
    expect(cpu().attributes("aria-expanded")).toBe("false");
    await wrapper.setProps({ renderKey: "2" });
    expect(cpu().attributes("aria-expanded")).toBe("true");
    wrapper.unmount();
  });

  it("accepts Any when devices are requested and no GPU types are available", async () => {
    const versionCheck = vi.mocked(useClusterStore().isClusterVersionSufficient).mockReturnValue(true);
    const wrapper = factory({ workloadSpec: { compute: { gpuDevicesRequest: 2 } } });
    const selector = wrapper.getComponent<typeof RunaiSelect>(".gpu-model-select");
    expect(selector.props("options")).toEqual([{ label: "Any", value: "any" }]);
    expect(selector.props("modelValue")).toBe("any");
    expect(await selector.getComponent(QSelect).vm.validate()).toBe(true);
    versionCheck.mockReset();
    wrapper.unmount();
  });

  it("shows the linked GPU type until the user explicitly overrides it, including Any", async () => {
    const wrapper = factory({ isLinked: true, linkedGpuType: "A100" });
    const selector = wrapper.getComponent<typeof RunaiSelect>(".gpu-model-select");
    expect(selector.props("modelValue")).toBe("A100");
    await selector.vm.$emit("update:model-value", "any");
    expect(wrapper.emitted("update")?.at(-1)?.[0]).toMatchObject({ gpuType: "any" });
    await wrapper.setProps({ workloadSpec: { gpuType: "any" } });
    expect(selector.props("modelValue")).toBe("any");
    await wrapper.setProps({ workloadSpec: { gpuType: "H100" } });
    expect(selector.props("modelValue")).toBe("H100");
    await wrapper.setProps({ workloadSpec: {}, isLinked: false });
    expect(selector.props("modelValue")).toBe("any");
    wrapper.unmount();
  });

  it("revalidates the same request when the GPU model, pools or project defaults change", async () => {
    const versionCheck = vi.mocked(useClusterStore().isClusterVersionSufficient).mockReturnValue(true);
    const pool = (id: string, type: string, gb: number) => ({
      id,
      name: id,
      clusterId: "cluster",
      gpuTypes: [{ type, totalDevices: 4, gpuMemoryBytes: gb * 1e9 }],
    });
    const pools = [pool("small", "A100", 40), pool("large", "H100", 80), pool("outside", "B200", 180)];
    const inventory = vi.spyOn(clusterService, "getNodepoolsMinimal").mockResolvedValue(pools);
    const project = vi.spyOn(orgUnitService, "getProject").mockResolvedValue({
      id: "project",
      clusterId: "cluster",
      resources: pools.map(({ id }) => ({ nodePool: { id } })),
      effective: { defaultNodePools: ["small"] },
    } as Project);
    const compute = { gpuRequestType: "memory", gpuMemoryRequest: "60G", gpuDevicesRequest: 2 } as const;
    const nodePools = ["small", "large"];
    const wrapper = factory({
      clusterId: "cluster",
      projectId: "project",
      nodePoolsResources: nodePools.map((value) => ({ value })),
      supportMultiFractionGpu: true,
      workloadSpec: { compute },
    });
    try {
      await flushPromises();
      const request = wrapper.get(".gpu-memory-section .policy-quantity-input");
      const message = "Enter a value over 0, up to 40";
      expect(request.text()).toContain(message);
      await wrapper.setProps({ workloadSpec: { compute, nodePools } });
      expect(request.text()).not.toContain(message);
      expect(request.get("input").attributes("max")).toBe("80");
      await wrapper.setProps({ workloadSpec: { compute, nodePools, gpuType: "A100" } });
      expect(request.text()).toContain(message);
      await wrapper.setProps({ workloadSpec: { compute, nodePools: ["large"] } });
      expect(request.text()).not.toContain(message);
      await wrapper.setProps({ workloadSpec: { compute, nodePools: ["small"] } });
      expect(request.text()).toContain(message);
      expect(request.get<HTMLInputElement>("input").element.value).toBe("60");
      await wrapper.setProps({ memoryNodePools: ["large"] });
      expect(request.text()).not.toContain(message);
      await wrapper.setProps({ memoryNodePools: [] });
      expect(request.text()).toContain(message);
    } finally {
      wrapper.unmount();
      versionCheck.mockReset();
      project.mockRestore();
      inventory.mockRestore();
    }
  });

  it("offers each exact model once across the accessible project pools", async () => {
    const inventory = vi.spyOn(clusterService, "getNodepoolsMinimal").mockResolvedValue([
      {
        id: "1",
        name: "mixed",
        clusterId: "cluster",
        gpuTypes: [
          { type: "A100", totalDevices: 4 },
          { type: "H100", totalDevices: 2 },
        ],
      },
      { id: "2", name: "other", clusterId: "cluster", gpuTypes: [{ type: "B200", totalDevices: 1 }] },
      { id: "3", name: "shared", clusterId: "cluster", gpuTypes: [{ type: "A100", totalDevices: 8 }] },
    ]);
    try {
      const wrapper = factory({
        clusterId: "cluster",
        nodePoolsResources: [{ value: "shared" }, { value: "mixed" }],
        workloadSpec: { nodePools: ["shared"] },
      });
      await flushPromises();
      const selector = wrapper.getComponent<typeof RunaiSelect>(".gpu-model-select");
      expect(selector.props("options")).toEqual([
        { label: "Any", value: "any" },
        { label: "A100", value: "A100", disable: false },
        { label: "H100", value: "H100", disable: false },
      ]);
      await selector.vm.$emit("update:model-value", "H100");
      expect(wrapper.emitted("update")?.at(-1)?.[0]).toEqual({ nodePools: ["shared", "mixed"], gpuType: "H100" });
      await wrapper.setProps({
        workloadSpec: { gpuType: "H100", nodePools: ["mixed"], recommendedGpuCapacityBytes: 80_000_000_000 },
      });
      expect(selector.props("modelValue")).toBe("H100");
      await selector.vm.$emit("update:model-value", "any");
      expect(wrapper.emitted("update")?.at(-1)?.[0]).toEqual({ nodePools: ["shared", "mixed"], gpuType: undefined });
      await wrapper.setProps({ workloadSpec: {}, nodePoolsResources: [{ value: "other" }] });
      expect(selector.props("options")).toEqual([
        { label: "Any", value: "any" },
        { label: "B200", value: "B200", disable: false },
      ]);
    } finally {
      inventory.mockRestore();
    }
  });

  it("intersects policy options with project membership, including CPU-only and ID-only pools", async () => {
    const inventory = vi.spyOn(clusterService, "getNodepoolsMinimal").mockResolvedValue([
      { id: "1", name: "allowed", clusterId: "cluster", gpuTypes: [{ type: "A100", totalDevices: 4 }] },
      { id: "2", name: "outside", clusterId: "cluster", gpuTypes: [{ type: "V100", totalDevices: 2 }] },
      { id: "3", name: "cpu", clusterId: "cluster" },
      { id: "4", name: "restricted", clusterId: "cluster", gpuTypes: [{ type: "H100", totalDevices: 1 }] },
    ]);
    const project = vi.spyOn(orgUnitService, "getProject").mockResolvedValue({
      id: "project",
      clusterId: "cluster",
      resources: [
        { nodePool: { id: "1" }, gpu: { limit: 0 } },
        { nodePool: { id: "3", name: "cpu" } },
        { nodePool: { id: "4" } },
      ],
    } as Project);
    try {
      const wrapper = factory({
        clusterId: "cluster",
        projectId: "project",
        nodePoolsResources: [{ value: "cpu" }, { value: "outside" }, { value: "allowed" }],
      });
      await flushPromises();
      const select = wrapper.getComponent<typeof RunaiSelect>(".gpu-model-select");
      expect(select.props("options")).toEqual([
        { label: "Any", value: "any" },
        { label: "A100", value: "A100", disable: false },
      ]);
      const menu = wrapper.getComponent(NodePoolsResourceSection).getComponent(RunaiDropdown);
      expect(menu.props("options")).toEqual([
        { id: "cpu", name: "cpu" },
        { id: "allowed", name: "allowed" },
      ]);
      await wrapper.setProps({ nodePoolsResources: [], policy: { rules: { nodePools: { options: [] } } } });
      expect(select.props("options")).toEqual([{ label: "Any", value: "any" }]);
      await wrapper.setProps({ policy: undefined });
      expect(select.props("options")).toEqual([
        { label: "Any", value: "any" },
        { label: "A100", value: "A100", disable: false },
        { label: "H100", value: "H100", disable: false },
      ]);
    } finally {
      project.mockRestore();
      inventory.mockRestore();
    }
  });

  it("ignores an earlier project response after switching projects", async () => {
    let finishPrevious!: (project: Project) => void;
    const previous = new Promise<Project>((resolve) => {
      finishPrevious = resolve;
    });
    const project = vi
      .spyOn(orgUnitService, "getProject")
      .mockReturnValueOnce(previous)
      .mockResolvedValue({ id: "current", clusterId: "cluster", resources: [{ nodePool: { id: "new" } }] } as Project);
    const inventory = vi.spyOn(clusterService, "getNodepoolsMinimal").mockResolvedValue([
      { id: "old", name: "old", clusterId: "cluster", gpuTypes: [{ type: "A100", totalDevices: 1 }] },
      { id: "new", name: "new", clusterId: "cluster", gpuTypes: [{ type: "H100", totalDevices: 1 }] },
    ]);
    const wrapper = factory({ clusterId: "cluster", projectId: "previous" });
    try {
      await wrapper.setProps({ projectId: "current" });
      await flushPromises();
      const selector = wrapper.getComponent<typeof RunaiSelect>(".gpu-model-select");
      const currentOptions = [
        { label: "Any", value: "any" },
        { label: "H100", value: "H100", disable: false },
      ];
      expect(selector.props("options")).toEqual(currentOptions);
      finishPrevious({ id: "previous", clusterId: "cluster", resources: [{ nodePool: { id: "old" } }] } as Project);
      await flushPromises();
      expect(selector.props("options")).toEqual(currentOptions);
      expect(inventory).toHaveBeenCalledTimes(1);
    } finally {
      wrapper.unmount();
      project.mockRestore();
      inventory.mockRestore();
    }
  });

  it("shows saved priorities during inventory loading and failure, then filters after retry", async () => {
    let rejectInventory!: (reason: Error) => void;
    const inventory = vi
      .spyOn(clusterService, "getNodepoolsMinimal")
      .mockImplementationOnce(
        () =>
          new Promise((_, reject) => {
            rejectInventory = reject;
          }),
      )
      .mockResolvedValue([
        { id: "1", name: "east", clusterId: "cluster", gpuTypes: [{ type: "H100", totalDevices: 1 }] },
        { id: "2", name: "west", clusterId: "cluster", gpuTypes: [{ type: "A100", totalDevices: 1 }] },
      ]);
    const saved = ["west", "east"];
    const wrapper = factory({
      clusterId: "cluster",
      nodePoolsResources: saved.map((value) => ({ value })),
      workloadSpec: { gpuType: "H100", nodePools: saved },
    });
    const visible = () => wrapper.findAll("tbody .pool-name").map((row) => row.text());
    try {
      await flushPromises();
      expect(visible()).toEqual(saved);
      rejectInventory(new Error("unavailable"));
      await flushPromises();
      expect(visible()).toEqual(saved);
      await wrapper.get('[role="status"] button').trigger("click");
      await flushPromises();
      expect(visible()).toEqual(["east"]);
      expect(wrapper.emitted("update")).toBeUndefined();
    } finally {
      wrapper.unmount();
      inventory.mockRestore();
    }
  });

  it.each([true, false])("recalculates priorities when applying a typed asset (inventory ready: %s)", async (ready) => {
    const pools = [
      { id: "1", name: "old", clusterId: "cluster", gpuTypes: [{ type: "A100", totalDevices: 1 }] },
      { id: "2", name: "new", clusterId: "cluster", gpuTypes: [{ type: "H100", totalDevices: 1 }] },
    ];
    let finish!: (result: typeof pools) => void;
    const inventory = vi.spyOn(clusterService, "getNodepoolsMinimal").mockImplementation(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );
    const project = vi.spyOn(orgUnitService, "getProject").mockResolvedValue({
      id: "project",
      clusterId: "cluster",
      resources: pools.map(({ id }) => ({ nodePool: { id } })),
    } as Project);
    const wrapper = factory({
      clusterId: "cluster",
      projectId: "project",
      workloadSpec: { gpuType: "H100", nodePools: ["old"] },
      renderKey: "1",
    });
    try {
      await flushPromises();
      if (ready) finish(pools);
      await flushPromises();
      expect(wrapper.emitted("update")).toBeUndefined();
      const assetSpec = { gpuType: "H100", nodePools: ["old"], compute: { gpuDevicesRequest: 0 } };
      await wrapper.setProps({ renderKey: "2", selectedName: "asset", workloadSpec: assetSpec });
      if (!ready) {
        expect(wrapper.emitted("update")).toBeUndefined();
        finish(pools);
      }
      await flushPromises();
      expect(wrapper.emitted("update")?.at(-1)?.[0]).toEqual({ ...assetSpec, nodePools: ["old", "new"] });
      await wrapper.setProps({ workloadSpec: { ...assetSpec, nodePools: ["old", "new"] } });
      expect(wrapper.findAll("tbody .pool-name").map((row) => row.text())).toEqual(["new"]);
      await wrapper.setProps({ renderKey: "3", policy: { rules: { nodePools: { canEdit: false } } } });
      expect(wrapper.emitted("update")).toHaveLength(1);
    } finally {
      wrapper.unmount();
      inventory.mockRestore();
      project.mockRestore();
    }
  });

  it("keeps only compatible pools available for a capacity-specific recommendation", async () => {
    const h100 = (gb: number) => ({ type: "H100", gpuMemoryBytes: gb * 1e9, totalDevices: 2 });
    const pools = [
      { id: "1", name: "small", clusterId: "cluster", gpuTypes: [h100(40)] },
      { id: "2", name: "large", clusterId: "cluster", gpuTypes: [h100(80)] },
      { id: "3", name: "mixed", clusterId: "cluster", gpuTypes: [h100(40), h100(80)] },
      { id: "4", name: "other", clusterId: "cluster", gpuTypes: [{ ...h100(80), type: "A100" }] },
      { id: "5", name: "restricted", clusterId: "cluster", gpuTypes: [h100(80)] },
    ];
    const inventory = vi.spyOn(clusterService, "getNodepoolsMinimal").mockResolvedValue(pools);
    const wrapper = factory({
      clusterId: "cluster",
      nodePoolsResources: pools.slice(0, 4).map(({ name }) => ({ value: name })),
      workloadSpec: { gpuType: "H100", recommendedGpuCapacityBytes: 80e9, nodePools: ["large"] },
    });
    try {
      await flushPromises();
      const saved = ["other", "small", "mixed"];
      expect(wrapper.vm.nodePoolsForGpuType("H100", saved, { defaults: { nodePools: saved } }, 80e9)).toEqual([
        "mixed",
        "large",
      ]);
      expect(wrapper.vm.nodePoolsForGpuType("H100", saved, undefined, 40e9)).toEqual(["small", "mixed"]);
      expect(wrapper.vm.nodePoolsForGpuType("H100", saved, undefined, 16e9)).toEqual([]);
      expect(wrapper.vm.nodePoolsForGpuType("H100", saved, { rules: { nodePools: { canEdit: false } } }, 80e9)).toBe(
        saved,
      );
      const section = wrapper.getComponent(NodePoolsResourceSection);
      expect(section.getComponent(RunaiDropdown).props("options")).toEqual([{ id: "mixed", name: "mixed" }]);
      section.vm.$emit("list-changed", ["small", "mixed", "large"]);
      expect(wrapper.emitted("update")?.at(-1)?.[0]).toMatchObject({ nodePools: ["mixed", "large"] });
    } finally {
      wrapper.unmount();
      inventory.mockRestore();
    }
  });

  it("uses unrestricted project pools for additions and preserves saved priorities when selecting a GPU", async () => {
    const pools = [
      { id: "1", name: "east", clusterId: "cluster", gpuTypes: [{ type: "H100", totalDevices: 1 }] },
      { id: "2", name: "west", clusterId: "cluster", gpuTypes: [{ type: "A100", totalDevices: 1 }] },
      { id: "3", name: "north", clusterId: "cluster", gpuTypes: [{ type: "H100", totalDevices: 1 }] },
      { id: "4", name: "outside", clusterId: "cluster", gpuTypes: [{ type: "B200", totalDevices: 1 }] },
    ];
    const inventory = vi.spyOn(clusterService, "getNodepoolsMinimal").mockResolvedValue(pools);
    const project = vi.spyOn(orgUnitService, "getProject").mockResolvedValue({
      id: "project",
      clusterId: "cluster",
      resources: pools.slice(0, 3).map(({ id }) => ({ nodePool: { id } })),
    } as Project);
    const saved = ["west", "east"];
    const wrapper = factory({ clusterId: "cluster", projectId: "project", workloadSpec: { nodePools: saved } });
    try {
      await flushPromises();
      const menu = wrapper.getComponent(NodePoolsResourceSection).getComponent(RunaiDropdown);
      expect(menu.props("options")).toEqual([{ id: "north", name: "north" }]);
      const selector = wrapper.getComponent<typeof RunaiSelect>(".gpu-model-select");
      await selector.vm.$emit("update:model-value", "H100");
      expect(wrapper.emitted("update")?.at(-1)?.[0]).toEqual({ gpuType: "H100", nodePools: [...saved, "north"] });
      await wrapper.setProps({ policy: { rules: { nodePools: { options: [] } } } });
      expect(menu.props("options")).toEqual([]);
      expect(selector.props("options")).toEqual([{ label: "Any", value: "any" }]);
    } finally {
      wrapper.unmount();
      inventory.mockRestore();
      project.mockRestore();
    }
  });

  it("keeps authorized named pools addable when GPU inventory is unavailable", async () => {
    const inventory = vi.spyOn(clusterService, "getNodepoolsMinimal").mockRejectedValue(new Error("unavailable"));
    const project = vi.spyOn(orgUnitService, "getProject").mockResolvedValue({
      id: "project",
      clusterId: "cluster",
      resources: [{ nodePool: { id: "1", name: "cpu" }, gpu: { limit: 0 } }],
    } as Project);
    try {
      const wrapper = factory({
        projectId: "project",
        clusterId: "cluster",
        workloadSpec: { gpuType: "H100", nodePools: ["gpu"] },
        nodePoolsResources: [{ value: "outside" }, { value: "cpu" }],
      });
      await flushPromises();
      expect(wrapper.get('[role="status"]').text()).toContain("GPU types couldn't be loaded.");
      expect(wrapper.getComponent(NodePoolsResourceSection).getComponent(RunaiDropdown).props("options")).toEqual([
        { id: "cpu", name: "cpu" },
      ]);
      expect(wrapper.emitted("update")).toBeUndefined();

      inventory.mockResolvedValue([]);
      await wrapper.get('[aid="retry-gpu-types"]').trigger("click");
      await flushPromises();
      expect(inventory).toHaveBeenCalledTimes(2);
      expect(project).toHaveBeenCalledTimes(1);
      expect(wrapper.find('[role="status"]').exists()).toBe(false);
    } finally {
      inventory.mockRestore();
      project.mockRestore();
    }
  });

  it("reorders the matching pools and preserves hidden priorities when removing or resetting rows", async () => {
    const names = ["first", "hidden", "second"];
    const workloadSpec = { nodePools: names, gpuType: "H100" };
    const inventory = vi.spyOn(clusterService, "getNodepoolsMinimal").mockResolvedValue(
      names.map((name) => ({
        id: name,
        name,
        clusterId: "cluster",
        gpuTypes: [{ type: name === "hidden" ? "A100" : "H100", totalDevices: 1 }],
      })),
    );
    try {
      const wrapper = factory({
        workloadSpec,
        clusterId: "cluster",
        nodePoolsResources: names.map((value) => ({ value })),
        policy: { defaults: { nodePools: names } },
      });
      await flushPromises();
      const updated = () => wrapper.emitted("update")?.at(-1)?.[0];
      const table = wrapper.get(".pool-card");
      expect(updated()).toBeUndefined();
      expect(table.find('[aid="pool-row-hidden"]').exists()).toBe(false);
      await table.get('button[aria-label^="Reorder second"]').trigger("keydown.up");
      expect(updated()).toEqual({ ...workloadSpec, nodePools: ["second", "hidden", "first"] });
      await table.get('button[aria-label="Remove first"]').trigger("click");
      expect(updated()).toEqual({ ...workloadSpec, nodePools: ["second", "hidden"] });
      expect(table.find('button[aria-label="Remove second"]').exists()).toBe(false);
      await table.get(".pool-toolbar button").trigger("click");
      expect(updated()).toEqual(workloadSpec);
      await wrapper.setProps({ workloadSpec: { ...workloadSpec, gpuType: "any" } });
      expect(table.findAll("tbody tr").map((row) => row.attributes("aid"))).toEqual(
        names.map((name) => "pool-row-" + name),
      );
    } finally {
      inventory.mockRestore();
    }
  });

  it.each([
    ["3.0.14", false],
    ["3.1", true],
    ["3.1.1", true],
  ] as const)("gates changes to GPU sharing on cluster version %s", (version, supported) => {
    const versionCheck = vi.mocked(useClusterStore().isClusterVersionSufficient);
    versionCheck.mockImplementation((id, required) => id === "cluster" && isNewerVersion(version, required));
    const wrapper = factory({ clusterId: "cluster", workloadSpec: { compute: { gpuDevicesRequest: 1 } } });
    try {
      expect(versionCheck).toHaveBeenCalledWith("cluster", "3.1");
      expect(wrapper.getComponent(RunaiRadioOptions).props("disable")).toBe(!supported);
      expect(wrapper.find('[role="note"]').exists()).toBe(!supported);
      expect(wrapper.emitted("update")).toBeUndefined();
    } finally {
      wrapper.unmount();
      versionCheck.mockReset();
    }
  });

  it("shows time-slicing implicitly and sends a user-selected mode", async () => {
    vi.mocked(useClusterStore().isClusterVersionSufficient).mockReturnValue(true);
    const compute = { gpuDevicesRequest: 1 };
    const wrapper = factory({ workloadSpec: { compute } });
    const radios = wrapper.findComponent(RunaiRadioOptions);
    expect(radios.props("modelValue")).toBe(GpuComputeMode.TimeSlicing);
    expect(wrapper.emitted("update")).toBeUndefined();
    await radios.vm.$emit("update:model-value", GpuComputeMode.SmSharing);
    expect(wrapper.emitted("update")?.at(-1)?.[0]).toEqual({
      compute: { ...compute, gpuComputeMode: GpuComputeMode.SmSharing },
    });
  });

  it("preselects and explains a single allowed sharing mode", () => {
    vi.mocked(useClusterStore().isClusterVersionSufficient).mockReturnValue(true);
    const wrapper = factory({
      workloadSpec: { compute: { gpuDevicesRequest: 1 } },
      policy: { rules: { compute: { gpuComputeMode: { options: [{ value: GpuComputeMode.SmSharing }] } } } },
    });
    const radios = wrapper.findComponent(RunaiRadioOptions);
    expect(radios.props("modelValue")).toBe(GpuComputeMode.SmSharing);
    expect(radios.props("disable")).toBe(true);
    expect(radios.props("disableTooltip")).toBe(errorMessages.CANT_BE_MODIFIED_POLICY);
    expect(wrapper.find('[role="note"]').exists()).toBe(false);
    expect(wrapper.emitted("update")?.at(-1)?.[0]).toEqual({
      compute: { gpuDevicesRequest: 1, gpuComputeMode: GpuComputeMode.SmSharing },
    });
  });

  it("renders correctly", () => {
    const wrapper = factory();
    expect(wrapper.exists()).toBe(true);
  });

  it("disables node affinity section when sectionDisabled is true", async () => {
    const wrapper = factory({ sectionDisabled: true });
    const nfSection = wrapper.findComponent({ name: "node-affinity" });

    expect(nfSection.vm.disabled).toBe(true);
  });

  it("emits load-section-templates event", async () => {
    const wrapper = factory();
    await wrapper.findComponent({ name: "hybrid-section-wrapper" }).vm.$emit("load-section-templates");
    expect(wrapper.emitted("load-section-templates")).toBeTruthy();
  });

  it("emits clear event", async () => {
    const wrapper = factory();
    await wrapper.findComponent({ name: "hybrid-section-wrapper" }).vm.$emit("clear");
    expect(wrapper.emitted("clear")).toBeTruthy();
  });

  it("emits reset event", async () => {
    const wrapper = factory();
    await wrapper.findComponent({ name: "hybrid-section-wrapper" }).vm.$emit("reset");
    expect(wrapper.emitted("reset")).toBeTruthy();
  });

  it("updates tolerations", async () => {
    const wrapper = factory();
    const tolerations: Toleration[] = [{ key: "key1", operator: "Equal", value: "value1", effect: "NoSchedule" }];
    await wrapper.vm.updateTolerations(tolerations);
    expect(wrapper.emitted("update")?.[0]?.[0]).toEqual({ tolerations: tolerations });
  });

  it("updates largeShmRequest", async () => {
    const wrapper = factory();
    await wrapper.vm.updateLargeShmRequest(true);
    expect(wrapper.emitted("update")?.[0]?.[0]).toEqual({ compute: { largeShmRequest: true } });
  });

  it("shows GPU resources section and summary for a GPU request", () => {
    const wrapper = factory({ workloadSpec: { compute: { gpuDevicesRequest: 1 } } });
    expect(wrapper.findComponent({ name: "gpu-resources-section" }).exists()).toBe(true);
    expect(wrapper.findComponent({ name: "gpu-resources-summary" }).exists()).toBe(true);
  });

  it("hides GPU resources section and summary when hideGpuResources is true", () => {
    const wrapper = factory({ hideGpuResources: true });
    expect(wrapper.findComponent({ name: "gpu-resources-section" }).exists()).toBe(false);
    expect(wrapper.findComponent({ name: "gpu-resources-summary" }).exists()).toBe(false);
  });

  describe("segment size", () => {
    it("shows the input for PyTorch worker specifications", () => {
      const wrapper = factory({
        workloadSpec: {
          distributedFramework: DistributedFramework.PyTorch,
          numWorkers: 4,
          segmentSize: 2,
        },
      });
      const segmentSizeInput = wrapper.findComponent({ name: "distributed-segment-size-input" });
      const workersInput = wrapper.findComponent({ name: "workers-input" });
      const gpuResources = wrapper.findComponent({ name: "gpu-resources-section" });
      const workerElasticity = wrapper.findComponent({ name: "worker-elasticity-section" });

      expect(segmentSizeInput.exists()).toBe(true);
      expect(segmentSizeInput.props("segmentSize")).toBe(2);
      expect(
        segmentSizeInput.element.compareDocumentPosition(gpuResources.element) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).not.toBe(0);
      expect(
        workersInput.element.compareDocumentPosition(segmentSizeInput.element) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).not.toBe(0);
      expect(
        segmentSizeInput.element.compareDocumentPosition(workerElasticity.element) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).not.toBe(0);
    });

    it("keeps segment size available when a PyTorch worker count is cleared", () => {
      const wrapper = factory({
        workloadSpec: { distributedFramework: DistributedFramework.PyTorch, numWorkers: null },
      });
      expect(wrapper.findComponent({ name: "distributed-segment-size-input" }).exists()).toBe(true);
      expect(wrapper.findComponent({ name: "worker-elasticity-section" }).exists()).toBe(false);
    });

    it("does not show the input for other distributed frameworks", () => {
      const wrapper = factory({
        workloadSpec: {
          distributedFramework: DistributedFramework.Tf,
          numWorkers: 4,
        },
      });

      expect(wrapper.findComponent({ name: "distributed-segment-size-input" }).exists()).toBe(false);
    });

    it("does not show the input when the specification has no workers", () => {
      const wrapper = factory({
        workloadSpec: {
          distributedFramework: DistributedFramework.PyTorch,
        },
      });

      expect(wrapper.findComponent({ name: "distributed-segment-size-input" }).exists()).toBe(false);
    });

    it("updates segmentSize without changing the rest of the specification", async () => {
      const workloadSpec = {
        distributedFramework: DistributedFramework.PyTorch,
        numWorkers: 4,
        segmentSize: null,
      };
      const wrapper = factory({ workloadSpec });

      await wrapper.findComponent({ name: "distributed-segment-size-input" }).vm.$emit("update", 2);

      expect(wrapper.emitted("update")?.[0]?.[0]).toEqual({ ...workloadSpec, segmentSize: 2 });
    });
  });
});
