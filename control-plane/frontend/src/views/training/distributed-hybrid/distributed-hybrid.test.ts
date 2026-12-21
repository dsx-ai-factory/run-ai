/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { VueWrapper } from "@vue/test-utils";
import { flushPromises, shallowMount } from "@vue/test-utils";
import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import DistributedHybrid from "@/views/training/distributed-hybrid/distributed-hybrid.vue";
import NodePoolsResourceSection from "@/components/section/compute-resource-section/node-pools-resource-section/node-pools-resource-section.vue";
import {
  ENodePoolsListOrigin,
  manuallyAddedGpuPoolsKey,
} from "@/components/section/compute-resource-section/node-pools-resource-section/node-pools-resource-section.models";
import { useAppStore } from "@/stores/app.store";
import { useAuthStore } from "@/stores/auth.store";
import { useTrainingStore } from "@/stores/training.store";
import { useClusterStore } from "@/stores/cluster.store";
import { workloadService } from "@/services/cluster/workload.service/workload.service";
import { credentialService } from "@/services/control-plane/credential.service/credential.service";
import { createTestingPinia } from "@pinia/testing";
import { mockQuasar } from "@/utils/unit-test.util/unit-test.util";
import { Quasar } from "quasar";
import { dataSourceService } from "@/services/control-plane/data-source.service/data-source.service";
import type { ConfigMapListInfo, SecretListInfo, StorageClassV2 } from "@/swagger-models/k8s-objects-tracker-client";
import type { IUISuperWorkloadCreationRequest } from "@/models/workload.model";
import { setActivePinia } from "pinia";
import { UidGidSource, type UnifiedWorkload, type WorkloadTypeConfig } from "@/swagger-models/workloads-client";
import type { CredentialsListResponseEntry, DistributedFramework } from "@/swagger-models/assets-service-client";
import { workloadHybridUtil } from "@/utils/workload-hybrid.util/workload-hybrid.util";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import type { Project } from "@/swagger-models/org-unit-service-client";
import { trainingService } from "@/services/control-plane/training.service/training.service";

vi.mock("@/services/control-plane/data-source.service/data-source.service");
vi.mock("@/services/control-plane/asset.service/asset.service");
vi.mock("@/services/control-plane/training.service/training.service");
vi.mock("@/services/control-plane/credential.service/credential.service");
vi.mock("@/services/cluster/workload.service/workload.service");
vi.mock("@/services/control-plane/policy.service/policy.service");
vi.mock("@/services/control-plane/org-unit.service/org-unit.service");

vi.mock("vue-router", () => ({
  useRoute: vi.fn(() => ({
    query: {
      clusterId: "test-cluster-id",
    },
  })),
  useRouter: vi.fn(() => ({
    push: vi.fn(),
  })),
}));

describe("distributed-hybrid.vue", () => {
  let wrapper: VueWrapper<InstanceType<typeof DistributedHybrid>>;

  let pinia = createTestingPinia({ createSpy: vi.fn, stubActions: false });
  let trainingStore = useTrainingStore(pinia);

  setActivePinia(pinia);

  const defaultQuery: Record<string, string> = {
    projectId: "123",
    trainingName: "tr-1",
    distFramework: "PyTorch",
  };

  function factory(query = defaultQuery, replaceQuery = true): void {
    wrapper = shallowMount(DistributedHybrid, {
      global: {
        plugins: [Quasar, pinia],
        mocks: {
          $route: {
            query: replaceQuery ? query : { ...defaultQuery, ...query },
          },
          $q: mockQuasar,
          $router: {
            push: vi.fn(),
          },
        },
      },
    });
  }

  beforeEach(() => {
    pinia = createTestingPinia({ createSpy: vi.fn, stubActions: false });
    trainingStore = useTrainingStore(pinia);
    useClusterStore(pinia);
    useAppStore(pinia);
    useAuthStore(pinia);

    setActivePinia(pinia);

    factory();
  });

  vi.mocked(workloadService.getUnifiedWorkload).mockImplementation(async (): Promise<UnifiedWorkload> => {
    return {
      projectInfo: {
        name: "proj-3",
      },
    };
  });
  vi.mocked(workloadService.getDefaultWorkloadPriorityByType).mockImplementation(
    async (): Promise<WorkloadTypeConfig> => {
      return {
        categoryId: "708a14a6-15c9-4672-b0a5-0513b79a900a",
        priorityId: "d27f5c47-b24f-4903-9235-967d2bcae3e4",
        preemptibility: "preemptible",
        name: "DistributedWorkload",
        group: "run.ai",
        categoryName: "Train",
        priorityName: "low",
        updatedAt: "0001-01-01T00:00:00Z",
        updatedBy: "system",
      };
    },
  );
  vi.mocked(orgUnitService.getProject).mockImplementation(async (): Promise<Project> => {
    return {
      description: "",
      nodeTypes: {},
      id: "4500001",
      name: "p-1",
      clusterId: "8e19deb0-9786-4022-a924-5cf2cb16a417",
      parentId: "4500000",
      requestedNamespace: "",
      enforceRunaiScheduler: true,
      status: {
        namespace: "runai-p-1",
        phase: "Ready",
        phaseMessage: "",
        nodePoolQuotaStatuses: [
          {
            allocated: {},
            allocatedNonPreemptible: {},
            requested: {},
            nodePoolName: "default",
            nodePoolId: "100000",
          },
        ],
        quotaStatus: {
          allocated: {},
          allocatedNonPreemptible: {},
          requested: {},
        },
        additionalStatusData: {
          conditions: [
            {
              type: "NamespaceReady",
              status: "True",
              lastTransitionTime: "2025-07-09T08:49:19Z",
              lastProbeTime: null,
            },
            {
              type: "RoleBindingsReady",
              status: "True",
              lastTransitionTime: "2025-07-09T08:49:19Z",
              lastProbeTime: null,
            },
            {
              type: "ServiceMonitorReady",
              status: "True",
              lastTransitionTime: "2025-07-09T08:49:19Z",
              lastProbeTime: null,
            },
            {
              type: "SecretsReady",
              status: "True",
              lastTransitionTime: "2025-07-09T08:49:19Z",
              lastProbeTime: null,
            },
            {
              type: "PvcsReady",
              status: "True",
              lastTransitionTime: "2025-07-09T08:49:19Z",
              lastProbeTime: null,
            },
            {
              type: "ConfigMapsReady",
              status: "True",
              lastTransitionTime: "2025-07-09T08:49:19Z",
              lastProbeTime: null,
            },
            {
              type: "QueuesReady",
              status: "True",
              lastTransitionTime: "2025-07-09T08:49:19Z",
              lastProbeTime: null,
            },
          ],
        },
      },
      totalResources: {
        gpuQuota: 12,
      },
      createdAt: "2025-07-09T08:49:13.633408Z",
      updatedAt: "2025-07-09T08:49:13.633408Z",
      createdBy: "test@run.ai",
      parent: {
        id: "4500000",
        name: "default",
      },
      effective: {
        defaultNodePools: ["default"],
        nodeTypes: {},
      },
      overtimeData: {},
      resources: [
        {
          nodePool: {
            id: "100000",
            name: "default",
          },
          gpu: {
            deserved: 12,
            limit: -1,
            overQuotaWeight: 12,
          },
        },
      ],
    };
  });

  vi.mocked(dataSourceService.listStorageClassV2).mockImplementation(async (): Promise<StorageClassV2[]> => {
    return [];
  });

  vi.mocked(dataSourceService.listExistingConfigMaps).mockImplementation(async (): Promise<ConfigMapListInfo[]> => {
    return [];
  });
  vi.mocked(credentialService.listCredentials).mockImplementation(async (): Promise<CredentialsListResponseEntry[]> => {
    return [];
  });
  vi.mocked(credentialService.listExistingSecrets).mockImplementation(async (): Promise<SecretListInfo[]> => {
    return [];
  });

  afterEach(() => {
    vi.clearAllMocks();
  });

  it("shows the recovery page when cluster priorities fail to load", async () => {
    await flushPromises();
    wrapper.unmount();
    vi.mocked(workloadService.getDefaultWorkloadPriorityByType).mockClear();
    const failure = new Error("Priorities unavailable");
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    vi.mocked(workloadService.getWorkloadClusterPriorities).mockRejectedValueOnce(failure);
    vi.mocked(useClusterStore(pinia).isClusterVersionSufficient).mockReturnValue(true);

    factory({ ...defaultQuery, clusterId: "test-cluster-id" });
    await flushPromises();

    expect(errorSpy).toHaveBeenCalledWith(expect.any(String), failure);
    expect(useAppStore(pinia).isFallback).toBe(true);
    expect(workloadService.getDefaultWorkloadPriorityByType).not.toHaveBeenCalled();
  });

  it("should render correctly", () => {
    expect(wrapper.html()).toContain("distributed-hybrid");
  });

  it("preserves separate worker and master image pull secrets when copying distributed training", async () => {
    await flushPromises();
    const workerSecrets = [{ name: "worker-registry" }];
    const masterSecrets = [{ name: "master-registry" }];
    vi.mocked(workloadService.getUnifiedWorkload).mockResolvedValueOnce({
      spec: {
        worker: {
          image: "worker-image",
          imagePullSecrets: workerSecrets,
          distributedFramework: "PyTorch",
          numWorkers: 2,
        },
        master: { image: "master-image", imagePullSecrets: masterSecrets },
      },
    });
    factory({ ...defaultQuery, fromCopyId: "source-distributed", clusterId: "test-cluster-id" });
    await flushPromises();

    wrapper.vm.workerContext.updateWorkloadName("distributed-copy");
    wrapper.vm.handleNextStep();
    wrapper.vm.onMasterContinue();
    await wrapper.vm.onSubmit();

    expect(trainingService.createDistributedFlat).toHaveBeenCalledWith(
      expect.objectContaining({
        name: "distributed-copy",
        spec: expect.objectContaining({ imagePullSecrets: workerSecrets }),
        masterSpec: expect.objectContaining({ imagePullSecrets: masterSecrets }),
      }),
    );
  });

  describe("life cycle - created", () => {
    it("should initiate details from query", async () => {
      expect(wrapper.vm.workerContext.hybridWorkloadModel.value.name).toBe("tr-1");
      expect(wrapper.vm.workerContext.hybridWorkloadModel.value.projectId).toBe("123");
      expect(wrapper.vm.workerContext.hybridWorkloadModel.value.spec.distributedFramework).toBe("PyTorch");
    });

    it("should initiate details from formState if it exists", async () => {
      const patchedState = {
        workloadModel: {
          projectId: "333",
          name: "from-store-tr",
          clusterId: "12312312",
          spec: { distributedFramework: "TensorFlow" as DistributedFramework },
        } as IUISuperWorkloadCreationRequest,
      };
      trainingStore.$patch({
        distributedWorkerFlatFormState: patchedState,
      });

      factory();

      expect(wrapper.vm.workerContext.hybridWorkloadModel.value.name).toEqual(patchedState.workloadModel.name);
      expect(wrapper.vm.workerContext.hybridWorkloadModel.value.projectId).toEqual(patchedState.workloadModel.projectId);
      expect(wrapper.vm.workerContext.hybridWorkloadModel.value.spec.distributedFramework).toEqual(
        patchedState.workloadModel.spec.distributedFramework,
      );
      expect(wrapper.vm.workerContext.hybridWorkloadModel.value.clusterId).toEqual(patchedState.workloadModel.clusterId);
    });

    it("should save the copied workloadId in the store if it was passed in query", async () => {
      factory({ fromCopyId: "some-id" }, false);
      expect(trainingStore.distFlatFromContext.fromCopyId).toBe("some-id");
    });

    it("should initiate the wizard steps correctly", async () => {
      expect(wrapper.vm.wizardLayout.steps.value).toEqual([
        { name: "Worker", title: "Workers", done: false },
        { name: "Master", title: "Master", done: false },
        { name: "Setup", title: "Workload setup", done: false },
      ]);
    });

    it("should set the current step properly if it was passed in the query", async () => {
      factory({ workloadFormName: "Master" }, false);
      await flushPromises();
      expect(wrapper.vm.wizardLayout.activeStep.value).toBe("Master");
    });

    it("should invoke both load secrets and sourceValuesOptions upon creation", async () => {
      factory();

      const secretsSpy = vi.spyOn(wrapper.vm, "loadSecrets");
      const sourceValuesOptionsSpy = vi.spyOn(wrapper.vm, "loadSourceValueOptions");

      await flushPromises();

      expect(secretsSpy).toHaveBeenCalled();
      expect(sourceValuesOptionsSpy).toHaveBeenCalled();
    });
  });

  describe("methods", () => {
    it.each([
      { flow: "new", source: UidGidSource.FromIdpToken },
      { flow: "copy", source: UidGidSource.FromIdpToken },
      { flow: "new", source: UidGidSource.Custom },
      { flow: "copy", source: UidGidSource.Custom },
    ])("onSubmit - should serialize each replica's $source identity in a $flow workload", async ({ flow, source }) => {
      await flushPromises();
      trainingStore.setDistFlatFromContext({
        fromCopyId: flow === "copy" ? "source-distributed-id" : null,
        templateId: null,
      });
      const originalIdentity = { runAsUid: 1001, runAsGid: 1002, supplementalGroups: "1003" };
      const workerIdentity = { runAsUid: 10001, runAsGid: 10002, supplementalGroups: "10003" };
      const masterIdentity = { runAsUid: 20001, runAsGid: 20002, supplementalGroups: "20003" };
      const security = { uidGidSource: source, ...originalIdentity };
      wrapper.vm.workerContext.hybridWorkloadModel.value.spec.security = { ...security };
      wrapper.vm.workerContext.hybridWorkloadModel.value.masterSpec = {};
      wrapper.vm.workerContext.hybridWorkloadModel.value.masterSpecSameAsWorker = false;
      wrapper.vm.masterContext.hybridWorkloadModel.value.spec.security = { ...security };
      wrapper.vm.distPolicy = {
        worker: { defaults: { security: workerIdentity } },
        master: { defaults: { security: masterIdentity } },
      };
      vi.mocked(trainingService.createDistributedFlat).mockResolvedValue({ workloadId: "created-id" } as never);

      await wrapper.vm.onSubmit();

      expect(trainingService.createDistributedFlat).toHaveBeenCalledOnce();
      const request = JSON.parse(JSON.stringify(vi.mocked(trainingService.createDistributedFlat).mock.calls[0][0]));
      expect(request.spec?.security).toEqual({
        uidGidSource: source,
        ...(source === UidGidSource.FromIdpToken ? {} : originalIdentity),
      });
      expect(request.masterSpec?.security).toEqual({
        uidGidSource: source,
        ...(source === UidGidSource.FromIdpToken ? {} : originalIdentity),
      });
      expect(wrapper.vm.workerContext.hybridWorkloadModel.value.spec.security).toEqual(security);
      expect(wrapper.vm.masterContext.hybridWorkloadModel.value.spec.security).toEqual(security);
    });

    it("onSubmit - should omit copied preemptibility when cluster does not support it", async () => {
      const clusterStore = useClusterStore(pinia);
      vi.mocked(clusterStore.isClusterVersionSufficient).mockReturnValue(false);
      vi.mocked(trainingService.createDistributedFlat).mockResolvedValue({ workloadId: "created-id" } as never);

      wrapper.vm.workerContext.hybridWorkloadModel.value = workloadHybridUtil.setDistributedUIDefaults(
        {
          name: "copy-dist-test",
          projectId: "123",
          clusterId: "unsupported-cluster",
          masterSpec: {},
          spec: {
            image: "alpine",
            command: "sleep infinity",
            nodePools: ["default"],
            priorityClass: "low",
            preemptibility: "preemptible",
            distributedFramework: "PyTorch" as DistributedFramework,
          },
        } as IUISuperWorkloadCreationRequest,
        false,
        null,
        "2.23",
      );
      wrapper.vm.masterContext.hybridWorkloadModel.value.spec = workloadHybridUtil.setDistributedMasterSpecUIDefaults(
        {
          image: "alpine",
          command: "sleep infinity",
          nodePools: ["default"],
          priorityClass: "low",
          preemptibility: "preemptible",
        },
        false,
        null,
        "2.23",
      );

      await wrapper.vm.onSubmit();

      const request = vi.mocked(trainingService.createDistributedFlat).mock.calls[0][0];
      expect(request.spec).toBeDefined();
      expect(request.spec?.priorityClass).toBe("low");
      expect(request.spec?.preemptibility).toBeUndefined();
      expect(request.masterSpec?.preemptibility).toBeUndefined();
    });

    it("preserves an explicit pool across worker step remounts without exposing it in the master", async () => {
      await flushPromises();
      const { workerContext, masterContext } = wrapper.vm;
      workerContext.hybridWorkloadModel.value.spec.gpuType = "A100";
      masterContext.hybridWorkloadModel.value.spec.gpuType = "A100";
      await flushPromises();
      const mountPools = (context: typeof workerContext) =>
        shallowMount(NodePoolsResourceSection, {
          global: { provide: { [manuallyAddedGpuPoolsKey]: context.manuallyAddedGpuPools } },
          props: {
            selectedNodePools: ["a100", "h100"],
            allNodePools: ["a100", "h100"],
            gpuType: "A100",
            nodePoolsListOrigin: ENodePoolsListOrigin.Project,
            inventory: [
              { clusterId: "cluster", id: "1", name: "a100", gpuTypes: [{ type: "A100", totalDevices: 1 }] },
              { clusterId: "cluster", id: "2", name: "h100", gpuTypes: [{ type: "H100", totalDevices: 1 }] },
            ],
          },
        });
      const worker = mountPools(workerContext);
      expect(worker.vm.visiblePools).toEqual([{ name: "a100" }]);
      worker.vm.addNodePoolSelected({ id: "h100", name: "h100" });
      await worker.setProps({ selectedNodePools: ["a100", "h100"] });
      worker.unmount();

      const master = mountPools(masterContext);
      expect(master.vm.visiblePools).toEqual([{ name: "a100" }]);
      master.unmount();
      const returnedWorker = mountPools(workerContext);
      expect(returnedWorker.vm.visiblePools).toEqual([{ name: "a100" }, { name: "h100" }]);
      expect(returnedWorker.vm.moreNodePoolsOptions).toEqual([]);
      returnedWorker.unmount();

      workerContext.hybridWorkloadModel.value.projectId = "different-project";
      await flushPromises();
      expect(workerContext.manuallyAddedGpuPools.size).toBe(0);
    });

    it("handleNextStep - should invoke this.Continue if masterSpec exists", async () => {
      const onContinueSpy = vi.spyOn(wrapper.vm, "onContinue");
      wrapper.vm.handleNextStep();
      expect(onContinueSpy).toHaveBeenCalled();
    });

    it("handleNextStep - should invoke onContinueToSetup if masterSpec does not exist", async () => {
      factory({ noMaster: "true" }, false);
      const onContinueToSetupSpy = vi.spyOn(wrapper.vm, "onContinueToSetup");
      wrapper.vm.handleNextStep();
      expect(onContinueToSetupSpy).toHaveBeenCalled();
    });

    it.each(["PyTorch", "TF", "XGBoost", "MPI"] as const)(
      "keeps %s master edits in the submitted workload after revisiting the worker step",
      async (framework) => {
        await flushPromises();
        const vm = wrapper.vm;
        const worker = vm.workerContext.hybridWorkloadModel.value;
        worker.spec = {
          ...worker.spec,
          distributedFramework: framework,
          image: "worker-image",
          numWorkers: 3,
          nodePools: ["worker-pool"],
          gpuType: "A100",
          compute: { gpuDevicesRequest: 1, gpuRequestType: "portion", gpuPortionRequest: 0.25 },
        };
        vm.handleNextStep();
        const master = vm.masterContext.hybridWorkloadModel.value;
        vm.updateMasterSpec({
          ...master.spec,
          image: "master-image",
          nodePools: ["master-pool", "fallback"],
          gpuType: "H100",
          compute: { gpuDevicesRequest: 2, gpuRequestType: "portion", gpuPortionRequest: 0.13 },
        });

        vm.onMasterContinue();
        vm.onSetupBack();
        vm.onBack();
        vm.handleNextStep();
        vm.onMasterContinue();
        await vm.onSubmit();

        const request = vi.mocked(trainingService.createDistributedFlat).mock.calls[0][0];
        expect(request.spec).toMatchObject({ image: "worker-image", gpuType: "A100", numWorkers: 3 });
        expect(request.masterSpec).toMatchObject({ image: "master-image", nodePools: ["master-pool", "fallback"] });
        if (framework === "MPI") {
          expect(request.masterSpec?.gpuType).toBeUndefined();
          expect(request.masterSpec?.compute?.gpuDevicesRequest).toBeUndefined();
        } else {
          expect(request.masterSpec).toMatchObject({
            gpuType: "H100",
            compute: { gpuDevicesRequest: 2, gpuPortionRequest: 0.13 },
          });
        }
      },
    );

    it("refreshes untouched defaults but keeps independent master settings when workers change", async () => {
      await flushPromises();
      const vm = wrapper.vm;
      const worker = vm.workerContext.hybridWorkloadModel.value;
      const master = vm.masterContext.hybridWorkloadModel.value;
      worker.spec.image = "first";
      vm.handleNextStep();
      expect(master.spec.image).toBe("first");
      vm.onBack();
      worker.spec.image = "second";
      vm.handleNextStep();
      expect(master.spec.image).toBe("second");

      master.spec.image = "custom";
      vm.onBack();
      worker.spec.image = "third";
      worker.spec.backoffLimit = 4;
      vm.handleNextStep();
      expect(master.spec).toMatchObject({ image: "custom", backoffLimit: 4 });
    });

    it("starts a new framework with fresh worker defaults after leaving a customized master", async () => {
      await flushPromises();
      wrapper.vm.handleNextStep();
      wrapper.vm.masterContext.hybridWorkloadModel.value.spec.image = "old-master";
      wrapper.vm.onBack();
      wrapper.vm.backToCreateNew();

      factory({ distFramework: "TF" }, false);
      await flushPromises();
      wrapper.vm.workerContext.hybridWorkloadModel.value.spec.image = "new-worker";
      wrapper.vm.handleNextStep();

      expect(wrapper.vm.masterContext.hybridWorkloadModel.value.spec.image).toBe("new-worker");
    });

    it("retains the selected master asset even when its values match the worker defaults", async () => {
      await flushPromises();
      const vm = wrapper.vm;
      vm.handleNextStep();
      const environment = vm.masterContext.selectedTemplates.value.environment;
      environment.id = "master-asset";
      vm.onBack();
      vm.handleNextStep();
      expect(environment.id).toBe("master-asset");
    });

    it("applies distinct master policy defaults only on the first visit", async () => {
      await flushPromises();
      const vm = wrapper.vm;
      vm.distPolicy = { worker: { rules: {} }, master: { rules: { image: { canEdit: true } } } };
      vm.workerContext.hybridWorkloadModel.value.spec.image = "worker";
      vm.handleNextStep();
      const master = vm.masterContext.hybridWorkloadModel.value;
      expect(master.spec.image).not.toBe("worker");

      master.spec.image = "custom";
      vm.onBack();
      vm.workerContext.hybridWorkloadModel.value.spec.terminationGracePeriodSeconds = 45;
      vm.handleNextStep();
      expect(master.spec).toMatchObject({ image: "custom", terminationGracePeriodSeconds: 45 });
    });

    it("initMasterModel - should set masterSpecSameAsWorker to undefined", async () => {
      wrapper.vm.initMasterModel();
      expect(wrapper.vm.workerContext.hybridWorkloadModel.value.masterSpecSameAsWorker).toBe(undefined);
    });

    it("updateMasterSpec - should update only the master spec", async () => {
      const updatedMasterSpec = {
        terminationGracePeriodSeconds: 10,
        autoDeletionTimeAfterCompletionSeconds: 10,
        backoffLimit: 10,
      };

      wrapper.vm.updateMasterSpec(updatedMasterSpec);

      // Verify master spec is updated
      expect(wrapper.vm.masterContext.hybridWorkloadModel.value.spec?.terminationGracePeriodSeconds).toBe(
        updatedMasterSpec.terminationGracePeriodSeconds,
      );
      expect(wrapper.vm.masterContext.hybridWorkloadModel.value.spec?.autoDeletionTimeAfterCompletionSeconds).toBe(
        updatedMasterSpec.autoDeletionTimeAfterCompletionSeconds,
      );
      expect(wrapper.vm.masterContext.hybridWorkloadModel.value.spec?.backoffLimit).toBe(updatedMasterSpec.backoffLimit);
    });

    it("redirectToPrevRoute - invoking should clear all form states", async () => {
      const patchedState = {
        workloadModel: {
          projectId: "333",
          name: "from-store-tr",
          clusterId: "12312312",
          spec: { distributedFramework: "TensorFlow" as DistributedFramework },
        } as IUISuperWorkloadCreationRequest,
      };

      trainingStore.$patch({
        distributedMasterFlatFormState: patchedState,
        distributedWorkerFlatFormState: patchedState,
        distFlatFromContext: { fromCopyId: "some-id", templateId: null },
      });

      const clearFormStatesSpy = vi.spyOn(wrapper.vm, "clearFormState");
      wrapper.vm.redirectToPrevRoute();
      expect(clearFormStatesSpy).toHaveBeenCalled();
      expect(trainingStore.distFlatFromContext.fromCopyId).toBe(null);
      expect(trainingStore.distributedMasterFlatFormState).toBe(null);
      expect(trainingStore.distributedWorkerFlatFormState).toBe(null);
    });

    it("onBack - should handle back button correctly", () => {
      wrapper.vm.onBack();
      expect(wrapper.vm.wizardLayout.activeStep.value).toBe("Worker");
      expect(wrapper.vm.wizardLayout.steps.value[0].done).toBe(false);
    });
  });
});
