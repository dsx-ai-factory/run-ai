/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { reactive } from "vue";
import { describe, vi, it, expect, afterEach, beforeEach } from "vitest";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { Quasar } from "quasar";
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
import { useAuthStore } from "@/stores/auth.store";
import { usePermissionStore } from "@/stores/permissions.store";
import { permissionService } from "@/services/authorization/permission.service/permission.service";
import { Action } from "@/swagger-models/authorization-client";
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

const orgUnitFormsV3Gate = vi.hoisted(() => ({ enabled: false }));
vi.mock("@/constants/org-unit.constants", () => ({
  get ENABLE_ORG_UNIT_FORMS_V3() {
    return orgUnitFormsV3Gate.enabled;
  },
}));
vi.mock("@/components/org-unit/v2/project/project-edit-form-v3", () => ({
  ProjectEditFormV3: {
    name: "ProjectEditFormV3",
    props: [
      "project",
      "department",
      "isNewProject",
      "isProjectSubmitting",
      "isScopeLoading",
      "readOnly",
      "nodePoolsMinimal",
    ],
    emits: ["on-cancel", "on-save", "update-scope"],
    template: "<div />",
  },
}));
vi.mock("@/services/control-plane/org-unit.service/org-unit.service");
vi.mock("@/services/control-plane/cluster.service/cluster.service");
vi.mock("@/services/infra/router.service/router.service");
vi.mock("@/services/authorization/permission.service/permission.service", () => ({
  permissionService: { getPermittedScopesForAction: vi.fn() },
}));
vi.mock("@/services/control-plane/rbac/access-rule.service/access-rule.service", () => ({
  accessRuleService: {
    getAccessRulesCount: vi.fn().mockResolvedValue(0),
  },
}));

const mockRouter = {
  push: vi.fn(),
  back: vi.fn(),
  replace: vi.fn(),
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
  let hasProjectUpdatePermission = true;

  const mountComponent = async (routeOverrides = {}) => {
    mockRoute = createMockRoute(routeOverrides);

    const pinia = createTestingPinia({ createSpy: vi.fn });
    const clusterStore = useClusterStore(pinia);
    clusterStore.$patch({ clusters: mockClusters });
    clusterStore.$patch({ selectedCluster: mockClusters[0] });
    vi.mocked(usePermissionStore(pinia).hasPermission).mockReturnValue(hasProjectUpdatePermission);

    wrapper = mount(ProjectEdit, {
      global: {
        plugins: [Quasar, pinia],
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
    orgUnitFormsV3Gate.enabled = false;
    hasProjectUpdatePermission = true;
    vi.clearAllMocks();
    vi.mocked(permissionService.getPermittedScopesForAction).mockResolvedValue({
      [Action.Update]: { system: true },
    } as never);

    // Default mock implementations
    vi.mocked(orgUnitService.getDefaultDepartment).mockResolvedValue(mockDepartment as Department);
    vi.mocked(orgUnitService.getDepartment).mockResolvedValue(mockDepartment as Department);
    vi.mocked(orgUnitService.getProject).mockResolvedValue(mockProject as Project);
    vi.mocked(orgUnitService.createProject).mockResolvedValue(mockProject as Project);
    vi.mocked(orgUnitService.updateProject).mockResolvedValue(mockProject as Project);
    vi.mocked(clusterService.getAllNodepoolsMinimal).mockResolvedValue([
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

      expect(clusterService.getAllNodepoolsMinimal).toHaveBeenCalled();
    });

    it("loads every node pool of the cluster, not only the first page", async () => {
      await mountComponent();

      expect(clusterService.getAllNodepoolsMinimal).toHaveBeenCalledWith([`clusterId==${CLUSTER_ID}`]);
      expect(clusterService.getNodepoolsMinimal).not.toHaveBeenCalled();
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
      vi.mocked(clusterService.getAllNodepoolsMinimal).mockRejectedValue(new Error("Network error"));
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

      expect(clusterService.getAllNodepoolsMinimal).toHaveBeenCalled();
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
      expect(clusterService.getAllNodepoolsMinimal).toHaveBeenCalled();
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
  // V3 form
  // ==========================================================================

  describe("V3 form", () => {
    const v3Form = () => wrapper.findComponent({ name: "ProjectEditFormV3" });
    const newProject = { name: "New Project", clusterId: CLUSTER_ID, parentId: DEPARTMENT_ID };

    beforeEach(() => {
      orgUnitFormsV3Gate.enabled = true;
    });

    it("opens the new form in place of today's form", async () => {
      await mountComponent();

      expect(v3Form().exists()).toBe(true);
      expect(wrapper.findComponent({ name: "ProjectEditFormV2" }).exists()).toBe(false);
      expect(v3Form().props()).toMatchObject({ isNewProject: true, department: mockDepartment });
    });

    it("gives a new project CPU and memory only in node pools with CPU quota on", async () => {
      vi.mocked(clusterService.getAllNodepoolsMinimal).mockResolvedValue([
        mockCpuEnabledNodePool,
        mockCpuDisabledNodePool,
      ] as NodepoolMinimal[]);
      vi.mocked(orgUnitService.getDefaultDepartment).mockResolvedValue({
        ...mockDepartment,
        resources: [mockCpuEnabledNodePool, mockCpuDisabledNodePool].map(({ id, name }) => ({
          nodePool: { id, name },
          gpu: { deserved: 0 },
        })),
      } as Department);

      await mountComponent();

      const resources = v3Form().props("project").resources as ResourcesNullable[];
      const byPool = (id: string) => resources.find((resource) => resource.nodePool?.id === id);
      expect(byPool(mockCpuEnabledNodePool.id)?.cpu).toBeTruthy();
      expect(byPool(mockCpuDisabledNodePool.id)).toMatchObject({ cpu: null, memory: null });
    });

    describe("review mode", () => {
      const editRoute = { name: PROJECT_ROUTE_NAMES.PROJECT_EDIT, params: { id: PROJECT_ID } };
      const scopes = (update: object) =>
        vi.mocked(permissionService.getPermittedScopesForAction).mockResolvedValue({ [Action.Update]: update } as never);

      it.each([
        { name: "the project itself", update: { projects: [PROJECT_ID] } },
        { name: "the project's department", update: { departments: [DEPARTMENT_ID] } },
        { name: "the project's cluster", update: { clusters: [CLUSTER_ID] } },
      ])("opens for editing when the user can update $name", async ({ update }) => {
        scopes(update);
        await mountComponent(editRoute);

        expect(v3Form().props("readOnly")).toBe(false);
        expect(useAppStore(wrapper.vm.$pinia).setPageTitleOverride).toHaveBeenCalledWith("Edit project: Test Project");
      });

      it("opens for review when the user can update only other projects", async () => {
        scopes({ projects: ["another-project"] });
        await mountComponent(editRoute);

        expect(v3Form().props("readOnly")).toBe(true);
        expect(useAppStore(wrapper.vm.$pinia).setPageTitleOverride).toHaveBeenCalledWith("Review project: Test Project");
      });

      it("opens for review without asking for scopes when the user can't update any project", async () => {
        hasProjectUpdatePermission = false;
        await mountComponent(editRoute);

        expect(v3Form().props("readOnly")).toBe(true);
        expect(permissionService.getPermittedScopesForAction).not.toHaveBeenCalled();
      });

      it("opens for review when the scopes can't be read", async () => {
        vi.mocked(permissionService.getPermittedScopesForAction).mockRejectedValue(new Error("Unavailable"));
        await mountComponent(editRoute);

        expect(v3Form().props("readOnly")).toBe(true);
        expect(useAppStore(wrapper.vm.$pinia).setPageTitleOverride).toHaveBeenCalledWith("Review project: Test Project");
      });

      it("keeps a new project editable", async () => {
        hasProjectUpdatePermission = false;
        await mountComponent();

        expect(v3Form().props("readOnly")).toBe(false);
      });
    });

    describe("when the node pools fail to load", () => {
      let logSpy: ReturnType<typeof vi.spyOn>;
      let errorSpy: ReturnType<typeof vi.spyOn>;
      const appStore = () => useAppStore(wrapper.vm.$pinia);

      beforeEach(() => {
        vi.mocked(clusterService.getAllNodepoolsMinimal).mockRejectedValue(new Error("Network error"));
        logSpy = vi.spyOn(console, "log").mockImplementation(() => {});
        errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
      });

      afterEach(() => {
        logSpy.mockRestore();
        errorSpy.mockRestore();
      });

      it("shows the failure page instead of a new project form without node pools", async () => {
        await mountComponent();

        expect(appStore().setFallback).toHaveBeenCalledWith(true);
        expect(notifyMock).toHaveBeenCalled();
        expect(v3Form().exists()).toBe(false);
      });

      it("shows the failure page for an existing project", async () => {
        await mountComponent({ name: PROJECT_ROUTE_NAMES.PROJECT_EDIT, params: { id: PROJECT_ID } });

        expect(appStore().setFallback).toHaveBeenCalledWith(true);
      });

      it("shows the failure page when switching the department fails to load its node pools", async () => {
        vi.mocked(clusterService.getAllNodepoolsMinimal).mockResolvedValueOnce([
          mockCpuEnabledNodePool,
        ] as NodepoolMinimal[]);
        await mountComponent();
        vi.mocked(orgUnitService.getDepartment).mockClear();

        v3Form().vm.$emit("update-scope", { clusterId: CLUSTER_ID, departmentId: "new-dept" });
        await flushPromises();

        expect(appStore().setFallback).toHaveBeenCalledWith(true);
        expect(orgUnitService.getDepartment).not.toHaveBeenCalled();
      });
    });

    describe("switching the department", () => {
      const departmentLoads = new Map<string, (department: Department) => void>();
      const departmentOf = (id: string) => ({ ...mockDepartment, id }) as Department;
      const switchDepartment = async (departmentId: string) => {
        v3Form().vm.$emit("update-scope", { clusterId: CLUSTER_ID, departmentId });
        await flushPromises();
      };

      beforeEach(() => {
        departmentLoads.clear();
        vi.mocked(orgUnitService.getDepartment).mockImplementation(
          (id) => new Promise((resolve) => departmentLoads.set(id, resolve)),
        );
      });

      it("tells the form the scope is loading until the new department's project is ready", async () => {
        await mountComponent();
        expect(v3Form().props("isScopeLoading")).toBe(false);

        await switchDepartment("dept-b");
        expect(v3Form().props("isScopeLoading")).toBe(true);

        departmentLoads.get("dept-b")?.(departmentOf("dept-b"));
        await flushPromises();

        expect(v3Form().props("isScopeLoading")).toBe(false);
        expect(v3Form().props("project").parentId).toBe("dept-b");
      });

      it("keeps the last chosen department when an earlier switch loads later", async () => {
        await mountComponent();

        await switchDepartment("dept-b");
        await switchDepartment("dept-c");
        departmentLoads.get("dept-c")?.(departmentOf("dept-c"));
        await flushPromises();
        departmentLoads.get("dept-b")?.(departmentOf("dept-b"));
        await flushPromises();

        expect(v3Form().props("project").parentId).toBe("dept-c");
        expect(v3Form().props("department").id).toBe("dept-c");
        expect(v3Form().props("isScopeLoading")).toBe(false);
      });

      it("keeps the scope loading while only an earlier switch has loaded", async () => {
        await mountComponent();

        await switchDepartment("dept-b");
        await switchDepartment("dept-c");
        departmentLoads.get("dept-b")?.(departmentOf("dept-b"));
        await flushPromises();

        expect(v3Form().props("isScopeLoading")).toBe(true);
        expect(v3Form().props("project").parentId).toBe(DEPARTMENT_ID);
      });

      it("keeps the project under the previous department when the chosen one fails to load", async () => {
        await mountComponent();
        const projectBefore = v3Form().props("project");
        vi.mocked(orgUnitService.getDepartment).mockRejectedValue(new Error("Unavailable"));
        const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

        await switchDepartment("dept-b");
        errorSpy.mockRestore();

        expect(v3Form().props("project")).toBe(projectBefore);
        expect(v3Form().props("project").parentId).toBe(DEPARTMENT_ID);
        expect(v3Form().props("department").id).toBe(DEPARTMENT_ID);
        expect(v3Form().props("isScopeLoading")).toBe(false);
      });

      it("keeps the previous department's node pools when another cluster's department fails to load", async () => {
        await mountComponent();
        const poolsBefore = v3Form().props("nodePoolsMinimal");
        vi.mocked(clusterService.getAllNodepoolsMinimal).mockResolvedValue([
          { ...mockCpuEnabledNodePool, id: "other-pool", name: "other-pool" },
        ] as NodepoolMinimal[]);
        vi.mocked(orgUnitService.getDepartment).mockRejectedValue(new Error("Unavailable"));
        const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

        v3Form().vm.$emit("update-scope", { clusterId: "other-cluster", departmentId: "dept-b" });
        await flushPromises();
        errorSpy.mockRestore();

        expect(v3Form().props("nodePoolsMinimal")).toEqual(poolsBefore);
        expect(v3Form().props("project").parentId).toBe(DEPARTMENT_ID);
      });

      it("takes the new cluster's node pools together with its department", async () => {
        await mountComponent();
        const otherPools = [{ ...mockCpuEnabledNodePool, id: "other-pool", name: "other-pool" }] as NodepoolMinimal[];
        vi.mocked(clusterService.getAllNodepoolsMinimal).mockResolvedValue(otherPools);

        v3Form().vm.$emit("update-scope", { clusterId: "other-cluster", departmentId: "dept-b" });
        await flushPromises();
        expect(v3Form().props("nodePoolsMinimal")).not.toEqual(otherPools);

        departmentLoads.get("dept-b")?.(departmentOf("dept-b"));
        await flushPromises();

        expect(v3Form().props("nodePoolsMinimal")).toEqual(otherPools);
        expect(v3Form().props("project").parentId).toBe("dept-b");
      });

      it("doesn't replace a created project with a switch that loads after the create", async () => {
        await mountComponent();

        await switchDepartment("dept-b");
        vi.mocked(orgUnitService.getDepartment).mockResolvedValue(mockDepartment as Department);
        v3Form().vm.$emit("on-save", { project: newProject, action: ESaveOrgUnitAction.Continue });
        await flushPromises();
        departmentLoads.get("dept-b")?.(departmentOf("dept-b"));
        await flushPromises();

        expect(v3Form().props("project")).toMatchObject({ id: PROJECT_ID, parentId: DEPARTMENT_ID });
        expect(v3Form().props("department").id).toBe(DEPARTMENT_ID);
      });
    });

    it("moves to the edit route after creating with Continue", async () => {
      await mountComponent();

      v3Form().vm.$emit("on-save", { project: newProject, action: ESaveOrgUnitAction.Continue });
      await flushPromises();

      expect(mockRouter.replace).toHaveBeenCalledWith(
        expect.objectContaining({ name: PROJECT_ROUTE_NAMES.PROJECT_EDIT, params: { id: PROJECT_ID } }),
      );
      expect(mockRouter.push).not.toHaveBeenCalled();
    });

    it("stops the page loading after moving from the new route to the edit route", async () => {
      await mountComponent();
      const appStore = useAppStore(wrapper.vm.$pinia);
      vi.mocked(appStore.setPageLoading).mockClear();

      mockRoute.name = PROJECT_ROUTE_NAMES.PROJECT_EDIT;
      await flushPromises();

      expect(appStore.setPageLoading).toHaveBeenLastCalledWith(false);
    });

    it("goes back to the projects page after creating with Close", async () => {
      await mountComponent();

      v3Form().vm.$emit("on-save", { project: newProject, action: ESaveOrgUnitAction.Close });
      await flushPromises();

      expect(mockRouter.replace).not.toHaveBeenCalled();
      expect(mockRouter.push).toHaveBeenCalledWith({
        name: PROJECT_ROUTE_NAMES.PROJECT_INDEX,
        query: { createdEntityId: PROJECT_ID },
      });
    });

    it("runs the follow-up before completing, and stays open when it fails", async () => {
      await mountComponent();
      const onSaved = vi.fn().mockRejectedValue(new Error("administrators failed"));
      const onComplete = vi.fn();
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});

      v3Form().vm.$emit("on-save", { project: newProject, action: ESaveOrgUnitAction.Close, onSaved, onComplete });
      await flushPromises();

      expect(onSaved).toHaveBeenCalledWith(expect.objectContaining({ id: PROJECT_ID }));
      expect(onComplete).toHaveBeenCalled();
      expect(mockRouter.push).not.toHaveBeenCalled();
      errorSpy.mockRestore();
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

    it("keeps the created project when reloading the user's org units fails", async () => {
      await mountComponent();
      vi.mocked(useAuthStore(wrapper.vm.$pinia).loadUserOrgUnits).mockRejectedValue(new Error("Unavailable"));
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
      const onSaved = vi.fn();
      const onComplete = vi.fn();
      const onError = vi.fn();

      wrapper.findComponent({ name: "ProjectEditFormV2" }).vm.$emit("on-save", {
        project: { name: "New Project", clusterId: CLUSTER_ID, parentId: DEPARTMENT_ID },
        action: ESaveOrgUnitAction.Continue,
        onSaved,
        onComplete,
        onError,
      });
      await flushPromises();

      expect(onSaved).toHaveBeenCalledWith(expect.objectContaining({ id: PROJECT_ID }));
      expect(onComplete).toHaveBeenCalled();
      expect(onError).not.toHaveBeenCalled();
      expect(notifyMock).toHaveBeenCalledWith(expect.objectContaining({ type: "positive" }));
      expect(notifyMock).not.toHaveBeenCalledWith(expect.objectContaining({ type: "negative" }));
      expect(wrapper.findComponent({ name: "ProjectEditFormV2" }).props("project").id).toBe(PROJECT_ID);
      errorSpy.mockRestore();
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
