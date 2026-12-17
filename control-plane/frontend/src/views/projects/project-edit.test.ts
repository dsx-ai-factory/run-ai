/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, vi, it, expect, afterEach, beforeEach } from "vitest";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { Quasar } from "quasar";
import { reactive } from "vue";
import ProjectEdit from "@/views/projects/project-edit.vue";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { PROJECT_ROUTE_NAMES } from "@/router/project.routes/project.routes.names";
import type { Department, Project, ResourcesNullable } from "@/swagger-models/org-unit-service-client";
import type { NodepoolMinimal } from "@/swagger-models/cluster-service-client";
import { createTestingPinia } from "@pinia/testing";
import { useClusterStore } from "@/stores/cluster.store";
import { useSettingStore } from "@/stores/setting.store";
import { useAppStore } from "@/stores/app.store";
import { usePermissionStore } from "@/stores/permissions.store";
import { ESaveOrgUnitAction } from "@/models/org-unit-forms.model";
import { requestToLeave } from "@/services/infra/router.service/router.service";
// ============================================================================
// Mock Data
// ============================================================================
import {
  mockClusters,
  CLUSTER_ID,
  PROJECT_ID,
  DEPARTMENT_ID,
  mockDepartment,
  mockDepartmentWithLimitedCpu,
  mockDepartmentWithUnlimitedCpu,
  mockDepartmentWithNodeTypes,
  mockProject,
  mockCpuEnabledNodePool,
  mockCpuDisabledNodePool,
  mockDepartmentWithMultipleDefaultPools,
  mockProjectInheritingPools,
  mockProjectWithExplicitDefaultPool,
} from "./project-edit.test.mocks";

// ============================================================================
// Mock Setup
// ============================================================================

vi.mock("@/services/control-plane/org-unit.service/org-unit.service");
vi.mock("@/services/control-plane/cluster.service/cluster.service");
vi.mock("@/services/infra/router.service/router.service");
vi.mock("@/services/control-plane/rbac/access-rule.service/access-rule.service", () => ({
  accessRuleService: {
    getAccessRulesCount: vi.fn().mockResolvedValue(0),
  },
}));

const mockRouter = {
  push: vi.fn(),
  back: vi.fn(),
};

const createMockRoute = (overrides = {}) =>
  reactive({
    name: PROJECT_ROUTE_NAMES.PROJECT_NEW,
    params: { id: "" },
    query: { clusterId: "test-cluster-id" },
    meta: {
      backPageName: PROJECT_ROUTE_NAMES.PROJECT_INDEX,
    },
    ...overrides,
  });

let mockRoute = createMockRoute();

vi.mock("vue-router", () => ({
  useRoute: () => mockRoute,
  useRouter: () => mockRouter,
}));

// ============================================================================
// Test Suite
// ============================================================================

describe("ProjectEdit", () => {
  let wrapper: VueWrapper<InstanceType<typeof ProjectEdit>>;
  let notifyMock: ReturnType<typeof vi.fn>;

  const mountComponent = async (routeOverrides = {}) => {
    mockRoute = createMockRoute(routeOverrides);

    const pinia = createTestingPinia({ createSpy: vi.fn });
    vi.mocked(usePermissionStore(pinia).hasPermission).mockReturnValue(true);
    const clusterStore = useClusterStore(pinia);
    clusterStore.$patch({ clusters: mockClusters });
    clusterStore.$patch({ selectedCluster: mockClusters[0] });

    wrapper = mount(ProjectEdit, {
      global: {
        plugins: [Quasar, pinia],
        stubs: { OrgUnitQuotaTable: true, AccessRulesStep: true },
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
    vi.mocked(orgUnitService.getDefaultDepartment).mockResolvedValue(mockDepartment as Department);
    vi.mocked(orgUnitService.getDepartment).mockResolvedValue(mockDepartment as Department);
    vi.mocked(orgUnitService.getProject).mockResolvedValue(mockProject as Project);
    vi.mocked(orgUnitService.createProject).mockResolvedValue(mockProject as Project);
    vi.mocked(orgUnitService.updateProject).mockResolvedValue(mockProject as Project);
    vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([
      mockCpuEnabledNodePool,
      mockCpuDisabledNodePool,
    ] as NodepoolMinimal[]);
    vi.mocked(requestToLeave).mockResolvedValue(true);
  });

  afterEach(() => {
    if (wrapper) {
      wrapper.unmount();
    }
  });

  const navigateTo = async (name: string) => {
    const wizard = wrapper.findComponent({ name: "RunaiWizardLayout" });
    const step = wizard.props("steps").find((step: { name: string }) => step.name === name);
    wizard.vm.$emit("step-click", { step, name });
    await flushPromises();
  };

  describe("quota refresh section preservation", () => {
    it("applies a delayed terminal refresh after clean navigation to the real GPU quota step", async () => {
      await mountComponent({ name: PROJECT_ROUTE_NAMES.PROJECT_EDIT, params: { id: PROJECT_ID } });
      await navigateTo("quota-source");
      let resolveRefresh!: (project: Project) => void;
      vi.mocked(orgUnitService.getProject).mockReturnValueOnce(
        new Promise((resolve) => {
          resolveRefresh = resolve;
        }),
      );
      wrapper.findComponent({ name: "ProjectEditFormV2" }).vm.$emit("refresh");
      await navigateTo("gpu-quota");
      expect(wrapper.findComponent({ name: "GpuQuotaStep" }).exists()).toBe(true);
      const fresh = structuredClone(mockProject) as Project;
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
        vi.mocked(orgUnitService.getProject).mockResolvedValue({ ...mockProject, quotaManagement: initial } as Project);
        await mountComponent({ name: PROJECT_ROUTE_NAMES.PROJECT_EDIT, params: { id: PROJECT_ID } });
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
        let resolveImmediate!: (project: Project) => void;
        vi.mocked(orgUnitService.getProject).mockReturnValueOnce(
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
        resolveImmediate({ ...mockProject, quotaManagement: pending } as Project);
        await flushPromises();
        expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe("quota-source");
        let resolveFinal!: (project: Project) => void;
        vi.mocked(orgUnitService.getProject).mockReturnValueOnce(
          new Promise((resolve) => {
            resolveFinal = resolve;
          }),
        );
        await vi.advanceTimersByTimeAsync(3000);
        await flushPromises();
        expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe("quota-source");
        resolveFinal({ ...mockProject, quotaManagement: terminal } as Project);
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
        await mountComponent({ name: PROJECT_ROUTE_NAMES.PROJECT_EDIT, params: { id: PROJECT_ID } });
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
        let resolveRefresh!: (project: Project) => void;
        if (stage === "final") {
          vi.mocked(orgUnitService.getProject).mockResolvedValueOnce({
            ...mockProject,
            quotaManagement: pending,
          } as Project);
        }
        vi.mocked(orgUnitService.getProject).mockReturnValueOnce(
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
        resolveRefresh({ ...mockProject, quotaManagement: stage === "final" ? synced : pending } as Project);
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
          name: PROJECT_ROUTE_NAMES.PROJECT_EDIT,
          params: { id: PROJECT_ID },
          query: { stepName: "scope-name" },
        });
        await navigateTo("quota-source");
        let resolveRefresh!: (project: Project) => void;
        vi.mocked(orgUnitService.getProject).mockReturnValueOnce(
          new Promise((resolve) => {
            resolveRefresh = resolve;
          }),
        );
        wrapper.findComponent({ name: "OrgUnitQuotaSource" }).vm.$emit("refresh");
        await flushPromises();
        if (navigateAway) await navigateTo("access-rules");
        resolveRefresh(mockProject as Project);
        await flushPromises();
        expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe(
          navigateAway ? "access-rules" : "quota-source",
        );
      },
    );

    it.each(["tour", "route"])("clears refresh section on a %s reset", async (reset) => {
      await mountComponent({ name: PROJECT_ROUTE_NAMES.PROJECT_EDIT, params: { id: PROJECT_ID } });
      await navigateTo("quota-source");
      wrapper.findComponent({ name: "OrgUnitQuotaSource" }).vm.$emit("refresh");
      await flushPromises();
      expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe("quota-source");
      if (reset === "route") {
        mockRoute.params.id = "another-project";
        await flushPromises();
        expect(wrapper.findComponent({ name: "ProjectEditFormV2" }).props("initialStep")).toBeUndefined();
      }
      Object.assign(mockRoute.query, { t: "restart", stepName: "scope-name" });
      await flushPromises();
      expect(wrapper.findComponent({ name: "RunaiWizardLayout" }).props("activeStep")).toBe("scope-name");
    });
  });

  describe("quota source metadata", () => {
    it.each([false, true])(
      "normalizes only edited revision-zero pools with adjustable weights %s",
      async (adjustable) => {
        const managed = structuredClone(mockProject) as Project;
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
        vi.mocked(orgUnitService.getProject).mockResolvedValue(managed);
        vi.mocked(clusterService.getNodepoolsMinimal).mockResolvedValue([
          {
            ...mockCpuEnabledNodePool,
            id: managed.resources[0].nodePool?.id,
            schedulingCapabilities: { ...mockCpuEnabledNodePool.schedulingCapabilities, adjustableWeights: adjustable },
          },
        ] as NodepoolMinimal[]);
        await mountComponent({ name: PROJECT_ROUTE_NAMES.PROJECT_EDIT, params: { id: PROJECT_ID } });
        const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
        const edited = structuredClone(managed);
        edited.resources[0].gpu.deserved = 5;
        form.vm.$emit("on-save", { project: edited, action: ESaveOrgUnitAction.Save });
        await flushPromises();
        const request = vi.mocked(orgUnitService.updateProject).mock.calls[0][1];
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
      await mountComponent({ name: PROJECT_ROUTE_NAMES.PROJECT_EDIT, params: { id: PROJECT_ID } });
      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      let resolveRefresh!: (project: Project) => void;
      vi.mocked(orgUnitService.getProject).mockReturnValueOnce(
        new Promise<Project>((resolve) => {
          resolveRefresh = resolve;
        }),
      );
      form.vm.$emit("refresh");
      const scope = form.findComponent({ name: "ScopeNameStep" });
      scope.vm.$emit("update:description", "Unsaved description");
      await flushPromises();
      resolveRefresh({ ...mockProject, description: "New server description" } as Project);
      await flushPromises();
      expect(wrapper.findComponent({ name: "ScopeNameStep" }).props("description")).toBe("Unsaved description");
    });
    it.each(["route", "unmount"])("ignores a refresh after %s changes", async (change) => {
      await mountComponent({ name: PROJECT_ROUTE_NAMES.PROJECT_EDIT, params: { id: PROJECT_ID } });
      let resolveRefresh!: (project: Project) => void;
      let rejectRefresh!: (error: Error) => void;
      vi.mocked(orgUnitService.getProject).mockReturnValueOnce(
        new Promise((resolve, reject) => {
          resolveRefresh = resolve;
          rejectRefresh = reject;
        }),
      );
      wrapper.findComponent({ name: "ProjectEditFormV2" }).vm.$emit("refresh", true);
      if (change === "unmount") {
        wrapper.unmount();
        rejectRefresh(new Error("Late failure"));
      } else {
        mockRoute.params.id = "another-project";
        resolveRefresh({ ...mockProject, description: "Stale description" } as Project);
      }
      await flushPromises();
      expect(notifyMock).not.toHaveBeenCalled();
      if (change === "route")
        expect(wrapper.findComponent({ name: "ScopeNameStep" }).props("description")).toBe(mockProject.description);
    });
    it("retains changed peer values even when the form was already dirty before a confirmed GET", async () => {
      await mountComponent({
        name: PROJECT_ROUTE_NAMES.PROJECT_EDIT,
        params: { id: PROJECT_ID },
        query: { stepName: "gpu-quota" },
      });
      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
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
      let resolveRefresh!: (project: Project) => void;
      vi.mocked(orgUnitService.getProject).mockReturnValueOnce(
        new Promise((resolve) => {
          resolveRefresh = resolve;
        }),
      );
      form.vm.$emit("refresh", true);
      table.vm.$emit("quota-changed", { ...peer, gpuQuota: 3 });
      await flushPromises();
      resolveRefresh(mockProject as Project);
      await flushPromises();
      expect(wrapper.findComponent({ name: "OrgUnitQuotaTable" }).props("pendingChanges").get("peer").newValue).toBe(3);
    });
    it("ignores an old synced GET resolving after handoff and keeps pending polling", async () => {
      vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
      try {
        await mountComponent({ name: PROJECT_ROUTE_NAMES.PROJECT_EDIT, params: { id: PROJECT_ID } });
        const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
        let resolveOld!: (project: Project) => void;
        vi.mocked(orgUnitService.getProject).mockReturnValueOnce(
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
        vi.mocked(orgUnitService.getProject).mockResolvedValueOnce({
          ...mockProject,
          quotaManagement: pending,
        } as Project);
        vi.mocked(orgUnitService.getQuotaSource).mockResolvedValue(pending);
        await navigateTo("quota-source");
        form.findComponent({ name: "OrgUnitQuotaSource" }).vm.$emit("change-source", "kubernetes");
        await flushPromises();
        resolveOld(mockProject as Project);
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
      await mountComponent({ name: PROJECT_ROUTE_NAMES.PROJECT_EDIT, params: { id: PROJECT_ID } });
      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      form.findComponent({ name: "ScopeNameStep" }).vm.$emit("update:description", "Confirmed dirty description");
      await flushPromises();
      vi.mocked(orgUnitService.getProject).mockResolvedValueOnce({
        ...mockProject,
        description: "Authoritative description",
      } as Project);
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
      await mountComponent({ name: PROJECT_ROUTE_NAMES.PROJECT_EDIT, params: { id: PROJECT_ID } });
      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      const scope = form.findComponent({ name: "ScopeNameStep" });
      scope.vm.$emit("update:description", "Previously confirmed dirty description");
      await flushPromises();
      let resolveRefresh!: (project: Project) => void;
      vi.mocked(orgUnitService.getProject).mockReturnValueOnce(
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
      expect(orgUnitService.getProject).toHaveBeenCalledTimes(2);
      resolveRefresh({ ...mockProject, description: "Server description" } as Project);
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
      const managed = structuredClone(mockProject) as Project;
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
      vi.mocked(orgUnitService.getProject).mockResolvedValue(managed);
      await mountComponent({ name: PROJECT_ROUTE_NAMES.PROJECT_EDIT, params: { id: PROJECT_ID } });
      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      form.vm.$emit("on-save", {
        project: { ...form.props("project"), description: "Changed description" },
        action: ESaveOrgUnitAction.Save,
      });
      await flushPromises();
      expect(orgUnitService.updateProject).toHaveBeenCalledWith(
        PROJECT_ID,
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
    it("loads default department for new project", async () => {
      await mountComponent();

      expect(orgUnitService.getDefaultDepartment).toHaveBeenCalledWith(CLUSTER_ID);
    });

    it("passes department to ProjectEditFormV2", async () => {
      await mountComponent();

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      expect(form.exists()).toBe(true);
      expect(form.props("department")).toEqual(mockDepartment);
    });

    it("sets isNewProject to true for new project route", async () => {
      await mountComponent();

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      expect(form.props("isNewProject")).toBe(true);
    });

    it("loads existing project for edit route", async () => {
      await mountComponent({
        name: PROJECT_ROUTE_NAMES.PROJECT_EDIT,
        params: { id: PROJECT_ID },
      });

      expect(orgUnitService.getProject).toHaveBeenCalledWith(PROJECT_ID);
    });

    it("sets isNewProject to false for edit route", async () => {
      await mountComponent({
        name: PROJECT_ROUTE_NAMES.PROJECT_EDIT,
        params: { id: PROJECT_ID },
      });

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      expect(form.props("isNewProject")).toBe(false);
    });

    it("loads department for existing project with parentId", async () => {
      await mountComponent({
        name: PROJECT_ROUTE_NAMES.PROJECT_EDIT,
        params: { id: PROJECT_ID },
      });

      expect(orgUnitService.getDepartment).toHaveBeenCalledWith(DEPARTMENT_ID);
    });
  });

  // ==========================================================================
  // Node Pools Loading Tests
  // ==========================================================================

  describe("Node Pools Loading", () => {
    it("loads node pools metadata on mount", async () => {
      await mountComponent();

      expect(clusterService.getNodepoolsMinimal).toHaveBeenCalled();
    });

    it("passes all node pools metadata to form", async () => {
      await mountComponent();

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      const nodePoolsMinimal = form.props("nodePoolsMinimal") as NodepoolMinimal[];

      // Should include all node pools (filtering happens in child component)
      expect(nodePoolsMinimal).toHaveLength(2);
      expect(nodePoolsMinimal[0].name).toBe("default");
      expect(nodePoolsMinimal[1].name).toBe("gpu-only");
    });

    it("handles node pools loading error gracefully", async () => {
      vi.mocked(clusterService.getNodepoolsMinimal).mockRejectedValue(new Error("Network error"));
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

      await mountComponent();

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      const nodePoolsMinimal = form.props("nodePoolsMinimal") as NodepoolMinimal[];

      expect(nodePoolsMinimal).toEqual([]);
      errorSpy.mockRestore();
    });

    it("loads node pools for existing project using project clusterId", async () => {
      await mountComponent({
        name: PROJECT_ROUTE_NAMES.PROJECT_EDIT,
        params: { id: PROJECT_ID },
      });

      expect(clusterService.getNodepoolsMinimal).toHaveBeenCalled();
    });
  });

  // ==========================================================================
  // Scope Update Tests
  // ==========================================================================

  describe("Scope Update", () => {
    it("reloads project and node pools when scope changes", async () => {
      await mountComponent();

      vi.clearAllMocks();

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      const newClusterId = "new-cluster-id";

      form.vm.$emit("update-scope", { clusterId: newClusterId, departmentId: "new-dept" });
      await flushPromises();

      expect(orgUnitService.getDepartment).toHaveBeenCalledWith("new-dept");
      expect(clusterService.getNodepoolsMinimal).toHaveBeenCalled();
    });

    it("loads default department when no departmentId provided", async () => {
      await mountComponent();

      vi.clearAllMocks();

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      const newClusterId = "new-cluster-id";

      form.vm.$emit("update-scope", { clusterId: newClusterId });
      await flushPromises();

      expect(orgUnitService.getDefaultDepartment).toHaveBeenCalledWith(newClusterId);
    });
  });

  // ==========================================================================
  // Cancel Tests
  // ==========================================================================

  describe("Cancel", () => {
    it("requests leave confirmation on cancel", async () => {
      await mountComponent();

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      form.vm.$emit("on-cancel");
      await flushPromises();

      expect(requestToLeave).toHaveBeenCalled();
    });

    it("navigates back when leave is allowed", async () => {
      vi.mocked(requestToLeave).mockResolvedValue(true);

      await mountComponent();

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      form.vm.$emit("on-cancel");
      await flushPromises();

      expect(mockRouter.back).toHaveBeenCalled();
    });

    it("does not navigate when leave is denied", async () => {
      vi.mocked(requestToLeave).mockResolvedValue(false);

      await mountComponent();

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      form.vm.$emit("on-cancel");
      await flushPromises();

      expect(mockRouter.back).not.toHaveBeenCalled();
    });
  });

  // ==========================================================================
  // Save Tests - Create
  // ==========================================================================

  describe("Save - Create Project", () => {
    it("creates project and shows success notification", async () => {
      await mountComponent();

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      const onCompleteMock = vi.fn();

      form.vm.$emit("on-save", {
        project: { name: "New Project", clusterId: CLUSTER_ID, parentId: DEPARTMENT_ID },
        action: ESaveOrgUnitAction.Close,
        onComplete: onCompleteMock,
      });
      await flushPromises();

      expect(orgUnitService.createProject).toHaveBeenCalled();
      expect(notifyMock).toHaveBeenCalled();
      expect(onCompleteMock).toHaveBeenCalled();
    });

    it("navigates to project index after create with Close action", async () => {
      await mountComponent();

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });

      form.vm.$emit("on-save", {
        project: { name: "New Project", clusterId: CLUSTER_ID, parentId: DEPARTMENT_ID },
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();

      expect(mockRouter.push).toHaveBeenCalledWith({
        name: PROJECT_ROUTE_NAMES.PROJECT_INDEX,
        query: { createdEntityId: PROJECT_ID },
      });
    });

    it("does not navigate after create with Continue action", async () => {
      await mountComponent();

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });

      form.vm.$emit("on-save", {
        project: { name: "New Project", clusterId: CLUSTER_ID, parentId: DEPARTMENT_ID },
        action: ESaveOrgUnitAction.Continue,
        onComplete: vi.fn(),
      });
      await flushPromises();

      expect(mockRouter.push).not.toHaveBeenCalled();
    });

    it("shows error notification on create failure", async () => {
      vi.mocked(orgUnitService.createProject).mockRejectedValue(new Error("Create failed"));
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

      await mountComponent();

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });

      form.vm.$emit("on-save", {
        project: { name: "New Project", clusterId: CLUSTER_ID, parentId: DEPARTMENT_ID },
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();

      expect(notifyMock).toHaveBeenCalled();
      expect(mockRouter.push).not.toHaveBeenCalled();
      errorSpy.mockRestore();
    });

    it("does NOT call onComplete callback when create fails", async () => {
      vi.mocked(orgUnitService.createProject).mockRejectedValue(new Error("Create failed"));
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

      await mountComponent();

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      const onCompleteMock = vi.fn();

      form.vm.$emit("on-save", {
        project: { name: "New Project", clusterId: CLUSTER_ID, parentId: DEPARTMENT_ID },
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

  describe("Save - Update Project", () => {
    it("updates project and shows success notification", async () => {
      await mountComponent({
        name: PROJECT_ROUTE_NAMES.PROJECT_EDIT,
        params: { id: PROJECT_ID },
      });

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      const onCompleteMock = vi.fn();

      form.vm.$emit("on-save", {
        project: { ...mockProject, name: "Updated Project" },
        action: ESaveOrgUnitAction.Close,
        onComplete: onCompleteMock,
      });
      await flushPromises();

      expect(orgUnitService.updateProject).toHaveBeenCalled();
      expect(notifyMock).toHaveBeenCalled();
      expect(onCompleteMock).toHaveBeenCalled();
    });

    it("navigates after update with Close action", async () => {
      await mountComponent({
        name: PROJECT_ROUTE_NAMES.PROJECT_EDIT,
        params: { id: PROJECT_ID },
      });

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });

      form.vm.$emit("on-save", {
        project: { ...mockProject, name: "Updated Project" },
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();

      expect(mockRouter.push).toHaveBeenCalled();
    });

    it("shows error notification on update failure", async () => {
      vi.mocked(orgUnitService.updateProject).mockRejectedValue(new Error("Update failed"));
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

      await mountComponent({
        name: PROJECT_ROUTE_NAMES.PROJECT_EDIT,
        params: { id: PROJECT_ID },
      });

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });

      form.vm.$emit("on-save", {
        project: { ...mockProject, name: "Updated Project" },
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();

      expect(notifyMock).toHaveBeenCalled();
      expect(mockRouter.push).not.toHaveBeenCalled();
      errorSpy.mockRestore();
    });

    it("does NOT call onComplete callback when update fails", async () => {
      vi.mocked(orgUnitService.updateProject).mockRejectedValue(new Error("Update failed"));
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

      await mountComponent({
        name: PROJECT_ROUTE_NAMES.PROJECT_EDIT,
        params: { id: PROJECT_ID },
      });

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      const onCompleteMock = vi.fn();

      form.vm.$emit("on-save", {
        project: { ...mockProject, name: "Updated Project" },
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
    it("passes isProjectSubmitting to form during save", async () => {
      // Make createProject hang to test loading state
      let resolveCreate: (value: Project) => void = () => {};
      vi.mocked(orgUnitService.createProject).mockImplementation(
        () =>
          new Promise((resolve) => {
            resolveCreate = resolve;
          }),
      );

      await mountComponent();

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      expect(form.props("isProjectSubmitting")).toBe(false);

      form.vm.$emit("on-save", {
        project: { name: "New Project", clusterId: CLUSTER_ID, parentId: DEPARTMENT_ID },
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();

      expect(form.props("isProjectSubmitting")).toBe(true);

      // Resolve the promise
      resolveCreate(mockProject as Project);
      await flushPromises();

      expect(form.props("isProjectSubmitting")).toBe(false);
    });
  });

  // ==========================================================================
  // Error Handling Tests
  // ==========================================================================

  describe("Error Handling", () => {
    it("handles department loading error", async () => {
      vi.mocked(orgUnitService.getDefaultDepartment).mockRejectedValue(new Error("Load failed"));
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

      await mountComponent();

      expect(notifyMock).toHaveBeenCalled();
      errorSpy.mockRestore();
    });

    it("handles project loading error for edit mode", async () => {
      vi.mocked(orgUnitService.getProject).mockRejectedValue(new Error("Project not found"));
      const logSpy = vi.spyOn(console, "log").mockImplementation(() => {});

      // This should set fallback to true in app store
      await mountComponent({
        name: PROJECT_ROUTE_NAMES.PROJECT_EDIT,
        params: { id: PROJECT_ID },
      });

      // Component should still exist even with error
      expect(wrapper.exists()).toBe(true);
      logSpy.mockRestore();
    });
  });

  // ==========================================================================
  // Props Passing Tests
  // ==========================================================================

  describe("Props Passing", () => {
    it("passes all required props to ProjectEditFormV2", async () => {
      await mountComponent();

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });

      expect(form.props()).toMatchObject({
        isNewProject: true,
        isProjectSubmitting: false,
      });
      expect(form.props("project")).toBeDefined();
      expect(form.props("department")).toBeDefined();
      expect(form.props("nodePoolsMinimal")).toBeDefined();
    });
  });

  // ==========================================================================
  // CPU Defaults Adjustment at Save Time
  // ==========================================================================

  describe("CPU Defaults Adjustment by Department (prepareProjectForSave)", () => {
    const mountWithCpuEnabled = async (departmentMock: Record<string, unknown>, routeOverrides = {}) => {
      mockRoute = createMockRoute(routeOverrides);

      const pinia = createTestingPinia({ createSpy: vi.fn });
      const clusterStore = useClusterStore(pinia);
      clusterStore.$patch({ clusters: mockClusters });
      clusterStore.$patch({ selectedCluster: mockClusters[0] });

      const settingStore = useSettingStore(pinia);
      settingStore.cpuResourcesQuota = { value: true };

      vi.mocked(orgUnitService.getDefaultDepartment).mockResolvedValue(departmentMock as unknown as Department);
      vi.mocked(orgUnitService.getDepartment).mockResolvedValue(departmentMock as unknown as Department);

      wrapper = mount(ProjectEdit, {
        global: {
          plugins: [Quasar, pinia],
          mocks: {
            $route: mockRoute,
            $router: mockRouter,
          },
        },
      });

      notifyMock = vi.fn();
      if (wrapper.vm.$q) {
        wrapper.vm.$q.notify = notifyMock;
      }

      await flushPromises();
    };

    const getResourceFromCreateCall = (nodePoolName: string) => {
      const createCall = vi.mocked(orgUnitService.createProject).mock.calls[0][0];
      return createCall.resources.find((r: ResourcesNullable) => r.nodePool?.name === nodePoolName);
    };

    const triggerSave = async () => {
      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      form.vm.$emit("on-save", {
        project: form.props("project"),
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();
    };

    it("sends cpu.deserved as 0 when department has limited CPU quota", async () => {
      await mountWithCpuEnabled(mockDepartmentWithLimitedCpu);
      await triggerSave();

      const resource = getResourceFromCreateCall("default");
      expect(resource?.cpu?.deserved).toBe(0);
    });

    it("sends memory.deserved as 0 when department has limited memory quota", async () => {
      await mountWithCpuEnabled(mockDepartmentWithLimitedCpu);
      await triggerSave();

      const resource = getResourceFromCreateCall("default");
      expect(resource?.memory?.deserved).toBe(0);
    });

    it("sends cpu.deserved as null when department has unlimited CPU quota", async () => {
      await mountWithCpuEnabled(mockDepartmentWithUnlimitedCpu);
      await triggerSave();

      const resource = getResourceFromCreateCall("default");
      expect(resource?.cpu?.deserved).toBeNull();
    });

    it("sends memory.deserved as null when department has unlimited memory quota", async () => {
      await mountWithCpuEnabled(mockDepartmentWithUnlimitedCpu);
      await triggerSave();

      const resource = getResourceFromCreateCall("default");
      expect(resource?.memory?.deserved).toBeNull();
    });

    it("does not adjust CPU defaults when CPU quota setting is disabled", async () => {
      vi.mocked(orgUnitService.getDefaultDepartment).mockResolvedValue(
        mockDepartmentWithLimitedCpu as unknown as Department,
      );
      await mountComponent();
      await triggerSave();

      const resource = getResourceFromCreateCall("default");
      // CPU should not be present when CPU quota is disabled
      expect(resource?.cpu).toBeNull();
    });
  });

  // ==========================================================================
  // Page Title Tests
  // ==========================================================================

  describe("Page Title", () => {
    it("sets pageTitleOverride with entity name for edit route", async () => {
      await mountComponent({
        name: PROJECT_ROUTE_NAMES.PROJECT_EDIT,
        params: { id: PROJECT_ID },
      });

      const appStore = useAppStore(wrapper.vm.$pinia);
      expect(appStore.setPageTitleOverride).toHaveBeenCalledWith(`Edit project: ${mockProject.name}`);
    });

    it("does not set pageTitleOverride for new project route", async () => {
      await mountComponent();

      const appStore = useAppStore(wrapper.vm.$pinia);
      expect(appStore.setPageTitleOverride).not.toHaveBeenCalledWith(expect.stringContaining("Edit project:"));
    });

    it("clears pageTitleOverride on unmount", async () => {
      await mountComponent({
        name: PROJECT_ROUTE_NAMES.PROJECT_EDIT,
        params: { id: PROJECT_ID },
      });

      const appStore = useAppStore(wrapper.vm.$pinia);
      wrapper.unmount();

      expect(appStore.setPageTitleOverride).toHaveBeenLastCalledWith(null);
    });
  });

  // ==========================================================================
  // Default Node Pools — dirty-tracking at Save Time (RUN-41143)
  // ==========================================================================

  describe("Default Node Pools (prepareProjectForSave)", () => {
    const editRoute = {
      name: PROJECT_ROUTE_NAMES.PROJECT_EDIT,
      params: { id: PROJECT_ID },
    };

    const getUpdatePayload = () => vi.mocked(orgUnitService.updateProject).mock.calls[0][1];

    const triggerSaveWithPools = async (pools: string[] | null) => {
      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      const baseProject = form.props("project") as Project;
      form.vm.$emit("on-save", {
        project: { ...baseProject, defaultNodePools: pools },
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();
    };

    const triggerSaveUnchanged = async () => {
      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      form.vm.$emit("on-save", {
        project: form.props("project"),
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();
    };

    describe("existing project that inherits from department (API defaultNodePools: null)", () => {
      beforeEach(async () => {
        vi.mocked(orgUnitService.getProject).mockResolvedValue(mockProjectInheritingPools as unknown as Project);
        vi.mocked(orgUnitService.getDepartment).mockResolvedValue(
          mockDepartmentWithMultipleDefaultPools as unknown as Department,
        );
        vi.mocked(orgUnitService.updateProject).mockResolvedValue(mockProjectInheritingPools as unknown as Project);
        await mountComponent(editRoute);
      });

      it("sends null when user saves without changing the pre-filled list (inherit unchanged)", async () => {
        await triggerSaveUnchanged();
        expect(getUpdatePayload().defaultNodePools).toBeNull();
      });

      it("sends the explicit list when user reduces to only 'default' (the customer bug scenario)", async () => {
        await triggerSaveWithPools(["default"]);
        expect(getUpdatePayload().defaultNodePools).toEqual(["default"]);
      });

      it("sends the explicit list when user removes some pools from the department list", async () => {
        await triggerSaveWithPools(["default", "dist"]);
        expect(getUpdatePayload().defaultNodePools).toEqual(["default", "dist"]);
      });

      it("sends null when user sets pools identical to the department list (no real change)", async () => {
        await triggerSaveWithPools(["default", "dist", "driver-test"]);
        expect(getUpdatePayload().defaultNodePools).toBeNull();
      });
    });

    describe("existing project with an explicit single-pool override already set", () => {
      beforeEach(async () => {
        vi.mocked(orgUnitService.getProject).mockResolvedValue(mockProjectWithExplicitDefaultPool as unknown as Project);
        vi.mocked(orgUnitService.getDepartment).mockResolvedValue(
          mockDepartmentWithMultipleDefaultPools as unknown as Department,
        );
        vi.mocked(orgUnitService.updateProject).mockResolvedValue(
          mockProjectWithExplicitDefaultPool as unknown as Project,
        );
        await mountComponent(editRoute);
      });

      it("preserves the existing ['default'] override when user saves without changing", async () => {
        await triggerSaveUnchanged();
        expect(getUpdatePayload().defaultNodePools).toEqual(["default"]);
      });

      it("sends the new value when user changes the explicit override", async () => {
        await triggerSaveWithPools(["default", "dist"]);
        expect(getUpdatePayload().defaultNodePools).toEqual(["default", "dist"]);
      });
    });

    describe("new project default node pools", () => {
      it("sends null when user creates a project without changing the pre-filled pools", async () => {
        vi.mocked(orgUnitService.getDepartment).mockResolvedValue(
          mockDepartmentWithMultipleDefaultPools as unknown as Department,
        );
        vi.mocked(orgUnitService.getDefaultDepartment).mockResolvedValue(
          mockDepartmentWithMultipleDefaultPools as unknown as Department,
        );
        await mountComponent();

        const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
        form.vm.$emit("on-save", {
          project: form.props("project"),
          action: ESaveOrgUnitAction.Close,
          onComplete: vi.fn(),
        });
        await flushPromises();

        const createPayload = vi.mocked(orgUnitService.createProject).mock.calls[0][0];
        expect(createPayload.defaultNodePools).toBeNull();
      });
    });
  });

  // ==========================================================================
  // Node Types Inheritance at Save Time
  // ==========================================================================

  describe("Node Types Inheritance (prepareProjectForSave)", () => {
    const triggerSave = async () => {
      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      form.vm.$emit("on-save", {
        project: form.props("project"),
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();
    };

    it("includes parent department nodeTypes in creation payload for new project", async () => {
      vi.mocked(orgUnitService.getDefaultDepartment).mockResolvedValue(
        mockDepartmentWithNodeTypes as unknown as Department,
      );
      await mountComponent();
      await triggerSave();

      const createCall = vi.mocked(orgUnitService.createProject).mock.calls[0][0];
      expect(createCall.nodeTypes).toEqual(mockDepartmentWithNodeTypes.nodeTypes);
    });

    it("does not include nodeTypes when department has no nodeTypes", async () => {
      await mountComponent();
      await triggerSave();

      const createCall = vi.mocked(orgUnitService.createProject).mock.calls[0][0];
      expect(createCall.nodeTypes).toBeUndefined();
    });

    it("does not override nodeTypes for existing project update", async () => {
      vi.mocked(orgUnitService.getDepartment).mockResolvedValue(mockDepartmentWithNodeTypes as unknown as Department);

      await mountComponent({
        name: PROJECT_ROUTE_NAMES.PROJECT_EDIT,
        params: { id: PROJECT_ID },
      });

      const form = wrapper.findComponent({ name: "ProjectEditFormV2" });
      form.vm.$emit("on-save", {
        project: { ...mockProject, name: "Updated" },
        action: ESaveOrgUnitAction.Close,
        onComplete: vi.fn(),
      });
      await flushPromises();

      expect(orgUnitService.updateProject).toHaveBeenCalled();
      expect(orgUnitService.createProject).not.toHaveBeenCalled();
    });
  });
});
