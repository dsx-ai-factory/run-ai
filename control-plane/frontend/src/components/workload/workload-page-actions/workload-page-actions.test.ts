/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, expect, it, vi } from "vitest";
import { shallowMount } from "@vue/test-utils";
import { createTestingPinia } from "@pinia/testing";
import { useAuthStore } from "@/stores/auth.store";
import type { OrgUnit } from "@/swagger-models/org-unit-service-client";
import type { RunaiActionButton } from "@/components/common/runai-page-actions/runai-action-button";
import WorkloadPageActions from "./workload-page-actions.vue";
import { EExternalWorkloadType, EWorkloadType } from "@/models/workload.model";
import { Phase, type Workload } from "@/swagger-models/workloads-client";
import { ResourceType } from "@/swagger-models/authorization-client";

vi.mock("@/services/infra/unleash.service/unleash.service");

const workflow = {
  id: "workflow",
  type: EExternalWorkloadType.Workflow,
  phase: Phase.Creating,
  projectId: "project",
  actionsSupport: { suspend: true, delete: true },
} as Workload;

function renderActions(selectedWorkloads: Workload[]) {
  const pinia = createTestingPinia({ createSpy: vi.fn });
  useAuthStore(pinia).orgUnits = [{ type: ResourceType.Project, id: "project" } as OrgUnit];
  return shallowMount(WorkloadPageActions, {
    props: {
      workload: selectedWorkloads[0],
      selectedWorkloads,
      selectedWorkloadsAmount: selectedWorkloads.length,
      loading: false,
      isClusterConnected: true,
      isDeletedViewType: false,
    },
    computed: {
      ...WorkloadPageActions.computed,
      canCreateWorkload: () => true,
      isMultipleWorkloadsActionSupported: () => true,
    },
    global: {
      plugins: [pinia],
      stubs: { RunaiTooltipWrapper: { template: "<div><slot /></div>" } },
    },
  });
}

describe("workflow cancel actions", () => {
  it("hides Run and enables Stop while Creating", () => {
    const wrapper = renderActions([workflow]);
    expect(wrapper.find('[aid="activate-workload-btn"]').exists()).toBe(false);
    const stop = wrapper.findComponent<typeof RunaiActionButton>('[aid="stop-workload-btn"]');
    expect(stop.props("disable")).toBe(false);
    stop.vm.$emit("click");
    expect(wrapper.emitted("action")).toEqual([["stop"]]);
  });

  it("hides Run after cancellation", () => {
    const wrapper = renderActions([{ ...workflow, phase: Phase.Stopped }]);
    expect(wrapper.find('[aid="activate-workload-btn"]').exists()).toBe(false);
    expect(wrapper.findComponent<typeof RunaiActionButton>('[aid="stop-workload-btn"]').props("disable")).toBe(true);
  });

  it("keeps Run available for a mixed selection containing a resumable job", () => {
    const training = { ...workflow, id: "training", type: EWorkloadType.Training, phase: Phase.Stopped };
    const wrapper = renderActions([{ ...workflow, phase: Phase.Stopped }, training]);
    expect(wrapper.findComponent<typeof RunaiActionButton>('[aid="activate-workload-btn"]').props("disable")).toBe(
      false,
    );
  });

  it("keeps Stop disabled when the cluster does not advertise suspend support", () => {
    const wrapper = renderActions([{ ...workflow, actionsSupport: { suspend: false } }]);
    expect(wrapper.findComponent<typeof RunaiActionButton>('[aid="stop-workload-btn"]').props("disable")).toBe(true);
  });
});
