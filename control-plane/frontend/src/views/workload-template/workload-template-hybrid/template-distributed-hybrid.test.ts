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
import type { ComputeAsset } from "@/swagger-models/assets-service-client";
import TemplateDistributedHybrid from "./template-distributed-hybrid.vue";

afterEach(() => vi.restoreAllMocks());

describe("distributed template compute links", () => {
  it.each([false, true])("initializes the master from a linked worker with sameAsWorker=%s", async (sameAsWorker) => {
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: "/", component: {} }] });
    vi.spyOn(credentialService, "listExistingSecrets").mockResolvedValue([]);
    const wrapper = shallowMount(TemplateDistributedHybrid, {
      global: { plugins: [Quasar, createTestingPinia({ createSpy: vi.fn }), router] },
    });
    await flushPromises();
    const { workerContext, masterContext } = wrapper.vm;
    vi.spyOn(computeResourceService, "getById").mockResolvedValue({
      meta: { name: "Named GPU" },
      spec: { gpuType: "A100", gpuDevicesRequest: 1 },
    } as ComputeAsset);
    const worker = workerContext.hybridWorkloadModel.value;
    worker.masterSpecSameAsWorker = sameAsWorker;
    worker.spec.compute = { gpuDevicesRequest: 1 };
    await workerContext.setupLinkedEntities({ compute: "asset" });
    wrapper.vm.initMasterModel();
    const master = masterContext.hybridWorkloadModel.value;
    expect(masterContext.linkedEntitiesIds.value.compute).toBe(sameAsWorker ? "asset" : undefined);
    expect(master.spec.gpuType).toBe(sameAsWorker ? undefined : "A100");
    expect(worker.spec.gpuType).toBeUndefined();
    wrapper.unmount();
  });
});
