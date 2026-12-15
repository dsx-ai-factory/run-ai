/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { VueWrapper } from "@vue/test-utils";
import { flushPromises, mount } from "@vue/test-utils";
import ComputeCreateForm from "./compute-resource-create-form.vue";
import { RunaiSelect } from "@/components/common/runai-select";
import { afterEach, beforeEach, describe, expect, test, vi, type MockedFunction } from "vitest";
import type { DefineComponent } from "vue";
import { setActivePinia } from "pinia";
import { createTestingPinia } from "@pinia/testing";
import { Quasar } from "quasar";
import { GpuComputeMode, GpuRequestType, Scope } from "@/swagger-models/assets-service-client";
import type { IProjectSectionModel } from "@/models/project.model";
import { assetService } from "@/services/control-plane/asset.service/asset.service";
import type { IUIComputeResourceCreation } from "@/models/compute-resource.model";
import { computeResourceService } from "@/services/control-plane/compute-resource.service/compute-resource.service";
import { orgTreeService } from "@/services/control-plane/rbac/org-tree.service/org-tree.service";
import { orgTreeServiceMock } from "@/services/control-plane/rbac/org-tree.service/org-tree.service.mock";
import { useClusterStore } from "@/stores/cluster.store";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { projectsMock } from "@/components/project/project-modal/project-modal.mock";

vi.mock("@/services/control-plane/asset.service/asset.service");

const pinia = createTestingPinia({ createSpy: vi.fn });

setActivePinia(pinia);

const validComputeModel: IUIComputeResourceCreation = {
  meta: {
    name: "test-101-name",
    scope: Scope.Project,
    projectId: 25,
  },
  spec: {
    gpuDevicesRequest: 1,
    gpuRequestType: GpuRequestType.Portion,
    gpuPortionRequest: 0.8,
    gpuPortionLimit: 0.8,
    cpuCoreRequest: 0.08,
    cpuMemoryRequest: "80M",
    largeShmRequest: false,
  },
};
describe("compute-resource-create-form.vue", () => {
  let computeCreateFormCmp: VueWrapper<InstanceType<typeof ComputeCreateForm>>;

  const mockIsExist = assetService.isExist as MockedFunction<typeof assetService.isExist>;

  const emptyComputeModel: IUIComputeResourceCreation = computeResourceService.getEmptyComputeResourceModel();

  const spyGetOrgTree = vi.spyOn(orgTreeService, "getOrgTree");
  const getProject = vi.spyOn(orgUnitService, "getProject");

  let clusterStore = useClusterStore(pinia);
  beforeEach(() => {
    spyGetOrgTree.mockReturnValue(orgTreeServiceMock.orgTree);
    getProject.mockResolvedValue({ ...projectsMock[0], resources: [] });
    clusterStore = useClusterStore(pinia);
    clusterStore.$patch({ currentCluster: { uuid: "34234-322-sdfs323" } });
    clusterStore.isClusterVersionSufficient = vi.fn().mockReturnValue(true);
    clusterStore.isAllClustersSupportSpecificVersion = vi.fn().mockReturnValue(true);

    computeCreateFormCmp = mount(ComputeCreateForm, {
      global: {
        plugins: [Quasar, pinia],
        mocks: {
          $route: {
            query: "",
          },
        },
      },
      props: {
        submitting: false,
        initialModel: emptyComputeModel as IUIComputeResourceCreation,
        isScopeSelectable: true,
      },
    });
    computeCreateFormCmp.vm.$q.notify = vi.fn(); // disabling notify to prevent it from failing tests
  });
  afterEach(() => {
    vi.clearAllMocks();
    vi.resetAllMocks();
  });

  test("component is loading properly", () => {
    expect(computeCreateFormCmp.html()).toContain("Compute resource");
    expect(computeCreateFormCmp.classes()).toContain("compute-resource-create-form");
  });

  test("form validation should fail when name is invalid", async () => {
    validComputeModel.meta.name = "";
    await computeCreateFormCmp.setData({ computeModel: validComputeModel });
    expect(await computeCreateFormCmp.vm.validate()).toBe(false);

    validComputeModel.meta.name = "1-3";
    await computeCreateFormCmp.setData({ computeModel: validComputeModel });
    expect(await computeCreateFormCmp.vm.validate()).toBe(false);

    validComputeModel.meta.name = "test-name-101";
    await computeCreateFormCmp.setData({ computeModel: validComputeModel });
    expect(await computeCreateFormCmp.vm.validate()).toBe(true);
  });

  test("updates the projectId & scope in the model when a new projectId & scope are emitted by project-section", async () => {
    const newScope: IProjectSectionModel = {
      scope: Scope.Project,
      projectId: 12,
    };
    const scopeSectionCmp = computeCreateFormCmp.findComponent<DefineComponent>("[aid='runai-scope-section']");
    scopeSectionCmp.vm.$emit("changed-scope", newScope);
    await computeCreateFormCmp.vm.$nextTick();
    expect(computeCreateFormCmp.vm.computeModel.meta.projectId).toBe(newScope.projectId);
    expect(computeCreateFormCmp.vm.computeModel.meta.scope).toBe(newScope.scope);
  });

  test("failing to submit the form when button is clicked and the form is invalid", async () => {
    // selecting scope so the rest of the form apears
    await computeCreateFormCmp.setData({
      computeModel: {
        meta: { ...computeCreateFormCmp.vm.computeModel.meta, scope: Scope.Project, projectId: 1 },
        spec: computeCreateFormCmp.vm.computeModel.spec,
      },
    });
    await computeCreateFormCmp.vm.$nextTick();

    // trigger submit
    computeCreateFormCmp.find("[aid=form-create-compute-btn]").trigger("click");

    expect(computeCreateFormCmp.emitted("submit")).toBeFalsy();
  });

  test("successfuly submitting the form when button is clicked and the form is valid", async () => {
    mockIsExist.mockResolvedValue(false);
    const validModel: IUIComputeResourceCreation = {
      meta: {
        name: "test-101-name",
        scope: Scope.Project,
        projectId: 25,
      },
      spec: {
        gpuDevicesRequest: 1,
        gpuRequestType: GpuRequestType.Portion,
        gpuPortionRequest: 0.8,
        gpuPortionLimit: 0.8,
        cpuCoreRequest: 0.08,
        cpuMemoryRequest: "80M",
        largeShmRequest: false,
      },
    };
    await computeCreateFormCmp.setData({ computeModel: validModel });
    await flushPromises();
    computeCreateFormCmp.find("[aid=form-create-compute-btn]").trigger("click");
    await flushPromises();
    await computeCreateFormCmp.vm.$nextTick();
    expect(computeCreateFormCmp.emitted().submit).toBeTruthy();
  });

  test.each([
    { name: "edited", devices: 1, request: 0.25, limit: 0.75, requestType: GpuRequestType.Portion },
    { name: "cleared", devices: 2, request: undefined, limit: undefined, requestType: undefined },
  ])(
    "submits $name memory portions without stale response aliases",
    async ({ devices, request, limit, requestType }) => {
      vi.spyOn(computeCreateFormCmp.vm, "validate").mockResolvedValue(true);
      const model = {
        meta: { name: "compute-alias-test", scope: Scope.Project, projectId: 25 },
        spec: {
          gpuDevicesRequest: 1,
          gpuRequestType: GpuRequestType.Portion,
          gpuPortionRequest: 0.5,
          gpuPortionLimit: 0.5,
          gpuMemoryPortionRequest: 0.5,
          gpuMemoryPortionLimit: 0.5,
          gpuComputeMode: GpuComputeMode.SmSharing,
          cpuCoreRequest: 2,
        },
      };
      await computeCreateFormCmp.setData({ computeModel: model });
      computeCreateFormCmp.vm.updateResourceSectionModel({
        gpuDevicesRequest: devices,
        gpuRequestType: requestType,
        gpuPortionRequest: request,
        gpuPortionLimit: limit,
        cpuCore: { request: 2 },
        cpuMemory: {},
      });
      await computeCreateFormCmp.vm.save();

      const submitted = computeCreateFormCmp.emitted<[IUIComputeResourceCreation]>("submit")?.[0][0];
      expect(submitted?.spec).toMatchObject({
        gpuDevicesRequest: devices,
        gpuPortionRequest: request,
        gpuPortionLimit: limit,
        gpuComputeMode: GpuComputeMode.SmSharing,
        cpuCoreRequest: 2,
      });
      expect(submitted?.spec).not.toHaveProperty("gpuMemoryPortionRequest");
      expect(submitted?.spec).not.toHaveProperty("gpuMemoryPortionLimit");
    },
  );

  test.each([
    { mode: "create", saved: undefined, selection: "Tesla-V100" },
    { mode: "edit", saved: "NVIDIA-A100-SXM4-40GB", selection: null },
  ])("submits the GPU type selected on $mode", async ({ mode, saved, selection }) => {
    const clusterId = "cluster-1";
    const loadPools = vi.spyOn(clusterService, "getNodepoolsMinimal").mockResolvedValueOnce([
      {
        id: "pool-1",
        name: "default",
        clusterId,
        gpuTypes: [{ type: "Tesla-V100", gpuMemoryBytes: 16_000_000_000, totalDevices: 1 }],
      },
    ]);
    vi.spyOn(computeCreateFormCmp.vm, "validate").mockResolvedValue(true);
    try {
      await computeCreateFormCmp.setProps({ isEditMode: mode === "edit" });
      await computeCreateFormCmp.setData({
        computeModel: {
          meta: { name: "gpu-compute", scope: Scope.Cluster, clusterId },
          spec: { gpuDevicesRequest: 1, gpuType: saved },
        },
      });
      await flushPromises();

      const resources = computeCreateFormCmp.get(".compute-resource-section-layout .left-panel .runai-section");
      expect(computeCreateFormCmp.findAll("[aid='compute-resource-gpu-type']")).toHaveLength(1);
      expect(resources.text()).toMatch(/Set the resources.*GPU type.*GPU devices/s);
      expect(computeCreateFormCmp.get("[aid='compute-resource-gpu-type']").text()).toContain(saved ?? "Any");
      const picker = computeCreateFormCmp
        .findAllComponents(RunaiSelect)
        .find((select) => select.props("label") === "GPU type");
      if (!picker) throw new Error("GPU type select component missing");
      expect(picker.props("modelValue")).toBe(saved ?? null);
      expect(picker.props("options")).toContainEqual({ label: "Any", value: null });
      expect(picker.props("options")).toContainEqual({ label: "Tesla-V100", value: "Tesla-V100" });
      if (saved) expect(picker.props("options")).toContainEqual({ label: saved, value: saved });

      picker.vm.$emit("update:model-value", selection);
      await computeCreateFormCmp.vm.save();
      const submitted = computeCreateFormCmp.emitted<[IUIComputeResourceCreation]>("submit")?.[0][0];
      expect(submitted?.spec).toMatchObject({ gpuType: selection, gpuDevicesRequest: 1 });
    } finally {
      loadPools.mockRestore();
    }
  });

  test.each([
    { destinationType: "L4", failed: false, expected: null },
    { destinationType: "H100", failed: false, expected: "H100" },
    { destinationType: "L4", failed: true, expected: "H100" },
  ])(
    "clears a selected GPU type only on confirmed incompatibility ($destinationType, inventory failed: $failed)",
    async ({ destinationType, failed, expected }) => {
      const inventory = [
        { clusterId: "cluster", id: "a", name: "a", gpuTypes: [{ type: "H100", totalDevices: 1 }] },
        { clusterId: "cluster", id: "b", name: "b", gpuTypes: [{ type: destinationType, totalDevices: 1 }] },
      ];
      const pools = vi.spyOn(clusterService, "getNodepoolsMinimal").mockResolvedValue(inventory);
      getProject.mockImplementation(async (id) => ({
        ...projectsMock[0],
        clusterId: "cluster",
        resources: [{ ...projectsMock[0].resources[0], nodePool: { id: id === "1" ? "a" : "b", name: "pool" } }],
      }));
      mockIsExist.mockResolvedValue(false);
      try {
        await computeCreateFormCmp.setData({
          computeModel: {
            meta: { name: "gpu-compute", scope: Scope.Project, projectId: 1 },
            spec: { gpuDevicesRequest: 0, cpuCoreRequest: 1, cpuMemoryRequest: "80M" },
          },
        });
        await flushPromises();
        expect(computeCreateFormCmp.vm.gpuTypes).toEqual(["H100"]);
        const picker = computeCreateFormCmp
          .findAllComponents(RunaiSelect)
          .find((select) => select.props("label") === "GPU type");
        if (!picker) throw new Error("GPU type select component missing");
        picker.vm.$emit("update:model-value", "H100");
        await flushPromises();
        expect(computeCreateFormCmp.vm.computeModel.spec.gpuType).toBe("H100");
        expect(computeCreateFormCmp.text()).toContain("Enter a value above 0");
        await computeCreateFormCmp.vm.save();
        expect(computeCreateFormCmp.emitted("submit")).toBeUndefined();
        let finish!: () => void;
        pools.mockImplementationOnce(async () => {
          await new Promise<void>((resolve) => {
            finish = resolve;
          });
          if (failed) throw new Error("Inventory unavailable");
          return inventory;
        });
        const scope = computeCreateFormCmp.findComponent<DefineComponent>("[aid='runai-scope-section']");
        scope.vm.$emit("changed-scope", { scope: Scope.Project, projectId: 25 });
        await flushPromises();
        await computeCreateFormCmp.vm.save();
        expect(computeCreateFormCmp.emitted("submit")).toBeUndefined();
        finish();
        await flushPromises();
        const option = failed ? "H100" : destinationType;
        expect(computeCreateFormCmp.vm.gpuTypeOptions).toEqual([
          { label: "Any", value: null },
          { label: option, value: option },
        ]);
        if (failed) expect(picker.props("hint")).toBe("GPU types could not be loaded");
        if (expected) {
          await computeCreateFormCmp.get('input[aid="gpu-devices-input"]').setValue("1");
          await flushPromises();
        }
        expect(computeCreateFormCmp.text()).not.toContain("Enter a value above 0");
        await computeCreateFormCmp.vm.save();
        const submitted = computeCreateFormCmp.emitted<[IUIComputeResourceCreation]>("submit")?.[0][0];
        expect(submitted?.meta.projectId).toBe(25);
        expect(submitted?.spec).toMatchObject({ gpuType: expected, gpuDevicesRequest: expected ? 1 : 0 });
      } finally {
        pools.mockRestore();
      }
    },
  );

  test("isExists is called when submitting the form", async () => {
    mockIsExist.mockResolvedValue(false);
    const validModel: IUIComputeResourceCreation = {
      meta: {
        name: "test-101-name",
        scope: Scope.Project,
        projectId: 25,
        clusterId: null,
      },
      spec: {
        gpuDevicesRequest: 1,
        gpuRequestType: GpuRequestType.Portion,
        gpuPortionRequest: 0.8,
        gpuPortionLimit: 0.8,
        cpuCoreRequest: 0.08,
        cpuMemoryRequest: "80M",
        largeShmRequest: false,
      },
    };
    await computeCreateFormCmp.setData({ computeModel: validModel });
    computeCreateFormCmp.find("[aid=form-create-compute-btn]").trigger("click");
    await flushPromises();
    expect(mockIsExist).toHaveBeenLastCalledWith("compute", validModel.meta.name, {
      scopeType: Scope.Project,
      scopeId: "25",
    });
  });
});
