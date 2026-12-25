/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { afterEach, describe, expect, it } from "vitest";
import { mount, type VueWrapper } from "@vue/test-utils";
import { Quasar } from "quasar";
import {
  AssetKind,
  GpuRequestType,
  Scope,
  type ComputeAsset,
  type ComputeAssetSpec,
} from "@/swagger-models/assets-service-client";
import ComputeResourceCard from "./compute-resource-card.vue";

let wrapper: VueWrapper | undefined;

function mountCard(spec: ComputeAssetSpec, overProvisioningEnabled = false) {
  const data: ComputeAsset = {
    meta: {
      id: "compute-1",
      name: "Compute resource",
      kind: AssetKind.Compute,
      scope: Scope.Project,
      createdBy: "test-user",
      createdAt: "2026-12-21T00:00:00Z",
      updatedBy: "test-user",
      updatedAt: "2026-12-21T00:00:00Z",
    },
    spec: { gpuDevicesRequest: 1, gpuRequestType: GpuRequestType.Portion, ...spec },
  };

  wrapper = mount(ComputeResourceCard, {
    global: {
      plugins: [Quasar],
      provide: { policy: null, isGPUOverProvisioningEnabled: overProvisioningEnabled },
    },
    props: { data, isSelected: false },
  });
  return wrapper;
}

function detailRow(card: VueWrapper, title: string) {
  return card.findAll(".compute-resource-card-details .row").find((row) => row.find(".info-title").text() === title);
}

afterEach(() => {
  wrapper?.unmount();
  wrapper = undefined;
});

describe("compute-resource-card GPU details", () => {
  it.each([
    [0.005, "0.5"],
    [0.501, "50.1"],
  ])("preserves the fractional percentage for a portion of %s", (portion, expected) => {
    const card = mountCard({ gpuPortionRequest: portion });
    const row = detailRow(card, "GPU % (of device):");

    expect(row?.get(".ellipsis").text()).toBe(expected);
  });

  it("preserves distinct fractional request and limit percentages when over-provisioning is enabled", () => {
    const card = mountCard({ gpuPortionRequest: 0.501, gpuPortionLimit: 0.502 }, true);

    expect(detailRow(card, "GPU % (of device):")?.get(".ellipsis").text()).toBe("50.1-50.2");
  });

  it("shows only the request when over-provisioning is disabled", () => {
    const card = mountCard({ gpuPortionRequest: 0.501, gpuPortionLimit: 0.502 });

    expect(detailRow(card, "GPU % (of device):")?.get(".ellipsis").text()).toBe("50.1");
  });

  it.each([undefined, null, 0])("omits the GPU details row for a request of %s", (gpuPortionRequest) => {
    const card = mountCard({ gpuPortionRequest, gpuPortionLimit: 0.502 }, true);

    expect(detailRow(card, "GPU % (of device):")).toBeUndefined();
  });

  it.each([undefined, null, 0])("shows only the request for a limit of %s", (gpuPortionLimit) => {
    const card = mountCard({ gpuPortionRequest: 0.501, gpuPortionLimit }, true);

    expect(detailRow(card, "GPU % (of device):")?.get(".ellipsis").text()).toBe("50.1");
  });

  it("keeps GPU memory values and units in a request-limit range", () => {
    const card = mountCard(
      { gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: "4G", gpuMemoryLimit: "8G" },
      true,
    );

    expect(detailRow(card, "GPU memory (GB):")?.get(".ellipsis").text()).toBe("4-8");
  });
});
