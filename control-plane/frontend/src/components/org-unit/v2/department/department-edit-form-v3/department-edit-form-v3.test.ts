/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import OrgUnitQuotaSource from "@/components/org-unit/v2/common/org-unit-quota-source/org-unit-quota-source.vue";
import { defaultQuotaManagement } from "@/models/quota-management.model";
import { RunaiSelect } from "@/components/common/runai-select";
import { CpuAllocationStep } from "@/components/org-unit/v2/department/steps/cpu-allocation-step";
import { CpuQuotaInput } from "@/components/org-unit/v2/common/cpu-quota-input";
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, describe, it, expect, vi, beforeEach } from "vitest";
import { createTestingPinia } from "@pinia/testing";
import { Notify, Quasar } from "quasar";
import { defineComponent, h, inject, ref } from "vue";
import { RunaiViewOnlyBadge, VIEW_ONLY_SECTIONS_KEY } from "@/components/common/runai-view-only-badge";
import { usePermissionStore } from "@/stores/permissions.store";
import { useClusterStore } from "@/stores/cluster.store";
import { accessRuleService } from "@/services/control-plane/rbac/access-rule.service/access-rule.service";
import { Action, ResourceType, ScopeType, type AccessRule } from "@/swagger-models/authorization-client";
import { rolesService } from "@/services/control-plane/rbac/roles.service/roles.service";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { OrgUnitWizardSummaryV3 } from "@/components/org-unit/v2/wizard-summary-v3";
import { storageUtil } from "@/utils/storage.util";
import { STORAGE_KEYS } from "@/models/storage.model";
import { useGuidedTourStore } from "@/stores/guided-tour.store";
import { EDepartmentTourVariant } from "@/services/guided-tour.service/guided-tours";
import DepartmentEditFormV3 from "./department-edit-form-v3.vue";
import { ScopeNameStep } from "@/components/org-unit/v2/department/steps/scope-name-step";
import { RunaiClusterSection } from "@/components/common/runai-cluster-selection/runai-cluster-section";
import { DepartmentNameSection } from "@/components/department/department-edit-form/department-name-section";
import { SchedulingRulesStep } from "@/components/org-unit/v2/common/scheduling-rules-step";
import { AccessRulesStep } from "@/components/org-unit/v2/common/access-rules-step";
import { NodePoolsPriorityList } from "@/components/org-unit/v2/common/node-pools-priority-list";
import { UnsavedChangesDialog } from "@/components/org-unit/v2/common/unsaved-changes-dialog";
import { useUnsavedChangesGuard } from "@/composables/org-unit/use-unsaved-changes-guard.composable";
import { RunaiFormWrapper } from "@/components/common/runai-form-wrapper";
import { OrgUnitFormFooter } from "@/components/org-unit/v2/org-unit-form-footer";
import {
  DEPARTMENT_ADMINISTRATOR_ROLE,
  EOrgUnitFormTooltip,
  EStepNames,
  ESaveOrgUnitAction,
  type ISaveOrgUnitPayload,
} from "@/models/org-unit-forms.model";
import type { IRunaiWizardLayoutStep } from "@/models/runai-wizard-layout.model";
import type { Department } from "@/swagger-models/org-unit-service-client";
import {
  mockCpuDisabledNodePool,
  mockCpuEnabledNodePool,
  mockDepartment,
  RunaiFormWrapperStub,
} from "@/components/org-unit/v2/department/department-edit-form-v2/department-edit-form-v2.mock";

const mockRouteQuery: { stepName?: string; startTour?: string } = {};
let deniedPermissions: [ResourceType, Action][] = [];

const rule = (id: number, roleName: string, roleId = 7) =>
  ({ id, roleId, roleName, subjectId: `user-${id}@run.ai`, scopeType: ScopeType.Department }) as AccessRule;

const administratorRules = (count: number) =>
  Array.from({ length: count }, (_, index) => rule(index + 1, DEPARTMENT_ADMINISTRATOR_ROLE));

const mockCounts = (administratorsCount: number, accessRulesCount: number) => {
  vi.mocked(accessRuleService.getAllAccessRules).mockResolvedValue(administratorRules(administratorsCount));
  vi.mocked(accessRuleService.getAccessRulesCount).mockResolvedValue(accessRulesCount);
};

vi.mock("@/services/control-plane/rbac/roles.service/roles.service", () => ({
  rolesService: { list: vi.fn().mockResolvedValue([]) },
}));

interface IRouteStub {
  params: Record<string, string | undefined>;
  query: Record<string, string | undefined>;
}

const routeGuards = vi.hoisted(() => ({
  leave: undefined as ((to: { name?: string; params: Record<string, string> }) => Promise<boolean>) | undefined,
  update: undefined as ((to: IRouteStub, from: IRouteStub) => Promise<boolean>) | undefined,
  replace: vi.fn(),
  name: "department-new",
}));
vi.mock("vue-router", () => ({
  useRoute: () => ({ query: mockRouteQuery, params: {}, name: routeGuards.name, meta: {} }),
  useRouter: () => ({ push: vi.fn(), back: vi.fn(), replace: routeGuards.replace }),
  onBeforeRouteLeave: (guard: typeof routeGuards.leave) => {
    routeGuards.leave = guard;
  },
  onBeforeRouteUpdate: (guard: typeof routeGuards.update) => {
    routeGuards.update = guard;
  },
}));

const leaveRequest = vi.hoisted(() => vi.fn());
vi.mock("@/services/infra/router.service/router.service", () => ({ requestToLeave: leaveRequest }));

vi.mock("@/services/control-plane/org-unit.service/org-unit.service", () => ({
  orgUnitService: {
    isDepartmentNameUnique: vi.fn().mockResolvedValue(true),
    getDepartment: vi.fn(),
    countProjects: vi.fn().mockResolvedValue(4),
    updateQuotaSource: vi.fn(),
    getQuotaSource: vi.fn(),
  },
}));

vi.mock("@/services/control-plane/rbac/access-rule.service/access-rule.service", () => ({
  accessRuleService: {
    getAccessRulesCount: vi.fn().mockResolvedValue(3),
    getAllAccessRules: vi.fn().mockResolvedValue([]),
    deleteAccessRule: vi.fn().mockResolvedValue(undefined),
  },
}));

const twoPoolDepartment = {
  ...mockDepartment,
  defaultNodePools: [mockCpuEnabledNodePool.name, mockCpuDisabledNodePool.name],
} as Department;

const administrators = {
  validation: { valid: true } as { valid: boolean; message?: string },
  hasPending: true,
  save: vi.fn(),
  reset: vi.fn(),
};

const gpuStep = { dirty: false, savesInFooter: false, save: vi.fn(), discard: vi.fn() };

const GpuAllocationStepStub = defineComponent({
  name: "GpuAllocationStep",
  emits: ["update:department-values", "saved"],
  props: { departmentId: String, nodePoolId: String, nodePoolName: String, readOnly: Boolean },
  setup(_, { expose, emit }) {
    expose({
      save: async () => {
        await gpuStep.save();
        emit("saved");
      },
      discard: () => gpuStep.discard(),
      get isDirty() {
        return gpuStep.dirty;
      },
      get savesInFooter() {
        return gpuStep.savesInFooter;
      },
    });
    return () => h("div", { class: "gpu-allocation-step-stub" });
  },
});

const cpuStep = { dirty: false, savesInFooter: false, save: vi.fn(), discard: vi.fn(), showInvalid: vi.fn() };

const CpuAllocationStepStub = defineComponent({
  name: "CpuAllocationStep",
  emits: ["saved", "retry-resources"],
  props: {
    departmentId: String,
    nodePoolId: String,
    nodePoolName: String,
    resources: Array,
    nodePoolQuotaStatuses: Array,
    subordinateResources: Array,
    nodePoolTotals: Object,
    readOnly: Boolean,
    isOnlyNodePool: Boolean,
    resourcesPending: Boolean,
    resourcesLoadFailed: Boolean,
  },
  setup(_, { expose, emit }) {
    expose({
      save: async () => {
        await cpuStep.save();
        emit("saved");
      },
      discard: () => cpuStep.discard(),
      showInvalid: () => cpuStep.showInvalid(),
      get isDirty() {
        return cpuStep.dirty;
      },
      get savesInFooter() {
        return cpuStep.savesInFooter;
      },
    });
    return () => h("div", { class: "cpu-allocation-step-stub" });
  },
});

const projectsStep = { dirty: false, savesInFooter: false, save: vi.fn(), discard: vi.fn() };

const ProjectsStepStub = defineComponent({
  name: "ProjectsStep",
  emits: ["project-created", "update:table-rows", "saved"],
  props: { departmentId: String, nodePoolId: String, nodePoolName: String, readOnly: Boolean },
  setup(_, { expose }) {
    expose({
      save: () => projectsStep.save(),
      discard: () => projectsStep.discard(),
      get isDirty() {
        return projectsStep.dirty;
      },
      get savesInFooter() {
        return projectsStep.savesInFooter;
      },
    });
    return () => h("div", { class: "projects-step-stub" });
  },
});

const AdministratorsFieldsStub = defineComponent({
  name: "OrgUnitAdministratorsFields",
  emits: ["update:count", "update:has-unsaved", "delete-existing"],
  props: { existingAdministrators: { type: Array, default: () => [] } },
  setup(_, { expose }) {
    expose({
      validate: () => administrators.validation,
      save: (scope: unknown) => administrators.save(scope),
      reset: () => administrators.reset(),
      get hasPendingAdministrators() {
        return administrators.hasPending;
      },
    });
    return () => h("div", { class: "administrators-fields-stub" });
  },
});

const mountForm = (
  props: Record<string, unknown> = {},
  stubs: Record<string, unknown> = {},
  provide: Record<symbol, unknown> = {},
) => {
  const pinia = createTestingPinia({ createSpy: vi.fn });
  vi.mocked(usePermissionStore(pinia).hasPermission).mockImplementation(
    (resource, action) => !deniedPermissions.some(([r, a]) => r === resource && a === action),
  );
  vi.mocked(useClusterStore(pinia).getClusterById).mockReturnValue({ uuid: "cluster-1", name: "tokyo" } as never);

  return mount(DepartmentEditFormV3, {
    props: {
      department: twoPoolDepartment,
      isNewDepartment: true,
      nodePoolsMinimal: [mockCpuEnabledNodePool, mockCpuDisabledNodePool],
      ...props,
    },
    global: {
      plugins: [[Quasar, { plugins: { Notify } }], pinia],
      provide,
      mocks: { $route: { query: {} }, $router: { push: vi.fn() } },
      stubs: {
        OrgUnitAdministratorsFields: AdministratorsFieldsStub,
        GpuAllocationStep: GpuAllocationStepStub,
        ProjectsStep: ProjectsStepStub,
        CpuAllocationStep: CpuAllocationStepStub,
        RunaiFormWrapper: RunaiFormWrapperStub,
        SchedulingRulesStep: true,
        AccessRulesStep: true,
        ...stubs,
      },
    },
  });
};

const wizardSteps = (wrapper: ReturnType<typeof mountForm>) =>
  wrapper.findComponent({ name: "RunaiWizardLayout" }).props("steps") as IRunaiWizardLayoutStep[];

const mountAtStep = async (stepName: EStepNames, props: Record<string, unknown> = {}) => {
  mockRouteQuery.stepName = stepName;
  const wrapper = mountForm(props);
  await flushPromises();
  return wrapper;
};

const clickStep = async (wrapper: ReturnType<typeof mountForm>, stepName: EStepNames) => {
  wrapper
    .findComponent({ name: "RunaiWizardLayout" })
    .vm.$emit("step-click", { step: { name: stepName }, name: stepName });
  await flushPromises();
};

describe("DepartmentEditFormV3", () => {
  beforeEach(() => {
    delete mockRouteQuery.stepName;
    delete mockRouteQuery.startTour;
    deniedPermissions = [];
    routeGuards.name = "department-new";
    vi.clearAllMocks();
    vi.mocked(orgUnitService.getDepartment).mockResolvedValue(twoPoolDepartment);
    gpuStep.dirty = false;
    gpuStep.savesInFooter = false;
    projectsStep.savesInFooter = false;
    cpuStep.dirty = false;
    cpuStep.savesInFooter = false;
    cpuStep.save.mockReset().mockResolvedValue(undefined);
    cpuStep.showInvalid.mockReset();
    administrators.validation = { valid: true };
    administrators.hasPending = true;
    administrators.save.mockReset().mockResolvedValue(undefined);
  });

  describe("quota ownership in the enabled V3 form", () => {
    it("shows the real quota source section only for existing departments and refreshes asynchronously", async () => {
      const refreshQuotaObject = vi.fn().mockResolvedValue(undefined);
      const wrapper = await mountAtStep(EStepNames.QuotaSource, {
        isNewDepartment: false,
        refreshQuotaObject,
        department: { ...twoPoolDepartment, quotaManagement: defaultQuotaManagement },
      });
      expect(wrapper.findComponent(OrgUnitQuotaSource).exists()).toBe(true);
      expect(wrapper.get('[aria-label="Quota management"]').text()).toContain("Quota sync:");
      expect(wrapper.findComponent(RunaiSelect).props("modelValue")).toBe("runai");
      await wrapper.get('[aid="quota-source-refresh"]').trigger("click");
      await flushPromises();
      expect(refreshQuotaObject).toHaveBeenCalledWith(true, expect.any(String));
      expect((wrapper.vm as unknown as { getActiveStep: () => string }).getActiveStep()).toBe(EStepNames.QuotaSource);
      wrapper.unmount();
      const creation = mountForm();
      expect(wizardSteps(creation).map(({ name }) => name)).not.toContain(EStepNames.QuotaSource);
      creation.unmount();
    });

    it("switches source through the real V3 source controls with a revision and draft-fenced refresh", async () => {
      const refreshQuotaObject = vi.fn().mockResolvedValue(undefined);
      const invalidateQuotaRefresh = vi.fn();
      vi.mocked(orgUnitService.updateQuotaSource).mockResolvedValue({ ...defaultQuotaManagement, revision: 9 });
      mockRouteQuery.stepName = EStepNames.QuotaSource;
      const wrapper = mountForm(
        {
          isNewDepartment: false,
          refreshQuotaObject,
          invalidateQuotaRefresh,
          department: {
            ...twoPoolDepartment,
            quotaManagement: { ...defaultQuotaManagement, source: "kubernetes", revision: 8, canEditQuotas: false },
          },
        },
        { QDialog: { template: "<div><slot /></div>" } },
      );
      await flushPromises();
      wrapper.findComponent(RunaiSelect).vm.$emit("update:model-value", "runai");
      await flushPromises();
      await wrapper.get('[aid="quota-source-confirm"]').trigger("click");
      await flushPromises();
      expect(orgUnitService.updateQuotaSource).toHaveBeenCalledWith("departments", twoPoolDepartment.id, "runai", 8);
      expect(invalidateQuotaRefresh).toHaveBeenCalledOnce();
      expect(refreshQuotaObject).toHaveBeenCalledWith(true, expect.any(String));
      wrapper.unmount();
    });

    it.each([
      { source: "kubernetes", phase: "synced" },
      { source: "runai", phase: "pending" },
    ])("locks CPU numbers, not lifecycle or independent projects, for $source/$phase", async ({ source, phase }) => {
      const wrapper = await mountAtStep(EStepNames.CPUQuota, {
        isNewDepartment: false,
        department: {
          ...twoPoolDepartment,
          quotaManagement: {
            ...defaultQuotaManagement,
            source,
            revision: 5,
            canEditQuotas: false,
            syncStatus: { phase },
          },
        },
      });
      expect(wrapper.findComponent(CpuAllocationStepStub).props("readOnly")).toBe(true);
      expect(wrapper.findComponent(CpuAllocationStepStub).vm.$attrs["read-only-message"]).toBeTruthy();
      await clickStep(wrapper, EStepNames.GpuQuota);
      expect(wrapper.findComponent(GpuAllocationStepStub).props("readOnly")).toBe(false);
      expect(wrapper.findComponent(GpuAllocationStepStub).vm.$attrs["quotas-locked"]).toBe(true);
      expect(wrapper.findComponent(NodePoolsPriorityList).props("disableReorder")).toBe(false);
      await clickStep(wrapper, EStepNames.Projects);
      expect(wrapper.findComponent(ProjectsStepStub).props("readOnly")).toBe(false);
      await clickStep(wrapper, EStepNames.SchedulingRules);
      expect(wrapper.findComponent(SchedulingRulesStep).props("readOnly")).toBe(false);
      wrapper.unmount();
    });

    it("keeps the refresh fingerprint stable when opening a clean real allocation step, but tracks dirty CPU edits", async () => {
      mockRouteQuery.stepName = EStepNames.QuotaSource;
      const wrapper = mountForm({ isNewDepartment: false }, { CpuAllocationStep: false });
      await flushPromises();
      const form = wrapper.vm as unknown as { getEditState: () => string; hasUnsavedChanges: () => boolean };
      const cleanSourceState = form.getEditState();

      await clickStep(wrapper, EStepNames.CPUQuota);
      expect(wrapper.findComponent(CpuAllocationStep).exists()).toBe(true);
      expect(form.hasUnsavedChanges()).toBe(false);
      expect(form.getEditState()).toBe(cleanSourceState);

      wrapper.findComponent(CpuQuotaInput).vm.$emit("update:model-value", 6);
      await flushPromises();
      expect(form.hasUnsavedChanges()).toBe(true);
      const firstDraft = form.getEditState();
      expect(firstDraft).not.toBe(cleanSourceState);
      wrapper.findComponent(CpuQuotaInput).vm.$emit("update:model-value", 7);
      await flushPromises();
      expect(form.getEditState()).not.toBe(firstDraft);
      (wrapper.findComponent(CpuAllocationStep).vm as unknown as { discard: () => void }).discard();
      await flushPromises();
      expect(form.getEditState()).toBe(cleanSourceState);
      wrapper.unmount();
    });

    it("exposes changing draft state even while the form remains dirty, and discards it", async () => {
      const wrapper = mountForm({ isNewDepartment: false }, { ScopeNameStep: true });
      await flushPromises();
      const form = wrapper.vm as unknown as {
        getEditState: () => string;
        hasUnsavedChanges: () => boolean;
        discard: () => void;
      };
      wrapper.findComponent(ScopeNameStep).vm.$emit("update:description", "first edit");
      await flushPromises();
      const first = form.getEditState();
      wrapper.findComponent(ScopeNameStep).vm.$emit("update:description", "second edit");
      await flushPromises();
      expect(form.hasUnsavedChanges()).toBe(true);
      expect(form.getEditState()).not.toBe(first);
      form.discard();
      await flushPromises();
      expect(form.hasUnsavedChanges()).toBe(false);
      wrapper.unmount();
    });
  });

  it("shows the six steps with Steps 2–6 disabled until Step 1 is done", async () => {
    const wrapper = mountForm();
    await flushPromises();

    const steps = wizardSteps(wrapper);
    expect(steps.map((step) => step.title)).toEqual([
      "Cluster & name",
      "GPU allocation",
      "CPU allocation",
      "Projects",
      "Scheduling rules",
      "Access rules",
    ]);
    expect(steps.slice(1).every((step) => step.disabled)).toBe(true);
    expect(wrapper.findComponent(ScopeNameStep).exists()).toBe(true);
  });

  it("switches to the narrow layout below the design's 1680px wide frame", async () => {
    const wrapper = mountForm();
    await flushPromises();

    const layout = wrapper.findComponent({ name: "RunaiWizardLayout" });
    expect(layout.props()).toMatchObject({
      width: "1201px",
      collapseLeftOnSmallScreen: true,
      hideRightOnSmallScreen: true,
      collapseLeftBreakpoint: 1680,
      hideRightBreakpoint: 1680,
    });
  });

  it("hides the CPU allocation step when no node pool has CPU quota on", async () => {
    const wrapper = mountForm({ nodePoolsMinimal: [mockCpuDisabledNodePool] });
    await flushPromises();

    expect(wizardSteps(wrapper).map((step) => step.name)).not.toContain(EStepNames.CPUQuota);
  });

  it("keeps the GPU allocation step when no node pool has quota on", async () => {
    const noQuotaPool = {
      ...mockCpuDisabledNodePool,
      schedulingCapabilities: { ...mockCpuDisabledNodePool.schedulingCapabilities, quota: false },
    };
    const wrapper = mountForm({ nodePoolsMinimal: [noQuotaPool] });
    await flushPromises();

    expect(wizardSteps(wrapper).map((step) => step.name)).toContain(EStepNames.GpuQuota);
  });

  it("opens every step in edit mode", async () => {
    const wrapper = mountForm({ isNewDepartment: false });
    await flushPromises();

    expect(wizardSteps(wrapper).every((step) => !step.disabled)).toBe(true);
  });

  it.each([
    { stepName: EStepNames.GpuQuota, disabled: [] },
    { stepName: EStepNames.CPUQuota, disabled: [mockCpuDisabledNodePool.name] },
  ])("lists every node pool with the first one selected in $stepName", async ({ stepName, disabled }) => {
    const wrapper = await mountAtStep(stepName, { isNewDepartment: false });

    const panel = wrapper.findComponent(NodePoolsPriorityList);
    expect(panel.props("nodePools")).toEqual(twoPoolDepartment.defaultNodePools);
    expect(panel.props("disabledNodePools")).toEqual(disabled);
    expect(panel.props("modelValue")).toBe(mockCpuEnabledNodePool.name);
  });

  it("disables the node pools without CPU quota in the CPU step and selects the first one with it", async () => {
    const wrapper = await mountAtStep(EStepNames.CPUQuota, {
      isNewDepartment: false,
      department: {
        ...twoPoolDepartment,
        defaultNodePools: [mockCpuDisabledNodePool.name, mockCpuEnabledNodePool.name],
      },
    });

    const panel = wrapper.findComponent(NodePoolsPriorityList);
    expect(panel.props("nodePools")).toEqual([mockCpuDisabledNodePool.name, mockCpuEnabledNodePool.name]);
    expect(panel.props("disabledNodePools")).toEqual([mockCpuDisabledNodePool.name]);
    expect(panel.props("disabledNodePoolTooltip")).toBe("To enable CPU quota, go to the node pool's form.");
    expect(panel.props("modelValue")).toBe(mockCpuEnabledNodePool.name);
  });

  describe("administrators", () => {
    afterEach(() => {
      vi.mocked(accessRuleService.getAccessRulesCount).mockResolvedValue(3);
      vi.mocked(accessRuleService.getAllAccessRules).mockResolvedValue([]);
    });

    const createFromStep1 = async () => {
      const wrapper = mountForm({}, { ScopeNameStep: true });
      await flushPromises();
      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
      await flushPromises();
      return wrapper;
    };

    it("shows the administrators card when creating and editing, not in view mode", async () => {
      const wrapper = mountForm();
      await flushPromises();
      expect(wrapper.find(".administrators-fields-stub").exists()).toBe(true);

      const editWrapper = mountForm({ isNewDepartment: false });
      await flushPromises();
      expect(editWrapper.find(".administrators-fields-stub").exists()).toBe(true);

      const viewWrapper = mountForm({ isNewDepartment: false, readOnly: true });
      await flushPromises();
      expect(viewWrapper.find(".administrators-fields-stub").exists()).toBe(false);
    });

    it("doesn't save or announce administrators when none are pending", async () => {
      administrators.hasPending = false;
      const wrapper = mountForm({ isNewDepartment: false }, { ScopeNameStep: true });
      await flushPromises();
      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
      await flushPromises();
      const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];
      const notify = vi.spyOn(Notify, "create");

      await payload.onSaved?.({ ...twoPoolDepartment, id: "dep-9" } as Department);

      expect(administrators.save).not.toHaveBeenCalled();
      expect(notify).not.toHaveBeenCalled();
    });

    it("doesn't load access rules the user can't read", async () => {
      const wrapper = await mountAtStep(EStepNames.AccessRules, {
        isNewDepartment: false,
        department: { ...twoPoolDepartment, id: "dep-9" },
      });
      vi.mocked(usePermissionStore().hasPermission).mockImplementation(
        (resource) => resource !== ResourceType.AccessRules,
      );
      vi.mocked(accessRuleService.getAllAccessRules).mockClear();
      vi.mocked(accessRuleService.getAccessRulesCount).mockClear();

      wrapper.findComponent(AccessRulesStep).vm.$emit("access-rule-deleted");
      await flushPromises();

      expect(accessRuleService.getAllAccessRules).not.toHaveBeenCalled();
      expect(wrapper.findComponent(OrgUnitWizardSummaryV3).props("administratorsCount")).toBeUndefined();
    });

    it("treats administrators that aren't saved yet as unsaved changes", async () => {
      const wrapper = mountForm({ isNewDepartment: false });
      await flushPromises();
      const initDirty = () => wrapper.findComponent(RunaiFormWrapper).props("initDirty");
      expect(initDirty()).toBe(false);

      wrapper.findComponent(AdministratorsFieldsStub).vm.$emit("update:has-unsaved", true);
      await flushPromises();

      expect(initDirty()).toBe(true);
    });

    it("doesn't create the department while the administrators are incomplete", async () => {
      administrators.validation = { valid: false, message: "Select at least one subject." };
      const wrapper = await createFromStep1();

      expect(wrapper.emitted("on-save")).toBeUndefined();
    });

    it("creates the administrators once the department exists, then reloads both counts", async () => {
      const wrapper = await createFromStep1();
      const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];
      mockCounts(1, 2);

      await payload.onSaved?.({ ...mockDepartment, id: "dep-9", clusterId: "cluster-1" } as Department);
      await flushPromises();

      expect(administrators.save).toHaveBeenCalledWith({
        scopeId: "dep-9",
        scopeType: ScopeType.Department,
        clusterId: "cluster-1",
      });
      expect(wrapper.findComponent(OrgUnitWizardSummaryV3).props()).toMatchObject({
        accessRulesCount: 2,
        administratorsCount: 1,
      });
    });

    it("doesn't reload the access rules count when creating and closing", async () => {
      const wrapper = mountForm({}, { ScopeNameStep: true });
      await flushPromises();
      vi.spyOn(storageUtil, "get").mockReturnValue(true);
      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-close");
      await flushPromises();
      const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];
      vi.mocked(accessRuleService.getAccessRulesCount).mockClear();

      await payload.onSaved?.({ ...mockDepartment, id: "dep-9", clusterId: "cluster-1" } as Department);

      expect(administrators.save).toHaveBeenCalled();
      expect(accessRuleService.getAccessRulesCount).not.toHaveBeenCalled();
    });

    it.each(["submit-and-continue", "submit-and-close"])(
      "stays on Step 1 with the counts reloaded when administrators fail on %s",
      async (event) => {
        vi.spyOn(storageUtil, "get").mockReturnValue(true);
        administrators.save.mockRejectedValueOnce(new Error("Couldn't add grace@run.ai as administrator"));
        const wrapper = mountForm({}, { ScopeNameStep: true });
        await flushPromises();
        wrapper.findComponent(OrgUnitFormFooter).vm.$emit(event);
        await flushPromises();
        const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];
        mockCounts(1, 1);

        await expect(payload.onSaved?.({ ...mockDepartment, id: "dep-9" } as Department)).rejects.toThrow();
        await wrapper.setProps({ isNewDepartment: false, department: { ...twoPoolDepartment, id: "dep-9" } });
        payload.onComplete?.();
        await flushPromises();

        expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe(EStepNames.ScopeName);
        expect(wizardSteps(wrapper)[0].done).toBe(false);
        expect(wrapper.findComponent(OrgUnitFormFooter).props("submittingAction")).toBeNull();
        expect(wrapper.findComponent(OrgUnitWizardSummaryV3).props("administratorsCount")).toBe(1);
      },
    );

    describe("leaving Step 1 of an existing department", () => {
      const editStep1 = async () => {
        const wrapper = mountForm({ isNewDepartment: false }, { ScopeNameStep: true });
        await flushPromises();
        return wrapper;
      };
      const isDialogOpen = (wrapper: ReturnType<typeof mountForm>) =>
        wrapper.findComponent(UnsavedChangesDialog).props("modelValue");

      it("asks to save a changed name before opening another step", async () => {
        const wrapper = await editStep1();
        wrapper.findComponent(ScopeNameStep).vm.$emit("update:name", "renamed");
        await clickStep(wrapper, EStepNames.GpuQuota);

        expect(isDialogOpen(wrapper)).toBe(true);
        wrapper.findComponent(UnsavedChangesDialog).vm.$emit("save");
        await flushPromises();
        const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];
        expect(payload).toMatchObject({ action: ESaveOrgUnitAction.Save, department: { name: "renamed" } });

        payload.onComplete?.();
        await flushPromises();
        expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe(EStepNames.GpuQuota);
      });

      it("asks about administrators that aren't saved yet, and discarding restores the name", async () => {
        const wrapper = await editStep1();
        wrapper.findComponent(AdministratorsFieldsStub).vm.$emit("update:has-unsaved", true);
        wrapper.findComponent(ScopeNameStep).vm.$emit("update:name", "renamed");
        await clickStep(wrapper, EStepNames.GpuQuota);
        expect(isDialogOpen(wrapper)).toBe(true);

        wrapper.findComponent(UnsavedChangesDialog).vm.$emit("discard");
        await flushPromises();

        expect(administrators.reset).toHaveBeenCalled();
        expect(wrapper.emitted("on-save")).toBeUndefined();
        expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe(EStepNames.GpuQuota);
        await clickStep(wrapper, EStepNames.ScopeName);
        expect(wrapper.findComponent(ScopeNameStep).props("name")).toBe(mockDepartment.name);
      });

      it("asks about unsaved changes before the last step closes, and closes without saving the department", async () => {
        const DirtyAccessRulesStep = defineComponent({
          name: "AccessRulesStep",
          setup() {
            useUnsavedChangesGuard().registerStepGuard(EStepNames.AccessRules, {
              isDirty: () => true,
              save: vi.fn(),
              discard: vi.fn(),
            });
            return () => h("div");
          },
        });
        const wrapper = mountForm(
          { isNewDepartment: false },
          { ScopeNameStep: true, AccessRulesStep: DirtyAccessRulesStep },
        );
        await flushPromises();
        await clickStep(wrapper, EStepNames.AccessRules);

        wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-close");
        await flushPromises();

        expect(isDialogOpen(wrapper)).toBe(true);
        wrapper.findComponent(UnsavedChangesDialog).vm.$emit("discard");
        await flushPromises();
        expect(wrapper.emitted("on-cancel")).toHaveLength(1);
        expect(wrapper.emitted("on-save")).toBeUndefined();
      });

      it("doesn't ask when Step 1's own save buttons are used", async () => {
        const wrapper = await editStep1();
        wrapper.findComponent(ScopeNameStep).vm.$emit("update:name", "renamed");
        wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
        await flushPromises();

        expect(isDialogOpen(wrapper)).toBe(false);
        expect(wrapper.emitted("on-save")).toHaveLength(1);
      });
    });

    describe("editing an existing department", () => {
      const mountEdit = async () => {
        const wrapper = mountForm({ isNewDepartment: false, department: { ...twoPoolDepartment, id: "dep-9" } });
        await flushPromises();
        return wrapper;
      };
      const administratorsCount = (wrapper: ReturnType<typeof mountForm>) =>
        wrapper.findComponent(OrgUnitWizardSummaryV3).props("administratorsCount");

      beforeEach(() => {
        mockCounts(4, 7);
      });

      it("lists and counts this department's administrator rules", async () => {
        const wrapper = await mountEdit();

        expect(vi.mocked(accessRuleService.getAllAccessRules).mock.calls.at(-1)?.[0]).toEqual([
          expect.stringContaining(ScopeType.Department),
          expect.stringContaining("dep-9"),
        ]);
        expect(administratorsCount(wrapper)).toBe(4);
        expect(wrapper.findComponent(AdministratorsFieldsStub).props("existingAdministrators")).toHaveLength(4);
        expect(wrapper.findComponent(OrgUnitWizardSummaryV3).props("accessRulesCount")).toBe(7);
      });

      it("counts custom roles that can update projects, not other roles", async () => {
        const projectPermission = (actions: string[]) => [{ resourceType: ResourceType.Project, actions }];
        vi.mocked(rolesService.list).mockResolvedValueOnce([
          { id: 50, name: "Department lead", custom: true, permissions: projectPermission(["read", "update"]) },
          { id: 51, name: "Project reader", custom: true, permissions: projectPermission(["read"]) },
          { id: 52, name: "Editor", custom: false, permissions: projectPermission(["read", "update"]) },
        ] as never);
        vi.mocked(accessRuleService.getAllAccessRules).mockResolvedValue([
          rule(1, DEPARTMENT_ADMINISTRATOR_ROLE),
          rule(2, "Department lead", 50),
          rule(3, "Project reader", 51),
          rule(4, "Editor", 52),
        ]);
        const wrapper = await mountEdit();

        expect(administratorsCount(wrapper)).toBe(2);
      });

      it("shows the count as not set when the user can't read roles", async () => {
        const wrapper = await mountAtStep(EStepNames.AccessRules, {
          isNewDepartment: false,
          department: { ...twoPoolDepartment, id: "dep-9" },
        });
        expect(administratorsCount(wrapper)).toBe(4);
        vi.mocked(usePermissionStore().hasPermission).mockImplementation((resource) => resource !== ResourceType.Roles);

        wrapper.findComponent(AccessRulesStep).vm.$emit("access-rule-deleted");
        await flushPromises();

        expect(administratorsCount(wrapper)).toBeUndefined();
      });

      it("keeps the list when a delete fails", async () => {
        const wrapper = await mountEdit();
        vi.mocked(accessRuleService.deleteAccessRule).mockRejectedValueOnce(new Error("failed"));
        const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
        vi.mocked(accessRuleService.getAllAccessRules).mockClear();

        wrapper
          .findComponent(AdministratorsFieldsStub)
          .vm.$emit("delete-existing", rule(2, DEPARTMENT_ADMINISTRATOR_ROLE));
        await flushPromises();

        expect(accessRuleService.getAllAccessRules).not.toHaveBeenCalled();
        expect(administratorsCount(wrapper)).toBe(4);
        errorSpy.mockRestore();
      });

      it("deletes an administrator from the list right away and reloads the counts", async () => {
        const wrapper = await mountEdit();
        mockCounts(3, 6);

        wrapper
          .findComponent(AdministratorsFieldsStub)
          .vm.$emit("delete-existing", rule(2, DEPARTMENT_ADMINISTRATOR_ROLE));
        await flushPromises();

        expect(accessRuleService.deleteAccessRule).toHaveBeenCalledWith(2);
        expect(administratorsCount(wrapper)).toBe(3);
        expect(wrapper.findComponent(OrgUnitWizardSummaryV3).props("accessRulesCount")).toBe(6);
      });

      it("shows the count as not set when a reload fails", async () => {
        const wrapper = await mountAtStep(EStepNames.AccessRules, {
          isNewDepartment: false,
          department: { ...twoPoolDepartment, id: "dep-9" },
        });
        expect(administratorsCount(wrapper)).toBe(4);
        vi.mocked(accessRuleService.getAllAccessRules).mockRejectedValue(new Error("failed"));

        wrapper.findComponent(AccessRulesStep).vm.$emit("access-rule-deleted");
        await flushPromises();

        expect(administratorsCount(wrapper)).toBeUndefined();
      });

      it("adds the administrators not saved yet to the saved count", async () => {
        const wrapper = await mountEdit();
        wrapper.findComponent(AdministratorsFieldsStub).vm.$emit("update:count", 2);
        await flushPromises();

        expect(administratorsCount(wrapper)).toBe(6);
      });

      it("saves new administrators with the department and then reloads the counts", async () => {
        const wrapper = await mountEdit();
        wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
        await flushPromises();
        const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];
        mockCounts(5, 8);

        await payload.onSaved?.({ ...twoPoolDepartment, id: "dep-9", clusterId: "cluster-1" } as Department);
        await flushPromises();

        expect(administrators.save).toHaveBeenCalledWith({
          scopeId: "dep-9",
          scopeType: ScopeType.Department,
          clusterId: "cluster-1",
        });
        expect(administratorsCount(wrapper)).toBe(5);
      });

      it("reloads the count after an access rule is added or removed", async () => {
        const wrapper = await mountAtStep(EStepNames.AccessRules, {
          isNewDepartment: false,
          department: { ...twoPoolDepartment, id: "dep-9" },
        });
        mockCounts(5, 8);
        wrapper.findComponent(AccessRulesStep).vm.$emit("access-rules-created", { succeeded: [{}] });
        await flushPromises();
        expect(administratorsCount(wrapper)).toBe(5);

        mockCounts(4, 8);
        wrapper.findComponent(AccessRulesStep).vm.$emit("access-rule-deleted");
        await flushPromises();
        expect(administratorsCount(wrapper)).toBe(4);
      });

      it("keeps the latest count when an earlier request answers last", async () => {
        const wrapper = await mountAtStep(EStepNames.AccessRules, {
          isNewDepartment: false,
          department: { ...twoPoolDepartment, id: "dep-9" },
        });
        let answerFirst: (rules: AccessRule[]) => void = () => undefined;
        vi.mocked(accessRuleService.getAllAccessRules)
          .mockImplementationOnce(() => new Promise<AccessRule[]>((resolve) => (answerFirst = resolve)))
          .mockResolvedValueOnce(administratorRules(6));
        wrapper.findComponent(AccessRulesStep).vm.$emit("access-rules-created", { succeeded: [{}] });
        wrapper.findComponent(AccessRulesStep).vm.$emit("access-rule-deleted");
        await flushPromises();
        answerFirst(administratorRules(1));
        await flushPromises();

        expect(administratorsCount(wrapper)).toBe(6);
      });

      it("locks the cluster and name with the design's tooltip", async () => {
        const wrapper = await mountEdit();

        expect(wrapper.findComponent(ScopeNameStep).props("isNewDepartment")).toBe(false);
        expect(wrapper.findComponent(RunaiClusterSection).props()).toMatchObject({
          disabled: true,
          disabledTooltipText: EOrgUnitFormTooltip.DepartmentScopeLockedV3,
        });
        expect(wrapper.findComponent(DepartmentNameSection).props()).toMatchObject({
          isEditMode: true,
          disabledTooltipText: EOrgUnitFormTooltip.DepartmentScopeLockedV3,
        });
      });
    });

    it("shows the cluster name and the administrators count in the summary", async () => {
      const wrapper = mountForm({ department: { ...twoPoolDepartment, id: undefined } });
      await flushPromises();
      wrapper.findComponent(AdministratorsFieldsStub).vm.$emit("update:count", 5);
      await flushPromises();

      expect(wrapper.findComponent(OrgUnitWizardSummaryV3).props()).toMatchObject({
        clusterName: "tokyo",
        administratorsCount: 5,
      });
    });
  });

  describe("leaving the page", () => {
    const mountExisting = async () => {
      const wrapper = mountForm({ isNewDepartment: false, department: { ...twoPoolDepartment, id: "dep-9" } });
      await flushPromises();
      return wrapper;
    };

    it("asks before browser back or an in-app link leaves the form", async () => {
      leaveRequest.mockResolvedValue(false);
      await mountExisting();

      await expect(routeGuards.leave?.({ name: "projects", params: {} })).resolves.toBe(false);
      expect(leaveRequest).toHaveBeenCalledOnce();
    });

    it("doesn't ask when the page moves between this department's edit and review routes", async () => {
      await mountExisting();

      await expect(routeGuards.leave?.({ name: "department-view", params: { id: "dep-9" } })).resolves.toBe(true);
      expect(leaveRequest).not.toHaveBeenCalled();
    });

    it("doesn't ask again once the user chose to leave", async () => {
      const wrapper = await mountExisting();

      wrapper.findComponent(RunaiFormWrapper).vm.$emit("leave-page");
      await expect(routeGuards.leave?.({ name: "projects", params: {} })).resolves.toBe(true);
      expect(leaveRequest).not.toHaveBeenCalled();
    });

    describe("starting a guide on a new department", () => {
      const newRoute: IRouteStub = { params: {}, query: {} };
      const guideRoute: IRouteStub = { params: {}, query: { startTour: "true", t: "1700000000000" } };
      const mountNew = async () => {
        const wrapper = mountForm({ isNewDepartment: true }, { ScopeNameStep: true });
        await flushPromises();
        return wrapper;
      };

      it("asks before dropping a typed name, and cancelling keeps it", async () => {
        leaveRequest.mockResolvedValue(false);
        const wrapper = await mountNew();
        wrapper.findComponent(ScopeNameStep).vm.$emit("update:name", "draft");
        await flushPromises();

        await expect(routeGuards.update?.(guideRoute, newRoute)).resolves.toBe(false);
        expect(leaveRequest).toHaveBeenCalledOnce();
        expect(wrapper.findComponent(ScopeNameStep).props("name")).toBe("draft");
      });

      it("starts without asking when nothing was entered", async () => {
        await mountNew();

        await expect(routeGuards.update?.(guideRoute, newRoute)).resolves.toBe(true);
        expect(leaveRequest).not.toHaveBeenCalled();
      });
    });

    it("keeps the open step in the URL", async () => {
      routeGuards.name = "department-edit";
      const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment: false });

      await clickStep(wrapper, EStepNames.SchedulingRules);

      expect(routeGuards.replace).toHaveBeenLastCalledWith({ query: { stepName: EStepNames.SchedulingRules } });
    });

    it("leaves the URL alone on the new department route, where it would cancel the move to the edit route", async () => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment: false });

      await clickStep(wrapper, EStepNames.SchedulingRules);

      expect(routeGuards.replace).not.toHaveBeenCalled();
    });
  });

  describe("node pool reorder", () => {
    const reordered = [mockCpuDisabledNodePool.name, mockCpuEnabledNodePool.name];

    it("switches pools without asking when only the order changed, and keeps the order", async () => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment: false });
      const list = wrapper.findComponent(NodePoolsPriorityList);
      list.vm.$emit("update:node-pools", reordered);
      await flushPromises();

      list.vm.$emit("update:modelValue", mockCpuDisabledNodePool.name);
      await flushPromises();

      expect(wrapper.findComponent(UnsavedChangesDialog).props("modelValue")).toBe(false);
      expect(list.props("modelValue")).toBe(mockCpuDisabledNodePool.name);
      expect(list.props("nodePools")).toEqual(reordered);
    });

    it("lists pools created after the department was saved after its saved order, without changing it", async () => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, {
        isNewDepartment: false,
        department: { ...twoPoolDepartment, defaultNodePools: [mockCpuDisabledNodePool.name] },
      });
      const list = wrapper.findComponent(NodePoolsPriorityList);

      expect(list.props("nodePools")).toEqual([mockCpuDisabledNodePool.name, mockCpuEnabledNodePool.name]);
      expect(wrapper.findComponent(RunaiFormWrapper).props("initDirty")).toBe(false);

      list.vm.$emit("update:node-pools", [mockCpuEnabledNodePool.name, mockCpuDisabledNodePool.name]);
      await clickStep(wrapper, EStepNames.SchedulingRules);
      wrapper.findComponent(UnsavedChangesDialog).vm.$emit("save");
      await flushPromises();

      const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];
      expect(payload.department?.defaultNodePools).toEqual([mockCpuEnabledNodePool.name, mockCpuDisabledNodePool.name]);
    });

    const reorderThenOpenSchedulingRules = async (isNewDepartment: boolean) => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment });

      wrapper.findComponent(NodePoolsPriorityList).vm.$emit("update:node-pools", reordered);
      await flushPromises();
      await clickStep(wrapper, EStepNames.SchedulingRules);
      return wrapper;
    };

    it("asks to save an edited department's new order before leaving the step, then saves it", async () => {
      const wrapper = await reorderThenOpenSchedulingRules(false);

      expect(wrapper.findComponent(UnsavedChangesDialog).props("modelValue")).toBe(true);
      expect(wrapper.findComponent(SchedulingRulesStep).exists()).toBe(false);

      wrapper.findComponent(UnsavedChangesDialog).vm.$emit("save");
      await flushPromises();

      const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];
      expect(payload.action).toBe(ESaveOrgUnitAction.Save);
      expect(payload.department?.defaultNodePools).toEqual(reordered);
      expect(wrapper.findComponent(SchedulingRulesStep).exists()).toBe(false);

      payload.onComplete?.();
      await flushPromises();
      expect(wrapper.findComponent(SchedulingRulesStep).exists()).toBe(true);
    });

    it("keeps the GPU values the step just saved when it saves the order after them", async () => {
      gpuStep.dirty = true;
      vi.mocked(orgUnitService.getDepartment).mockResolvedValue({
        ...twoPoolDepartment,
        resources: [{ ...twoPoolDepartment.resources[0], gpu: { deserved: 22 }, rank: "High" }],
      });
      const wrapper = await reorderThenOpenSchedulingRules(false);

      wrapper.findComponent(UnsavedChangesDialog).vm.$emit("save");
      await flushPromises();

      expect(gpuStep.save).toHaveBeenCalledOnce();
      const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];
      expect(payload.department?.defaultNodePools).toEqual(reordered);
      expect(payload.department?.resources[0]).toMatchObject({
        gpu: { deserved: 22 },
        rank: "High",
        cpu: { deserved: 2000 },
      });
      gpuStep.dirty = false;
    });

    it.each([
      {
        name: "the name",
        save: async (wrapper: ReturnType<typeof mountForm>) => {
          await clickStep(wrapper, EStepNames.ScopeName);
          wrapper.findComponent(ScopeNameStep).vm.$emit("update:name", "renamed");
          wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
        },
      },
      {
        name: "the scheduling rules",
        save: async (wrapper: ReturnType<typeof mountForm>) => {
          await clickStep(wrapper, EStepNames.SchedulingRules);
          wrapper.findComponent(SchedulingRulesStep).vm.$emit("save-scheduling-rules", { schedulingRules: null });
        },
      },
    ])("keeps the GPU values the step saved when it later saves $name", async ({ save }) => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment: false });
      vi.mocked(orgUnitService.getDepartment).mockResolvedValue({
        ...twoPoolDepartment,
        resources: [{ ...twoPoolDepartment.resources[0], gpu: { deserved: 22 } }],
      });
      wrapper.findComponent(GpuAllocationStepStub).vm.$emit("saved");
      await flushPromises();

      await save(wrapper);
      await flushPromises();

      const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];
      expect(payload.department?.resources[0]).toMatchObject({ gpu: { deserved: 22 }, cpu: { deserved: 2000 } });
    });

    it("sends the GPU maximum the step saved after it's gone, when only the description is saved", async () => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment: false });
      vi.mocked(orgUnitService.getDepartment).mockResolvedValue({
        ...twoPoolDepartment,
        resources: [{ ...twoPoolDepartment.resources[0], gpu: { deserved: 10, limit: 5 } }],
      });
      wrapper.findComponent(GpuAllocationStepStub).vm.$emit("saved");

      await clickStep(wrapper, EStepNames.ScopeName);
      expect(wrapper.findComponent(GpuAllocationStepStub).exists()).toBe(false);
      wrapper.findComponent(ScopeNameStep).vm.$emit("update:description", "changed");
      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
      await flushPromises();

      expect(orgUnitService.getDepartment).toHaveBeenCalledWith(twoPoolDepartment.id);
      const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];
      expect(payload.department).toMatchObject({ description: "changed" });
      expect(payload.department?.resources[0]).toMatchObject({ gpu: { deserved: 10, limit: 5 } });
    });

    it.each(["submit-and-continue", "submit-and-close"] as const)(
      "saves the order with the department's row from the footer's %s",
      async (event) => {
        gpuStep.savesInFooter = true;
        const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment: false });
        wrapper.findComponent(NodePoolsPriorityList).vm.$emit("update:node-pools", reordered);
        await flushPromises();

        wrapper.findComponent(OrgUnitFormFooter).vm.$emit(event);
        await flushPromises();

        expect(gpuStep.save).toHaveBeenCalledOnce();
        const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];
        expect(payload.department?.defaultNodePools).toEqual(reordered);
        expect(wrapper.emitted("on-cancel")).toBeUndefined();
        payload.onComplete?.();
        await flushPromises();
        if (event === "submit-and-close") expect(wrapper.emitted("on-cancel")).toHaveLength(1);
        else expect(wizardSteps(wrapper).find((step) => step.name === EStepNames.GpuQuota)?.done).toBe(true);
      },
    );

    it.each(["submit-and-continue", "submit-and-close"] as const)(
      "saves the projects from the footer's %s when the step saves there",
      async (event) => {
        projectsStep.savesInFooter = true;
        projectsStep.save.mockResolvedValue(undefined);
        const wrapper = await mountAtStep(EStepNames.Projects, { isNewDepartment: false });

        expect(wrapper.findComponent(OrgUnitFormFooter).props("isFirstStep")).toBe(true);
        wrapper.findComponent(OrgUnitFormFooter).vm.$emit(event);
        await flushPromises();

        expect(projectsStep.save).toHaveBeenCalledOnce();
        expect(gpuStep.save).not.toHaveBeenCalled();
        if (event === "submit-and-close") expect(wrapper.emitted("on-cancel")).toHaveLength(1);
        else expect(wizardSteps(wrapper).find((step) => step.name === EStepNames.Projects)?.done).toBe(true);
      },
    );

    it("stays on the projects step when saving them from the footer fails", async () => {
      projectsStep.savesInFooter = true;
      projectsStep.save.mockRejectedValue(new Error("Some projects weren't saved"));
      const wrapper = await mountAtStep(EStepNames.Projects, { isNewDepartment: false });

      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
      await flushPromises();

      expect(wizardSteps(wrapper).find((step) => step.name === EStepNames.Projects)?.done).toBeFalsy();
      expect(wrapper.findComponent(OrgUnitFormFooter).props("submittingAction")).toBeNull();
    });

    it("stays on the step with the order unsaved when the save fails", async () => {
      const wrapper = await reorderThenOpenSchedulingRules(false);

      wrapper.findComponent(UnsavedChangesDialog).vm.$emit("save");
      await flushPromises();
      const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];
      payload.onError?.();
      await flushPromises();

      expect(wrapper.findComponent(SchedulingRulesStep).exists()).toBe(false);
      expect(wrapper.findComponent(NodePoolsPriorityList).props("nodePools")).toEqual(reordered);
      expect(wrapper.findComponent(RunaiFormWrapper).props("initDirty")).toBe(true);
    });

    it("sends one save when Save changes is clicked again or the dialog is closed while saving", async () => {
      const wrapper = await reorderThenOpenSchedulingRules(false);
      const dialog = wrapper.findComponent(UnsavedChangesDialog);

      dialog.vm.$emit("save");
      dialog.vm.$emit("save");
      await flushPromises();
      dialog.vm.$emit("update:model-value", false);
      await flushPromises();

      expect(wrapper.emitted("on-save")).toHaveLength(1);
      const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];
      payload.onComplete?.();
      await flushPromises();
      expect(wrapper.findComponent(SchedulingRulesStep).exists()).toBe(true);
    });

    it("locks reordering while a save is in progress", async () => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment: false, isDepartmentSubmitting: true });

      expect(wrapper.findComponent(NodePoolsPriorityList).props("disableReorder")).toBe(true);
    });

    it("restores the saved order when the user discards it", async () => {
      const wrapper = await reorderThenOpenSchedulingRules(false);

      wrapper.findComponent(UnsavedChangesDialog).vm.$emit("discard");
      await flushPromises();

      expect(wrapper.emitted("on-save")).toBeUndefined();
      expect(wrapper.findComponent(SchedulingRulesStep).exists()).toBe(true);

      await clickStep(wrapper, EStepNames.GpuQuota);
      expect(wrapper.findComponent(NodePoolsPriorityList).props("nodePools")).toEqual(
        twoPoolDepartment.defaultNodePools,
      );
    });

    it("keeps the selected node pool and marks the form dirty until the order is restored", async () => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment: false });
      const isDirty = () => wrapper.findComponent(RunaiFormWrapper).props("initDirty");
      const panel = () => wrapper.findComponent(NodePoolsPriorityList);
      expect(isDirty()).toBe(false);

      panel().vm.$emit("update:node-pools", reordered);
      await flushPromises();
      expect(panel().props("modelValue")).toBe(mockCpuEnabledNodePool.name);
      expect(isDirty()).toBe(true);

      panel().vm.$emit("update:node-pools", twoPoolDepartment.defaultNodePools);
      await flushPromises();
      expect(isDirty()).toBe(false);
    });

    it("doesn't count a reorder that ends where it started as unsaved when pools were added later", async () => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, {
        isNewDepartment: false,
        department: { ...twoPoolDepartment, defaultNodePools: [mockCpuDisabledNodePool.name] },
      });
      const list = wrapper.findComponent(NodePoolsPriorityList);

      list.vm.$emit("update:node-pools", [mockCpuEnabledNodePool.name, mockCpuDisabledNodePool.name]);
      list.vm.$emit("update:node-pools", [mockCpuDisabledNodePool.name, mockCpuEnabledNodePool.name]);
      await flushPromises();

      expect(wrapper.findComponent(RunaiFormWrapper).props("initDirty")).toBe(false);
    });

    it("shows the order set in GPU allocation in the CPU allocation step, with pools without CPU quota disabled", async () => {
      const h100Pool = { ...mockCpuEnabledNodePool, id: "pool-3", name: "h100-pool" };
      const wrapper = await mountAtStep(EStepNames.GpuQuota, {
        isNewDepartment: false,
        department: {
          ...mockDepartment,
          defaultNodePools: [mockCpuEnabledNodePool.name, mockCpuDisabledNodePool.name, h100Pool.name],
        },
        nodePoolsMinimal: [mockCpuEnabledNodePool, mockCpuDisabledNodePool, h100Pool],
      });

      wrapper
        .findComponent(NodePoolsPriorityList)
        .vm.$emit("update:node-pools", [h100Pool.name, mockCpuDisabledNodePool.name, mockCpuEnabledNodePool.name]);
      await flushPromises();
      await clickStep(wrapper, EStepNames.CPUQuota);
      wrapper.findComponent(UnsavedChangesDialog).vm.$emit("save");
      await flushPromises();
      const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];
      payload.onComplete?.();
      await flushPromises();

      const list = wrapper.findComponent(NodePoolsPriorityList);
      expect(list.props("nodePools")).toEqual([
        h100Pool.name,
        mockCpuDisabledNodePool.name,
        mockCpuEnabledNodePool.name,
      ]);
      expect(list.props("disabledNodePools")).toEqual([mockCpuDisabledNodePool.name]);
    });

    it("moves to the next step from view mode without saving", async () => {
      const wrapper = await mountAtStep(EStepNames.ScopeName, { isNewDepartment: false, readOnly: true });
      expect(wrapper.findComponent(OrgUnitFormFooter).props("continueInReadOnly")).toBe(true);

      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("next");
      await flushPromises();

      expect(wizardSteps(wrapper).find((step) => step.name === EStepNames.ScopeName)?.done).toBe(true);
      expect(wrapper.findComponent(NodePoolsPriorityList).exists()).toBe(true);
      expect(wrapper.emitted("on-save")).toBeUndefined();
    });

    it("hides reordering in view mode, also where it would be disabled", async () => {
      const wrapper = await mountAtStep(EStepNames.CPUQuota, { isNewDepartment: false, readOnly: true });

      expect(wrapper.findComponent(NodePoolsPriorityList).props("hideReorder")).toBe(true);
    });

    it("uses the compact side padding below 1680px", async () => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment: false });

      expect(wrapper.find(".department-edit-form-v3").classes()).toContain("department-edit-form-v3--compact");
    });

    it("hides reordering in view mode", async () => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment: false, readOnly: true });

      expect(wrapper.findComponent(NodePoolsPriorityList).props("hideReorder")).toBe(true);
    });

    it("allows reordering only in the GPU allocation step", async () => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment: false });
      expect(wrapper.findComponent(NodePoolsPriorityList).props()).toMatchObject({
        hideReorder: false,
        disableReorder: false,
        disableReorderTooltip: undefined,
      });

      for (const step of [EStepNames.CPUQuota, EStepNames.Projects]) {
        await clickStep(wrapper, step);
        expect(wrapper.findComponent(NodePoolsPriorityList).props()).toMatchObject({
          disableReorder: true,
          disableReorderTooltip: EOrgUnitFormTooltip.NodePoolsReorderOnGpuStep,
        });
      }
    });
  });

  describe("step from the URL", () => {
    it.each([
      {
        name: "opens a valid step of an existing department",
        stepName: EStepNames.CPUQuota,
        isNew: false,
        want: EStepNames.CPUQuota,
      },
      {
        name: "sends today's GPU over quota link to GPU quota",
        stepName: EStepNames.OverQuota,
        isNew: false,
        want: EStepNames.GpuQuota,
      },
      {
        name: "falls back to the first step for an unknown step",
        stepName: "no-such-step",
        isNew: false,
        want: EStepNames.ScopeName,
      },
      {
        name: "falls back to the first step while a new department's other steps are locked",
        stepName: EStepNames.GpuQuota,
        isNew: true,
        want: EStepNames.ScopeName,
      },
      {
        name: "doesn't mark Step 1 as done for a new department",
        stepName: EStepNames.ScopeName,
        isNew: true,
        want: EStepNames.ScopeName,
      },
    ])("$name", async ({ stepName, isNew, want }) => {
      const wrapper = await mountAtStep(stepName as EStepNames, { isNewDepartment: isNew });

      expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe(want);
      if (isNew) expect(wizardSteps(wrapper)[0].done).toBe(false);
    });
  });

  it("labels Step 1's save buttons without the entity name, as in the design", async () => {
    const wrapper = mountForm({ isNewDepartment: false }, { ScopeNameStep: true });
    await flushPromises();

    expect(wrapper.findComponent(OrgUnitFormFooter).props("omitEntityWhenSaving")).toBe(true);
  });

  it("ignores a second Step 1 save while the first is running", async () => {
    vi.spyOn(storageUtil, "get").mockReturnValue(true);
    const wrapper = mountForm({ isNewDepartment: false }, { ScopeNameStep: true });
    await flushPromises();

    wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
    await flushPromises();
    wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-close");
    await flushPromises();

    expect(wrapper.emitted("on-save")).toHaveLength(1);
  });

  it("moves past Step 1 only once the department is saved", async () => {
    const wrapper = mountForm({ isNewDepartment: false }, { ScopeNameStep: true });
    await flushPromises();

    wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
    await flushPromises();
    expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe(EStepNames.ScopeName);

    const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];
    payload.onComplete?.();
    await flushPromises();

    expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe(EStepNames.GpuQuota);
  });

  describe("failed saves", () => {
    it.each(["submit-and-continue", "submit-and-close"])("stops the busy state after a failed %s", async (event) => {
      vi.spyOn(storageUtil, "get").mockReturnValue(true);
      const wrapper = mountForm({}, { ScopeNameStep: true });
      await flushPromises();

      wrapper.findComponent(OrgUnitFormFooter).vm.$emit(event);
      await flushPromises();
      expect(wrapper.findComponent(OrgUnitFormFooter).props("submittingAction")).not.toBeNull();

      const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];
      payload.onError?.();
      await flushPromises();

      expect(wrapper.findComponent(OrgUnitFormFooter).props("submittingAction")).toBeNull();
      expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe(EStepNames.ScopeName);
    });
  });

  it("saves and closes when Scheduling rules is the last step", async () => {
    const pinia = createTestingPinia({ createSpy: vi.fn });
    vi.mocked(usePermissionStore(pinia).hasPermission).mockImplementation(
      (resource) => resource !== ResourceType.AccessRules,
    );
    mockRouteQuery.stepName = EStepNames.SchedulingRules;
    const wrapper = mount(DepartmentEditFormV3, {
      props: { department: twoPoolDepartment, isNewDepartment: false, nodePoolsMinimal: [mockCpuEnabledNodePool] },
      global: {
        plugins: [[Quasar, { plugins: { Notify } }], pinia],
        stubs: { RunaiFormWrapper: RunaiFormWrapperStub, SchedulingRulesStep: true },
      },
    });
    await flushPromises();

    const step = wrapper.findComponent(SchedulingRulesStep);
    expect(step.props("isLastStep")).toBe(true);
    step.vm.$emit("save-scheduling-rules", { schedulingRules: null, navigateAfterSave: true });
    await flushPromises();
    const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];

    expect(payload.action).toBe(ESaveOrgUnitAction.Close);
    payload.onComplete?.();
    await flushPromises();
    expect(wrapper.findComponent(SchedulingRulesStep).exists()).toBe(true);
  });

  it("renders today's access rules step and the footer in the last step", async () => {
    const wrapper = await mountAtStep(EStepNames.AccessRules, { isNewDepartment: false });

    expect(wrapper.findComponent(AccessRulesStep).exists()).toBe(true);
    expect(wrapper.findComponent(OrgUnitFormFooter).props("isLastStep")).toBe(true);
  });

  describe("view-only badge", () => {
    const AccessRulesStepProbe = defineComponent({
      setup: () => ({ viewOnly: inject(VIEW_ONLY_SECTIONS_KEY, null) }),
      template: '<div class="access-rules-probe">{{ viewOnly }}</div>',
    });

    const mountViewOnlyAt = async (stepName: EStepNames) => {
      mockRouteQuery.stepName = stepName;
      const wrapper = mountForm(
        { isNewDepartment: false, readOnly: true },
        { AccessRulesStep: AccessRulesStepProbe },
        { [VIEW_ONLY_SECTIONS_KEY as symbol]: ref(true) },
      );
      await flushPromises();
      return wrapper;
    };

    it("marks the department's sections view-only", async () => {
      const wrapper = await mountViewOnlyAt(EStepNames.GpuQuota);

      expect(wrapper.findComponent(RunaiViewOnlyBadge).exists()).toBe(true);
    });

    it("keeps access rules editable, since they follow their own permission", async () => {
      const wrapper = await mountViewOnlyAt(EStepNames.AccessRules);

      expect(wrapper.find(".access-rules-probe").text()).toBe("false");
    });
  });

  describe("CPU allocation step", () => {
    const cpuStub = (wrapper: ReturnType<typeof mountForm>) => wrapper.findComponent(CpuAllocationStepStub);

    it("shows the CPU quota of a node pool with CPU quota on, with what validates it", async () => {
      const nodePoolTotals = { [mockCpuEnabledNodePool.name]: { cpuCores: 64, memoryBytes: 1024 } };
      const wrapper = await mountAtStep(EStepNames.CPUQuota, { isNewDepartment: false, nodePoolTotals });

      expect(wrapper.findComponent(NodePoolsPriorityList).props()).toMatchObject({
        nodePools: twoPoolDepartment.defaultNodePools,
        disabledNodePools: [mockCpuDisabledNodePool.name],
        alwaysShow: true,
      });
      expect(cpuStub(wrapper).props()).toMatchObject({
        departmentId: twoPoolDepartment.id,
        nodePoolId: mockCpuEnabledNodePool.id,
        nodePoolName: mockCpuEnabledNodePool.name,
        resources: twoPoolDepartment.resources,
        nodePoolTotals,
      });
    });

    it("takes the saved CPU values into the form so a later department update keeps them", async () => {
      const wrapper = await mountAtStep(EStepNames.CPUQuota, { isNewDepartment: false });
      const saved = {
        ...twoPoolDepartment,
        resources: twoPoolDepartment.resources.map((resource) => ({
          ...resource,
          cpu: { deserved: 6000 },
          memory: { deserved: 3, units: "GB" },
        })),
      } as Department;
      vi.mocked(orgUnitService.getDepartment).mockResolvedValue(saved);

      cpuStub(wrapper).vm.$emit("saved");
      await flushPromises();

      expect(orgUnitService.getDepartment).toHaveBeenCalledWith(twoPoolDepartment.id);
      expect(cpuStub(wrapper).props("resources")).toEqual([
        expect.objectContaining({ cpu: { deserved: 6000 }, memory: { deserved: 3, units: "GB" } }),
      ]);
    });

    it("checks the CPU quota against the department's projects as they are when the step opens", async () => {
      const projectsAggregatedResources = [
        { nodePool: { id: mockCpuEnabledNodePool.id, name: "default" }, cpu: { deserved: 8000 } },
      ];
      const nodePoolQuotaStatuses = [{ nodePoolName: "default", allocatedNonPreemptible: { cpu: 2000 } }];
      vi.mocked(orgUnitService.getDepartment).mockResolvedValue({
        ...twoPoolDepartment,
        projectsAggregatedResources,
        status: { nodePoolQuotaStatuses },
      } as unknown as Department);

      const wrapper = await mountAtStep(EStepNames.CPUQuota, { isNewDepartment: false });

      expect(orgUnitService.getDepartment).toHaveBeenCalledWith(twoPoolDepartment.id);
      expect(cpuStub(wrapper).props()).toMatchObject({
        subordinateResources: projectsAggregatedResources,
        nodePoolQuotaStatuses,
      });
    });

    it("doesn't report a saved CPU quota as unsaved when reloading the department fails", async () => {
      const wrapper = await mountAtStep(EStepNames.CPUQuota, { isNewDepartment: false });
      const notify = vi.spyOn(Notify, "create");
      vi.mocked(orgUnitService.getDepartment).mockRejectedValueOnce(new Error("Unavailable"));

      cpuStub(wrapper).vm.$emit("saved");
      await flushPromises();

      expect(notify).not.toHaveBeenCalled();
      expect(cpuStub(wrapper).props("resources")).toEqual(twoPoolDepartment.resources);
    });

    const withResource = (resource: Partial<Department["resources"][number]>) =>
      ({
        ...twoPoolDepartment,
        resources: twoPoolDepartment.resources.map((saved) => ({ ...saved, ...resource })),
      }) as Department;

    const pendingDepartment = () => {
      let resolve!: (department: Department) => void;
      const promise = new Promise<Department>((done) => (resolve = done));
      return { promise, resolve };
    };

    it("keeps the later CPU values when an earlier reload answers last, and sends them with the next update", async () => {
      const wrapper = await mountAtStep(EStepNames.CPUQuota, { isNewDepartment: false });
      const first = pendingDepartment();
      const second = pendingDepartment();
      vi.mocked(orgUnitService.getDepartment).mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise);

      cpuStub(wrapper).vm.$emit("saved");
      cpuStub(wrapper).vm.$emit("saved");
      second.resolve(withResource({ cpu: { deserved: 4000 } }));
      await flushPromises();
      first.resolve(withResource({ cpu: { deserved: 3000 } }));
      await flushPromises();

      expect(cpuStub(wrapper).props("resources")).toEqual([expect.objectContaining({ cpu: { deserved: 4000 } })]);
      await clickStep(wrapper, EStepNames.ScopeName);
      wrapper.findComponent(ScopeNameStep).vm.$emit("update:description", "changed");
      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
      await flushPromises();

      const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];
      expect(payload.department?.resources[0]).toMatchObject({ cpu: { deserved: 4000 } });
    });

    it("ignores a reload that answers after the form moved to another department", async () => {
      const wrapper = await mountAtStep(EStepNames.CPUQuota, { isNewDepartment: false });
      const stale = pendingDepartment();
      vi.mocked(orgUnitService.getDepartment)
        .mockReturnValueOnce(stale.promise)
        .mockReturnValueOnce(pendingDepartment().promise);

      cpuStub(wrapper).vm.$emit("saved");
      await wrapper.setProps({ department: { ...twoPoolDepartment, id: "dept-2" } });
      stale.resolve(withResource({ cpu: { deserved: 9000 } }));
      await flushPromises();

      expect(cpuStub(wrapper).props("resources")).toEqual(twoPoolDepartment.resources);
    });

    it("takes the GPU maximum saved in the GPU step, so the CPU limits follow it", async () => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment: false });
      wrapper.findComponent(GpuAllocationStepStub).vm.$emit("saved");
      vi.mocked(orgUnitService.getDepartment).mockResolvedValue(withResource({ gpu: { deserved: 10, limit: -1 } }));

      await clickStep(wrapper, EStepNames.CPUQuota);

      expect(cpuStub(wrapper).props("resources")).toEqual([
        expect.objectContaining({ gpu: { deserved: 10, limit: -1 } }),
      ]);
    });

    it("holds the CPU save while the GPU maximum saved in the GPU step is still loading", async () => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment: false });
      wrapper.findComponent(GpuAllocationStepStub).vm.$emit("saved");
      const reload = pendingDepartment();
      vi.mocked(orgUnitService.getDepartment).mockReturnValueOnce(reload.promise);

      await clickStep(wrapper, EStepNames.CPUQuota);
      expect(cpuStub(wrapper).props()).toMatchObject({ resourcesPending: true, resourcesLoadFailed: false });

      reload.resolve(withResource({ gpu: { deserved: 0, limit: -1 } }));
      await flushPromises();

      expect(cpuStub(wrapper).props()).toMatchObject({
        resourcesPending: false,
        resourcesLoadFailed: false,
        resources: [expect.objectContaining({ gpu: { deserved: 0, limit: -1 } })],
      });
    });

    it("blocks the CPU save when the GPU maximum saved in the GPU step fails to load, until a retry loads it", async () => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment: false });
      wrapper.findComponent(GpuAllocationStepStub).vm.$emit("saved");
      vi.mocked(orgUnitService.getDepartment).mockRejectedValueOnce(new Error("Unavailable"));

      await clickStep(wrapper, EStepNames.CPUQuota);
      expect(cpuStub(wrapper).props()).toMatchObject({ resourcesPending: false, resourcesLoadFailed: true });

      const callsBeforeRetry = vi.mocked(orgUnitService.getDepartment).mock.calls.length;
      vi.mocked(orgUnitService.getDepartment).mockResolvedValueOnce(withResource({ gpu: { deserved: 0, limit: 0 } }));
      cpuStub(wrapper).vm.$emit("retry-resources");
      await flushPromises();

      expect(orgUnitService.getDepartment).toHaveBeenCalledTimes(callsBeforeRetry + 1);
      expect(cpuStub(wrapper).props()).toMatchObject({
        resourcesPending: false,
        resourcesLoadFailed: false,
        resources: [expect.objectContaining({ gpu: { deserved: 0, limit: 0 } })],
      });
    });

    it("asks before leaving the step with unsaved CPU values, and saves them first", async () => {
      const wrapper = await mountAtStep(EStepNames.CPUQuota, { isNewDepartment: false });
      cpuStep.dirty = true;

      await clickStep(wrapper, EStepNames.GpuQuota);
      expect(wrapper.findComponent(UnsavedChangesDialog).props("modelValue")).toBe(true);

      wrapper.findComponent(UnsavedChangesDialog).vm.$emit("save");
      await flushPromises();

      expect(cpuStep.save).toHaveBeenCalledOnce();
      expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe(EStepNames.GpuQuota);
    });

    it("has the step say why when Save changes is clicked with an invalid CPU value", async () => {
      mockRouteQuery.stepName = EStepNames.CPUQuota;
      const validate = vi
        .spyOn((RunaiFormWrapper as unknown as { methods: { validate: () => Promise<boolean> } }).methods, "validate")
        .mockResolvedValue(false);
      const wrapper = mountForm({ isNewDepartment: false });
      await flushPromises();
      cpuStep.dirty = true;

      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("next");
      await flushPromises();
      wrapper.findComponent(UnsavedChangesDialog).vm.$emit("save");
      await flushPromises();

      expect(cpuStep.showInvalid).toHaveBeenCalledOnce();
      expect(cpuStep.save).not.toHaveBeenCalled();
      expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe(EStepNames.CPUQuota);
      validate.mockRestore();
    });

    it.each(["submit-and-continue", "submit-and-close"])(
      "saves the CPU values from the footer on %s when the step saves there",
      async (event) => {
        cpuStep.savesInFooter = true;
        const wrapper = await mountAtStep(EStepNames.CPUQuota, { isNewDepartment: false });

        expect(wrapper.findComponent(OrgUnitFormFooter).props("isFirstStep")).toBe(true);
        wrapper.findComponent(OrgUnitFormFooter).vm.$emit(event);
        await flushPromises();

        expect(cpuStep.save).toHaveBeenCalledOnce();
      },
    );

    it("stays on the step when saving the CPU values from the footer fails", async () => {
      cpuStep.savesInFooter = true;
      cpuStep.save.mockRejectedValue(new Error("Rejected"));
      const wrapper = await mountAtStep(EStepNames.CPUQuota, { isNewDepartment: false });

      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
      await flushPromises();

      expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe(EStepNames.CPUQuota);
      expect(wrapper.emitted("on-cancel")).toBeUndefined();
    });
  });

  describe("Projects step", () => {
    afterEach(() => {
      projectsStep.dirty = false;
      projectsStep.save.mockReset();
      projectsStep.discard.mockReset();
    });

    const projectsStub = (wrapper: ReturnType<typeof mountForm>) => wrapper.findComponent(ProjectsStepStub);

    it("shows the selected node pool's projects of the department", async () => {
      const wrapper = await mountAtStep(EStepNames.Projects, { isNewDepartment: false });

      expect(projectsStub(wrapper).props()).toMatchObject({
        departmentId: twoPoolDepartment.id,
        nodePoolId: mockCpuEnabledNodePool.id,
        nodePoolName: mockCpuEnabledNodePool.name,
      });
    });

    it("counts the department's projects in the summary, and recounts after one is created here", async () => {
      const wrapper = await mountAtStep(EStepNames.Projects, { isNewDepartment: false });

      expect(orgUnitService.countProjects).toHaveBeenCalledWith({ filterBy: [`parentId==${twoPoolDepartment.id}`] });
      expect(wrapper.findComponent(OrgUnitWizardSummaryV3).props("projectsCount")).toBe(4);

      vi.mocked(orgUnitService.countProjects).mockResolvedValueOnce(5);
      projectsStub(wrapper).vm.$emit("project-created", { id: "new" });
      await flushPromises();

      expect(wrapper.findComponent(OrgUnitWizardSummaryV3).props("projectsCount")).toBe(5);
    });

    it("counts projects for a department created in this form", async () => {
      const wrapper = mountForm({ department: { ...twoPoolDepartment, id: undefined } }, { ScopeNameStep: true });
      await flushPromises();

      expect(wrapper.findComponent(OrgUnitWizardSummaryV3).props("projectsCount")).toBe(0);
      expect(orgUnitService.countProjects).not.toHaveBeenCalled();

      await wrapper.setProps({ isNewDepartment: false, department: { ...twoPoolDepartment, id: "dep-9" } });
      vi.mocked(orgUnitService.countProjects).mockResolvedValueOnce(1);
      await clickStep(wrapper, EStepNames.Projects);
      await flushPromises();
      projectsStub(wrapper).vm.$emit("project-created", { id: "new" });
      await flushPromises();

      expect(orgUnitService.countProjects).toHaveBeenCalledWith({ filterBy: ["parentId==dep-9"] });
      expect(wrapper.findComponent(OrgUnitWizardSummaryV3).props("projectsCount")).toBe(1);
    });

    it("keeps the newest project count when an earlier count returns late", async () => {
      let resolveFirst: (value: number) => void = () => undefined;
      vi.mocked(orgUnitService.countProjects).mockReturnValueOnce(
        new Promise<number>((resolve) => (resolveFirst = resolve)) as never,
      );
      const wrapper = await mountAtStep(EStepNames.Projects, { isNewDepartment: false });

      vi.mocked(orgUnitService.countProjects).mockResolvedValueOnce(5);
      projectsStub(wrapper).vm.$emit("project-created", { id: "new" });
      await flushPromises();
      resolveFirst(4);
      await flushPromises();

      expect(wrapper.findComponent(OrgUnitWizardSummaryV3).props("projectsCount")).toBe(5);
    });

    it("leaves the summary's project count unset when it can't be loaded", async () => {
      vi.mocked(orgUnitService.countProjects).mockRejectedValueOnce(new Error("Denied"));
      const wrapper = await mountAtStep(EStepNames.Projects, { isNewDepartment: false });

      expect(wrapper.findComponent(OrgUnitWizardSummaryV3).props("projectsCount")).toBeUndefined();
    });

    it("asks before switching node pools with unsaved project edits, and saves them first", async () => {
      const wrapper = await mountAtStep(EStepNames.Projects, { isNewDepartment: false });
      projectsStep.dirty = true;

      wrapper.findComponent(NodePoolsPriorityList).vm.$emit("update:modelValue", mockCpuDisabledNodePool.name);
      await flushPromises();
      expect(wrapper.findComponent(UnsavedChangesDialog).props("modelValue")).toBe(true);

      wrapper.findComponent(UnsavedChangesDialog).vm.$emit("save");
      await flushPromises();

      expect(projectsStep.save).toHaveBeenCalledOnce();
      expect(wrapper.findComponent(NodePoolsPriorityList).props("modelValue")).toBe(mockCpuDisabledNodePool.name);
    });
  });

  describe("GPU allocation step", () => {
    afterEach(() => {
      gpuStep.dirty = false;
      gpuStep.savesInFooter = false;
      gpuStep.save.mockReset();
      gpuStep.discard.mockReset();
    });

    const gpuStepStub = (wrapper: ReturnType<typeof mountForm>) => wrapper.findComponent(GpuAllocationStepStub);

    it("shows the selected node pool's table for the department", async () => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment: false });

      expect(gpuStepStub(wrapper).props()).toMatchObject({
        departmentId: twoPoolDepartment.id,
        nodePoolId: mockCpuEnabledNodePool.id,
        nodePoolName: mockCpuEnabledNodePool.name,
      });
    });

    it("asks before switching node pools with unsaved table edits, and saves them first", async () => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment: false });
      gpuStep.dirty = true;

      wrapper.findComponent(NodePoolsPriorityList).vm.$emit("update:modelValue", mockCpuDisabledNodePool.name);
      await flushPromises();
      expect(wrapper.findComponent(UnsavedChangesDialog).props("modelValue")).toBe(true);
      expect(wrapper.findComponent(NodePoolsPriorityList).props("modelValue")).toBe(mockCpuEnabledNodePool.name);

      wrapper.findComponent(UnsavedChangesDialog).vm.$emit("save");
      await flushPromises();

      expect(gpuStep.save).toHaveBeenCalledOnce();
      expect(wrapper.findComponent(NodePoolsPriorityList).props("modelValue")).toBe(mockCpuDisabledNodePool.name);
    });

    it("switches node pools right away when the table has no edits", async () => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment: false });

      wrapper.findComponent(NodePoolsPriorityList).vm.$emit("update:modelValue", mockCpuDisabledNodePool.name);
      await flushPromises();

      expect(wrapper.findComponent(UnsavedChangesDialog).props("modelValue")).toBe(false);
      expect(wrapper.findComponent(NodePoolsPriorityList).props("modelValue")).toBe(mockCpuDisabledNodePool.name);
    });

    it("saves the department's row from the footer when only that row is shown", async () => {
      gpuStep.savesInFooter = true;
      const wrapper = await mountAtStep(EStepNames.GpuQuota, { isNewDepartment: false });
      await flushPromises();

      expect(wrapper.findComponent(OrgUnitFormFooter).props("isFirstStep")).toBe(true);
      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
      await flushPromises();

      expect(gpuStep.save).toHaveBeenCalledOnce();
      expect(wizardSteps(wrapper).find((step) => step.name === EStepNames.GpuQuota)?.done).toBe(true);
    });

    it.each([
      {
        name: "a guaranteed quota pool",
        capabilities: mockCpuEnabledNodePool.schedulingCapabilities,
        details: ["Guaranteed GPUs 4", "Rank High", "Weight 3", "Max GPU allocation Unlimited"],
      },
      {
        name: "a Ranked pool",
        capabilities: { quota: false, ranks: true, adjustableWeights: true, limits: false },
        details: ["Rank High", "Weight 3"],
      },
    ])("lists the values $name supports in the summary as the table changes", async ({ capabilities, details }) => {
      const wrapper = await mountAtStep(EStepNames.GpuQuota, {
        isNewDepartment: false,
        nodePoolsMinimal: [{ ...mockCpuEnabledNodePool, schedulingCapabilities: capabilities }, mockCpuDisabledNodePool],
      });

      gpuStepStub(wrapper).vm.$emit("update:department-values", mockCpuEnabledNodePool.name, {
        quota: 4,
        rank: "High",
        weight: 3,
        limit: -1,
      });
      await flushPromises();

      expect(wrapper.findComponent(OrgUnitWizardSummaryV3).props("nodePoolResources")).toContainEqual({
        name: mockCpuEnabledNodePool.name,
        details,
      });
    });
  });

  describe("guided tour", () => {
    beforeEach(() => {
      vi.spyOn(storageUtil, "get").mockReturnValue(undefined);
    });

    const exploreDialog = (wrapper: ReturnType<typeof mountForm>) =>
      wrapper.findComponent({ name: "ExploreNewExperienceDialog" });

    const mountExisting = (props: Record<string, unknown> = {}) =>
      mountForm({ isNewDepartment: false, department: { ...twoPoolDepartment, id: "dep-9" }, ...props });

    it("offers the creation tour on a new department until it's seen", async () => {
      const wrapper = mountForm();
      await flushPromises();

      expect(exploreDialog(wrapper).props()).toMatchObject({ modelValue: true, entityType: "department-v3" });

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
      expect(routeGuards.replace).toHaveBeenCalledWith({ query: {} });
    });

    it("never offers a tour in view mode, or on an existing department to a user who can create departments", async () => {
      const viewWrapper = mountExisting({ readOnly: true });
      await flushPromises();
      expect(exploreDialog(viewWrapper).exists()).toBe(false);

      const editWrapper = mountExisting();
      await flushPromises();
      expect(exploreDialog(editWrapper).exists()).toBe(false);
    });

    it("starts the creation tour from the dialog and marks it seen", async () => {
      const save = vi.spyOn(storageUtil, "save");
      const wrapper = mountForm();
      await flushPromises();

      exploreDialog(wrapper).vm.$emit("start-tour");

      expect(save).toHaveBeenCalledWith(STORAGE_KEYS.DEPARTMENT_V3_TOUR_SEEN, true);
      const [getOptions] = vi.mocked(useGuidedTourStore().openDepartmentV3GuidedTour).mock.calls[0];
      expect(getOptions()).toEqual({
        variant: EDepartmentTourVariant.Creation,
        hasMultipleNodePools: true,
        hasProjectsStep: true,
        hasCpuQuota: true,
      });
    });

    it("marks the tour seen when skipped", async () => {
      const save = vi.spyOn(storageUtil, "save");
      const wrapper = mountForm();
      await flushPromises();

      exploreDialog(wrapper).vm.$emit("skip");

      expect(save).toHaveBeenCalledWith(STORAGE_KEYS.DEPARTMENT_V3_TOUR_SEEN, true);
      expect(useGuidedTourStore().openDepartmentV3GuidedTour).not.toHaveBeenCalled();
    });

    it("gives a department administrator the Projects tour on the Projects step", async () => {
      deniedPermissions = [[ResourceType.Department, Action.Create]];
      const adminWrapper = mountExisting();
      await flushPromises();

      expect(exploreDialog(adminWrapper).props("modelValue")).toBe(true);
      exploreDialog(adminWrapper).vm.$emit("start-tour");
      await flushPromises();

      expect(adminWrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe(EStepNames.Projects);
      const [getOptions] = vi.mocked(useGuidedTourStore().openDepartmentV3GuidedTour).mock.calls[0];
      expect(getOptions()).toMatchObject({ variant: EDepartmentTourVariant.Projects });
    });

    it("moves the tour on once the department is created", async () => {
      const wrapper = mountForm({}, { ScopeNameStep: true });
      await flushPromises();
      wrapper.findComponent(OrgUnitFormFooter).vm.$emit("submit-and-continue");
      await flushPromises();
      const [payload] = wrapper.emitted("on-save")?.[0] as [ISaveOrgUnitPayload<Department>];

      await payload.onSaved?.({ ...twoPoolDepartment, id: "dep-9" } as Department);
      payload.onComplete?.();
      await flushPromises();

      expect(useGuidedTourStore().continueDepartmentTourAfterCreate).toHaveBeenCalled();
    });

    it("ends the tour when the form closes", async () => {
      const wrapper = mountForm();
      await flushPromises();
      const store = useGuidedTourStore();
      store.isDepartmentTourActive = true;

      wrapper.unmount();

      expect(store.destroy).toHaveBeenCalled();
    });
  });
});
