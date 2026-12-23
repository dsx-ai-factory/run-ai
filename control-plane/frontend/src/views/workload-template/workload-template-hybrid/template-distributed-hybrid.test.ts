/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { createTestingPinia } from "@pinia/testing";
import { flushPromises, shallowMount } from "@vue/test-utils";
import { Quasar } from "quasar";
import { afterEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";
import { computeResourceService } from "@/services/control-plane/compute-resource.service/compute-resource.service";
import { credentialService } from "@/services/control-plane/credential.service/credential.service";
import { type ComputeAsset, DistributedFramework } from "@/swagger-models/assets-service-client";
import { workloadHybridUtil } from "@/utils/workload-hybrid.util/workload-hybrid.util";
import TemplateDistributedHybrid from "./template-distributed-hybrid.vue";

afterEach(() => vi.restoreAllMocks());

describe("distributed template compute links", () => {
  it.each([
    { framework: DistributedFramework.PyTorch, sameAsWorker: false, gpu: 1, linked: false },
    { framework: DistributedFramework.PyTorch, sameAsWorker: true, gpu: 1, linked: true },
    { framework: DistributedFramework.Mpi, sameAsWorker: true, gpu: 1, linked: false },
    { framework: DistributedFramework.Mpi, sameAsWorker: true, gpu: 0, linked: true },
    { framework: DistributedFramework.Mpi, sameAsWorker: true, gpu: undefined, linked: true },
  ])(
    "initializes $framework master from a linked worker with sameAsWorker=$sameAsWorker, gpu=$gpu",
    async ({ framework, sameAsWorker, gpu, linked }) => {
      const router = createRouter({ history: createMemoryHistory(), routes: [{ path: "/", component: {} }] });
      vi.spyOn(credentialService, "listExistingSecrets").mockResolvedValue([]);
      const wrapper = shallowMount(TemplateDistributedHybrid, {
        global: { plugins: [Quasar, createTestingPinia({ createSpy: vi.fn }), router] },
      });
      await flushPromises();
      const { workerContext, masterContext } = wrapper.vm;
      const compute = { cpuCoreRequest: 2, gpuDevicesRequest: gpu };
      vi.spyOn(computeResourceService, "getById").mockResolvedValue({
        meta: { name: "Worker resources" },
        spec: { ...compute, gpuType: gpu ? "A100" : undefined },
      } as ComputeAsset);
      const worker = workerContext.hybridWorkloadModel.value;
      worker.masterSpecSameAsWorker = sameAsWorker;
      worker.spec.compute = compute;
      worker.spec.distributedFramework = framework;
      await workerContext.setupLinkedEntities({ compute: "asset" });
      wrapper.vm.initMasterModel();
      const master = masterContext.hybridWorkloadModel.value;
      const request = workloadHybridUtil.prepareDistributedTemplateFlatRequest(
        { ...worker, masterSpec: master.spec },
        { worker: workerContext.linkedEntitiesIds.value, master: masterContext.linkedEntitiesIds.value },
      );
      expect(request.assets?.compute).toBe("asset");
      expect(request.spec?.gpuType).toBeUndefined();
      expect(request.master?.assets?.compute).toBe(linked ? "asset" : undefined);
      expect(request.master?.spec?.gpuType).toBe(sameAsWorker ? undefined : "A100");
      if (framework === DistributedFramework.Mpi && gpu) {
        expect(request.master?.spec?.compute?.cpuCoreRequest).toBe(2);
        expect(request.master?.spec?.compute?.gpuDevicesRequest).toBeUndefined();
      }
      wrapper.unmount();
    },
  );
});
