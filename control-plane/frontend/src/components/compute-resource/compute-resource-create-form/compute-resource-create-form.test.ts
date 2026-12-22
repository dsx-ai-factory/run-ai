/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { VueWrapper } from "@vue/test-utils";
import { flushPromises, mount } from "@vue/test-utils";
import ComputeCreateForm from "./compute-resource-create-form.vue";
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
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import type { Department, Project } from "@/swagger-models/org-unit-service-client";
import { useAuthStore } from "@/stores/auth.store";
import { useClusterStore } from "@/stores/cluster.store";
import type { RunaiSelect } from "@/components/common/runai-select";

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

  let clusterStore = useClusterStore(pinia);
  beforeEach(() => {
    spyGetOrgTree.mockReturnValue(orgTreeServiceMock.orgTree);
    useAuthStore(pinia).$patch({ orgUnits: orgTreeServiceMock.orgUnits });
    const clusterId = orgTreeServiceMock.orgTree.children[0].id;
    vi.spyOn(orgUnitService, "getProject").mockResolvedValue({
      id: "25",
      clusterId,
      resources: [{ nodePool: { id: "pool" } }],
    } as Project);
    vi.spyOn(clusterService, "getNodepoolsMinimal").mockResolvedValue([
      { id: "pool", name: "gpu", clusterId, gpuTypes: [{ type: "NVIDIA-H100", totalDevices: 4 }] },
    ]);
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
    computeCreateFormCmp.unmount();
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

  test.each([
    { edit: false, gpuType: undefined, request: "60G" },
    { edit: true, gpuType: undefined, request: "60000M" },
    { edit: false, gpuType: "A100", request: "60000M" },
    { edit: true, gpuType: "A100", request: "60G" },
  ])(
    "waits for project GPU memory before submitting $request (edit=$edit, GPU=$gpuType)",
    async ({ edit, gpuType, request }) => {
      const form = computeCreateFormCmp;
      const clusterId = orgTreeServiceMock.orgTree.children[0].id;
      mockIsExist.mockResolvedValue(false);
      vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([
        { id: "pool", clusterId, name: "gpu", gpuTypes: [{ type: "A100", totalDevices: 1, gpuMemoryBytes: 40e9 }] },
      ]);
      let finish!: (project: Project) => void;
      vi.mocked(orgUnitService.getProject).mockReturnValueOnce(
        new Promise<Project>((resolve) => {
          finish = resolve;
        }),
      );
      await form.setProps({ isEditMode: edit });
      await form.setData({
        computeModel: {
          meta: validComputeModel.meta,
          spec: {
            gpuType,
            gpuDevicesRequest: 1,
            gpuRequestType: GpuRequestType.Memory,
            gpuMemoryRequest: request,
            cpuCoreRequest: 1,
            cpuMemoryRequest: "80M",
          },
        },
      });
      await flushPromises();
      expect(form.vm.gpuTypesLoading).toBe(true);
      await form.vm.save();
      expect(form.emitted("submit")).toBeUndefined();

      finish({ id: "25", clusterId, resources: [{ nodePool: { id: "pool" } }] } as Project);
      await flushPromises();
      await form.vm.save();
      expect(form.emitted("submit")).toBeUndefined();
      expect(form.text()).toContain("Enter a value over 0, up to 40");

      await form.get('input[aid="gpu-request-input"]').setValue(request.endsWith("M") ? "40000" : "40");
      await flushPromises();
      await form.vm.save();
      expect(form.emitted("submit")).toHaveLength(1);
    },
  );

  test.each(["scope", "GPU model", "device count"])(
    "discards stale memory validation when the %s changes during submission",
    async (change) => {
      const form = computeCreateFormCmp;
      const clusterId = orgTreeServiceMock.orgTree.children[0].id;
      mockIsExist.mockResolvedValue(false);
      vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([
        {
          id: "pool",
          clusterId,
          name: "gpu",
          gpuTypes: [{ type: "A100", totalDevices: 2, maxDevicesPerNode: 2, gpuMemoryBytes: 40e9 }],
        },
        { id: "large", clusterId, name: "large", gpuTypes: [{ type: "H100", totalDevices: 1, gpuMemoryBytes: 80e9 }] },
      ]);
      await form.setData({
        computeModel: {
          meta: { name: "scope-change", scope: Scope.Cluster, clusterId },
          spec: {
            gpuDevicesRequest: 1,
            gpuRequestType: GpuRequestType.Memory,
            gpuMemoryRequest: "60G",
            cpuCoreRequest: 1,
            cpuMemoryRequest: "80M",
          },
        },
      });
      await flushPromises();
      const request = () => form.get('input[aid="gpu-request-input"]').attributes("max");
      expect(request()).toBe("80");
      let finish!: (success: boolean) => void;
      vi.spyOn(form.vm, "validate").mockReturnValueOnce(
        new Promise<boolean>((resolve) => {
          finish = resolve;
        }),
      );
      const saving = form.vm.save();
      await flushPromises();
      if (change === "scope") {
        form.vm.updateScope({ scope: Scope.Project, projectId: 25 });
      } else {
        form.vm.updateResourceSectionModel({
          ...form.vm.resourceSectionModel,
          ...(change === "GPU model" ? { gpuType: "A100" } : { gpuDevicesRequest: 2 }),
        });
      }
      await flushPromises();
      expect(request()).toBe("40");
      finish(true);
      await saving;
      expect(form.emitted("submit")).toBeUndefined();
    },
  );

  test("allows a memory request at the fallback maximum once inventory returns without capacity", async () => {
    mockIsExist.mockResolvedValue(false);
    await computeCreateFormCmp.setData({
      computeModel: {
        meta: validComputeModel.meta,
        spec: {
          gpuDevicesRequest: 1,
          gpuRequestType: GpuRequestType.Memory,
          gpuMemoryRequest: "1000G",
          cpuCoreRequest: 1,
          cpuMemoryRequest: "80M",
        },
      },
    });
    await flushPromises();
    await computeCreateFormCmp.vm.save();
    expect(computeCreateFormCmp.emitted("submit")).toHaveLength(1);
  });

  test("narrows GPU types, memory validation and summary together from tenant to department to project", async () => {
    const clusterId = orgTreeServiceMock.orgTree.children[0].id;
    vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([
      { id: "pool", name: "project", clusterId, gpuTypes: [{ type: "A100", totalDevices: 1, gpuMemoryBytes: 40e9 }] },
      { id: "shared", name: "shared", clusterId, gpuTypes: [{ type: "H100", totalDevices: 1, gpuMemoryBytes: 80e9 }] },
      { id: "other", name: "other", clusterId, gpuTypes: [{ type: "L4", totalDevices: 1, gpuMemoryBytes: 100e9 }] },
      {
        id: "remote",
        name: "project",
        clusterId: "second",
        gpuTypes: [{ type: "T4", totalDevices: 1, gpuMemoryBytes: 200e9 }],
      },
    ]);
    vi.spyOn(orgUnitService, "getDepartment").mockResolvedValue({
      id: "1",
      clusterId,
      resources: [{ nodePool: { id: "pool" } }, { nodePool: { id: "shared" } }],
    } as Department);
    await computeCreateFormCmp.setData({
      computeModel: {
        meta: { name: "scoped-compute", scope: Scope.Tenant },
        spec: { gpuDevicesRequest: 1, gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: "20G" },
      },
    });
    await flushPromises();
    const select = computeCreateFormCmp.getComponent<typeof RunaiSelect>(".gpu-model-select");
    const options = () => select.props("options").map((option) => (typeof option === "object" ? option.value : option));
    const checkMemory = (max: string, percent: string) => {
      expect(computeCreateFormCmp.get('[aid="gpu-request-input"]').attributes("max")).toBe(max);
      expect(computeCreateFormCmp.get(".compute-group .memory").text()).toContain(`20 GB (${percent}%)`);
    };
    expect(options()).toEqual(["any", "A100", "H100", "L4", "T4"]);
    checkMemory("200", "10–50");
    computeCreateFormCmp.vm.updateScope({ scope: Scope.Department, departmentId: "1" });
    await flushPromises();
    expect(options()).toEqual(["any", "A100", "H100"]);
    checkMemory("80", "25–50");
    await computeCreateFormCmp.setData({
      computeModel: { meta: { scope: Scope.Project, projectId: 25, departmentId: "1" } },
    });
    await flushPromises();
    expect(options()).toEqual(["any", "A100"]);
    checkMemory("40", "50");
  });

  test.each([
    { selected: "H100", expected: undefined, retry: false },
    { selected: "H100", expected: undefined, retry: true },
    { selected: "A100", expected: "A100", retry: false },
  ])("rechecks $selected on a project change (retry $retry)", async ({ selected, expected, retry }) => {
    mockIsExist.mockResolvedValue(false);
    const clusterId = orgTreeServiceMock.orgTree.children[0].id;
    vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([
      { id: "pool", name: "a", clusterId, gpuTypes: [{ type: "A100", totalDevices: 4 }] },
      { id: "other", name: "h", clusterId, gpuTypes: [{ type: "H100", totalDevices: 4 }] },
    ]);
    await computeCreateFormCmp.setData({
      computeModel: {
        meta: { name: "scoped-compute", scope: Scope.Cluster, clusterId },
        spec: { ...validComputeModel.spec },
      },
    });
    await flushPromises();
    const select = computeCreateFormCmp.getComponent<typeof RunaiSelect>(".gpu-model-select");
    select.vm.$emit("update:model-value", selected);
    await flushPromises();
    expect(select.props("modelValue")).toBe(selected);

    if (retry) vi.mocked(orgUnitService.getProject).mockRejectedValueOnce(new Error("Project lookup failed"));
    computeCreateFormCmp.getComponent<DefineComponent>("[aid=runai-scope-section]").vm.$emit("changed-scope", {
      scope: Scope.Project,
      projectId: 25,
    });
    await computeCreateFormCmp.vm.$nextTick();
    expect(select.props("modelValue")).toBe(selected);
    await flushPromises();
    if (retry) {
      expect(select.props("modelValue")).toBe(selected);
      await computeCreateFormCmp.get("[aid=retry-gpu-types]").trigger("click");
      await flushPromises();
    }
    expect(select.props("modelValue")).toBe(expected ?? "any");

    await computeCreateFormCmp.vm.save();
    const submitted = computeCreateFormCmp.emitted<[IUIComputeResourceCreation]>("submit")?.[0][0];
    expect(submitted?.meta.projectId).toBe(25);
    expect(submitted?.spec.gpuType).toBe(expected);
    expect(submitted?.spec.gpuPortionRequest).toBe(0.8);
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
    ["NVIDIA-H100", "NVIDIA-H100"],
    ["any", undefined],
  ] as const)("submits the selected GPU model %s after editing resources", async (value, expected) => {
    await computeCreateFormCmp.setData({
      computeModel: { meta: validComputeModel.meta, spec: { ...validComputeModel.spec, gpuType: "A100" } },
    });
    await flushPromises();
    expect(orgUnitService.getProject).toHaveBeenCalledTimes(1);
    expect(clusterService.getNodepoolsMinimal).toHaveBeenCalledTimes(1);
    const select = computeCreateFormCmp.getComponent<typeof RunaiSelect>(".gpu-model-select");
    expect(select.props("options")).toContainEqual({ label: "NVIDIA-H100", value: "NVIDIA-H100", disable: false });
    expect(select.props("modelValue")).toBe("A100");
    await select.vm.$emit("update:model-value", value);
    await computeCreateFormCmp.vm.$nextTick();
    const model = computeCreateFormCmp.vm.resourceSectionModel;
    computeCreateFormCmp.vm.updateResourceSectionModel({ ...model, cpuCore: { request: 2 } });
    vi.spyOn(computeCreateFormCmp.vm, "validate").mockResolvedValue(true);
    await computeCreateFormCmp.vm.save();
    const submitted = computeCreateFormCmp.emitted<[IUIComputeResourceCreation]>("submit")?.[0][0];
    expect(submitted?.spec.gpuType).toBe(expected);
    expect(submitted?.spec.cpuCoreRequest).toBe(2);
  });

  test.each([
    { mode: "create", saved: undefined, selection: "Tesla-V100" },
    { mode: "edit", saved: "NVIDIA-A100-SXM4-40GB", selection: "any" },
  ])("submits the GPU type selected on $mode", async ({ mode, saved, selection }) => {
    const clusterId = "cluster-1";
    vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([
      {
        id: "pool-1",
        name: "default",
        clusterId,
        gpuTypes: [{ type: "Tesla-V100", gpuMemoryBytes: 16_000_000_000, totalDevices: 1 }],
      },
    ]);
    vi.spyOn(computeCreateFormCmp.vm, "validate").mockResolvedValue(true);
    await computeCreateFormCmp.setProps({ isEditMode: mode === "edit" });
    await computeCreateFormCmp.setData({
      computeModel: {
        meta: { name: "gpu-compute", scope: Scope.Cluster, clusterId },
        spec: { gpuDevicesRequest: 1, gpuType: saved },
      },
    });
    await flushPromises();

    const resources = computeCreateFormCmp.get(".compute-resource-section-layout .left-panel .runai-section");
    expect(computeCreateFormCmp.findAll(".gpu-model-select")).toHaveLength(1);
    expect(resources.text()).toMatch(/Set the resources.*GPU type.*GPU devices/s);
    expect(computeCreateFormCmp.get(".gpu-model-select").text()).toContain(saved ?? "Any");
    const picker = computeCreateFormCmp.getComponent<typeof RunaiSelect>(".gpu-model-select");
    expect(picker.props("modelValue")).toBe(saved ?? "any");
    expect(picker.props("options")).toContainEqual({ label: "Any", value: "any" });
    expect(picker.props("options")).toContainEqual({ label: "Tesla-V100", value: "Tesla-V100", disable: false });
    if (saved) expect(picker.props("options")).toContainEqual({ label: saved, value: saved, disable: true });

    await picker.vm.$emit("update:model-value", selection);
    await computeCreateFormCmp.vm.save();
    const submitted = computeCreateFormCmp.emitted<[IUIComputeResourceCreation]>("submit")?.[0][0];
    expect(submitted?.spec).toMatchObject({
      gpuType: selection === "any" ? undefined : selection,
      gpuDevicesRequest: 1,
    });
  });

  test.each([
    { destinationType: "L4", failed: false, expected: undefined },
    { destinationType: "H100", failed: false, expected: "H100" },
    { destinationType: "L4", failed: true, expected: "H100" },
  ])(
    "clears a selected GPU type only on confirmed incompatibility ($destinationType, inventory failed: $failed)",
    async ({ destinationType, failed, expected }) => {
      const clusterId = orgTreeServiceMock.orgTree.children[0].id;
      const inventory = [
        { clusterId, id: "a", name: "a", gpuTypes: [{ type: "H100", totalDevices: 1 }] },
        { clusterId, id: "b", name: "b", gpuTypes: [{ type: destinationType, totalDevices: 1 }] },
      ];
      vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue(inventory);
      mockIsExist.mockResolvedValue(false);
      await computeCreateFormCmp.setData({
        computeModel: {
          meta: { name: "gpu-compute", scope: Scope.Cluster, clusterId },
          spec: { gpuDevicesRequest: 0, cpuCoreRequest: 1, cpuMemoryRequest: "80M" },
        },
      });
      await flushPromises();
      const picker = computeCreateFormCmp.getComponent<typeof RunaiSelect>(".gpu-model-select");
      picker.vm.$emit("update:model-value", "H100");
      await flushPromises();
      expect(computeCreateFormCmp.vm.computeModel.spec.gpuType).toBe("H100");
      expect(computeCreateFormCmp.text()).toContain("Enter a value above 0");
      await computeCreateFormCmp.vm.save();
      expect(computeCreateFormCmp.emitted("submit")).toBeUndefined();
      let finish!: () => void;
      vi.mocked(orgUnitService.getProject).mockImplementationOnce(async () => {
        await new Promise<void>((resolve) => {
          finish = resolve;
        });
        if (failed) throw new Error("Inventory unavailable");
        return { id: "25", clusterId, resources: [{ nodePool: { id: "b" } }] } as Project;
      });
      const scope = computeCreateFormCmp.findComponent<DefineComponent>("[aid='runai-scope-section']");
      scope.vm.$emit("changed-scope", { scope: Scope.Project, projectId: 25 });
      await flushPromises();
      await computeCreateFormCmp.vm.save();
      expect(computeCreateFormCmp.emitted("submit")).toBeUndefined();
      finish();
      await flushPromises();
      const option = failed ? "H100" : destinationType;
      expect(picker.props("options")).toEqual([
        { label: "Any", value: "any" },
        { label: option, value: option, disable: failed },
      ]);
      if (failed) expect(computeCreateFormCmp.find("[aid=retry-gpu-types]").exists()).toBe(true);
      if (expected) {
        await computeCreateFormCmp.get('input[aid="gpu-devices-input"]').setValue("1");
        await flushPromises();
      }
      expect(computeCreateFormCmp.text()).not.toContain("Enter a value above 0");
      await computeCreateFormCmp.vm.save();
      const submitted = computeCreateFormCmp.emitted<[IUIComputeResourceCreation]>("submit")?.[0][0];
      expect(submitted?.meta.projectId).toBe(25);
      expect(submitted?.spec).toMatchObject({ gpuType: expected, gpuDevicesRequest: expected ? 1 : 0 });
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
