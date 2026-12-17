/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { createTestingPinia } from "@pinia/testing";
import { enableAutoUnmount, flushPromises, shallowMount } from "@vue/test-utils";
import { Quasar } from "quasar";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { catalogService } from "@/services/control-plane/catalog.service/catalog.service";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import type { RecommendationResponse } from "@/swagger-models/catalog-service-client";
import type { Project } from "@/swagger-models/org-unit-service-client";
import type { IUISuperWorkloadCreationRequest } from "@/models/workload.model";
import Form from "./nim-inference-submit-form.vue";

const image = "nvcr.io/nim/bigcode/starcoder2-7b";
const sizing: RecommendationResponse = {
  image,
  tag: "latest",
  results: [80e9, 40e9].map((capacity) => ({
    gpuType: "H100",
    gpuMemoryCapacityBytes: capacity,
    status: "recommended",
    recommendation: { allocationType: "gpu_count", gpuCount: 80e9 / capacity, gpuMemoryPerDeviceBytes: capacity },
  })),
};

enableAutoUnmount(afterEach);
afterEach(() => vi.restoreAllMocks());
beforeEach(() => {
  vi.spyOn(orgUnitService, "getProject").mockImplementation(
    async (id) =>
      ({
        id,
        clusterId: "cluster",
        resources: [{ nodePool: { id: "1", name: "small" } }, { nodePool: { id: "2", name: "large" } }],
      }) as Project,
  );
  vi.spyOn(clusterService, "getNodepoolsMinimal").mockResolvedValue(
    ["small", "large"].map((name, i) => ({
      id: String(i + 1),
      name,
      clusterId: "cluster",
      gpuTypes: [{ type: "H100", gpuMemoryBytes: (i + 1) * 40e9, maxDevicesPerNode: 2, totalDevices: 2 }],
    })),
  );
  vi.spyOn(catalogService, "recommendInferenceResources").mockResolvedValue(sizing);
});

async function mountForm() {
  const notify = vi.fn();
  const modelValue = {
    clusterId: "cluster",
    projectId: "1",
    spec: { image, nodePools: ["large", "small"], gpuType: "L4", compute: { gpuDevicesRequest: 1 } },
  } as IUISuperWorkloadCreationRequest;
  // Exercise the form's actual watchers and drawer handlers without mounting unrelated sections.
  const wrapper = shallowMount(Form, {
    props: {
      modelValue,
      navigation: {},
      sectionTemplates: { selectedTemplates: { "compute-resource": { renderKey: 0, sectionKey: 0 } } },
      clusterConfig: { projectNodePoolsResources: [] },
      dataSources: {},
      features: { supportMultiFractionGpu: true },
      uiState: {
        submitting: false,
        drawerFilters: {},
        drawerDataEntity: null,
        isDrawerOpen: false,
        isWorkloadTemplate: false,
        uiState: { selectedModelSource: "nim" },
      },
    } as unknown as InstanceType<typeof Form>["$props"],
    global: {
      plugins: [createTestingPinia({ createSpy: vi.fn }), Quasar],
      stubs: { ComputeSummaryLayout: false },
      mocks: { $q: { notify } },
    },
  });
  await flushPromises();
  const vm = wrapper.vm;
  const lastUpdate = () => {
    const update = wrapper.emitted<[IUISuperWorkloadCreationRequest]>("update:model-value")?.at(-1);
    if (!update) throw new Error("Expected the form to emit an updated workload");
    return update[0];
  };
  return { wrapper, vm, notify, modelValue, lastUpdate };
}

describe("NIM recommendations in the submission form", () => {
  it("shares one project and node pool lookup between the summary and recommendations", async () => {
    const { wrapper, vm } = await mountForm();
    expect(wrapper.find(".summary-panel").exists()).toBe(true);
    expect(vm.gpuRecommendationItems).toHaveLength(2);
    expect(orgUnitService.getProject).toHaveBeenCalledTimes(1);
    expect(clusterService.getNodepoolsMinimal).toHaveBeenCalledTimes(1);
  });

  it("dismisses the hint only for the current inference form, including after reselecting its model", async () => {
    const { wrapper, vm, modelValue } = await mountForm();
    expect(vm.showRecommendationHint).toBe(true);
    wrapper.getComponent({ name: "WorkloadCreationDrawer" }).vm.$emit("recommendations-revealed");
    expect(vm.showRecommendationHint).toBe(false);

    await wrapper.setProps({ modelValue: { ...modelValue, spec: { ...modelValue.spec, image: "" } } });
    await flushPromises();
    await wrapper.setProps({ modelValue });
    await flushPromises();
    expect(vm.gpuRecommendationItems).toHaveLength(2);
    expect(vm.showRecommendationHint).toBe(false);

    wrapper.unmount();
    const next = await mountForm();
    expect(next.vm.showRecommendationHint).toBe(true);
  });

  it("aborts the old lookup and ignores its late response after a model change", async () => {
    let resolveOld!: (response: RecommendationResponse) => void;
    const lookup = vi.mocked(catalogService.recommendInferenceResources);
    lookup.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveOld = resolve;
        }),
    );
    const { wrapper, vm, modelValue, notify } = await mountForm();
    expect(vm.recommendationsLoading).toBe(true);
    const nextImage = "nvcr.io/nim/meta/llama";
    await wrapper.setProps({ modelValue: { ...modelValue, spec: { ...modelValue.spec, image: nextImage + ":v2" } } });
    await flushPromises();
    expect(lookup.mock.calls[0][1].aborted).toBe(true);
    expect(lookup.mock.calls[1][0]).toEqual({ clusterId: "cluster", image: nextImage, tag: "v2" });
    resolveOld({ ...sizing, results: [] });
    await flushPromises();
    expect(vm.gpuRecommendationItems).toHaveLength(2);
    expect(vm.recommendationsLoading).toBe(false);
    expect(notify).not.toHaveBeenCalled();
  });

  it("applies each capacity to its own pools and restores the original settings on clear", async () => {
    const { wrapper, vm, lastUpdate, modelValue } = await mountForm();
    const rows = vm.gpuRecommendationItems;
    expect(rows.map((row) => row.name)).toEqual(["H100 (40 GB) - Min resources", "H100 (80 GB) - Min resources"]);
    expect(rows[0].id).not.toBe(rows[1].id);
    for (const [i, row] of rows.entries()) {
      wrapper.getComponent({ name: "WorkloadCreationDrawer" }).vm.$emit("select", row);
      expect(lastUpdate().spec).toMatchObject({
        gpuType: "H100",
        recommendedGpuCapacityBytes: (i + 1) * 40e9,
        nodePools: [i ? "large" : "small"],
        compute: { gpuDevicesRequest: i ? 1 : 2 },
      });
      await wrapper.setProps({ modelValue: lastUpdate() });
    }
    vm.resetCompute();
    expect(lastUpdate().spec.recommendedGpuCapacityBytes).toBe(80e9);
    vm.clearCompute();
    expect(lastUpdate().spec).toMatchObject(modelValue.spec);
    expect(lastUpdate().spec.recommendedGpuCapacityBytes).toBeUndefined();
    expect(catalogService.recommendInferenceResources).toHaveBeenCalledTimes(1);
  });

  const oneGpuPolicy = {
    policyData: { rules: { compute: { gpuDevicesRequest: { max: 1 } } } },
    policyViewDetails: {},
  } as InstanceType<typeof Form>["$props"]["policy"];

  it("restores the previous GPU settings when Reset can no longer apply the selected row", async () => {
    const { wrapper, vm, modelValue, lastUpdate } = await mountForm();
    wrapper.getComponent({ name: "WorkloadCreationDrawer" }).vm.$emit("select", vm.gpuRecommendationItems[0]);
    expect(lastUpdate().spec.compute?.gpuDevicesRequest).toBe(2);
    await wrapper.setProps({ modelValue: lastUpdate(), policy: oneGpuPolicy });
    vm.resetCompute();
    expect(vm.selectedRecommendation).toBeNull();
    expect(lastUpdate().spec).toMatchObject(modelValue.spec);
    expect(lastUpdate().spec.recommendedGpuCapacityBytes).toBeUndefined();
  });

  it("filters without refetching and refuses a previously visible item once policy changes", async () => {
    const { wrapper, vm } = await mountForm();
    const { id, name } = vm.gpuRecommendationItems[0];
    await wrapper.setProps({ policy: oneGpuPolicy });
    expect(vm.gpuRecommendationItems.map((row) => row.name)).toEqual(["H100 (80 GB) - Min resources"]);
    wrapper.getComponent({ name: "WorkloadCreationDrawer" }).vm.$emit("select", { id, name });
    expect(wrapper.emitted("update:model-value")).toBeUndefined();
    expect(catalogService.recommendInferenceResources).toHaveBeenCalledTimes(1);
  });

  it("reports a failed lookup but treats an empty success as normal", async () => {
    vi.mocked(catalogService.recommendInferenceResources)
      .mockRejectedValueOnce(new Error("Unavailable"))
      .mockResolvedValueOnce({ ...sizing, results: [] });
    const { wrapper, vm, notify, modelValue } = await mountForm();
    expect(vm.recommendationsFailed).toBe(true);
    expect(notify).toHaveBeenCalledWith(expect.objectContaining({ message: "GPU recommendations could not be loaded" }));
    await wrapper.setProps({ modelValue: { ...modelValue, projectId: "2" } });
    await flushPromises();
    expect(vm.gpuRecommendationItems).toHaveLength(0);
    expect(vm.recommendationsFailed).toBe(false);
    expect(notify).toHaveBeenCalledTimes(1);
  });
});
