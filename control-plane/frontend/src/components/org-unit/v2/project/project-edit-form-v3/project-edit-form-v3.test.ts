/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { flushPromises, mount } from "@vue/test-utils";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createTestingPinia } from "@pinia/testing";
import { Notify, Quasar } from "quasar";
import { defineComponent, h } from "vue";
import { usePermissionStore } from "@/stores/permissions.store";
import { useClusterStore } from "@/stores/cluster.store";
import { accessRuleService } from "@/services/control-plane/rbac/access-rule.service/access-rule.service";
import { rolesService } from "@/services/control-plane/rbac/roles.service/roles.service";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { Action, ResourceType, ScopeType } from "@/swagger-models/authorization-client";
import type { Project, ProjectCreationRequest } from "@/swagger-models/org-unit-service-client";
import { OrgUnitWizardSummaryV3 } from "@/components/org-unit/v2/wizard-summary-v3";
import { OrgUnitFormFooter } from "@/components/org-unit/v2/org-unit-form-footer";
import { OrgUnitCreationWarningDialog } from "@/components/org-unit/v2/common/org-unit-creation-warning-dialog";
import { NodePoolsPriorityList } from "@/components/org-unit/v2/common/node-pools-priority-list";
import { EQuotaEntity } from "@/models/resource.model";
import {
  EOrgUnitFormTooltip,
  EStepNames,
  ESaveOrgUnitAction,
  PROJECT_ADMINISTRATOR_ROLE,
  type ISaveOrgUnitPayload,
} from "@/models/org-unit-forms.model";
import type { IRunaiWizardLayoutStep } from "@/models/runai-wizard-layout.model";
import { storageUtil } from "@/utils/storage.util";
import {
  mockCpuDisabledNodePool,
  mockCpuEnabledNodePool,
  mockDepartment,
  mockProject,
  mockProjectCreationRequest,
  RunaiFormWrapperStub,
} from "@/components/org-unit/v2/project/project-edit-form-v2/project-edit-form-v2.mock";
import ProjectEditFormV3 from "./project-edit-form-v3.vue";

const mockRouteQuery: { stepName?: string } = {};
let deniedPermissions: [ResourceType, Action][] = [];

vi.mock("@/services/control-plane/rbac/roles.service/roles.service", () => ({
  rolesService: { list: vi.fn().mockResolvedValue([]) },
}));

const routeMocks = vi.hoisted(() => ({ replace: vi.fn(), name: "project-new" }));
vi.mock("vue-router", () => ({
  useRoute: () => ({ query: mockRouteQuery, params: {}, name: routeMocks.name, meta: {} }),
  useRouter: () => ({ push: vi.fn(), back: vi.fn(), replace: routeMocks.replace }),
  onBeforeRouteLeave: vi.fn(),
  onBeforeRouteUpdate: vi.fn(),
}));

vi.mock("@/services/infra/router.service/router.service", () => ({ requestToLeave: vi.fn() }));

vi.mock("@/services/control-plane/org-unit.service/org-unit.service", () => ({
  orgUnitService: { getProject: vi.fn() },
}));

vi.mock("@/services/control-plane/rbac/access-rule.service/access-rule.service", () => ({
  accessRuleService: {
    getAccessRulesCount: vi.fn().mockResolvedValue(3),
    getAllAccessRules: vi.fn().mockResolvedValue([]),
    deleteAccessRule: vi.fn().mockResolvedValue(undefined),
  },
}));

const twoPoolProject = {
  ...mockProject,
  defaultNodePools: [mockCpuEnabledNodePool.name, mockCpuDisabledNodePool.name],
} as Project;

const administrators = { hasPending: true, save: vi.fn() };

const AdministratorsFieldsStub = defineComponent({
  name: "OrgUnitAdministratorsFields",
  props: { defaultRole: String, existingAdministrators: { type: Array, default: () => [] } },
  setup(_, { expose }) {
    expose({
      validate: () => ({ valid: true }),
      save: (scope: unknown) => administrators.save(scope),
      reset: vi.fn(),
      get hasPendingAdministrators() {
        return administrators.hasPending;
      },
    });
    return () => h("div", { class: "administrators-fields-stub" });
  },
});

const stepState = { savesInFooter: false, save: vi.fn() };

const exposeAllocationStep = (expose: (exposed: Record<string, unknown>) => void, emitSaved: () => void) =>
  expose({
    save: async () => {
      await stepState.save();
      emitSaved();
    },
    discard: vi.fn(),
    showInvalid: vi.fn(),
    isDirty: false,
    get savesInFooter() {
      return stepState.savesInFooter;
    },
  });

const ProjectsStepStub = defineComponent({
  name: "ProjectsStep",
  emits: ["saved", "update:current-values", "update:table-rows"],
  props: {
    departmentId: String,
    currentProjectId: String,
    nodePoolId: String,
    nodePoolName: String,
    readOnly: Boolean,
  },
  setup(_, { expose, emit }) {
    exposeAllocationStep(expose, () => emit("saved"));
    return () => h("div");
  },
});

const CpuAllocationStepStub = defineComponent({
  name: "CpuAllocationStep",
  emits: ["saved", "retry-resources"],
  props: {
    entityType: String,
    orgUnitId: String,
    nodePoolId: String,
    nodePoolName: String,
    resources: Array,
    parentResources: Array,
    readOnly: Boolean,
    resourcesPending: Boolean,
    resourcesLoadFailed: Boolean,
  },
  setup(_, { expose, emit }) {
    exposeAllocationStep(expose, () => emit("saved"));
    return () => h("div");
  },
});

const mountForm = (props: Record<string, unknown> = {}) => {
  const pinia = createTestingPinia({ createSpy: vi.fn });
  vi.mocked(usePermissionStore(pinia).hasPermission).mockImplementation(
    (resource, action) => !deniedPermissions.some(([r, a]) => r === resource && a === action),
  );
  vi.mocked(useClusterStore(pinia).getClusterById).mockReturnValue({ uuid: "cluster-1", name: "tokyo" } as never);

  return mount(ProjectEditFormV3, {
    props: {
      project: mockProjectCreationRequest,
      department: mockDepartment,
      isNewProject: true,
      nodePoolsMinimal: [mockCpuEnabledNodePool, mockCpuDisabledNodePool],
      ...props,
    },
    global: {
      plugins: [[Quasar, { plugins: { Notify } }], pinia],
      mocks: { $route: { query: {} }, $router: { push: vi.fn() } },
      stubs: {
        OrgUnitAdministratorsFields: AdministratorsFieldsStub,
        ProjectsStep: ProjectsStepStub,
        CpuAllocationStep: CpuAllocationStepStub,
        RunaiFormWrapper: RunaiFormWrapperStub,
        ScopeNameStep: true,
        SchedulingRulesStep: true,
        AccessRulesStep: true,
      },
    },
  });
};

type Wrapper = ReturnType<typeof mountForm>;

const wizardSteps = (wrapper: Wrapper) =>
  wrapper.findComponent({ name: "RunaiWizardLayout" }).props("steps") as IRunaiWizardLayoutStep[];

const activeStepName = (wrapper: Wrapper) => wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep");

const mountExistingAtStep = async (stepName: string, props: Record<string, unknown> = {}) => {
  mockRouteQuery.stepName = stepName;
  routeMocks.name = "project-edit";
  const wrapper = mountForm({ project: twoPoolProject, isNewProject: false, ...props });
  await flushPromises();
  return wrapper;
};

const clickStep = async (wrapper: Wrapper, name: EStepNames) => {
  wrapper.findComponent({ name: "RunaiWizardLayout" }).vm.$emit("step-click", { step: { name }, name });
  await flushPromises();
};

const withGpu = (gpu: Project["resources"][number]["gpu"]): Project => ({
  ...twoPoolProject,
  resources: [{ ...twoPoolProject.resources[0], gpu }],
});

const savePayload = (wrapper: Wrapper) =>
  (wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Project | ProjectCreationRequest>])[0];

describe("ProjectEditFormV3", () => {
  beforeEach(() => {
    delete mockRouteQuery.stepName;
    deniedPermissions = [];
    routeMocks.name = "project-new";
    vi.clearAllMocks();
    vi.restoreAllMocks();
    vi.mocked(rolesService.list).mockResolvedValue([]);
    vi.mocked(orgUnitService.getProject).mockResolvedValue(twoPoolProject);
    vi.mocked(accessRuleService.getAccessRulesCount).mockResolvedValue(3);
    vi.mocked(accessRuleService.getAllAccessRules).mockResolvedValue([]);
    administrators.hasPending = true;
    administrators.save.mockReset().mockResolvedValue(undefined);
    stepState.savesInFooter = false;
    stepState.save.mockReset().mockResolvedValue(undefined);
  });

  describe("steps", () => {
    it("shows the five steps with Steps 2–5 disabled until the project is created", async () => {
      const wrapper = mountForm();
      await flushPromises();

      const steps = wizardSteps(wrapper);
      expect(steps.map((step) => step.title)).toEqual([
        "Department & name",
        "GPU allocation",
        "CPU allocation",
        "Scheduling rules",
        "Access rules",
      ]);
      expect(steps.slice(1).every((step) => step.disabled)).toBe(true);
    });

    it("hides the CPU allocation step when no node pool has CPU quota on", async () => {
      const wrapper = mountForm({ nodePoolsMinimal: [mockCpuDisabledNodePool] });
      await flushPromises();

      expect(wizardSteps(wrapper).map((step) => step.name)).not.toContain(EStepNames.CPUQuota);
    });

    it("opens the GPU allocation step for a link to today's GPU over quota step", async () => {
      const wrapper = await mountExistingAtStep(EStepNames.OverQuota);

      expect(activeStepName(wrapper)).toBe(EStepNames.GpuQuota);
    });
  });

  describe("Step 1", () => {
    it("offers administrators with the project administrator role", async () => {
      const wrapper = mountForm();
      await flushPromises();

      expect(wrapper.findComponent(AdministratorsFieldsStub).props("defaultRole")).toBe(PROJECT_ADMINISTRATOR_ROLE);
    });

    it("creates the project, saves its administrators and moves to the GPU allocation step", async () => {
      const wrapper = mountForm();
      await flushPromises();

      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
      await flushPromises();
      const payload = savePayload(wrapper);
      expect(payload).toMatchObject({ action: ESaveOrgUnitAction.Continue, project: { name: "new-project" } });

      await payload.onSaved?.({ ...mockProject, id: "project-9" });
      await wrapper.setProps({ isNewProject: false, project: { ...mockProject, id: "project-9" } });
      payload.onComplete?.();
      await flushPromises();

      expect(administrators.save).toHaveBeenCalledWith({
        scopeId: "project-9",
        scopeType: ScopeType.Project,
        clusterId: "cluster-1",
      });
      expect(activeStepName(wrapper)).toBe(EStepNames.GpuQuota);
    });

    it("stays on Step 1 when an administrator couldn't be saved", async () => {
      administrators.save.mockRejectedValue(new Error("failed"));
      const wrapper = mountForm();
      await flushPromises();

      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
      await flushPromises();
      const payload = savePayload(wrapper);
      await payload.onSaved?.({ ...mockProject, id: "project-9" }).catch(() => undefined);
      payload.onComplete?.();
      await flushPromises();

      expect(activeStepName(wrapper)).toBe(EStepNames.ScopeName);
    });

    it("warns before creating and closing a project with nothing allocated", async () => {
      vi.spyOn(storageUtil, "get").mockReturnValue(null);
      const wrapper = mountForm();
      await flushPromises();

      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-close");
      await flushPromises();

      expect(wrapper.findComponent(OrgUnitCreationWarningDialog).props("modelValue")).toBe(true);
      expect(wrapper.emitted("on-save")).toBeUndefined();

      wrapper.findComponent(OrgUnitCreationWarningDialog).vm.$emit("create-and-close");
      await flushPromises();

      expect(savePayload(wrapper).action).toBe(ESaveOrgUnitAction.Close);
    });

    it("creates and closes right away once the warning is dismissed for good", async () => {
      vi.spyOn(storageUtil, "get").mockReturnValue(true);
      const wrapper = mountForm();
      await flushPromises();

      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-close");
      await flushPromises();

      expect(savePayload(wrapper).action).toBe(ESaveOrgUnitAction.Close);
    });
  });

  describe("GPU allocation step", () => {
    it("shows the department's projects for the selected node pool, with this project as the current one", async () => {
      const wrapper = await mountExistingAtStep(EStepNames.GpuQuota);

      expect(wrapper.findComponent(ProjectsStepStub).props()).toMatchObject({
        departmentId: mockProject.parentId,
        currentProjectId: mockProject.id,
        nodePoolId: mockCpuEnabledNodePool.id,
        nodePoolName: mockCpuEnabledNodePool.name,
      });
      expect(wrapper.findComponent(NodePoolsPriorityList).props("disableReorder")).toBe(false);
    });

    it("shows the values being edited in the summary", async () => {
      const wrapper = await mountExistingAtStep(EStepNames.GpuQuota);
      const before = wrapper.findComponent(OrgUnitWizardSummaryV3).props("nodePoolResources");

      wrapper
        .findComponent(ProjectsStepStub)
        .vm.$emit("update:current-values", mockCpuEnabledNodePool.name, { quota: 7 });
      await flushPromises();

      const after = wrapper.findComponent(OrgUnitWizardSummaryV3).props("nodePoolResources");
      expect(after).not.toEqual(before);
      expect(JSON.stringify(after)).toContain("7");
    });

    it("saves the step from the footer and then moves on", async () => {
      stepState.savesInFooter = true;
      const wrapper = await mountExistingAtStep(EStepNames.GpuQuota);

      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
      await flushPromises();

      expect(stepState.save).toHaveBeenCalledTimes(1);
      expect(wrapper.emitted("on-save")).toBeUndefined();
      expect(activeStepName(wrapper)).toBe(EStepNames.CPUQuota);
    });
  });

  describe("CPU allocation step", () => {
    it("validates the project against its department's node pool quota", async () => {
      const wrapper = await mountExistingAtStep(EStepNames.CPUQuota);

      expect(wrapper.findComponent(CpuAllocationStepStub).props()).toMatchObject({
        entityType: EQuotaEntity.project,
        orgUnitId: mockProject.id,
        nodePoolId: mockCpuEnabledNodePool.id,
        parentResources: mockDepartment.resources,
      });
    });

    it("locks the node pool order and the node pools without CPU quota", async () => {
      const wrapper = await mountExistingAtStep(EStepNames.CPUQuota);

      expect(wrapper.findComponent(NodePoolsPriorityList).props()).toMatchObject({
        disableReorder: true,
        disabledNodePools: [mockCpuDisabledNodePool.name],
      });
    });

    it.each([
      { canEditNodePools: true, tooltip: EOrgUnitFormTooltip.ProjectNodePoolCpuQuotaDisabled },
      { canEditNodePools: false, tooltip: EOrgUnitFormTooltip.NodePoolCpuQuotaDisabledNoPermission },
    ])(
      "explains a node pool without CPU quota (can edit node pools: $canEditNodePools)",
      async ({ canEditNodePools, tooltip }) => {
        deniedPermissions = canEditNodePools ? [] : [[ResourceType.Nodepools, Action.Update]];
        const wrapper = await mountExistingAtStep(EStepNames.CPUQuota);

        expect(wrapper.findComponent(NodePoolsPriorityList).props("disabledNodePoolTooltip")).toBe(tooltip);
      },
    );

    it("takes the saved CPU and memory after the step saves", async () => {
      const savedResources = [{ ...twoPoolProject.resources[0], cpu: { deserved: 4000 } }];
      vi.mocked(orgUnitService.getProject).mockResolvedValue({ ...twoPoolProject, resources: savedResources });
      const wrapper = await mountExistingAtStep(EStepNames.CPUQuota);

      wrapper.findComponent(CpuAllocationStepStub).vm.$emit("saved");
      await flushPromises();

      expect(orgUnitService.getProject).toHaveBeenCalledWith(mockProject.id);
      expect(wrapper.findComponent(CpuAllocationStepStub).props("resources")).toMatchObject([
        { cpu: { deserved: 4000 } },
      ]);
    });

    it("holds the CPU save while the GPU maximum saved in the GPU step is still loading", async () => {
      const wrapper = await mountExistingAtStep(EStepNames.GpuQuota);
      wrapper.findComponent(ProjectsStepStub).vm.$emit("saved");
      let resolveReload: (project: Project) => void = () => undefined;
      vi.mocked(orgUnitService.getProject).mockReturnValueOnce(new Promise((resolve) => (resolveReload = resolve)));

      await clickStep(wrapper, EStepNames.CPUQuota);
      const cpuStep = () => wrapper.findComponent(CpuAllocationStepStub);
      expect(cpuStep().props()).toMatchObject({ resourcesPending: true, resourcesLoadFailed: false });

      resolveReload(withGpu({ deserved: 0, limit: -1 }));
      await flushPromises();

      expect(cpuStep().props()).toMatchObject({
        resourcesPending: false,
        resourcesLoadFailed: false,
        resources: [expect.objectContaining({ gpu: { deserved: 0, limit: -1 } })],
      });
    });

    it("blocks the CPU save when the GPU maximum saved in the GPU step fails to load, until a retry loads it", async () => {
      const wrapper = await mountExistingAtStep(EStepNames.GpuQuota);
      wrapper.findComponent(ProjectsStepStub).vm.$emit("saved");
      vi.mocked(orgUnitService.getProject).mockRejectedValueOnce(new Error("Unavailable"));

      await clickStep(wrapper, EStepNames.CPUQuota);
      const cpuStep = () => wrapper.findComponent(CpuAllocationStepStub);
      expect(cpuStep().props()).toMatchObject({ resourcesPending: false, resourcesLoadFailed: true });

      const callsBeforeRetry = vi.mocked(orgUnitService.getProject).mock.calls.length;
      vi.mocked(orgUnitService.getProject).mockResolvedValueOnce(withGpu({ deserved: 0, limit: 0 }));
      cpuStep().vm.$emit("retry-resources");
      await flushPromises();

      expect(orgUnitService.getProject).toHaveBeenCalledTimes(callsBeforeRetry + 1);
      expect(cpuStep().props()).toMatchObject({
        resourcesPending: false,
        resourcesLoadFailed: false,
        resources: [expect.objectContaining({ gpu: { deserved: 0, limit: 0 } })],
      });
    });
  });

  describe("summary", () => {
    it("describes a project under its department", async () => {
      const wrapper = await mountExistingAtStep(EStepNames.GpuQuota);

      expect(wrapper.findComponent(OrgUnitWizardSummaryV3).props()).toMatchObject({
        entityType: EQuotaEntity.project,
        departmentName: mockDepartment.name,
        accessRulesCount: 3,
        administratorsCount: 0,
      });
    });
  });

  describe("step in the URL", () => {
    it("keeps the open step in the URL once the project exists", async () => {
      const wrapper = await mountExistingAtStep(EStepNames.GpuQuota);

      wrapper
        .findComponent({ name: "RunaiWizardLayout" })
        .vm.$emit("step-click", { step: { name: EStepNames.SchedulingRules }, name: EStepNames.SchedulingRules });
      await flushPromises();

      expect(routeMocks.replace).toHaveBeenCalledWith({ query: { stepName: EStepNames.SchedulingRules } });
    });
  });
});
