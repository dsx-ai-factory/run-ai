/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { Quasar } from "quasar";
import { afterEach, describe, expect, it, vi } from "vitest";
import { createApp } from "vue";
import { createMemoryHistory, createRouter } from "vue-router";
import { workloadService } from "@/services/cluster/workload.service/workload.service";
import { computeResourceService } from "@/services/control-plane/compute-resource.service/compute-resource.service";
import type { ComputeAsset } from "@/swagger-models/assets-service-client";
import type { UnifiedWorkload } from "@/swagger-models/workloads-client";
import { workloadHybridUtil } from "@/utils/workload-hybrid.util/workload-hybrid.util";
import { EHybridFormTypes } from "./helpers/use-hybrid-templates.mapper";
import { useHybridTemplates } from "./use-hybrid-templates.composable";

const app = createApp({})
  .use(Quasar)
  .use(createRouter({ history: createMemoryHistory(), routes: [{ path: "/", component: {} }] }));
const template = (type: EHybridFormTypes) => app.runWithContext(() => useHybridTemplates(type, undefined, true));
const asset = { meta: { name: "Named GPU" }, spec: { gpuType: "A100", gpuDevicesRequest: 1 } } as ComputeAsset;

afterEach(() => vi.restoreAllMocks());

describe("GPU placement in linked compute templates", () => {
  it("inherits when linked, materializes the selection on unlink, and resets overrides on relink", async () => {
    const context = template(EHybridFormTypes.Workspace);
    vi.spyOn(workloadService, "getUnifiedWorkload").mockResolvedValue({
      spec: { worker: { gpuType: "A100", compute: { gpuDevicesRequest: 1 } } },
    } as UnifiedWorkload);
    const request = () =>
      workloadHybridUtil.prepareWorkspaceTemplateFlatRequest(
        context.hybridWorkloadModel.value,
        context.linkedEntitiesIds.value,
      );
    context.displayComputesList();
    await context.handleSelection({ id: "asset", name: "Named GPU" });
    expect(request().spec?.gpuType).toBe("A100");
    context.toggleComputeLinked();
    expect(request().assets?.compute).toBe("asset");
    expect(request().spec?.gpuType).toBeUndefined();
    expect(request().spec?.compute).toBeUndefined();
    context.toggleComputeLinked();
    expect(request().spec?.gpuType).toBe("A100");
    expect(request().spec?.compute?.gpuDevicesRequest).toBe(1);
    context.toggleComputeLinked();
    context.hybridWorkloadModel.value.spec.gpuType = "H100";
    expect(request().spec?.gpuType).toBe("H100");
    context.toggleComputeLinked();
    expect(request().spec?.gpuType).toBe("H100");
    context.toggleComputeLinked();
    expect(request().spec?.gpuType).toBeUndefined();
  });

  it.each([undefined, "A100", "H100", "any"])(
    "retains a saved override of %s independently of the effective GPU type",
    async (saved) => {
      vi.spyOn(computeResourceService, "getById").mockResolvedValue(asset);
      const context = template(EHybridFormTypes.Training);
      context.hybridWorkloadModel.value.spec.gpuType = saved ?? "A100";
      await context.setupLinkedEntities({ compute: "asset" }, saved);
      const request = workloadHybridUtil.prepareTrainingTemplateFlatRequestToUpdate(
        context.hybridWorkloadModel.value,
        context.linkedEntitiesIds.value,
      );
      expect(request.spec?.gpuType).toBe(saved);
      expect(request.assets?.compute).toBe("asset");
      context.resetComputeToDefault();
      expect(context.hybridWorkloadModel.value.spec.gpuType).toBeUndefined();
      context.toggleComputeLinked();
      expect(context.hybridWorkloadModel.value.spec.gpuType).toBe("A100");
    },
  );

  it("keeps distributed worker and master overrides independent on create and update", async () => {
    vi.spyOn(computeResourceService, "getById").mockResolvedValue(asset);
    const worker = template(EHybridFormTypes.DistributedWorker);
    const master = template(EHybridFormTypes.DistributedMaster);
    worker.hybridWorkloadModel.value.spec.gpuType = "A100";
    master.hybridWorkloadModel.value.spec.gpuType = "any";
    await worker.setupLinkedEntities({ compute: "worker" }, undefined);
    await master.setupLinkedEntities({ compute: "master" }, "any");
    const model = { ...worker.hybridWorkloadModel.value, masterSpec: master.hybridWorkloadModel.value.spec };
    const links = { worker: worker.linkedEntitiesIds.value, master: master.linkedEntitiesIds.value };
    for (const prepare of [
      workloadHybridUtil.prepareDistributedTemplateFlatRequest,
      workloadHybridUtil.prepareDistributedTemplateFlatRequestToUpdate,
    ]) {
      const request = prepare(model, links);
      expect(request.assets?.compute).toBe("worker");
      expect(request.spec?.gpuType).toBeUndefined();
      expect(request.master?.assets?.compute).toBe("master");
      expect(request.master?.spec?.gpuType).toBe("any");
    }
  });
});
