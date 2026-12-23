/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, expect, it, vi } from "vitest";
import { shallowMount } from "@vue/test-utils";
import { createTestingPinia } from "@pinia/testing";
import { usePermissionStore } from "@/stores/permissions.store";
import { useAuthStore } from "@/stores/auth.store";
import type { OrgUnit } from "@/swagger-models/org-unit-service-client";
import type { RunaiActionButton } from "@/components/common/runai-page-actions/runai-action-button";
import WorkloadPageActions from "./workload-page-actions.vue";
import { EExternalWorkloadType, EWorkloadType, EWorkloadErrorMessage } from "@/models/workload.model";
import { Phase, SourceApi, type Workload } from "@/swagger-models/workloads-client";
import { ResourceType, Action } from "@/swagger-models/authorization-client";

import { workspaceWorkload } from "@/utils/workload.util/workload.util.mocks";

vi.mock("@/services/infra/unleash.service/unleash.service");

const workflow: Workload = {
  ...workspaceWorkload,
  id: "workflow",
  type: EExternalWorkloadType.Workflow,
  additionalFields: { nativeWorkflow: true },
  kubernetesRef: { group: "argoproj.io", version: "v1alpha1" },
  phase: Phase.Creating,
  projectId: "project",
  actionsSupport: { suspend: true, delete: true },
};

function renderActions(
  selectedWorkloads: Workload[],
  permissions: (resource: ResourceType | ResourceType[], action: Action) => boolean = () => true,
) {
  const pinia = createTestingPinia({ createSpy: vi.fn });
  vi.mocked(usePermissionStore(pinia).hasPermission).mockImplementation(permissions);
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
      isMultipleWorkloadsActionSupported: () => true,
    },
    global: {
      plugins: [pinia],
      stubs: {
        RunaiTooltipWrapper: {
          name: "RunaiTooltipWrapper",
          props: ["displayTooltip", "tooltipText"],
          template: "<div><slot /></div>",
        },
      },
    },
  });
}

describe("workflow cancel actions", () => {
  it("explains missing workload permission for a running native workflow", () => {
    const wrapper = renderActions(
      [{ ...workflow, phase: Phase.Running }],
      (resource, action) => resource === ResourceType.Workflows && action === Action.Update,
    );
    expect(wrapper.vm.stopBtnTooltip).toBe(EWorkloadErrorMessage.StopActionNotAuthorized);
  });

  it("does not report a missing project for multiple stopped workflows in an existing project", () => {
    const wrapper = renderActions([
      { ...workflow, phase: Phase.Stopped },
      { ...workflow, id: "second", phase: Phase.Stopped },
    ]);
    expect(wrapper.vm.stopBtnTooltip).not.toContain("project no longer exists");
    expect(wrapper.findComponent<typeof RunaiActionButton>('[aid="stop-workload-btn"]').props("disable")).toBe(true);
  });

  it.each([
    ["native workflow", workflow],
    ["regular workload", { ...workflow, type: "Job", phase: Phase.Running }],
  ])("requires the existing workload create permission for %s Stop", (_name, workload) => {
    const wrapper = renderActions(
      [workload as Workload],
      (resource, action) => resource === ResourceType.Workflows && action === Action.Update,
    );
    expect(wrapper.vm.canCreateWorkload).toBe(false);
    expect(wrapper.findComponent<typeof RunaiActionButton>('[aid="stop-workload-btn"]').props("disable")).toBe(true);
  });

  it("allows native Stop with the existing workload create permission", () => {
    const wrapper = renderActions(
      [workflow],
      (resource, action) => resource === ResourceType.Workloads && action === Action.Create,
    );
    expect(wrapper.findComponent<typeof RunaiActionButton>('[aid="stop-workload-btn"]').props("disable")).toBe(false);
  });

  it("keeps native workflows and regular workloads in the same Stop selection", () => {
    const job = { ...workflow, id: "job", type: "Job", phase: Phase.Running };
    const wrapper = renderActions(
      [workflow, job],
      (resource, action) => resource === ResourceType.Workloads && action === Action.Create,
    );
    expect(wrapper.vm.selectedStoppableWorkloads.map((w: Workload) => w.id)).toEqual([workflow.id, job.id]);
    expect(wrapper.findComponent<typeof RunaiActionButton>('[aid="stop-workload-btn"]').props("disable")).toBe(false);
  });

  it("preserves the generic V2 disabled Stop tooltip", () => {
    const wrapper = renderActions([{ ...workflow, type: "Job", phase: Phase.Failed, sourceApi: SourceApi.WorkloadsV2 }]);
    expect(wrapper.vm.stopBtnTooltip).toBe(EWorkloadErrorMessage.ActionNotSupported);
    const native = renderActions([{ ...workflow, phase: Phase.Failed, sourceApi: SourceApi.WorkloadsV2 }]);
    expect(native.vm.stopBtnTooltip).not.toBe(EWorkloadErrorMessage.ActionNotSupported);
  });

  it("disables Run with an explanation and enables Stop while Creating", () => {
    const wrapper = renderActions([workflow]);
    const run = wrapper.findComponent<typeof RunaiActionButton>('[aid="activate-workload-btn"]');
    expect(run.exists()).toBe(true);
    expect(run.props("disable")).toBe(true);
    const tooltip = wrapper.findComponent({ name: "RunaiTooltipWrapper" });
    expect(tooltip.props("displayTooltip")).toBe(true);
    expect(tooltip.props("tooltipText")).toBe("Workflows cannot be resumed after cancellation.");
    const stop = wrapper.findComponent<typeof RunaiActionButton>('[aid="stop-workload-btn"]');
    expect(stop.props("disable")).toBe(false);
    expect(stop.props("btnAction")).toBe("stop");
    stop.vm.$emit("click");
    expect(wrapper.emitted("action")).toEqual([["stop"]]);
  });

  it("keeps Run visible and disabled with an explanation after cancellation", () => {
    const wrapper = renderActions([{ ...workflow, phase: Phase.Stopped }]);
    const run = wrapper.findComponent<typeof RunaiActionButton>('[aid="activate-workload-btn"]');
    expect(run.exists()).toBe(true);
    expect(run.props("disable")).toBe(true);
    const tooltip = wrapper.findComponent({ name: "RunaiTooltipWrapper" });
    expect(tooltip.props("displayTooltip")).toBe(true);
    expect(tooltip.props("tooltipText")).toBe("Workflows cannot be resumed after cancellation.");
    expect(wrapper.findComponent<typeof RunaiActionButton>('[aid="stop-workload-btn"]').props("disable")).toBe(true);
  });

  it("allows Run for a YAML-submitted Argo workflow", () => {
    const wrapper = renderActions([{ ...workflow, phase: Phase.Stopped, additionalFields: {} }]);
    expect(wrapper.findComponent<typeof RunaiActionButton>('[aid="stop-workload-btn"]').props("btnAction")).toBe("stop");
    expect(wrapper.findComponent<typeof RunaiActionButton>('[aid="activate-workload-btn"]').props("disable")).toBe(
      false,
    );
  });

  it("keeps another API group's Workflow resumable", () => {
    const wrapper = renderActions([
      { ...workflow, phase: Phase.Stopped, kubernetesRef: { group: "example.com", version: "v1" } },
    ]);
    expect(wrapper.findComponent<typeof RunaiActionButton>('[aid="activate-workload-btn"]').props("disable")).toBe(
      false,
    );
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
