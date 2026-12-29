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
import { type Project, type ProjectCreationRequest, Units } from "@/swagger-models/org-unit-service-client";
import { OrgUnitWizardSummaryV3 } from "@/components/org-unit/v2/wizard-summary-v3";
import { OrgUnitFormFooter } from "@/components/org-unit/v2/org-unit-form-footer";
import { RunaiFormWrapper } from "@/components/common/runai-form-wrapper";
import { ScopeNameStep } from "@/components/org-unit/v2/project/steps/scope-name-step";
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
import { STORAGE_KEYS } from "@/models/storage.model";
import { useGuidedTourStore } from "@/stores/guided-tour.store";
import {
  mockCpuDisabledNodePool,
  mockCpuEnabledNodePool,
  mockDepartment,
  mockProject,
  mockProjectCreationRequest,
  RunaiFormWrapperStub,
} from "@/components/org-unit/v2/project/project-edit-form-v3/project-edit-form.mock";
import ProjectEditFormV3 from "./project-edit-form-v3.vue";

const mockRouteQuery: { stepName?: string; startTour?: string } = {};
let deniedPermissions: [ResourceType, Action][] = [];

vi.mock("@/services/control-plane/rbac/roles.service/roles.service", () => ({
  rolesService: { list: vi.fn().mockResolvedValue([]) },
}));

const routeMocks = vi.hoisted(() => ({
  replace: vi.fn(),
  name: "project-new",
  leave: undefined as ((to: { name?: string; params: Record<string, string> }) => Promise<boolean>) | undefined,
  update: undefined as
    | ((to: Record<string, Record<string, string>>, from: Record<string, Record<string, string>>) => Promise<boolean>)
    | undefined,
}));
vi.mock("vue-router", () => ({
  useRoute: () => ({ query: mockRouteQuery, params: {}, name: routeMocks.name, meta: {} }),
  useRouter: () => ({ push: vi.fn(), back: vi.fn(), replace: routeMocks.replace }),
  onBeforeRouteLeave: (guard: typeof routeMocks.leave) => {
    routeMocks.leave = guard;
  },
  onBeforeRouteUpdate: (guard: typeof routeMocks.update) => {
    routeMocks.update = guard;
  },
}));

const leaveRequest = vi.hoisted(() => vi.fn());
vi.mock("@/services/infra/router.service/router.service", () => ({ requestToLeave: leaveRequest }));

vi.mock("@/services/control-plane/org-unit.service/org-unit.service", () => ({
  orgUnitService: { getProject: vi.fn(), nodePoolResourcesWritesSettled: vi.fn().mockResolvedValue(undefined) },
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
  emits: ["saved"],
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
    delete mockRouteQuery.startTour;
    deniedPermissions = [];
    routeMocks.name = "project-new";
    vi.clearAllMocks();
    vi.restoreAllMocks();
    vi.mocked(rolesService.list).mockResolvedValue([]);
    vi.mocked(orgUnitService.getProject).mockResolvedValue(twoPoolProject);
    vi.mocked(orgUnitService.nodePoolResourcesWritesSettled).mockResolvedValue(undefined);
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

    it("locks the description and hides the administrators in review mode", async () => {
      const wrapper = mountForm({ project: twoPoolProject, isNewProject: false, readOnly: true });
      await flushPromises();

      expect(wrapper.findComponent(ScopeNameStep).props("readOnly")).toBe(true);
      expect(wrapper.findComponent(AdministratorsFieldsStub).exists()).toBe(false);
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

    it("ends the creation tour but stays on Step 1 when an administrator couldn't be saved", async () => {
      administrators.save.mockRejectedValue(new Error("failed"));
      const wrapper = mountForm();
      const store = useGuidedTourStore();
      store.isProjectTourActive = true;
      store.tourState.activeIndex = 0;
      await flushPromises();

      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
      await flushPromises();
      const payload = savePayload(wrapper);
      await payload.onSaved?.({ ...mockProject, id: "project-9" }).catch(() => undefined);
      payload.onComplete?.();
      await flushPromises();

      expect(activeStepName(wrapper)).toBe(EStepNames.ScopeName);
      expect(store.destroy).toHaveBeenCalledOnce();
      expect(store.continueProjectTourAfterCreate).not.toHaveBeenCalled();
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

  describe("while the chosen department is loading", () => {
    it.each(["submit-and-close", "submit-and-continue"])("doesn't create the project on %s", async (event) => {
      vi.spyOn(storageUtil, "get").mockReturnValue(true);
      const wrapper = mountForm({ isScopeLoading: true });
      await flushPromises();

      expect(wrapper.findComponent(OrgUnitFormFooter).props("disabled")).toBe(true);
      wrapper.findComponent(OrgUnitFormFooter).vm.$emit(event);
      await flushPromises();

      expect(wrapper.emitted("on-save")).toBeUndefined();
    });

    it("creates the project once the department has loaded", async () => {
      const wrapper = mountForm({ isScopeLoading: true });
      await flushPromises();
      await wrapper.setProps({ isScopeLoading: false });

      expect(wrapper.findComponent(OrgUnitFormFooter).props("disabled")).toBe(false);
      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
      await flushPromises();

      expect(wrapper.emitted("on-save")).toHaveLength(1);
    });
  });

  describe("without a department, when the first one chosen failed to load", () => {
    it.each(["submit-and-close", "submit-and-continue"])("doesn't create the project on %s", async (event) => {
      vi.spyOn(storageUtil, "get").mockReturnValue(true);
      const wrapper = mountForm({ project: { ...mockProjectCreationRequest, clusterId: "", parentId: "" } });
      await flushPromises();

      expect(wrapper.findComponent(OrgUnitFormFooter).props("disabled")).toBe(true);
      wrapper.findComponent(OrgUnitFormFooter).vm.$emit(event);
      await flushPromises();

      expect(wrapper.emitted("on-save")).toBeUndefined();
    });
  });

  it("sends the allocation as saved now, which another tab may have changed, with a Step 1 update", async () => {
    const wrapper = await mountExistingAtStep(EStepNames.ScopeName);
    vi.mocked(orgUnitService.getProject).mockResolvedValue({
      ...twoPoolProject,
      resources: [
        { ...twoPoolProject.resources[0], cpu: { deserved: 6000 }, memory: { deserved: 12288, units: Units.Mb } },
      ],
    });

    wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
    await flushPromises();

    expect(orgUnitService.nodePoolResourcesWritesSettled).toHaveBeenCalled();
    expect(savePayload(wrapper).project?.resources?.[0]).toMatchObject({
      cpu: { deserved: 6000 },
      memory: { deserved: 12288 },
    });
  });

  describe("starting the guide from the Help menu", () => {
    const newRoute = (t: string) => ({ params: {}, query: { t } });

    beforeEach(() => {
      leaveRequest.mockReset().mockResolvedValue(false);
    });

    it("asks before the form is rebuilt over a typed draft", async () => {
      const wrapper = mountForm();
      await flushPromises();
      wrapper.findComponent(ScopeNameStep).vm.$emit("update:name", "draft");
      await flushPromises();

      await expect(routeMocks.update?.(newRoute("2"), newRoute("1"))).resolves.toBe(false);
      expect(leaveRequest).toHaveBeenCalledTimes(1);
    });

    it("doesn't ask when nothing was typed", async () => {
      mountForm();
      await flushPromises();

      await expect(routeMocks.update?.(newRoute("2"), newRoute("1"))).resolves.toBe(true);
      expect(leaveRequest).not.toHaveBeenCalled();
    });

    it("doesn't ask for a change that keeps the same form", async () => {
      const wrapper = mountForm();
      await flushPromises();
      wrapper.findComponent(ScopeNameStep).vm.$emit("update:name", "draft");
      await flushPromises();

      await expect(routeMocks.update?.(newRoute("1"), newRoute("1"))).resolves.toBe(true);
      expect(leaveRequest).not.toHaveBeenCalled();
    });
  });

  describe("unsaved draft of a new project", () => {
    const isDirty = (wrapper: Wrapper) => wrapper.findComponent(RunaiFormWrapper).props("initDirty");
    const mountWithTypedName = async () => {
      const wrapper = mountForm();
      await flushPromises();
      wrapper.findComponent(ScopeNameStep).vm.$emit("update:name", "draft");
      await flushPromises();
      return wrapper;
    };

    it("stays unsaved, with the typed name, after choosing another department", async () => {
      const wrapper = await mountWithTypedName();
      expect(isDirty(wrapper)).toBe(true);

      await wrapper.setProps({ project: { ...mockProjectCreationRequest, parentId: "dept-b" } });

      expect(wrapper.findComponent(ScopeNameStep).props()).toMatchObject({ name: "draft", parentId: "dept-b" });
      expect(isDirty(wrapper)).toBe(true);
    });

    it("counts as saved once the project is created with Continue", async () => {
      const wrapper = await mountWithTypedName();
      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
      await flushPromises();

      await wrapper.setProps({ isNewProject: false, project: { ...mockProject, id: "project-9", name: "draft" } });
      savePayload(wrapper).onComplete?.();
      await flushPromises();

      expect(isDirty(wrapper)).toBe(false);
    });
  });

  describe("leaving the page during Save & Close", () => {
    const elsewhere = { name: "projects", params: {} };
    const created = { ...mockProject, id: "project-9" };
    const startSaveAndClose = async () => {
      vi.spyOn(storageUtil, "get").mockReturnValue(true);
      const wrapper = mountForm();
      await flushPromises();
      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-close");
      await flushPromises();
      return savePayload(wrapper);
    };

    beforeEach(() => {
      leaveRequest.mockReset().mockResolvedValue(false);
    });

    it("refuses browser Back while the save is in flight, so the pending administrator is still saved", async () => {
      const payload = await startSaveAndClose();

      await expect(routeMocks.leave?.(elsewhere)).resolves.toBe(false);
      expect(leaveRequest).not.toHaveBeenCalled();

      await payload.onSaved?.(created);
      expect(administrators.save).toHaveBeenCalledWith(expect.objectContaining({ scopeId: "project-9" }));
    });

    it("lets the form close without asking once the project and its administrator are saved", async () => {
      const payload = await startSaveAndClose();

      await payload.onSaved?.(created);

      await expect(routeMocks.leave?.(elsewhere)).resolves.toBe(true);
      expect(leaveRequest).not.toHaveBeenCalled();
    });

    it("asks before leaving after the administrator couldn't be saved", async () => {
      administrators.save.mockRejectedValue(new Error("failed"));
      const payload = await startSaveAndClose();

      await payload.onSaved?.(created).catch(() => undefined);
      payload.onComplete?.();
      await flushPromises();

      await expect(routeMocks.leave?.(elsewhere)).resolves.toBe(false);
      expect(leaveRequest).toHaveBeenCalledOnce();
    });

    it("asks before leaving after the save failed", async () => {
      const payload = await startSaveAndClose();

      payload.onError?.();
      await flushPromises();

      await expect(routeMocks.leave?.(elsewhere)).resolves.toBe(false);
      expect(leaveRequest).toHaveBeenCalledOnce();
    });

    it("refuses to leave while the parent is still saving", async () => {
      await mountExistingAtStep(EStepNames.SchedulingRules, { isProjectSubmitting: true });

      await expect(routeMocks.leave?.(elsewhere)).resolves.toBe(false);
      expect(leaveRequest).not.toHaveBeenCalled();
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

    it("shows only the edited guaranteed GPUs in the summary", async () => {
      const wrapper = await mountExistingAtStep(EStepNames.GpuQuota);
      const before = wrapper.findComponent(OrgUnitWizardSummaryV3).props("nodePoolResources");

      wrapper
        .findComponent(ProjectsStepStub)
        .vm.$emit("update:current-values", mockCpuEnabledNodePool.name, { quota: 7, rank: "High", weight: 2, limit: 9 });
      await flushPromises();

      const after = wrapper.findComponent(OrgUnitWizardSummaryV3).props("nodePoolResources");
      expect(after).not.toEqual(before);
      expect(after).toContainEqual({ name: mockCpuEnabledNodePool.name, details: ["Guaranteed GPUs 7"] });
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

  describe("node pool reorder", () => {
    const savedOrder = [mockCpuDisabledNodePool.name];
    const shownOrder = [mockCpuDisabledNodePool.name, mockCpuEnabledNodePool.name];
    const mountWithOnePoolSaved = () =>
      mountExistingAtStep(EStepNames.GpuQuota, { project: { ...twoPoolProject, defaultNodePools: savedOrder } });

    it("saves the saved list, not every pool of the cluster, after a reorder that ends where it started", async () => {
      const wrapper = await mountWithOnePoolSaved();
      const list = wrapper.findComponent(NodePoolsPriorityList);
      expect(list.props("nodePools")).toEqual(shownOrder);

      list.vm.$emit("update:node-pools", [...shownOrder].reverse());
      list.vm.$emit("update:node-pools", shownOrder);
      await flushPromises();

      await clickStep(wrapper, EStepNames.ScopeName);
      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
      await flushPromises();

      expect(savePayload(wrapper).project?.defaultNodePools).toEqual(savedOrder);
    });

    it("saves the new order when the reorder ends somewhere else", async () => {
      const wrapper = await mountWithOnePoolSaved();
      const reordered = [...shownOrder].reverse();

      wrapper.findComponent(NodePoolsPriorityList).vm.$emit("update:node-pools", reordered);
      await flushPromises();
      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
      await flushPromises();

      expect(savePayload(wrapper).project?.defaultNodePools).toEqual(reordered);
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
      { canEditNodePools: true, tooltip: EOrgUnitFormTooltip.NodePoolCpuQuotaDisabled },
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

    it("blocks the CPU save when the GPU maximum saved in the GPU step fails to load", async () => {
      const wrapper = await mountExistingAtStep(EStepNames.GpuQuota);
      wrapper.findComponent(ProjectsStepStub).vm.$emit("saved");
      vi.mocked(orgUnitService.getProject).mockRejectedValueOnce(new Error("Unavailable"));

      await clickStep(wrapper, EStepNames.CPUQuota);
      const cpuStep = () => wrapper.findComponent(CpuAllocationStepStub);
      expect(cpuStep().props()).toMatchObject({ resourcesPending: false, resourcesLoadFailed: true });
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

  describe("guided tour", () => {
    beforeEach(() => {
      vi.spyOn(storageUtil, "get").mockReturnValue(undefined);
    });

    const exploreDialog = (wrapper: Wrapper) => wrapper.findComponent({ name: "ExploreNewExperienceDialog" });

    it("offers the creation tour on a new project until it's seen", async () => {
      const wrapper = mountForm();
      await flushPromises();

      expect(exploreDialog(wrapper).props()).toMatchObject({ modelValue: true, entityType: "project-v3" });

      vi.spyOn(storageUtil, "get").mockReturnValue(true);
      const seenWrapper = mountForm();
      await flushPromises();
      expect(exploreDialog(seenWrapper).props("modelValue")).toBe(false);
    });

    it("offers it again from the Help menu and drops the request from the URL", async () => {
      vi.spyOn(storageUtil, "get").mockReturnValue(true);
      mockRouteQuery.startTour = "true";
      const wrapper = mountForm();
      await flushPromises();

      expect(exploreDialog(wrapper).props("modelValue")).toBe(true);
      expect(routeMocks.replace).toHaveBeenCalledWith({ query: {} });
    });

    it("never offers the tour on an existing project", async () => {
      const editWrapper = await mountExistingAtStep(EStepNames.GpuQuota);
      expect(exploreDialog(editWrapper).exists()).toBe(false);

      const viewWrapper = await mountExistingAtStep(EStepNames.GpuQuota, { readOnly: true });
      expect(exploreDialog(viewWrapper).exists()).toBe(false);
    });

    it("starts the creation tour from the dialog and marks it seen", async () => {
      const save = vi.spyOn(storageUtil, "save");
      const wrapper = mountForm();
      await flushPromises();

      exploreDialog(wrapper).vm.$emit("start-tour");

      expect(save).toHaveBeenCalledWith(STORAGE_KEYS.PROJECT_V3_TOUR_SEEN, true);
      const [getOptions] = vi.mocked(useGuidedTourStore().openProjectV3GuidedTour).mock.calls[0];
      expect(getOptions()).toEqual({
        hasMultipleNodePools: true,
        hasCpuQuota: true,
      });
    });

    it("marks the tour seen when skipped", async () => {
      const save = vi.spyOn(storageUtil, "save");
      const wrapper = mountForm();
      await flushPromises();

      exploreDialog(wrapper).vm.$emit("skip");

      expect(save).toHaveBeenCalledWith(STORAGE_KEYS.PROJECT_V3_TOUR_SEEN, true);
      expect(useGuidedTourStore().openProjectV3GuidedTour).not.toHaveBeenCalled();
    });

    it("moves the tour on once the project is created", async () => {
      const wrapper = mountForm();
      await flushPromises();
      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
      await flushPromises();
      const payload = savePayload(wrapper);

      await payload.onSaved?.({ ...mockProject, id: "project-9" });
      payload.onComplete?.();
      await flushPromises();

      expect(useGuidedTourStore().continueProjectTourAfterCreate).toHaveBeenCalled();
    });

    it("skips the pool list until multiple pools are available", async () => {
      const wrapper = mountForm({ nodePoolsMinimal: [] });
      await flushPromises();
      exploreDialog(wrapper).vm.$emit("start-tour");
      const [options] = vi.mocked(useGuidedTourStore().openProjectV3GuidedTour).mock.calls[0];
      expect(options().hasMultipleNodePools).toBe(false);
      await wrapper.setProps({ nodePoolsMinimal: [mockCpuEnabledNodePool, mockCpuDisabledNodePool] });
      expect(options().hasMultipleNodePools).toBe(true);
    });

    it("leaves other tours alone when the form closes", async () => {
      const wrapper = mountForm();
      await flushPromises();
      const store = useGuidedTourStore();
      store.isDepartmentTourActive = true;
      wrapper.unmount();
      expect(store.destroy).not.toHaveBeenCalled();
    });

    it("ends the tour when the form closes", async () => {
      const wrapper = mountForm();
      await flushPromises();
      const store = useGuidedTourStore();
      store.isProjectTourActive = true;

      wrapper.unmount();

      expect(store.destroy).toHaveBeenCalled();
    });
  });
});
