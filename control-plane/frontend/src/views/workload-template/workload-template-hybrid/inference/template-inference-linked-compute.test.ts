/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { createTestingPinia } from "@pinia/testing";
import { flushPromises, shallowMount } from "@vue/test-utils";
import { Quasar } from "quasar";
import { afterEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";
import { workloadService } from "@/services/cluster/workload.service/workload.service";
import { credentialService } from "@/services/control-plane/credential.service/credential.service";
import { workloadTemplateService } from "@/services/control-plane/workload-template.service/workload-template.service";
import { useInferenceStore } from "@/stores/inference.store";
import type { InferenceTemplate, UnifiedWorkload } from "@/swagger-models/workloads-client";
import TemplateInferenceHuggingFace from "./template-inference-hugging-face.vue";
import TemplateInferenceNim from "./template-inference-nim.vue";

afterEach(() => vi.restoreAllMocks());

describe("inference template compute links", () => {
  it.each([
    ["NIM", TemplateInferenceNim],
    ["Hugging Face", TemplateInferenceHuggingFace],
  ] as const)("retains the compute link when submitting a %s template", async (_, component) => {
    const pinia = createTestingPinia({ createSpy: vi.fn });
    const inferenceStore = useInferenceStore(pinia);
    vi.mocked(inferenceStore.getInferenceFormUIState).mockReturnValue({});
    vi.mocked(inferenceStore.getTemplateModel).mockReturnValue({
      name: "example",
      clusterId: "cluster",
      projectId: "project",
      spec: {},
    });
    vi.spyOn(credentialService, "listExistingSecrets").mockResolvedValue([]);
    vi.spyOn(workloadService, "getUnifiedWorkload").mockResolvedValue({
      spec: { worker: { gpuType: "A100", compute: { gpuDevicesRequest: 1 } } },
    } as UnifiedWorkload);
    const create = vi.spyOn(workloadTemplateService, "createInferenceTemplateFlat").mockResolvedValue({
      meta: { id: "template" },
    } as InferenceTemplate);
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: "/", component: {} }] });
    vi.spyOn(router, "push").mockResolvedValue(undefined);
    const wrapper = shallowMount(component, {
      global: { plugins: [Quasar, pinia, router], mocks: { $q: { notify: vi.fn() } } },
    });
    await flushPromises();
    wrapper.vm.displayComputesList();
    await wrapper.vm.handleSelection({ id: "asset", name: "Named GPU" });
    wrapper.vm.toggleComputeLinked();
    await wrapper.vm.submitInference();
    const request = create.mock.calls[0][0];
    expect(request.assets?.compute).toBe("asset");
    expect(request.spec?.gpuType).toBeUndefined();
    expect(request.spec?.compute).toBeUndefined();
    wrapper.unmount();
  });
});
