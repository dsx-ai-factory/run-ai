/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, it, expect, vi, beforeEach } from "vitest";
import { reactive } from "vue";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createTestingPinia } from "@pinia/testing";
import { setActivePinia } from "pinia";
import { Quasar } from "quasar";
import WorkloadYamlNew from "./workload-yaml-new.vue";

// stores
import { useAppStore } from "@/stores/app.store";
import { useClusterStore } from "@/stores/cluster.store";
import { useAuthStore } from "@/stores/auth.store";
import { useSettingStore } from "@/stores/setting.store";
import { useWorkloadStore } from "@/stores/workload.store";

// services
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { workloadService } from "@/services/cluster/workload.service/workload.service";
import { permissionService } from "@/services/authorization/permission.service/permission.service";

// models
import { Preemptibility } from "@/models/workload.model";
import type { ProjectMetadata } from "@/swagger-models/org-unit-service-client";
import {
  DesiredPhase,
  WorkloadUpdateState,
  type WorkloadV2,
  type WorkloadV2GetResponse,
} from "@/swagger-models/workloads-manager-client";
import { WORKLOAD_ROUTE_NAMES } from "@/router/workloads.routes/workloads.routes.names";
import { yamlUtil } from "@/utils/yaml.util";

// Mock services
vi.mock("@/services/control-plane/org-unit.service/org-unit.service");
vi.mock("@/services/cluster/workload.service/workload.service");
vi.mock("@/services/authorization/permission.service/permission.service");

// Mock vue-router's useRoute
vi.mock("vue-router", async (importOriginal) => {
  const actual = await importOriginal();
  return {
    ...(actual as object),
    useRoute: () => ({
      query: { clusterId: "cluster-1" },
      params: {},
    }),
  };
});

const { mockLoadWorkloadPriorities } = vi.hoisted(() => ({
  mockLoadWorkloadPriorities: vi.fn().mockResolvedValue(undefined),
}));
vi.mock("@/composables/use-workload-priorities.composable", async () => {
  const { ref, computed } = await import("vue");
  return {
    useWorkloadPriorities: () => ({
      workloadPriorities: ref([]),
      loadWorkloadPriorities: mockLoadWorkloadPriorities,
      supportPriorityClass: computed(() => true),
    }),
  };
});

const pinia = createTestingPinia({ createSpy: vi.fn });
setActivePinia(pinia);

const mockRouter = {
  push: vi.fn(),
  replace: vi.fn(),
  back: vi.fn(),
};

const mockNotify = vi.fn();

const mockClusters = [
  { uuid: "cluster-1", tenantId: 1, name: "Test Cluster", createdAt: "2024-01-01", version: "2.23" },
];

const mockProjects = [
  {
    id: "1",
    name: "project-1",
    namespace: "runai-project-1",
    phase: "Ready",
    clusterId: "cluster-1",
    createdAt: "2024-01-01",
    allocated: 0,
    deserved: 0,
  },
  {
    id: "2",
    name: "project-2",
    namespace: "runai-project-2",
    phase: "Ready",
    clusterId: "cluster-1",
    createdAt: "2024-01-01",
    allocated: 0,
    deserved: 0,
  },
] as ProjectMetadata[];

describe("workload-yaml-new.vue", () => {
  let wrapper: VueWrapper<InstanceType<typeof WorkloadYamlNew>>;
  const appStore = useAppStore(pinia);
  const clusterStore = useClusterStore(pinia);
  const authStore = useAuthStore(pinia);

  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(orgUnitService.getProjectsMetadata).mockResolvedValue(mockProjects);
    vi.mocked(permissionService.getPermittedScopesForAction).mockResolvedValue({} as never);
    vi.mocked(workloadService.canSubmitWorkload).mockReturnValue(null);

    clusterStore.$patch({ clusters: mockClusters as never });
    useSettingStore(pinia).$patch({ yamlSubmissionSetting: { enabled: true } });
    vi.spyOn(clusterStore, "getClusterById").mockImplementation(
      (id: string) => mockClusters.find((c) => c.uuid === id) as never,
    );
    appStore.$patch({ pageLoading: false });
    authStore.$patch({ orgUnits: [] });
  });

  function createWrapper(workloadId?: string) {
    return mount(WorkloadYamlNew, {
      global: {
        plugins: [Quasar, pinia],
        mocks: {
          $router: mockRouter,
          $route: reactive({
            query: { clusterId: "cluster-1" },
            params: { id: workloadId },
          }),
          $q: {
            notify: mockNotify,
          },
        },
        stubs: {
          TitleAndBackSection: { props: ["summary"], template: "<span>{{ summary }}</span>" },
          RunaiClusterSection: {
            template: "<div aid='cluster-section'>Cluster Section</div>",
            props: ["entityName", "clusterId", "disabledClusterOptions"],
            emits: ["update:cluster-id"],
          },
          ProjectSection: {
            template: "<div aid='project-section'>Project Section</div>",
            props: ["loading", "selectedProjectId", "projects", "clusterId", "showOverrideHint", "disableClosing"],
            emits: ["project-changed"],
          },
          GeneralSection: {
            name: "GeneralSection",
            template: "<div aid='general-section'>General Section</div>",
            props: [
              "workloadFormType",
              "sectionDisabled",
              "singlePodWorkload",
              "generalModel",
              "supportPreemptibility",
              "workloadPriorityData",
              "showAnnotationsAndLabels",
              "showAutoDeletionSection",
              "overrideHints",
            ],
            emits: ["general-model-changed"],
          },
          YamlWorkloadSection: {
            template: "<div aid='yaml-workload-section'>YAML Section</div>",
            props: ["yaml", "clusterId", "selectedFormValues", "isUpdate"],
            emits: ["yaml-input", "validation-changed", "yaml-loaded", "dryrun-success"],
          },
          WorkloadFormWrapper: {
            template: "<div><slot></slot></div>",
            props: ["formState", "submitting", "submitBtnText", "cancelBtnText"],
            emits: ["leave-page", "canceled", "submit"],
          },
          RunaiExpansionWrapper: {
            template: "<div><slot></slot></div>",
          },
        },
      },
    });
  }

  describe("Component Initialization", () => {
    it("should render the component", async () => {
      wrapper = createWrapper();
      await flushPromises();

      expect(wrapper.exists()).toBe(true);
      expect(wrapper.classes()).toContain("workload-yaml-new");
    });

    it("should initialize with empty YAML content", async () => {
      wrapper = createWrapper();
      await flushPromises();

      expect(wrapper.vm.yamlContent).toBe("");
      expect(wrapper.vm.isYamlValid).toBe(false);
    });

    it("should set default cluster from query params", async () => {
      wrapper = createWrapper();
      await flushPromises();

      expect(wrapper.vm.selectedClusterId).toBe("cluster-1");
    });
  });

  it.each([undefined, "a"])("redirects before loading the form when YAML submission is disabled (id %s)", async (id) => {
    useSettingStore(pinia).$patch({ yamlSubmissionSetting: { enabled: false } });
    wrapper = createWrapper(id);
    await flushPromises();

    expect(mockRouter.replace).toHaveBeenCalledWith({ name: WORKLOAD_ROUTE_NAMES.WORKLOAD_INDEX });
    expect(workloadService.getWorkloadV2ById).not.toHaveBeenCalled();
    expect(permissionService.getPermittedScopesForAction).not.toHaveBeenCalled();
  });

  describe("Update via YAML", () => {
    const requested = { apiVersion: "apps/v1", kind: "Deployment", metadata: { name: "demo" }, spec: { replicas: 3 } };
    const response: WorkloadV2GetResponse = {
      workload: {
        metadata: {
          id: "a",
          name: "demo",
          projectId: "1",
          projectName: "p1",
          clusterId: "cluster-1",
          priority: "high",
        } as WorkloadV2["metadata"],
        desiredPhase: DesiredPhase.Running,
        rawManifest: requested,
        workloadManifest: { ...requested, spec: { replicas: 4 } },
      },
      updateInfo: {
        updateStatus: { state: WorkloadUpdateState.Failed, updateCount: 130 },
        acceptedManifest: {
          rawManifest: { ...requested, spec: { replicas: 2 } },
          workloadManifest: {},
          updateCount: 120,
        },
      },
    };

    it("loads the requested manifest and keeps Cluster, Project and General read-only", async () => {
      vi.mocked(workloadService.getWorkloadV2ById).mockResolvedValueOnce(response);
      wrapper = createWrapper("a");
      await flushPromises();

      expect(workloadService.getWorkloadV2ById).toHaveBeenCalledWith("a");
      expect(yamlUtil.yamlToObject(wrapper.vm.yamlContent)).toEqual(requested);
      expect(appStore.setPageTitleOverride).toHaveBeenCalledWith("Update workload demo");
      expect(wrapper.text()).toContain("Test Cluster");
      expect(wrapper.text()).toContain("p1");
      expect(wrapper.find("[aid='project-section']").exists()).toBe(false);
      expect(wrapper.getComponent({ name: "GeneralSection" }).props("sectionDisabled")).toBe(true);
      expect(useWorkloadStore().getYamlFormState).not.toHaveBeenCalled();
    });

    it("resets the form when switching between Create and different workloads", async () => {
      const secondManifest = { ...requested, metadata: { name: "second" } };
      vi.mocked(workloadService.getWorkloadV2ById)
        .mockResolvedValueOnce(response)
        .mockResolvedValueOnce({
          ...response,
          workload: {
            ...response.workload,
            metadata: { ...response.workload.metadata, id: "b", name: "second" },
            rawManifest: secondManifest,
          },
        });
      wrapper = createWrapper();
      await flushPromises();
      wrapper.vm.onYamlInput("kind: Job");
      wrapper.vm.$route.params.id = "a";
      await flushPromises();
      expect(yamlUtil.yamlToObject(wrapper.vm.yamlContent)).toEqual(requested);
      wrapper.vm.onYamlValidationChanged(true);

      wrapper.vm.$route.params.id = "b";
      await flushPromises();
      expect(yamlUtil.yamlToObject(wrapper.vm.yamlContent)).toEqual(secondManifest);
      expect(wrapper.vm.isYamlValid).toBe(false);

      delete wrapper.vm.$route.params.id;
      await flushPromises();
      expect(wrapper.vm.yamlContent).toBe("");
      expect(wrapper.vm.selectedProjectId).toBeNull();
      expect(wrapper.find("[aid='cluster-section']").exists()).toBe(true);
      expect(appStore.setPageTitleOverride).toHaveBeenLastCalledWith(null);
    });

    it.each(["resolves", "rejects"])("ignores an old GET that %s after returning to workload A", async (outcome) => {
      let finishFirst!: () => void;
      const first = new Promise<void>((resolve) => (finishFirst = resolve));
      vi.mocked(workloadService.getWorkloadV2ById)
        .mockImplementationOnce(async () => {
          await first;
          if (outcome === "rejects") throw new Error("Workload unavailable");
          return response;
        })
        .mockResolvedValueOnce({
          ...response,
          workload: { ...response.workload, metadata: { ...response.workload.metadata, id: "b" } },
        })
        .mockResolvedValueOnce(response);
      wrapper = createWrapper("a");
      await flushPromises();
      wrapper.vm.$route.params.id = "b";
      await flushPromises();
      wrapper.vm.$route.params.id = "a";
      await flushPromises();
      expect(yamlUtil.yamlToObject(wrapper.vm.yamlContent)).toEqual(requested);

      const draft = "apiVersion: apps/v1\nkind: Deployment\nspec:\n  replicas: 5";
      wrapper.vm.onYamlInput(draft);
      finishFirst();
      await flushPromises();
      expect(wrapper.vm.yamlContent).toBe(draft);
      expect(mockRouter.replace).not.toHaveBeenCalled();
      expect(mockNotify).not.toHaveBeenCalled();
    });

    it("submits only the replacement manifest and preserves the original project on paste or upload", async () => {
      vi.mocked(workloadService.getWorkloadV2ById).mockResolvedValueOnce(response);
      wrapper = createWrapper("a");
      await flushPromises();

      const replacement = "apiVersion: apps/v1\nkind: Deployment\nspec:\n  replicas: 5";
      wrapper.vm.onYamlValidationChanged(true);
      wrapper.vm.onYamlInput(replacement);
      wrapper.vm.onYamlLoaded(replacement);
      expect(wrapper.vm.selectedProjectId).toBe(1);
      expect(wrapper.vm.generalModel.priorityClass).toBe("high");
      expect(orgUnitService.getProjectsMetadata).not.toHaveBeenCalled();
      await wrapper.vm.onSubmit();

      expect(workloadService.updateWorkloadFromYaml).toHaveBeenCalledExactlyOnceWith("a", {
        manifest: { apiVersion: "apps/v1", kind: "Deployment", spec: { replicas: 5 } },
      });
      expect(workloadService.createWorkloadFromYaml).not.toHaveBeenCalled();
      expect(useWorkloadStore().setWorkloadAdded).not.toHaveBeenCalled();
      expect(mockRouter.push).toHaveBeenCalledWith({
        name: WORKLOAD_ROUTE_NAMES.WORKLOAD_INDEX,
        query: { clusterId: "cluster-1" },
      });
    });

    it("keeps the editor closed for a native workload", async () => {
      vi.mocked(workloadService.getWorkloadV2ById).mockResolvedValueOnce({ ...response, updateInfo: undefined });
      wrapper = createWrapper("a");
      await flushPromises();
      expect(wrapper.find("[aid='yaml-workload-section']").exists()).toBe(false);
      expect(mockRouter.replace).toHaveBeenCalledWith({ name: WORKLOAD_ROUTE_NAMES.WORKLOAD_INDEX });
      expect(mockNotify).toHaveBeenCalledWith(expect.objectContaining({ type: "negative" }));
    });

    it("returns to the grid if the workload could not be loaded", async () => {
      vi.mocked(workloadService.getWorkloadV2ById).mockRejectedValueOnce(new Error("Workload not found"));
      wrapper = createWrapper("a");
      await flushPromises();
      expect(wrapper.find("[aid='yaml-workload-section']").exists()).toBe(false);
      expect(mockRouter.replace).toHaveBeenCalledWith({ name: WORKLOAD_ROUTE_NAMES.WORKLOAD_INDEX });
      expect(mockNotify).toHaveBeenCalledWith(expect.objectContaining({ message: "Workload not found" }));
    });

    it("doesn't submit empty or invalid YAML", async () => {
      vi.mocked(workloadService.getWorkloadV2ById).mockResolvedValueOnce(response);
      wrapper = createWrapper("a");
      await flushPromises();
      wrapper.vm.onYamlInput("");
      wrapper.vm.onYamlValidationChanged(true);
      await wrapper.vm.onSubmit();
      wrapper.vm.onYamlInput("spec: [");
      wrapper.vm.onYamlValidationChanged(false);
      await wrapper.vm.onSubmit();
      expect(workloadService.updateWorkloadFromYaml).not.toHaveBeenCalled();
      expect(workloadService.createWorkloadFromYaml).not.toHaveBeenCalled();
    });

    it("opens a pending workload and keeps the edits if PUT returns 409", async () => {
      vi.mocked(workloadService.getWorkloadV2ById).mockResolvedValueOnce({
        ...response,
        updateInfo: { updateStatus: { state: WorkloadUpdateState.Pending, updateCount: 140 }, acceptedManifest: null },
      });
      const message = "Another update is pending";
      vi.mocked(workloadService.updateWorkloadFromYaml).mockRejectedValueOnce({
        response: { status: 409, data: { message } },
      });
      wrapper = createWrapper("a");
      await flushPromises();
      expect(yamlUtil.yamlToObject(wrapper.vm.yamlContent)).toEqual(requested);
      const edited = "apiVersion: apps/v1\nkind: Deployment\nspec:\n  replicas: 6";
      wrapper.vm.onYamlInput(edited);
      wrapper.vm.onYamlValidationChanged(true);
      await wrapper.vm.onSubmit();
      expect(workloadService.updateWorkloadFromYaml).toHaveBeenCalledOnce();
      expect(mockNotify).toHaveBeenCalledWith(expect.objectContaining({ type: "negative", message }));
      expect(wrapper.vm.yamlContent).toBe(edited);
      expect(wrapper.vm.submitting).toBe(false);
      expect(mockRouter.push).not.toHaveBeenCalled();
    });
  });

  describe("YAML Input Handling", () => {
    it("should update yamlContent on yaml-input event", async () => {
      wrapper = createWrapper();
      await flushPromises();

      const yamlContent = "apiVersion: v1\nkind: Pod";
      wrapper.vm.onYamlInput(yamlContent);

      expect(wrapper.vm.yamlContent).toBe(yamlContent);
    });

    it("should load projects when YAML is valid and cluster is selected", async () => {
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.isYamlValid = true;
      wrapper.vm.isClusterSectionValid = true;
      wrapper.vm.loadedProjects = [];
      wrapper.vm.yamlContent = "apiVersion: v1";

      await wrapper.vm.onYamlInput("apiVersion: v1\nkind: Pod");
      await flushPromises();

      expect(orgUnitService.getProjectsMetadata).toHaveBeenCalled();
    });
  });

  it("does not assume arbitrary YAML is single-pod based on the default training form type", async () => {
    wrapper = createWrapper();
    await flushPromises();
    wrapper.vm.selectedClusterId = "cluster-1";
    wrapper.vm.isClusterSectionValid = true;
    wrapper.vm.yamlContent = "apiVersion: apps/v1\nkind: Deployment\nspec:\n  replicas: 3";
    await flushPromises();

    expect(wrapper.findComponent({ name: "GeneralSection" }).props("singlePodWorkload")).toBe(false);
  });

  describe("YAML Loaded Handling (File Upload/Paste)", () => {
    it("should reset user overrides when YAML is loaded", async () => {
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.userOverrides = { project: true, priority: true, preemptibility: true };

      wrapper.vm.onYamlLoaded("apiVersion: v1\nkind: Pod");

      expect(wrapper.vm.userOverrides).toEqual({
        project: false,
        priority: false,
        preemptibility: false,
      });
    });

    it("should extract values from YAML on bulk load", async () => {
      wrapper = createWrapper();
      await flushPromises();

      // Priority and preemptibility are extracted from metadata (not spec)
      const yamlContent = `
apiVersion: v1
kind: Pod
metadata:
  namespace: runai-project-1
  priority: high
  preemptibility: Preemptible
spec:
  containers: []
`;

      wrapper.vm.onYamlLoaded(yamlContent);

      expect(wrapper.vm.yamlExtractedValues.namespace).toBe("runai-project-1");
      expect(wrapper.vm.yamlExtractedValues.priority).toBe("high");
      expect(wrapper.vm.yamlExtractedValues.preemptibility).toBe("Preemptible");
    });
  });

  describe("Project Auto-Selection by Namespace", () => {
    it("should auto-select project matching YAML namespace", async () => {
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.loadedProjects = mockProjects;
      wrapper.vm.userOverrides.project = false;

      wrapper.vm.autoSelectProjectByNamespace("runai-project-1");

      expect(wrapper.vm.selectedProjectId).toBe(1);
    });

    it("should NOT auto-select project if user has overridden", async () => {
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.loadedProjects = mockProjects;
      wrapper.vm.userOverrides.project = true;
      wrapper.vm.selectedProjectId = 2;

      wrapper.vm.autoSelectProjectByNamespace("runai-project-1");

      expect(wrapper.vm.selectedProjectId).toBe(2); // unchanged
    });

    it("should NOT auto-select if no matching project found", async () => {
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.loadedProjects = mockProjects;
      wrapper.vm.selectedProjectId = null;

      wrapper.vm.autoSelectProjectByNamespace("runai-nonexistent");

      expect(wrapper.vm.selectedProjectId).toBeNull();
    });
  });

  describe("Dry-Run Validation Success Handling", () => {
    it("should update isDryRunValid on successful result", async () => {
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
      wrapper = createWrapper();
      await flushPromises();

      const workload = {
        metadata: {
          projectId: "1",
          priority: "high",
          preemptibility: "Preemptible",
        },
      } as unknown as WorkloadV2;

      await wrapper.vm.onDryRunSuccess(workload);
      await flushPromises();

      expect(wrapper.vm.isDryRunValid).toBe(true);
      errorSpy.mockRestore();
    });

    it("should apply project from validation response", async () => {
      const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.loadedProjects = mockProjects;

      const workload = {
        metadata: { projectId: "2" },
      } as unknown as WorkloadV2;

      await wrapper.vm.onDryRunSuccess(workload);
      await flushPromises();

      expect(wrapper.vm.selectedProjectId).toBe(2);
      errorSpy.mockRestore();
    });

    it("should apply priority from validation response", async () => {
      wrapper = createWrapper();
      await flushPromises();

      const workload = {
        metadata: { priority: "high" },
      } as unknown as WorkloadV2;

      await wrapper.vm.onDryRunSuccess(workload);
      await flushPromises();

      expect(wrapper.vm.generalModel.priorityClass).toBe("high");
    });

    it("should apply preemptibility from validation response", async () => {
      // Mock cluster version check to enable preemptibility support
      vi.spyOn(clusterStore, "isClusterVersionSufficient").mockReturnValue(true);

      wrapper = createWrapper();
      await flushPromises();

      // Set selectedClusterId so supportPreemptibility computed works
      wrapper.vm.selectedClusterId = "cluster-1";

      const workload = {
        metadata: { preemptibility: "Preemptible" },
      } as unknown as WorkloadV2;

      await wrapper.vm.onDryRunSuccess(workload);
      await flushPromises();

      expect(wrapper.vm.generalModel.preemptibility).toBe("Preemptible");
    });

    // Note: apiOverrides.priority is no longer tracked
    // Override hints are now computed by comparing generalModel values vs yamlExtractedValues
  });

  describe("Override Hints", () => {
    it("should show project override hint when API returned different project", async () => {
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.apiOverrides.project = true;

      expect(wrapper.vm.showProjectOverrideHint).toBe(true);
    });

    it("should show project override hint when user manually changed project", async () => {
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.loadedProjects = mockProjects;
      wrapper.vm.yamlExtractedValues.namespace = "runai-project-1";
      wrapper.vm.userOverrides.project = true;
      wrapper.vm.selectedProjectId = 2; // different from YAML

      expect(wrapper.vm.showProjectOverrideHint).toBe(true);
    });

    it("should NOT show project override hint when project matches YAML", async () => {
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.loadedProjects = mockProjects;
      wrapper.vm.yamlExtractedValues.namespace = "runai-project-1";
      wrapper.vm.userOverrides.project = true;
      wrapper.vm.selectedProjectId = 1; // matches YAML

      expect(wrapper.vm.showProjectOverrideHint).toBe(false);
    });

    it("should show priority override hint when current value differs from YAML", async () => {
      wrapper = createWrapper();
      await flushPromises();

      // YAML has "low" but current model has "high"
      wrapper.vm.yamlExtractedValues.priority = "low";
      wrapper.vm.generalModel.priorityClass = "high";

      expect(wrapper.vm.overrideHints.priority).toBe(true);
    });

    it("should NOT show priority override hint when values match", async () => {
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.yamlExtractedValues.priority = "high";
      wrapper.vm.generalModel.priorityClass = "high";

      expect(wrapper.vm.overrideHints.priority).toBe(false);
    });

    it("should show preemptibility override hint when current value differs from YAML", async () => {
      wrapper = createWrapper();
      await flushPromises();

      // YAML has Preemptible but current model has NonPreemptible
      wrapper.vm.yamlExtractedValues.preemptibility = Preemptibility.Preemptible;
      wrapper.vm.generalModel.preemptibility = Preemptibility.NonPreemptible;

      expect(wrapper.vm.overrideHints.preemptibility).toBe(true);
    });

    it("should NOT show preemptibility override hint when values match", async () => {
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.yamlExtractedValues.preemptibility = Preemptibility.Preemptible;
      wrapper.vm.generalModel.preemptibility = Preemptibility.Preemptible;

      expect(wrapper.vm.overrideHints.preemptibility).toBe(false);
    });
  });

  describe("General Model Changes", () => {
    it("should update generalModel when onGeneralModelChanged is called", async () => {
      wrapper = createWrapper();
      await flushPromises();

      const newModel = {
        ...wrapper.vm.generalModel,
        priorityClass: "high",
      };

      wrapper.vm.onGeneralModelChanged(newModel);

      expect(wrapper.vm.generalModel.priorityClass).toBe("high");
    });

    // Note: userOverrides for priority/preemptibility are no longer tracked
    // Override hints are computed by comparing generalModel vs yamlExtractedValues
  });

  describe("Selected Form Values Computed", () => {
    it("should return current form values", async () => {
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.selectedProjectId = 1;
      wrapper.vm.generalModel.priorityClass = "high";
      wrapper.vm.generalModel.preemptibility = Preemptibility.Preemptible;

      const formValues = wrapper.vm.selectedFormValues;

      expect(formValues.projectId).toBe(1);
      expect(formValues.priority).toBe("high");
      expect(formValues.preemptibility).toBe(Preemptibility.Preemptible);
    });

    it("should handle null values", async () => {
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.selectedProjectId = null;
      wrapper.vm.generalModel.priorityClass = null;
      wrapper.vm.generalModel.preemptibility = null;

      const formValues = wrapper.vm.selectedFormValues;

      expect(formValues.projectId).toBeNull();
      expect(formValues.priority).toBeNull();
      expect(formValues.preemptibility).toBeNull();
    });
  });

  describe("Cluster Version Requirements", () => {
    it("should disable clusters below minimum version", async () => {
      clusterStore.$patch({
        clusters: [
          { uuid: "old-cluster", tenantId: 1, name: "Old Cluster", createdAt: "2024-01-01", version: "2.20" },
          { uuid: "new-cluster", tenantId: 1, name: "New Cluster", createdAt: "2024-01-01", version: "2.23" },
        ] as never,
      });

      // Mock the version check
      vi.spyOn(clusterStore, "isClusterVersionSufficient").mockImplementation(
        (clusterId: string | null) => clusterId === "new-cluster",
      );

      wrapper = createWrapper();
      await flushPromises();

      const disabledOptions = wrapper.vm.disabledClusterOptions;

      expect(disabledOptions["old-cluster"]).toBeDefined();
      expect(disabledOptions["new-cluster"]).toBeUndefined();
    });
  });

  describe("Form Sections Visibility", () => {
    it("should show form sections when YAML has content", async () => {
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.selectedClusterId = "cluster-1";
      wrapper.vm.isClusterSectionValid = true;
      wrapper.vm.yamlContent = "apiVersion: v1";

      expect(wrapper.vm.showFormSections).toBe(true);
    });

    it("should hide form sections when YAML is empty", async () => {
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.selectedClusterId = "cluster-1";
      wrapper.vm.isClusterSectionValid = true;
      wrapper.vm.yamlContent = "";

      expect(wrapper.vm.showFormSections).toBe(false);
    });

    it("should hide form sections when cluster is not valid", async () => {
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.selectedClusterId = "cluster-1";
      wrapper.vm.isClusterSectionValid = false;
      wrapper.vm.yamlContent = "apiVersion: v1";

      expect(wrapper.vm.showFormSections).toBe(false);
    });
  });

  describe("Form State Preservation", () => {
    const workloadStore = useWorkloadStore(pinia);

    beforeEach(() => {
      workloadStore.clearYamlFormState();
    });

    describe("saveFormState", () => {
      it("should save YAML content and general settings to store", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.yamlContent = "apiVersion: v1\nkind: Pod";
        wrapper.vm.generalModel.priorityClass = "high";
        wrapper.vm.generalModel.preemptibility = Preemptibility.Preemptible;

        wrapper.vm.saveFormState();

        expect(workloadStore.setYamlFormState).toHaveBeenCalledWith({
          yamlContent: "apiVersion: v1\nkind: Pod",
          priorityClass: "high",
          preemptibility: Preemptibility.Preemptible,
          mnnvl: null,
        });
      });

      it("should save null values when fields are not set", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.yamlContent = "apiVersion: v1";
        wrapper.vm.generalModel.priorityClass = null;
        wrapper.vm.generalModel.preemptibility = null;

        wrapper.vm.saveFormState();

        expect(workloadStore.setYamlFormState).toHaveBeenCalledWith({
          yamlContent: "apiVersion: v1",
          priorityClass: null,
          preemptibility: null,
          mnnvl: null,
        });
      });
    });

    describe("loadFormState", () => {
      it("should restore state from store and return saved state", async () => {
        const savedState = {
          yamlContent: "apiVersion: v1\nkind: Pod",
          priorityClass: "low",
          preemptibility: Preemptibility.NonPreemptible,
          mnnvl: null,
        };

        vi.mocked(workloadStore.getYamlFormState).mockReturnValue(savedState);

        wrapper = createWrapper();
        await flushPromises();

        // Reset values first
        wrapper.vm.yamlContent = "";
        wrapper.vm.generalModel.priorityClass = null;
        wrapper.vm.generalModel.preemptibility = null;

        const result = wrapper.vm.loadFormState();

        expect(result).toEqual(savedState);
        expect(wrapper.vm.yamlContent).toBe("apiVersion: v1\nkind: Pod");
        expect(wrapper.vm.generalModel.priorityClass).toBe("low");
        expect(wrapper.vm.generalModel.preemptibility).toBe(Preemptibility.NonPreemptible);
        expect(workloadStore.clearYamlFormState).toHaveBeenCalled();
      });

      it("should return null when no saved state exists", async () => {
        vi.mocked(workloadStore.getYamlFormState).mockReturnValue(null);

        wrapper = createWrapper();
        await flushPromises();

        const result = wrapper.vm.loadFormState();

        expect(result).toBeNull();
      });

      it("should handle undefined priority and preemptibility", async () => {
        const savedState = {
          yamlContent: "apiVersion: v1",
          priorityClass: null,
          preemptibility: null,
          mnnvl: null,
        };

        vi.mocked(workloadStore.getYamlFormState).mockReturnValue(savedState);

        wrapper = createWrapper();
        await flushPromises();

        const result = wrapper.vm.loadFormState();

        expect(result).toEqual(savedState);
        expect(wrapper.vm.generalModel.priorityClass).toBeNull();
        expect(wrapper.vm.generalModel.preemptibility).toBeNull();
      });
    });

    describe("clearFormState", () => {
      it("should clear form state from store", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.clearFormState();

        expect(workloadStore.clearYamlFormState).toHaveBeenCalled();
      });
    });
  });

  describe("findProjectByNamespace", () => {
    it("should find project by exact namespace match", async () => {
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.loadedProjects = mockProjects;

      const result = wrapper.vm.findProjectByNamespace("runai-project-1");

      expect(result).toBeDefined();
      expect(result?.id).toBe("1");
      expect(result?.name).toBe("project-1");
    });

    it("should return undefined when no project matches namespace", async () => {
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.loadedProjects = mockProjects;

      const result = wrapper.vm.findProjectByNamespace("nonexistent-namespace");

      expect(result).toBeUndefined();
    });

    it("should return undefined for empty projects list", async () => {
      wrapper = createWrapper();
      await flushPromises();

      wrapper.vm.loadedProjects = [];

      const result = wrapper.vm.findProjectByNamespace("runai-project-1");

      expect(result).toBeUndefined();
    });

    it("should match custom namespace without runai prefix", async () => {
      wrapper = createWrapper();
      await flushPromises();

      const projectsWithCustomNamespace = [
        ...mockProjects,
        {
          id: "3",
          name: "custom-project",
          namespace: "my-custom-namespace",
          phase: "Ready",
          clusterId: "cluster-1",
          createdAt: "2024-01-01",
          allocated: 0,
          deserved: 0,
        },
      ] as ProjectMetadata[];

      wrapper.vm.loadedProjects = projectsWithCustomNamespace;

      const result = wrapper.vm.findProjectByNamespace("my-custom-namespace");

      expect(result).toBeDefined();
      expect(result?.id).toBe("3");
      expect(result?.name).toBe("custom-project");
    });
  });
});
