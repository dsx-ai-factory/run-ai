/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, vi, it, expect, afterEach, beforeEach } from "vitest";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { Quasar } from "quasar";
import { reactive } from "vue";
import { departmentRoutes } from "@/router/department.routes/department.routes";
import { Action } from "@/swagger-models/authorization-client";
import DepartmentEdit from "@/views/department/department-edit.vue";
import type { DepartmentEditFormV3 } from "@/components/org-unit/v2/department/department-edit-form-v3";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { DEPARTMENT_ROUTE_NAMES } from "@/router/department.routes/department.routes.names";
import type { Department, Resources } from "@/swagger-models/org-unit-service-client";
import { NodeTelemetryType, type NodepoolMinimal } from "@/swagger-models/cluster-service-client";
import { createTestingPinia } from "@pinia/testing";
import { useClusterStore } from "@/stores/cluster.store";
import { useSettingStore } from "@/stores/setting.store";
import { ESaveOrgUnitAction } from "@/models/org-unit-forms.model";
import { requestToLeave } from "@/services/infra/router.service/router.service";
import { orgUnitUtil } from "@/utils/org-unit.util";
import { deepCopy } from "@/utils/common.util";
import { useAppStore } from "@/stores/app.store";
import { useAuthStore } from "@/stores/auth.store";
import { RunaiViewOnlyBadge } from "@/components/common/runai-view-only-badge";
import { usePermissionStore } from "@/stores/permissions.store";

// ============================================================================
// Mock Data
// ============================================================================
import {
  mockClusters,
  CLUSTER_ID,
  DEPARTMENT_ID,
  mockDepartment,
  mockCpuEnabledNodePool,
  mockCpuDisabledNodePool,
} from "./department-edit.test.mocks";

// ============================================================================
// Mock Setup
// ============================================================================

const orgUnitFormsV3Gate = vi.hoisted(() => ({ enabled: false, real: false }));
vi.mock("@/constants/org-unit.constants", () => ({
  get ENABLE_ORG_UNIT_FORMS_V3() {
    return orgUnitFormsV3Gate.enabled;
  },
}));
vi.mock("@/components/org-unit/v2/department/department-edit-form-v3", async () => {
  const { inject } = await import("vue");
  const actual = await vi.importActual<{ DepartmentEditFormV3: typeof DepartmentEditFormV3 }>(
    "@/components/org-unit/v2/department/department-edit-form-v3",
  );
  const { VIEW_ONLY_SECTIONS_KEY } = await import("@/components/common/runai-view-only-badge");
  const stub = {
    name: "DepartmentEditFormV3",
    props: [
      "department",
      "isNewDepartment",
      "isDepartmentSubmitting",
      "nodePoolsMinimal",
      "readOnly",
      "nodePoolTotals",
      "initialStep",
      "refreshQuotaObject",
      "invalidateQuotaRefresh",
    ],
    setup: () => ({ viewOnlySections: inject(VIEW_ONLY_SECTIONS_KEY, null) }),
    template: "<div />",
  };
  return {
    get DepartmentEditFormV3() {
      return orgUnitFormsV3Gate.real ? actual.DepartmentEditFormV3 : stub;
    },
  };
});
vi.mock("@/services/control-plane/org-unit.service/org-unit.service");
vi.mock("@/services/control-plane/cluster.service/cluster.service");
vi.mock("@/services/infra/router.service/router.service");
vi.mock("@/services/control-plane/rbac/access-rule.service/access-rule.service", () => ({
  accessRuleService: {
    getAccessRulesCount: vi.fn().mockResolvedValue(0),
    getAllAccessRules: vi.fn().mockResolvedValue([]),
  },
}));
vi.mock("@/services/control-plane/rbac/roles.service/roles.service", () => ({
  rolesService: { list: vi.fn().mockResolvedValue([]) },
}));

const editAccess = vi.hoisted(() => ({
  canEdit: true,
  canEditDepartment: vi.fn(),
  options: {} as { onRetried?: () => void },
}));
vi.mock("@/composables/org-unit/use-department-edit-access.composable", () => ({
  useDepartmentEditAccess: (options: { onRetried?: () => void } = {}) => {
    editAccess.options = options;
    return {
      loadEditAccess: vi.fn().mockResolvedValue(true),
      canEditDepartment: editAccess.canEditDepartment,
    };
  },
}));

const mockRouter = {
  push: vi.fn(),
  back: vi.fn(),
  replace: vi.fn(),
};

const createMockRoute = (overrides = {}) =>
  reactive({
    name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_NEW as string,
    params: { id: "" } as Record<string, string>,
    query: { clusterId: "test-cluster-id" } as Record<string, string>,
    meta: {
      backPageName: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_INDEX,
    },
    ...overrides,
  });

let mockRoute = createMockRoute();

vi.mock("vue-router", () => ({
  useRoute: () => mockRoute,
  useRouter: () => mockRouter,
  onBeforeRouteLeave: vi.fn(),
  onBeforeRouteUpdate: vi.fn(),
}));

// ============================================================================
// Test Suite
// ============================================================================

describe("DepartmentEdit", () => {
  let wrapper: VueWrapper<InstanceType<typeof DepartmentEdit>>;
  let notifyMock: ReturnType<typeof vi.fn>;

  const mountComponent = async (routeOverrides = {}, stubs: Record<string, boolean> = {}) => {
    mockRoute = createMockRoute(routeOverrides);

    const pinia = createTestingPinia({ createSpy: vi.fn });
    vi.mocked(usePermissionStore(pinia).hasPermission).mockReturnValue(true);
    const clusterStore = useClusterStore(pinia);
    clusterStore.$patch({ clusters: mockClusters });
    clusterStore.$patch({ selectedCluster: mockClusters[0] });

    wrapper = mount(DepartmentEdit, {
      global: {
        plugins: [Quasar, pinia],
        stubs: { OrgUnitQuotaTable: true, AccessRulesStep: true, ...stubs },
        mocks: {
          $route: mockRoute,
          $router: mockRouter,
        },
      },
    });

    // Mock notify
    notifyMock = vi.fn();
    if (wrapper.vm.$q) {
      wrapper.vm.$q.notify = notifyMock;
    }

    await flushPromises();
  };

  beforeEach(() => {
    vi.clearAllMocks();

    // Default mock implementations
    vi.mocked(orgUnitService.getDepartment).mockResolvedValue(mockDepartment as Department);
    vi.mocked(orgUnitService.createDepartment).mockResolvedValue(mockDepartment as Department);
    vi.mocked(orgUnitService.updateDepartment).mockResolvedValue(mockDepartment as Department);
    vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([
      mockCpuEnabledNodePool,
      mockCpuDisabledNodePool,
    ] as NodepoolMinimal[]);
    vi.mocked(clusterService.getNodeTelemetry).mockResolvedValue({
      timestamp: "",
      type: "",
      values: [
        {
          groups: [{ key: "Nodepool", value: "default" }],
          value: "10",
        },
      ],
    });
    vi.mocked(requestToLeave).mockResolvedValue(true);
    editAccess.canEdit = true;
    editAccess.canEditDepartment.mockImplementation(() => editAccess.canEdit);
  });

  afterEach(() => {
    orgUnitFormsV3Gate.enabled = false;
    orgUnitFormsV3Gate.real = false;
    mockRouter.replace.mockReset();
    if (wrapper) {
      wrapper.unmount();
    }
  });

  describe("Node pool flow gate", () => {
    it("opens today's form when the gate is off", async () => {
      await mountComponent();

      expect(wrapper.findComponent({ name: "DepartmentEditFormV2" }).exists()).toBe(true);
      expect(wrapper.findComponent({ name: "DepartmentEditFormV3" }).exists()).toBe(false);
    });

    it("opens the new form with the same props when the gate is on", async () => {
      const editRoute = { name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT, params: { id: DEPARTMENT_ID } };
      await mountComponent(editRoute);
      const todaysFormProps = wrapper.findComponent({ name: "DepartmentEditFormV2" }).props();
      wrapper.unmount();

      orgUnitFormsV3Gate.enabled = true;
      await mountComponent(editRoute);

      const form = wrapper.findComponent({ name: "DepartmentEditFormV3" });
      expect(form.exists()).toBe(true);
      expect(form.props()).toEqual({
        ...todaysFormProps,
        refreshQuotaObject: expect.any(Function),
        invalidateQuotaRefresh: expect.any(Function),
      });
      expect(wrapper.findComponent({ name: "DepartmentEditFormV2" }).exists()).toBe(false);
    });
  });

  const navigateTo = async (name: string) => {
    const wizard = wrapper.findComponent({ name: "RunaiWizardLayout" });
    const step = wizard.props("steps").find((step: { name: string }) => step.name === name);
    wizard.vm.$emit("step-click", { step, name });
    await flushPromises();
  };

  describe("quota refresh section preservation", () => {
    it("accepts a delayed GET through reactive V3 stepName query navigation", async () => {
      orgUnitFormsV3Gate.enabled = true;
      orgUnitFormsV3Gate.real = true;
      vi.mocked(orgUnitService.countProjects).mockResolvedValue(0);
      mockRouter.replace.mockImplementation(async (location: { query?: Record<string, string> }) => {
        if (location.query) mockRoute.query = { ...location.query };
      });
      await mountComponent(
        {
          name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
          params: { id: DEPARTMENT_ID },
          query: { stepName: "quota-source" },
        },
        {
          GpuAllocationStep: true,
          CpuAllocationStep: true,
          ProjectsStep: true,
          ExploreNewExperienceDialog: true,
        },
      );
      const form = wrapper.findComponent({ name: "DepartmentEditFormV3" });
      let resolveRefresh!: (department: Department) => void;
      vi.mocked(orgUnitService.getDepartment).mockReturnValueOnce(
        new Promise((resolve) => {
          resolveRefresh = resolve;
        }),
      );
      form.vm.$emit("refresh");
      await navigateTo("gpu-quota");
      expect(mockRouter.replace).toHaveBeenCalledWith({ query: { stepName: "gpu-quota" } });
      expect(mockRoute.query.stepName).toBe("gpu-quota");
      const fresh = structuredClone(mockDepartment) as Department;
      fresh.resources[0].gpu.deserved = 7;
      fresh.quotaManagement = {
        source: "kubernetes",
        requestedSource: "kubernetes",
        revision: 2,
        canEditQuotas: false,
        syncStatus: { phase: "synced" },
      };
      resolveRefresh(fresh);
      await flushPromises();
      const refreshed = wrapper.findComponent({ name: "DepartmentEditFormV3" });
      expect(refreshed.props("department").resources[0].gpu.deserved).toBe(7);
      expect(refreshed.props("department").quotaManagement.revision).toBe(2);
      expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe("gpu-quota");
      expect(mockRoute.query.stepName).toBe("gpu-quota");
    });
    it("applies a delayed terminal refresh after clean navigation to the real GPU quota step", async () => {
      vi.mocked(orgUnitService.sumDepartmentNodePoolResources).mockResolvedValue({ deservedSum: 0, weightsSum: 0 });
      await mountComponent({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT, params: { id: DEPARTMENT_ID } });
      await navigateTo("quota-source");
      let resolveRefresh!: (department: Department) => void;
      vi.mocked(orgUnitService.getDepartment).mockReturnValueOnce(
        new Promise((resolve) => {
          resolveRefresh = resolve;
        }),
      );
      wrapper.findComponent({ name: "DepartmentEditFormV2" }).vm.$emit("refresh");
      await navigateTo("gpu-quota");
      expect(wrapper.findComponent({ name: "GpuQuotaStep" }).exists()).toBe(true);
      const fresh = structuredClone(mockDepartment) as Department;
      fresh.resources[0].gpu.deserved = 7;
      fresh.quotaManagement = {
        source: "kubernetes",
        requestedSource: "kubernetes",
        revision: 2,
        canEditQuotas: false,
        syncStatus: { phase: "synced" },
      };
      resolveRefresh(fresh);
      await flushPromises();
      expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe("gpu-quota");
      const gpu = wrapper.findComponent({ name: "GpuQuotaStep" });
      expect(gpu.props("orgUnit").resources[0].gpu.deserved).toBe(7);
      expect(gpu.props("orgUnit").quotaManagement.revision).toBe(2);
      expect(gpu.props("readOnly")).toBe(true);
    });
    it.each([
      ["runai", "kubernetes", "synced"],
      ["kubernetes", "runai", "synced"],
      ["runai", "kubernetes", "error"],
      ["kubernetes", "runai", "error"],
    ] as const)("keeps quota source through %s to %s ending %s", async (source, requestedSource, phase) => {
      vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
      try {
        const initial = {
          source,
          requestedSource: source,
          revision: 1,
          canEditQuotas: source === "runai",
          syncStatus: { phase: "synced" as const },
        };
        vi.mocked(orgUnitService.getDepartment).mockResolvedValue({
          ...mockDepartment,
          quotaManagement: initial,
        } as Department);
        await mountComponent({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT, params: { id: DEPARTMENT_ID } });
        await navigateTo("quota-source");
        const pending = {
          ...initial,
          requestedSource,
          revision: 2,
          canEditQuotas: false,
          syncStatus: { phase: "pending" as const },
        };
        const terminal = { ...pending, source: phase === "synced" ? requestedSource : source, syncStatus: { phase } };
        vi.mocked(orgUnitService.updateQuotaSource).mockResolvedValueOnce(pending);
        let resolveImmediate!: (department: Department) => void;
        vi.mocked(orgUnitService.getDepartment).mockReturnValueOnce(
          new Promise((resolve) => {
            resolveImmediate = resolve;
          }),
        );
        wrapper.findComponent({ name: "OrgUnitQuotaSource" }).vm.$emit("change-source", requestedSource);
        await flushPromises();
        expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe("quota-source");
        expect(wrapper.findComponent({ name: "OrgUnitQuotaSource" }).props("management").syncStatus.phase).toBe(
          "pending",
        );
        vi.mocked(orgUnitService.getQuotaSource).mockResolvedValueOnce(terminal);
        resolveImmediate({ ...mockDepartment, quotaManagement: pending } as Department);
        await flushPromises();
        expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe("quota-source");
        let resolveFinal!: (department: Department) => void;
        vi.mocked(orgUnitService.getDepartment).mockReturnValueOnce(
          new Promise((resolve) => {
            resolveFinal = resolve;
          }),
        );
        await vi.advanceTimersByTimeAsync(3000);
        await flushPromises();
        expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe("quota-source");
        resolveFinal({ ...mockDepartment, quotaManagement: terminal } as Department);
        await flushPromises();
        expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe("quota-source");
        expect(wrapper.findComponent({ name: "OrgUnitQuotaSource" }).props("management").syncStatus.phase).toBe(phase);
      } finally {
        wrapper.unmount();
        vi.useRealTimers();
      }
    });

    it.each(["immediate", "final"])("respects navigation during the %s handoff GET", async (stage) => {
      vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
      try {
        await mountComponent({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT, params: { id: DEPARTMENT_ID } });
        await navigateTo("quota-source");
        const pending = {
          source: "runai",
          requestedSource: "kubernetes",
          revision: 1,
          canEditQuotas: false,
          syncStatus: { phase: "pending" },
        } as const;
        const synced = { ...pending, source: "kubernetes", syncStatus: { phase: "synced" } } as const;
        vi.mocked(orgUnitService.updateQuotaSource).mockResolvedValueOnce(pending);
        vi.mocked(orgUnitService.getQuotaSource).mockResolvedValueOnce(synced);
        let resolveRefresh!: (department: Department) => void;
        if (stage === "final") {
          vi.mocked(orgUnitService.getDepartment).mockResolvedValueOnce({
            ...mockDepartment,
            quotaManagement: pending,
          } as Department);
        }
        vi.mocked(orgUnitService.getDepartment).mockReturnValueOnce(
          new Promise((resolve) => {
            resolveRefresh = resolve;
          }),
        );
        wrapper.findComponent({ name: "OrgUnitQuotaSource" }).vm.$emit("change-source", "kubernetes");
        await flushPromises();
        if (stage === "final") {
          await vi.advanceTimersByTimeAsync(3000);
          await flushPromises();
        }
        await navigateTo("access-rules");
        resolveRefresh({ ...mockDepartment, quotaManagement: stage === "final" ? synced : pending } as Department);
        await flushPromises();
        expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe("access-rules");
      } finally {
        wrapper.unmount();
        vi.useRealTimers();
      }
    });

    it.each([false, true])(
      "preserves the commit-time section during manual refresh, navigate away %s",
      async (navigateAway) => {
        await mountComponent({
          name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
          params: { id: DEPARTMENT_ID },
          query: { stepName: "scope-name" },
        });
        await navigateTo("quota-source");
        let resolveRefresh!: (department: Department) => void;
        vi.mocked(orgUnitService.getDepartment).mockReturnValueOnce(
          new Promise((resolve) => {
            resolveRefresh = resolve;
          }),
        );
        wrapper.findComponent({ name: "OrgUnitQuotaSource" }).vm.$emit("refresh");
        await flushPromises();
        if (navigateAway) await navigateTo("access-rules");
        resolveRefresh(mockDepartment as Department);
        await flushPromises();
        expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe(
          navigateAway ? "access-rules" : "quota-source",
        );
      },
    );

    it.each(["tour", "route"])("clears refresh section on a %s reset", async (reset) => {
      await mountComponent({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT, params: { id: DEPARTMENT_ID } });
      await navigateTo("quota-source");
      wrapper.findComponent({ name: "OrgUnitQuotaSource" }).vm.$emit("refresh");
      await flushPromises();
      expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe("quota-source");
      if (reset === "route") {
        mockRoute.params.id = "another-department";
        await flushPromises();
        expect(wrapper.findComponent({ name: "DepartmentEditFormV2" }).props("initialStep")).toBeUndefined();
      }
      Object.assign(mockRoute.query, { t: "restart", stepName: "scope-name" });
      await flushPromises();
      expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe("scope-name");
    });
  });

  describe("locked nonnumeric saves", () => {
    beforeEach(() => {
      vi.spyOn(console, "error").mockImplementation(() => {});
    });
    afterEach(() => vi.mocked(console.error).mockRestore());

    const lockedDepartment = (pending = false): Department => {
      const managed = structuredClone(mockDepartment) as Department;
      managed.defaultNodePools = ["default", "gpu-only"];
      managed.quotaManagement = {
        source: pending ? "runai" : "kubernetes",
        requestedSource: "kubernetes",
        revision: 2,
        canEditQuotas: false,
        syncStatus: { phase: pending ? "pending" : "synced" },
      };
      managed.resources[0] = {
        nodePool: { id: "pool-1", name: "default" },
        rank: "Medium",
        gpu: { deserved: 1, limit: 3, overQuotaWeight: 17 },
        cpu: { deserved: 125, limit: 337, overQuotaWeight: 19 },
        memory: { deserved: 0.125, units: "Mib", limit: 1.375, overQuotaWeight: 23 },
      };
      managed.resources.push({ ...structuredClone(managed.resources[0]), nodePool: { id: "pool-2", name: "gpu-only" } });
      return managed;
    };

    it.each([
      [false, "order"],
      [false, "rank"],
      [true, "order"],
      [true, "rank"],
    ] as const)(
      "allows V3 pending=%s %s then description/order saves without touching numeric quotas",
      async (pending, change) => {
        orgUnitFormsV3Gate.enabled = true;
        const managed = lockedDepartment(pending);
        vi.mocked(orgUnitService.getDepartment).mockResolvedValue(managed);
        vi.mocked(orgUnitService.updateDepartment).mockImplementation(
          async (_id, request) => ({ ...managed, ...request }) as Department,
        );
        await mountComponent({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT, params: { id: DEPARTMENT_ID } });
        const form = () => wrapper.findComponent({ name: "DepartmentEditFormV3" });
        const onComplete = vi.fn();
        const onError = vi.fn();
        const edited = deepCopy(form().props("department")) as Department;
        if (change === "rank") edited.resources[0].rank = "High";
        else {
          edited.resources.reverse();
          edited.defaultNodePools?.reverse();
        }
        form().vm.$emit("on-save", { department: edited, action: ESaveOrgUnitAction.Save, onComplete, onError });
        await flushPromises();
        expect(orgUnitService.updateDepartment).toHaveBeenCalledTimes(1);
        const followUp = deepCopy(form().props("department")) as Department;
        followUp.description = "Changed after rank/order save";
        followUp.resources.reverse();
        followUp.defaultNodePools?.reverse();
        form().vm.$emit("on-save", { department: followUp, action: ESaveOrgUnitAction.Save, onComplete, onError });
        await flushPromises();
        expect(onComplete).toHaveBeenCalledTimes(2);
        expect(onError).not.toHaveBeenCalled();
        expect(orgUnitService.updateDepartment).toHaveBeenCalledTimes(2);
        for (const [, request] of vi.mocked(orgUnitService.updateDepartment).mock.calls) {
          expect(request.quotaManagementRevision).toBe(2);
          for (const resource of request.resources ?? []) {
            const original = managed.resources.find((pool) => pool.nodePool?.id === resource.nodePool?.id);
            expect(resource.gpu).toEqual(original?.gpu);
            expect(resource.cpu).toEqual(original?.cpu);
            expect(resource.memory).toEqual(original?.memory);
          }
        }
        const lastRequest = vi.mocked(orgUnitService.updateDepartment).mock.calls[1][1];
        expect(lastRequest.description).toBe(followUp.description);
        expect(lastRequest.defaultNodePools).toEqual(followUp.defaultNodePools);
        if (change === "rank")
          expect(lastRequest.resources?.find((pool) => pool.nodePool?.id === "pool-1")?.rank).toBe("High");
      },
    );

    it.each(["gpu", "cpu", "memory", "resource membership", "default pool membership"])(
      "rejects locked %s changes and completes the error callback",
      async (change) => {
        orgUnitFormsV3Gate.enabled = true;
        const managed = lockedDepartment();
        vi.mocked(orgUnitService.getDepartment).mockResolvedValue(managed);
        await mountComponent({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT, params: { id: DEPARTMENT_ID } });
        const edited = structuredClone(managed);
        if (change === "gpu") edited.resources[0].gpu.deserved = 2;
        else if (change === "cpu") edited.resources[0].cpu = { ...edited.resources[0].cpu, limit: 500 };
        else if (change === "memory") edited.resources[0].memory = { ...edited.resources[0].memory, units: "GB" };
        else if (change === "resource membership") edited.resources.pop();
        else edited.defaultNodePools = ["default"];
        const onComplete = vi.fn();
        const onError = vi.fn();
        wrapper.findComponent({ name: "DepartmentEditFormV3" }).vm.$emit("on-save", {
          department: edited,
          action: ESaveOrgUnitAction.Save,
          onComplete,
          onError,
        });
        await flushPromises();
        expect(orgUnitService.updateDepartment).not.toHaveBeenCalled();
        expect(onComplete).not.toHaveBeenCalled();
        expect(onError).toHaveBeenCalledOnce();
        expect(notifyMock).toHaveBeenCalledWith(expect.objectContaining({ type: "negative" }));
      },
    );
  });

  describe("quota source metadata", () => {
    it.each([false, true])(
      "normalizes only edited revision-zero pools with adjustable weights %s",
      async (adjustable) => {
        const managed = structuredClone(mockDepartment) as Department;
        managed.quotaManagement = {
          source: "runai",
          requestedSource: "runai",
          revision: 0,
          canEditQuotas: true,
          syncStatus: { phase: "synced" },
        };
        managed.resources[0].gpu = { deserved: 1, limit: 3, overQuotaWeight: 17 };
        managed.resources[0].cpu = { deserved: 125, limit: 337, overQuotaWeight: 19 };
        managed.resources[0].memory = { deserved: 0.125, units: "Mib", limit: 1.375, overQuotaWeight: 23 };
        const unchanged = { ...structuredClone(managed.resources[0]), nodePool: { id: "untouched", name: "untouched" } };
        managed.resources.push(unchanged);
        vi.mocked(orgUnitService.getDepartment).mockResolvedValue(managed);
        vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([
          {
            ...mockCpuEnabledNodePool,
            id: managed.resources[0].nodePool?.id,
            schedulingCapabilities: { ...mockCpuEnabledNodePool.schedulingCapabilities, adjustableWeights: adjustable },
          },
        ] as NodepoolMinimal[]);
        await mountComponent({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT, params: { id: DEPARTMENT_ID } });
        const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
        const edited = structuredClone(managed);
        edited.resources[0].gpu.deserved = 5;
        form.vm.$emit("on-save", { department: edited, action: ESaveOrgUnitAction.Save });
        await flushPromises();
        const request = vi.mocked(orgUnitService.updateDepartment).mock.calls[0][1];
        expect(request.quotaManagementRevision).toBe(0);
        expect(request.resources?.[0].gpu).toMatchObject({
          deserved: 5,
          limit: 5,
          overQuotaWeight: adjustable ? 17 : 5,
        });
        expect(request.resources?.[0].cpu).toMatchObject({ deserved: 125, limit: 125, overQuotaWeight: 125 });
        expect(request.resources?.[0].memory).toMatchObject({
          deserved: 0.125,
          limit: 0.125,
          overQuotaWeight: 0.125,
          units: "Mib",
        });
        expect(request.resources?.[1]).toEqual(unchanged);
      },
    );
    it("does not overwrite a description edited while a poll-triggered object refresh is in flight", async () => {
      await mountComponent({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT, params: { id: DEPARTMENT_ID } });
      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      let resolveRefresh!: (department: Department) => void;
      vi.mocked(orgUnitService.getDepartment).mockReturnValueOnce(
        new Promise<Department>((resolve) => {
          resolveRefresh = resolve;
        }),
      );
      form.vm.$emit("refresh");
      const scope = form.findComponent({ name: "ScopeNameStep" });
      scope.vm.$emit("update:description", "Unsaved description");
      await flushPromises();
      resolveRefresh({ ...mockDepartment, description: "New server description" } as Department);
      await flushPromises();
      expect(wrapper.findComponent({ name: "ScopeNameStep" }).props("description")).toBe("Unsaved description");
    });
    it.each(["route", "unmount"])("ignores a refresh after %s changes", async (change) => {
      await mountComponent({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT, params: { id: DEPARTMENT_ID } });
      let resolveRefresh!: (department: Department) => void;
      let rejectRefresh!: (error: Error) => void;
      vi.mocked(orgUnitService.getDepartment).mockReturnValueOnce(
        new Promise((resolve, reject) => {
          resolveRefresh = resolve;
          rejectRefresh = reject;
        }),
      );
      wrapper.findComponent({ name: "DepartmentEditFormV2" }).vm.$emit("refresh", true);
      if (change === "unmount") {
        wrapper.unmount();
        rejectRefresh(new Error("Late failure"));
      } else {
        mockRoute.params.id = "another-department";
        resolveRefresh({ ...mockDepartment, description: "Stale description" } as Department);
      }
      await flushPromises();
      expect(notifyMock).not.toHaveBeenCalled();
      if (change === "route")
        expect(wrapper.findComponent({ name: "ScopeNameStep" }).props("description")).toBe(mockDepartment.description);
    });
    it("retains changed peer values even when the form was already dirty before a confirmed GET", async () => {
      vi.mocked(orgUnitService.sumDepartmentNodePoolResources).mockResolvedValue({ deservedSum: 0, weightsSum: 0 });
      await mountComponent({
        name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
        params: { id: DEPARTMENT_ID },
        query: { stepName: "gpu-quota" },
      });
      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      const gpu = form.findComponent({ name: "GpuQuotaStep" });
      await gpu.vm.$.exposed?.expandDepartmentSection();
      await flushPromises();
      const table = gpu.findComponent({ name: "OrgUnitQuotaTable" });
      const peer = {
        entityId: "peer",
        entityName: "Peer",
        nodePoolId: "pool-1",
        nodePoolName: "default",
        originalValue: 1,
        originalLimit: 3,
        originalOverQuotaWeight: 1,
      };
      table.vm.$emit("quota-changed", { ...peer, gpuQuota: 2 });
      await flushPromises();
      let resolveRefresh!: (department: Department) => void;
      vi.mocked(orgUnitService.getDepartment).mockReturnValueOnce(
        new Promise((resolve) => {
          resolveRefresh = resolve;
        }),
      );
      form.vm.$emit("refresh", true);
      table.vm.$emit("quota-changed", { ...peer, gpuQuota: 3 });
      await flushPromises();
      resolveRefresh(mockDepartment as Department);
      await flushPromises();
      expect(wrapper.findComponent({ name: "OrgUnitQuotaTable" }).props("pendingChanges").get("peer").newValue).toBe(3);
    });
    it("ignores an old synced GET resolving after handoff and keeps pending polling", async () => {
      vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
      try {
        await mountComponent({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT, params: { id: DEPARTMENT_ID } });
        const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
        let resolveOld!: (department: Department) => void;
        vi.mocked(orgUnitService.getDepartment).mockReturnValueOnce(
          new Promise((resolve) => {
            resolveOld = resolve;
          }),
        );
        form.vm.$emit("refresh", true);
        const pending = {
          source: "runai",
          requestedSource: "kubernetes",
          revision: 1,
          canEditQuotas: false,
          syncStatus: { phase: "pending" },
        } as const;
        vi.mocked(orgUnitService.updateQuotaSource).mockResolvedValueOnce(pending);
        vi.mocked(orgUnitService.getDepartment).mockResolvedValueOnce({
          ...mockDepartment,
          quotaManagement: pending,
        } as Department);
        vi.mocked(orgUnitService.getQuotaSource).mockResolvedValue(pending);
        await navigateTo("quota-source");
        form.findComponent({ name: "OrgUnitQuotaSource" }).vm.$emit("change-source", "kubernetes");
        await flushPromises();
        resolveOld(mockDepartment as Department);
        await flushPromises();
        const selector = wrapper.findComponent({ name: "OrgUnitQuotaSource" });
        expect(selector.props("management").syncStatus.phase).toBe("pending");
        expect(selector.props("management").requestedSource).toBe("kubernetes");
        await vi.advanceTimersByTimeAsync(3000);
        expect(orgUnitService.getQuotaSource).toHaveBeenCalled();
      } finally {
        wrapper.unmount();
        vi.useRealTimers();
      }
    });
    it.each(["manual", "handoff"])("discards only the unchanged confirmed edits on %s", async (operation) => {
      await mountComponent({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT, params: { id: DEPARTMENT_ID } });
      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      form.findComponent({ name: "ScopeNameStep" }).vm.$emit("update:description", "Confirmed dirty description");
      await flushPromises();
      vi.mocked(orgUnitService.getDepartment).mockResolvedValueOnce({
        ...mockDepartment,
        description: "Authoritative description",
      } as Department);
      vi.mocked(orgUnitService.updateQuotaSource).mockResolvedValueOnce({
        source: "runai",
        requestedSource: "kubernetes",
        revision: 1,
        canEditQuotas: false,
        syncStatus: { phase: "pending" },
      });
      await navigateTo("quota-source");
      const selector = form.findComponent({ name: "OrgUnitQuotaSource" });
      if (operation === "manual") selector.vm.$emit("refresh");
      else selector.vm.$emit("change-source", "kubernetes");
      await flushPromises();
      expect(requestToLeave).toHaveBeenCalledOnce();
      await navigateTo("scope-name");
      expect(wrapper.findComponent({ name: "ScopeNameStep" }).props("description")).toBe("Authoritative description");
    });
    it.each(["manual", "handoff", "handoff PUT"])("retains new edits during confirmed %s refresh", async (operation) => {
      await mountComponent({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT, params: { id: DEPARTMENT_ID } });
      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      const scope = form.findComponent({ name: "ScopeNameStep" });
      scope.vm.$emit("update:description", "Previously confirmed dirty description");
      await flushPromises();
      let resolveRefresh!: (department: Department) => void;
      vi.mocked(orgUnitService.getDepartment).mockReturnValueOnce(
        new Promise((resolve) => {
          resolveRefresh = resolve;
        }),
      );
      await navigateTo("quota-source");
      let resolvePut!: () => void;
      if (operation !== "manual") {
        const pending = {
          source: "runai",
          requestedSource: "kubernetes",
          revision: 1,
          canEditQuotas: false,
          syncStatus: { phase: "pending" },
        } as const;
        vi.mocked(orgUnitService.updateQuotaSource).mockReturnValueOnce(
          operation === "handoff PUT"
            ? new Promise((resolve) => {
                resolvePut = () => resolve(pending);
              })
            : Promise.resolve(pending),
        );
        form.findComponent({ name: "OrgUnitQuotaSource" }).vm.$emit("change-source", "kubernetes");
      } else {
        form.findComponent({ name: "OrgUnitQuotaSource" }).vm.$emit("refresh");
      }
      await flushPromises();
      expect(form.findComponent({ name: "OrgUnitQuotaSource" }).props("busy")).toBe(true);
      await navigateTo("scope-name");
      wrapper
        .findComponent({ name: "ScopeNameStep" })
        .vm.$emit("update:description", "New description after confirmation");
      await flushPromises();
      if (operation === "handoff PUT") {
        resolvePut();
        await flushPromises();
      }
      expect(orgUnitService.getDepartment).toHaveBeenCalledTimes(2);
      resolveRefresh({ ...mockDepartment, description: "Server description" } as Department);
      await flushPromises();
      expect(wrapper.findComponent({ name: "ScopeNameStep" }).props("description")).toBe(
        "New description after confirmation",
      );
    });
    it.each([
      ["runai", 0],
      ["runai", 42],
      ["kubernetes", 42],
    ] as const)("preserves exact quotas on a %s revision %s description save", async (source, revision) => {
      const managed = structuredClone(mockDepartment) as Department;
      managed.quotaManagement = {
        source,
        requestedSource: source,
        revision,
        canEditQuotas: source === "runai",
        syncStatus: { phase: "synced" },
      };
      managed.resources[0].cpu = { deserved: 125, limit: 337, overQuotaWeight: 19 };
      managed.resources[0].memory = { deserved: 0.125, units: "Mib", limit: 1.375, overQuotaWeight: 23 };
      managed.resources[0].gpu = { deserved: 1, limit: 3, overQuotaWeight: 17 };
      vi.mocked(orgUnitService.getDepartment).mockResolvedValue(managed);
      await mountComponent({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT, params: { id: DEPARTMENT_ID } });
      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      form.vm.$emit("on-save", {
        department: { ...form.props("department"), description: "Changed description" },
        action: ESaveOrgUnitAction.Save,
      });
      await flushPromises();
      expect(orgUnitService.updateDepartment).toHaveBeenCalledWith(
        DEPARTMENT_ID,
        expect.objectContaining({
          description: "Changed description",
          resources: managed.resources,
          quotaManagementRevision: revision,
        }),
      );
    });
  });

  // ==========================================================================
  // Initial Loading Tests
  // ==========================================================================

  describe("Initial Loading", () => {
    it("creates empty department for new department route", async () => {
      await mountComponent();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      expect(form.exists()).toBe(true);
    });

    it("sets isNewDepartment to true for new department route", async () => {
      await mountComponent();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      expect(form.props("isNewDepartment")).toBe(true);
    });

    it("loads existing department for edit route", async () => {
      await mountComponent({
        name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
        params: { id: DEPARTMENT_ID },
      });

      expect(orgUnitService.getDepartment).toHaveBeenCalledWith(DEPARTMENT_ID);
    });

    it("sets isNewDepartment to false for edit route", async () => {
      await mountComponent({
        name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
        params: { id: DEPARTMENT_ID },
      });

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      expect(form.props("isNewDepartment")).toBe(false);
    });
  });

  describe("Edit access", () => {
    const editRoute = {
      name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
      params: { id: DEPARTMENT_ID },
      query: { clusterId: CLUSTER_ID },
    };

    it("stays on the edit route when the department is in the user's edit scope", async () => {
      await mountComponent(editRoute);

      expect(editAccess.canEditDepartment).toHaveBeenCalledWith({
        id: DEPARTMENT_ID,
        clusterId: mockDepartment.clusterId,
      });
      expect(mockRouter.replace).not.toHaveBeenCalled();
    });

    it("opens the view route when the department is out of the user's edit scope", async () => {
      editAccess.canEdit = false;
      await mountComponent(editRoute);

      expect(mockRouter.replace).toHaveBeenCalledWith({
        name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_VIEW,
        params: editRoute.params,
        query: editRoute.query,
      });
    });

    const viewOnlySections = () =>
      (wrapper.findComponent({ name: "DepartmentEditFormV3" }).vm as unknown as { viewOnlySections: boolean })
        .viewOnlySections;

    it("marks the view form view-only when the user can't edit the department", async () => {
      orgUnitFormsV3Gate.enabled = true;
      editAccess.canEdit = false;
      await mountComponent({ ...editRoute, name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_VIEW });

      expect(viewOnlySections()).toBe(true);
    });

    it("doesn't show the view-only badge in the V2 form", async () => {
      editAccess.canEdit = false;
      await mountComponent({ ...editRoute, name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_VIEW });

      expect(wrapper.findComponent({ name: "DepartmentEditFormV2" }).exists()).toBe(true);
      expect(wrapper.findComponent(RunaiViewOnlyBadge).exists()).toBe(false);
    });

    it("doesn't mark the view form view-only for a user who can edit the department", async () => {
      orgUnitFormsV3Gate.enabled = true;
      await mountComponent({ ...editRoute, name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_VIEW });

      expect(viewOnlySections()).toBe(false);
    });

    it("reloads and rechecks access when the URL moves to another department", async () => {
      await mountComponent(editRoute);
      editAccess.canEdit = false;

      mockRoute.params.id = "other-department";
      await flushPromises();

      expect(orgUnitService.getDepartment).toHaveBeenLastCalledWith("other-department");
      expect(editAccess.canEditDepartment).toHaveBeenLastCalledWith({
        id: "other-department",
        clusterId: mockDepartment.clusterId,
      });
      expect(mockRouter.replace).toHaveBeenCalledWith(
        expect.objectContaining({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_VIEW }),
      );
    });

    it("reloads the department when browser Back returns from New to its edit route", async () => {
      orgUnitFormsV3Gate.enabled = true;
      await mountComponent({ ...editRoute, params: { id: DEPARTMENT_ID } });

      mockRoute.name = DEPARTMENT_ROUTE_NAMES.DEPARTMENT_NEW;
      mockRoute.params.id = "";
      mockRoute.query = { clusterId: CLUSTER_ID, startTour: "true", t: "1700000000000" };
      await flushPromises();
      expect(wrapper.findComponent({ name: "DepartmentEditFormV3" }).props("department").name).toBe("");

      mockRoute.name = DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT;
      mockRoute.params.id = DEPARTMENT_ID;
      mockRoute.query = { clusterId: CLUSTER_ID };
      await flushPromises();

      expect(vi.mocked(orgUnitService.getDepartment).mock.calls).toEqual([[DEPARTMENT_ID], [DEPARTMENT_ID]]);
      expect(wrapper.findComponent({ name: "DepartmentEditFormV3" }).props("department").name).toBe(mockDepartment.name);
    });

    it("rechecks access when the route switches from view to edit", async () => {
      editAccess.canEdit = false;
      await mountComponent({ ...editRoute, name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_VIEW });

      mockRoute.name = DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT;
      await flushPromises();

      expect(mockRouter.replace).toHaveBeenCalledWith(
        expect.objectContaining({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_VIEW }),
      );
    });

    it("returns to edit once a retried access check allows it", async () => {
      editAccess.canEdit = false;
      await mountComponent(editRoute);
      mockRoute.name = DEPARTMENT_ROUTE_NAMES.DEPARTMENT_VIEW;
      await flushPromises();

      editAccess.canEdit = true;
      editAccess.options.onRetried?.();
      await flushPromises();

      expect(mockRouter.replace).toHaveBeenLastCalledWith(
        expect.objectContaining({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT }),
      );
    });

    it("stops the page loading after switching between view and edit", async () => {
      await mountComponent(editRoute);
      const appStore = useAppStore();
      vi.mocked(appStore.setPageLoading).mockClear();

      mockRoute.name = DEPARTMENT_ROUTE_NAMES.DEPARTMENT_VIEW;
      await flushPromises();

      expect(appStore.setPageLoading).toHaveBeenLastCalledWith(false);
    });

    it("lets readers open the edit route, so the view can send them to review", () => {
      const editRouteRecord = departmentRoutes.children?.find(
        (route) => route.name === DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
      );

      expect(editRouteRecord?.meta?.minPermittedActions).toEqual([Action.Read]);
    });

    it("doesn't check edit access on the view route", async () => {
      editAccess.canEdit = false;
      await mountComponent({ ...editRoute, name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_VIEW });

      expect(mockRouter.replace).not.toHaveBeenCalled();
    });
  });

  // ==========================================================================
  // Node Pools Loading Tests
  // ==========================================================================

  describe("Node Pools Loading", () => {
    it("loads node pools metadata on mount for new department", async () => {
      await mountComponent();

      expect(clusterService.getNodepoolsMinimal).toHaveBeenCalled();
    });

    it("passes all node pools metadata to form", async () => {
      await mountComponent();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      const nodePoolsMinimal = form.props("nodePoolsMinimal") as NodepoolMinimal[];

      expect(nodePoolsMinimal).toHaveLength(2);
      expect(nodePoolsMinimal[0].name).toBe("default");
      expect(nodePoolsMinimal[1].name).toBe("gpu-only");
    });

    it("says the node pools couldn't load and shows the error page instead of empty steps", async () => {
      vi.mocked(clusterService.getNodepoolsMinimal).mockRejectedValue(new Error("Network error"));
      const logSpy = vi.spyOn(console, "log").mockImplementation(() => {});

      await mountComponent();

      expect(notifyMock).toHaveBeenCalledWith(expect.objectContaining({ type: "negative" }));
      expect(useAppStore(wrapper.vm.$pinia).setFallback).toHaveBeenCalledWith(true);
      expect(wrapper.findComponent({ name: "DepartmentEditFormV2" }).exists()).toBe(false);
      logSpy.mockRestore();
    });

    it("loads node pools for existing department using department clusterId", async () => {
      await mountComponent({
        name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
        params: { id: DEPARTMENT_ID },
      });

      expect(clusterService.getNodepoolsMinimal).toHaveBeenCalled();
    });

    it("loads GPU, CPU core and CPU memory totals on mount, whatever the CPU quota setting", async () => {
      await mountComponent();

      const types = vi.mocked(clusterService.getNodeTelemetry).mock.calls.map(([type]) => type);
      expect(types).toEqual([
        NodeTelemetryType.TotalGpus,
        NodeTelemetryType.TotalCpuCores,
        NodeTelemetryType.TotalCpuMemoryBytes,
      ]);
    });

    it("handles node pool telemetry loading error gracefully", async () => {
      vi.mocked(clusterService.getNodeTelemetry).mockRejectedValue(new Error("Telemetry error"));
      const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});

      await mountComponent();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      const nodePoolTotals = form.props("nodePoolTotals");

      // Should pass empty object when telemetry fails
      expect(nodePoolTotals).toEqual({});
      warnSpy.mockRestore();
    });
  });

  // ==========================================================================
  // Scope Update Tests
  // ==========================================================================

  describe("Scope Update", () => {
    it("reloads department and node pools when scope changes", async () => {
      await mountComponent();

      vi.clearAllMocks();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      const newClusterId = "new-cluster-id";

      form.vm.$emit("update-scope", { clusterId: newClusterId });
      await flushPromises();

      expect(clusterService.getNodepoolsMinimal).toHaveBeenCalled();
    });

    it("reloads node pool telemetry when scope changes", async () => {
      await mountComponent();

      vi.clearAllMocks();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      const newClusterId = "new-cluster-id";

      form.vm.$emit("update-scope", { clusterId: newClusterId });
      await flushPromises();

      expect(clusterService.getNodeTelemetry).toHaveBeenCalledTimes(3);
    });
  });

  // ==========================================================================
  // Cancel Tests
  // ==========================================================================

  describe("Cancel", () => {
    it("requests leave confirmation on cancel", async () => {
      await mountComponent();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      form.vm.$emit("on-cancel");
      await flushPromises();

      expect(requestToLeave).toHaveBeenCalled();
    });

    it("navigates back when leave is allowed", async () => {
      vi.mocked(requestToLeave).mockResolvedValue(true);
      window.history.replaceState({ back: "/departments" }, "");

      await mountComponent();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      form.vm.$emit("on-cancel");
      await flushPromises();

      expect(mockRouter.back).toHaveBeenCalled();
      window.history.replaceState(null, "");
    });

    it("opens the departments page when there's no page to go back to", async () => {
      vi.mocked(requestToLeave).mockResolvedValue(true);
      window.history.replaceState(null, "");

      await mountComponent();
      wrapper.findComponent({ name: "DepartmentEditFormV2" }).vm.$emit("on-cancel");
      await flushPromises();

      expect(mockRouter.back).not.toHaveBeenCalled();
      expect(mockRouter.push).toHaveBeenCalledWith({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_INDEX });
    });

    it("does not navigate when leave is denied", async () => {
      vi.mocked(requestToLeave).mockResolvedValue(false);

      await mountComponent();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      form.vm.$emit("on-cancel");
      await flushPromises();

      expect(mockRouter.back).not.toHaveBeenCalled();
    });
  });

  // ==========================================================================
  // Save Tests - Create
  // ==========================================================================

  describe("Save - Create Department", () => {
    it("creates department and shows success notification", async () => {
      await mountComponent();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      const onCompleteMock = vi.fn();

      form.vm.$emit("on-save", {
        department: { name: "New Department", clusterId: CLUSTER_ID },
        action: ESaveOrgUnitAction.Close,
        onComplete: onCompleteMock,
      });
      await flushPromises();

      expect(orgUnitService.createDepartment).toHaveBeenCalled();
      expect(notifyMock).toHaveBeenCalled();
      expect(onCompleteMock).toHaveBeenCalled();
    });

    it("navigates to department index after create with Close action", async () => {
      await mountComponent();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });

      form.vm.$emit("on-save", {
        department: { name: "New Department", clusterId: CLUSTER_ID },
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();

      expect(mockRouter.push).toHaveBeenCalledWith({
        name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_INDEX,
        query: { createdEntityId: DEPARTMENT_ID },
      });
    });

    it("runs the form's follow-up for a created department before navigating away", async () => {
      await mountComponent();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      const steps: string[] = [];
      vi.mocked(mockRouter.push).mockImplementationOnce(() => {
        steps.push("navigate");
        return Promise.resolve();
      });
      const onSaved = vi.fn(async (saved: Department) => {
        steps.push(`created ${saved.id}`);
      });

      form.vm.$emit("on-save", {
        department: { name: "New Department", clusterId: CLUSTER_ID },
        action: ESaveOrgUnitAction.Close,
        onSaved,
      });
      await flushPromises();

      expect(steps).toEqual([`created ${DEPARTMENT_ID}`, "navigate"]);
    });

    it("stays open after creating with Close when the form's follow-up fails", async () => {
      await mountComponent();
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
      const onComplete = vi.fn();

      wrapper.findComponent({ name: "DepartmentEditFormV2" }).vm.$emit("on-save", {
        department: { name: "New Department", clusterId: CLUSTER_ID },
        action: ESaveOrgUnitAction.Close,
        onSaved: vi.fn().mockRejectedValue(new Error("administrators failed")),
        onComplete,
      });
      await flushPromises();

      expect(orgUnitService.createDepartment).toHaveBeenCalledTimes(1);
      expect(mockRouter.push).not.toHaveBeenCalled();
      expect(onComplete).toHaveBeenCalled();
      errorSpy.mockRestore();
    });

    it("reports the department as created even when the form's follow-up fails", async () => {
      await mountComponent();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      const onComplete = vi.fn();
      const consoleError = vi.spyOn(console, "error").mockImplementation(() => {});
      form.vm.$emit("on-save", {
        department: { name: "New Department", clusterId: CLUSTER_ID },
        action: ESaveOrgUnitAction.Continue,
        onSaved: vi.fn().mockRejectedValue(new Error("follow-up failed")),
        onComplete,
      });
      await flushPromises();

      expect(onComplete).toHaveBeenCalled();
      expect(orgUnitService.createDepartment).toHaveBeenCalledTimes(1);
      consoleError.mockRestore();
    });

    it("does not navigate after create with Continue action", async () => {
      await mountComponent();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });

      form.vm.$emit("on-save", {
        department: { name: "New Department", clusterId: CLUSTER_ID },
        action: ESaveOrgUnitAction.Continue,
        onComplete: vi.fn(),
      });
      await flushPromises();

      expect(mockRouter.push).not.toHaveBeenCalled();
    });

    it("shows error notification on create failure", async () => {
      vi.mocked(orgUnitService.createDepartment).mockRejectedValue(new Error("Create failed"));
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

      await mountComponent();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });

      form.vm.$emit("on-save", {
        department: { name: "New Department", clusterId: CLUSTER_ID },
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();

      expect(notifyMock).toHaveBeenCalled();
      expect(mockRouter.push).not.toHaveBeenCalled();
      errorSpy.mockRestore();
    });

    it("tells the form when the save fails", async () => {
      vi.mocked(orgUnitService.createDepartment).mockRejectedValue(new Error("Create failed"));
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
      await mountComponent();

      const onError = vi.fn();
      const onComplete = vi.fn();
      wrapper.findComponent({ name: "DepartmentEditFormV2" }).vm.$emit("on-save", {
        department: { name: "New Department", clusterId: CLUSTER_ID },
        action: ESaveOrgUnitAction.Continue,
        onComplete,
        onError,
      });
      await flushPromises();

      expect(onError).toHaveBeenCalledTimes(1);
      expect(onComplete).not.toHaveBeenCalled();
      errorSpy.mockRestore();
    });

    it("does NOT call onComplete callback when create fails", async () => {
      vi.mocked(orgUnitService.createDepartment).mockRejectedValue(new Error("Create failed"));
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

      await mountComponent();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      const onCompleteMock = vi.fn();

      form.vm.$emit("on-save", {
        department: { name: "New Department", clusterId: CLUSTER_ID },
        action: ESaveOrgUnitAction.Continue,
        onComplete: onCompleteMock,
      });
      await flushPromises();

      expect(onCompleteMock).not.toHaveBeenCalled();
      errorSpy.mockRestore();
    });
  });

  // ==========================================================================
  // Save Tests - Update
  // ==========================================================================

  describe("Save - Update Department", () => {
    it("updates department and shows success notification", async () => {
      await mountComponent({
        name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
        params: { id: DEPARTMENT_ID },
      });

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      const onCompleteMock = vi.fn();

      form.vm.$emit("on-save", {
        department: { ...mockDepartment, name: "Updated Department" },
        action: ESaveOrgUnitAction.Close,
        onComplete: onCompleteMock,
      });
      await flushPromises();

      expect(orgUnitService.updateDepartment).toHaveBeenCalled();
      expect(notifyMock).toHaveBeenCalled();
      expect(onCompleteMock).toHaveBeenCalled();
    });

    it("runs the form's follow-up after an update too, before navigating", async () => {
      await mountComponent({
        name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
        params: { id: DEPARTMENT_ID },
      });

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      const steps: string[] = [];
      vi.mocked(mockRouter.push).mockImplementationOnce(() => {
        steps.push("navigate");
        return Promise.resolve();
      });
      const onSaved = vi.fn(async () => {
        steps.push("saved");
      });
      form.vm.$emit("on-save", { department: mockDepartment, action: ESaveOrgUnitAction.Close, onSaved });
      await flushPromises();

      expect(orgUnitService.updateDepartment).toHaveBeenCalled();
      expect(steps).toEqual(["saved", "navigate"]);
    });

    it("stays open when the form's follow-up fails after a Close save", async () => {
      await mountComponent({
        name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
        params: { id: DEPARTMENT_ID },
      });
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      const onComplete = vi.fn();
      form.vm.$emit("on-save", {
        department: mockDepartment,
        action: ESaveOrgUnitAction.Close,
        onSaved: vi.fn().mockRejectedValue(new Error("administrators failed")),
        onComplete,
      });
      await flushPromises();

      expect(mockRouter.push).not.toHaveBeenCalled();
      expect(onComplete).toHaveBeenCalled();
      errorSpy.mockRestore();
    });

    it("doesn't run the follow-up when the save fails", async () => {
      await mountComponent({
        name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
        params: { id: DEPARTMENT_ID },
      });
      vi.mocked(orgUnitService.updateDepartment).mockRejectedValueOnce(new Error("failed"));
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      const onSaved = vi.fn();
      const onError = vi.fn();
      form.vm.$emit("on-save", { department: mockDepartment, action: ESaveOrgUnitAction.Save, onSaved, onError });
      await flushPromises();

      expect(onSaved).not.toHaveBeenCalled();
      expect(onError).toHaveBeenCalled();
      errorSpy.mockRestore();
    });

    it("navigates after update with Close action", async () => {
      await mountComponent({
        name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
        params: { id: DEPARTMENT_ID },
      });

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });

      form.vm.$emit("on-save", {
        department: { ...mockDepartment, name: "Updated Department" },
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();

      expect(mockRouter.push).toHaveBeenCalled();
    });

    it("shows error notification on update failure", async () => {
      vi.mocked(orgUnitService.updateDepartment).mockRejectedValue(new Error("Update failed"));
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

      await mountComponent({
        name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
        params: { id: DEPARTMENT_ID },
      });

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });

      form.vm.$emit("on-save", {
        department: { ...mockDepartment, name: "Updated Department" },
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();

      expect(notifyMock).toHaveBeenCalled();
      expect(mockRouter.push).not.toHaveBeenCalled();
      errorSpy.mockRestore();
    });

    it("does NOT call onComplete callback when update fails", async () => {
      vi.mocked(orgUnitService.updateDepartment).mockRejectedValue(new Error("Update failed"));
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

      await mountComponent({
        name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
        params: { id: DEPARTMENT_ID },
      });

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      const onCompleteMock = vi.fn();

      form.vm.$emit("on-save", {
        department: { ...mockDepartment, name: "Updated Department" },
        action: ESaveOrgUnitAction.Continue,
        onComplete: onCompleteMock,
      });
      await flushPromises();

      expect(onCompleteMock).not.toHaveBeenCalled();
      errorSpy.mockRestore();
    });
  });

  // ==========================================================================
  // Loading State Tests
  // ==========================================================================

  describe("Loading States", () => {
    it("passes isDepartmentSubmitting to form during save", async () => {
      // Make createDepartment hang to test loading state
      let resolveCreate: (value: Department) => void = () => {};
      vi.mocked(orgUnitService.createDepartment).mockImplementation(
        () =>
          new Promise((resolve) => {
            resolveCreate = resolve;
          }),
      );

      await mountComponent();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      expect(form.props("isDepartmentSubmitting")).toBe(false);

      form.vm.$emit("on-save", {
        department: { name: "New Department", clusterId: CLUSTER_ID },
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();

      expect(form.props("isDepartmentSubmitting")).toBe(true);

      // Resolve the promise
      resolveCreate(mockDepartment as Department);
      await flushPromises();

      expect(form.props("isDepartmentSubmitting")).toBe(false);
    });
  });

  // ==========================================================================
  // Props Passing Tests
  // ==========================================================================

  describe("Props Passing", () => {
    it("passes all required props to DepartmentEditFormV2", async () => {
      await mountComponent();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });

      expect(form.props()).toMatchObject({
        isNewDepartment: true,
        isDepartmentSubmitting: false,
      });
      expect(form.props("department")).toBeDefined();
      expect(form.props("nodePoolsMinimal")).toBeDefined();
      expect(form.props("nodePoolTotals")).toBeDefined();
    });

    const mockTelemetry = (byType: Map<NodeTelemetryType, [string, string][] | Error>) =>
      vi.mocked(clusterService.getNodeTelemetry).mockImplementation(async (type) => {
        const values = byType.get(type);
        if (values instanceof Error) throw values;
        return {
          timestamp: "",
          type: "",
          values: (values ?? []).map(([nodePool, value]) => ({ groups: [{ key: "Nodepool", value: nodePool }], value })),
        };
      });

    it("passes nodePoolTotals with correct structure to form", async () => {
      mockTelemetry(
        new Map([
          [
            NodeTelemetryType.TotalGpus,
            [
              ["default", "20"],
              ["gpu-pool", "8"],
            ],
          ],
          [NodeTelemetryType.TotalCpuCores, [["default", "64"]]],
          [NodeTelemetryType.TotalCpuMemoryBytes, [["default", "10737418240"]]],
        ]),
      );

      await mountComponent();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      expect(form.props("nodePoolTotals")).toEqual({
        default: { cpuCores: 64, memoryBytes: 10737418240, totalGpus: 20 },
        "gpu-pool": { cpuCores: 0, memoryBytes: 0, totalGpus: 8 },
      });
    });

    it("keeps the GPU totals when the CPU telemetry fails", async () => {
      mockTelemetry(
        new Map<NodeTelemetryType, [string, string][] | Error>([
          [NodeTelemetryType.TotalGpus, [["default", "20"]]],
          [NodeTelemetryType.TotalCpuCores, new Error("Network error")],
          [NodeTelemetryType.TotalCpuMemoryBytes, new Error("Network error")],
        ]),
      );

      await mountComponent();

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      expect(form.props("nodePoolTotals")).toEqual({
        default: { cpuCores: 0, memoryBytes: 0, totalGpus: 20 },
      });
    });
  });

  // ==========================================================================
  // Page Title Tests
  // ==========================================================================

  describe("Page Title", () => {
    it("sets pageTitleOverride with entity name for edit route", async () => {
      await mountComponent({
        name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
        params: { id: DEPARTMENT_ID },
      });

      const appStore = useAppStore(wrapper.vm.$pinia);
      expect(appStore.setPageTitleOverride).toHaveBeenCalledWith(`Edit department: ${mockDepartment.name}`);
    });

    it("titles the view route as a review", async () => {
      await mountComponent({
        name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_VIEW,
        params: { id: DEPARTMENT_ID },
      });

      const appStore = useAppStore(wrapper.vm.$pinia);
      expect(appStore.setPageTitleOverride).toHaveBeenLastCalledWith(`Review department: ${mockDepartment.name}`);
    });

    it("does not set pageTitleOverride for new department route", async () => {
      await mountComponent();

      const appStore = useAppStore(wrapper.vm.$pinia);
      expect(appStore.setPageTitleOverride).not.toHaveBeenCalledWith(expect.stringContaining("Edit department:"));
    });

    it("clears pageTitleOverride on unmount", async () => {
      await mountComponent({
        name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
        params: { id: DEPARTMENT_ID },
      });

      const appStore = useAppStore(wrapper.vm.$pinia);
      wrapper.unmount();

      expect(appStore.setPageTitleOverride).toHaveBeenLastCalledWith(null);
    });
  });

  // ==========================================================================
  // Over-Quota Priority Feature Toggle Tests
  // ==========================================================================

  describe("V3 form and node pool capabilities", () => {
    beforeEach(() => {
      orgUnitFormsV3Gate.enabled = true;
    });

    it("keeps the saved weights whatever the tenant over-quota setting", async () => {
      await mountComponent({
        name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
        params: { id: DEPARTMENT_ID },
      });
      vi.spyOn(useSettingStore(wrapper.vm.$pinia), "isOverQuotaPriorityEnabled", "get").mockReturnValue(false);

      wrapper.findComponent({ name: "DepartmentEditFormV3" }).vm.$emit("on-save", {
        department: {
          ...mockDepartment,
          resources: [{ nodePool: { name: "default", id: "pool-1" }, gpu: { deserved: 2, overQuotaWeight: 7 } }],
        },
        action: ESaveOrgUnitAction.Save,
      });
      await flushPromises();

      const [, request] = vi.mocked(orgUnitService.updateDepartment).mock.calls[0];
      expect(request.resources?.[0].gpu?.overQuotaWeight).toBe(7);
    });

    it("gives a new department CPU and memory only in node pools with CPU quota", async () => {
      await mountComponent();
      expect(useSettingStore(wrapper.vm.$pinia).isCPUResourcesQuotaEnabled).toBe(false);

      const [cpuPool, gpuOnlyPool] = wrapper.findComponent({ name: "DepartmentEditFormV3" }).props("department")
        .resources as Resources[];
      expect(cpuPool.nodePool?.id).toBe(mockCpuEnabledNodePool.id);
      expect(cpuPool.cpu).toMatchObject({ deserved: null });
      expect(cpuPool.memory).toMatchObject({ deserved: null });
      expect(gpuOnlyPool.cpu).toBeNull();
      expect(gpuOnlyPool.memory).toBeNull();
    });

    it("creates a department with the weight equal to the quota in pools without adjustable weights", async () => {
      vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([
        mockCpuEnabledNodePool,
        {
          ...mockCpuDisabledNodePool,
          schedulingCapabilities: { ...mockCpuDisabledNodePool.schedulingCapabilities, adjustableWeights: false },
        },
      ] as NodepoolMinimal[]);
      await mountComponent();
      const form = wrapper.findComponent({ name: "DepartmentEditFormV3" });

      form.vm.$emit("on-save", {
        department: { ...form.props("department"), name: "new-department" },
        action: ESaveOrgUnitAction.Close,
      });
      await flushPromises();

      const [request] = vi.mocked(orgUnitService.createDepartment).mock.calls[0];
      const [adjustable, fixed] = request.resources ?? [];
      expect(adjustable.gpu).toMatchObject({ deserved: 0, overQuotaWeight: 2 });
      expect(fixed.gpu).toMatchObject({ deserved: 0, overQuotaWeight: 0 });
    });

    it("moves to the new department's edit route after Create & Continue, keeping the step", async () => {
      await mountComponent({ query: { clusterId: "test-cluster-id", stepName: "scope-name" } });

      wrapper.findComponent({ name: "DepartmentEditFormV3" }).vm.$emit("on-save", {
        department: { ...mockDepartment, id: undefined },
        action: ESaveOrgUnitAction.Continue,
      });
      await flushPromises();

      expect(mockRouter.replace).toHaveBeenCalledWith({
        name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
        params: { id: mockDepartment.id },
        query: { clusterId: "test-cluster-id", stepName: "scope-name" },
      });
      expect(mockRouter.push).not.toHaveBeenCalled();
      expect(useAppStore(wrapper.vm.$pinia).setPageTitleOverride).toHaveBeenLastCalledWith(
        `Edit department: ${mockDepartment.name}`,
      );
    });

    it("keeps the created department when reloading the user's org units fails, so a retry updates it", async () => {
      await mountComponent();
      const consoleError = vi.spyOn(console, "error").mockImplementation(() => {});
      vi.mocked(useAuthStore(wrapper.vm.$pinia).loadUserOrgUnits).mockRejectedValueOnce(new Error("503"));
      const onSaved = vi.fn();
      const onError = vi.fn();
      const form = () => wrapper.findComponent({ name: "DepartmentEditFormV3" });

      form().vm.$emit("on-save", {
        department: { ...mockDepartment, id: undefined },
        action: ESaveOrgUnitAction.Save,
        onSaved,
        onError,
      });
      await flushPromises();

      expect(onSaved).toHaveBeenCalledWith(mockDepartment);
      expect(onError).not.toHaveBeenCalled();
      expect(mockRouter.replace).toHaveBeenCalledWith(
        expect.objectContaining({
          name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
          params: { id: mockDepartment.id },
        }),
      );
      mockRoute.name = DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT;
      mockRoute.params.id = mockDepartment.id as string;
      await flushPromises();

      form().vm.$emit("on-save", { department: form().props("department"), action: ESaveOrgUnitAction.Save });
      await flushPromises();

      expect(orgUnitService.createDepartment).toHaveBeenCalledTimes(1);
      expect(orgUnitService.updateDepartment).toHaveBeenCalledWith(mockDepartment.id, expect.anything());
      consoleError.mockRestore();
    });

    it("keeps the created department without loading it again once Create & Continue moves to its edit route", async () => {
      await mountComponent();

      wrapper.findComponent({ name: "DepartmentEditFormV3" }).vm.$emit("on-save", {
        department: { ...mockDepartment, id: undefined },
        action: ESaveOrgUnitAction.Continue,
      });
      await flushPromises();
      mockRoute.name = DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT;
      mockRoute.params.id = mockDepartment.id as string;
      await flushPromises();

      expect(orgUnitService.getDepartment).not.toHaveBeenCalled();
      expect(wrapper.findComponent({ name: "DepartmentEditFormV3" }).props("department").id).toBe(mockDepartment.id);
    });

    it("keeps the latest cluster's node pools when an earlier cluster answers last", async () => {
      await mountComponent();
      let answerFirst: (pools: NodepoolMinimal[]) => void = () => undefined;
      vi.mocked(clusterService.getNodepoolsMinimal)
        .mockImplementationOnce(() => new Promise((resolve) => (answerFirst = resolve)))
        .mockResolvedValueOnce([mockCpuDisabledNodePool] as NodepoolMinimal[]);
      const form = wrapper.findComponent({ name: "DepartmentEditFormV3" });

      form.vm.$emit("update-scope", { clusterId: "cluster-a" });
      form.vm.$emit("update-scope", { clusterId: "cluster-b" });
      await flushPromises();
      answerFirst([mockCpuEnabledNodePool] as NodepoolMinimal[]);
      await flushPromises();

      expect(wrapper.findComponent({ name: "DepartmentEditFormV3" }).props("nodePoolsMinimal")).toEqual([
        mockCpuDisabledNodePool,
      ]);
    });

    it("shows the error page when another department opened in the page can't load", async () => {
      await mountComponent({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT, params: { id: DEPARTMENT_ID } });
      vi.mocked(orgUnitService.getDepartment).mockRejectedValue(new Error("Not found"));
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

      mockRoute.params.id = "deleted-department";
      await flushPromises();

      expect(useAppStore(wrapper.vm.$pinia).setFallback).toHaveBeenCalledWith(true);
      errorSpy.mockRestore();
    });
  });

  describe("Over-Quota Priority Feature Toggle", () => {
    it("calls updateOverQuotaWeightToDeserved when feature is disabled", async () => {
      const updateOverQuotaWeightToDeservedSpy = vi.spyOn(orgUnitUtil, "updateOverQuotaWeightToDeserved");
      const alignCpuAndMemoryLimitsByGpuSpy = vi.spyOn(orgUnitUtil, "alignCpuAndMemoryLimitsByGpu");

      await mountComponent();

      const pinia = wrapper.vm.$pinia;
      if (pinia) {
        const settingStore = useSettingStore(pinia);
        // Mock feature toggle as disabled
        vi.spyOn(settingStore, "isOverQuotaPriorityEnabled", "get").mockReturnValue(false);
      }

      const departmentWithResources = {
        ...mockDepartment,
        resources: [
          {
            nodePool: { name: "default", id: "1" },
            gpu: { deserved: 10, overQuotaWeight: 5, limit: null },
          },
        ] as Resources[],
      };

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      form.vm.$emit("on-save", {
        department: departmentWithResources,
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();

      expect(alignCpuAndMemoryLimitsByGpuSpy).toHaveBeenCalled();
      expect(updateOverQuotaWeightToDeservedSpy).toHaveBeenCalled();
    });

    it("preserves the GPU weight when adjustable weights are enabled", async () => {
      const alignCpuAndMemoryLimitsByGpuSpy = vi.spyOn(orgUnitUtil, "alignCpuAndMemoryLimitsByGpu");

      await mountComponent();

      const pinia = wrapper.vm.$pinia;
      if (pinia) {
        const settingStore = useSettingStore(pinia);
        // Mock feature toggle as enabled
        vi.spyOn(settingStore, "isOverQuotaPriorityEnabled", "get").mockReturnValue(true);
      }

      const departmentWithResources = {
        ...mockDepartment,
        resources: [
          {
            nodePool: { name: "default", id: "1" },
            gpu: { deserved: 10, overQuotaWeight: 5, limit: null },
          },
        ] as Resources[],
      };

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      form.vm.$emit("on-save", {
        department: departmentWithResources,
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();

      expect(alignCpuAndMemoryLimitsByGpuSpy).toHaveBeenCalled();
      expect(vi.mocked(orgUnitService.createDepartment).mock.calls[0][0].resources?.[0].gpu?.overQuotaWeight).toBe(5);
    });

    it("does not transform resources when resources array is empty", async () => {
      const updateOverQuotaWeightToDeservedSpy = vi.spyOn(orgUnitUtil, "updateOverQuotaWeightToDeserved");
      const alignCpuAndMemoryLimitsByGpuSpy = vi.spyOn(orgUnitUtil, "alignCpuAndMemoryLimitsByGpu");

      await mountComponent();

      const departmentWithoutResources = {
        ...mockDepartment,
        resources: [],
      };

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      form.vm.$emit("on-save", {
        department: departmentWithoutResources,
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();

      expect(alignCpuAndMemoryLimitsByGpuSpy).not.toHaveBeenCalled();
      expect(updateOverQuotaWeightToDeservedSpy).not.toHaveBeenCalled();
    });

    it("creates department successfully when feature is disabled and overQuotaWeight is set", async () => {
      await mountComponent();

      const pinia = wrapper.vm.$pinia;
      if (pinia) {
        const settingStore = useSettingStore(pinia);
        vi.spyOn(settingStore, "isOverQuotaPriorityEnabled", "get").mockReturnValue(false);
      }

      const departmentWithOverQuota = {
        name: "Test Department",
        clusterId: CLUSTER_ID,
        resources: [
          {
            nodePool: { name: "default", id: "1" },
            gpu: { deserved: 10, overQuotaWeight: 5, limit: null },
          },
        ] as Resources[],
      };

      const form = wrapper.findComponent({ name: "DepartmentEditFormV2" });
      form.vm.$emit("on-save", {
        department: departmentWithOverQuota,
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();

      // Should successfully create without backend validation error
      expect(orgUnitService.createDepartment).toHaveBeenCalled();
      expect(notifyMock).toHaveBeenCalled();
      expect(mockRouter.push).toHaveBeenCalled();
    });
  });
});
