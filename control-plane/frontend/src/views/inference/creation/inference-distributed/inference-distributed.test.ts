/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, it, expect, vi, beforeEach } from "vitest";
import { mount, flushPromises, type VueWrapper } from "@vue/test-utils";
import { Quasar } from "quasar";
import { ref } from "vue";
import InferenceDistributed from "./inference-distributed.vue";
import { EDistributedInferenceType } from "./inference-distributed.model";
import { EServerType } from "@/models/inference.model";
import { UidGidSource, WorkloadDesiredPhase } from "@/swagger-models/workloads-client";
import { inferenceService } from "@/services/control-plane/inference.service/inference.service";

// eslint-disable-next-line @typescript-eslint/no-explicit-any
type AnyWrapper = VueWrapper<any>;

/**
 * Unit tests for the continueToWorkers method in inference-distributed.vue
 *
 * These tests mount the actual component and test the continueToWorkers method directly.
 */

// Mock stores
vi.mock("@/stores/app.store", () => ({
  useAppStore: () => ({
    isPageLoading: false,
    setPageLoading: vi.fn(),
    setFallback: vi.fn(),
  }),
}));

const mockSaveDistributedFormState = vi.fn();
const mockGetDistributedState = vi.fn(() => null);

vi.mock("@/stores/inference.store", () => ({
  useInferenceStore: () => ({
    getDistributedState: mockGetDistributedState,
    saveDistributedFormState: mockSaveDistributedFormState,
    clearDistributedFormState: vi.fn(),
    clearInferenceFormUIState: vi.fn(),
    clearPresetFormModel: vi.fn(),
  }),
}));

vi.mock("@/stores/cluster.store", () => ({
  useClusterStore: () => ({
    isClusterVersionSufficient: vi.fn(() => true),
    clusterList: [],
    setSelectedClusterById: vi.fn(),
  }),
}));

vi.mock("@/stores/auth.store", () => ({
  useAuthStore: () => ({ tenant: { id: 1 } }),
}));

vi.mock("@/stores/data-source.store", () => ({
  useDataSourceStore: () => ({}),
}));

vi.mock("@/stores/workload.store", () => ({
  useWorkloadStore: () => ({ setWorkloadAdded: vi.fn() }),
}));

// Mock services
vi.mock("@/services/control-plane/credential.service/credential.service", () => ({
  credentialService: { listSecrets: vi.fn(() => Promise.resolve({ entries: [] })) },
}));

vi.mock("@/services/control-plane/org-unit.service/org-unit.service", () => ({
  orgUnitService: { getProjectById: vi.fn(() => Promise.resolve({})) },
}));

vi.mock("@/services/infra/router.service/router.service", () => ({
  requestToLeave: vi.fn(() => Promise.resolve(true)),
}));

vi.mock("@/services/cluster/workload.service/workload.service", () => ({
  workloadService: { getDefaultPreemptibilityByType: vi.fn() },
}));

vi.mock("@/services/control-plane/inference.service/inference.service", () => ({
  inferenceService: { createDistributedInference: vi.fn() },
}));

// Mock composables
interface MockWorkloadModel {
  clusterId: string;
  projectId: string;
  name: string;
  spec: {
    leader?: Record<string, unknown>;
    worker?: Record<string, unknown>;
    workers?: number;
    replicas?: number;
    nodePools?: string[];
    servingPort?: { protocol: string; container: number };
  };
}

const mockLeaderModel = ref<MockWorkloadModel>({
  clusterId: "cluster-1",
  projectId: "project-1",
  name: "my-workload",
  spec: {
    leader: {
      compute: { cpuCoreRequest: 4, gpuDevicesRequest: 2 },
      image: "leader-image:latest",
    },
    nodePools: ["pool-1", "pool-2"],
  },
});

const mockWorkerModel = ref<MockWorkloadModel>({
  clusterId: "old-cluster",
  projectId: "old-project",
  name: "old-name",
  spec: {
    worker: {
      compute: { cpuCoreRequest: 1, gpuDevicesRequest: 0 },
      image: "worker-image:v1",
    },
    nodePools: [],
  },
});

const mockCreateSectionsClearedStates = vi.fn();

vi.mock("@/composables/use-hybrid-templates.composable", () => ({
  useHybridTemplates: vi.fn((formType: string) => {
    if (formType === "distributedInferenceLeader") {
      return {
        hybridWorkloadModel: mockLeaderModel,
        selectedTemplates: ref({}),
        createSectionsClearedStates: vi.fn(),
        closeDrawer: vi.fn(),
      };
    }
    return {
      hybridWorkloadModel: mockWorkerModel,
      selectedTemplates: ref({}),
      createSectionsClearedStates: mockCreateSectionsClearedStates,
      closeDrawer: vi.fn(),
    };
  }),
}));

vi.mock("@/composables/helpers/use-hybrid-templates.mapper", () => ({
  EHybridFormTypes: {
    DistributedInferenceLeader: "distributedInferenceLeader",
    DistributedInferenceWorker: "distributedInferenceWorker",
  },
}));

const mockMarkStepComplete = vi.fn();
const mockNextStep = vi.fn();

vi.mock("@/composables/use-wizard-layout.composable", () => ({
  useWizardLayout: () => ({
    steps: ref([]),
    activeStep: ref("Leader"),
    markStepComplete: mockMarkStepComplete,
    markStepIncomplete: vi.fn(),
    nextStep: mockNextStep,
    previousStep: vi.fn(),
    goToStep: vi.fn(),
  }),
}));

vi.mock("@/composables/use-environment-variables-section.composable", () => ({
  useEnvironmentVariablesSection: () => ({
    environmentVariablesSourceValueOptions: ref([]),
    loadSourceValueOptions: vi.fn(() => Promise.resolve()),
  }),
}));

vi.mock("@/composables/use-workload-priorities.composable", () => ({
  useWorkloadPriorities: () => ({
    workloadPriorities: ref([]),
    loadWorkloadPriorities: vi.fn(() => Promise.resolve()),
    loadDefaultWorkloadPriority: vi.fn(() => Promise.resolve()),
    supportPriorityClass: false,
  }),
}));

// Mock vue-router
vi.mock("vue-router", () => ({
  useRoute: () => ({
    query: { clusterId: "cluster-1", projectId: "project-1" },
  }),
}));

describe("inference-distributed.vue", () => {
  describe("continueToWorkers", () => {
    let wrapper: AnyWrapper;

    const createWrapper = () => {
      return mount(InferenceDistributed, {
        global: {
          plugins: [Quasar],
          stubs: {
            "runai-wizard-layout": {
              template: "<div><slot /></div>",
            },
            "notification-alert-bar": true,
            "inference-distributed-leader-form": true,
            "inference-distributed-worker-form": true,
            "inference-distributed-workload-setup": true,
          },
          mocks: {
            $router: { push: vi.fn(), replace: vi.fn() },
            $route: { query: { clusterId: "cluster-1", projectId: "project-1" } },
            $q: { notify: vi.fn() },
          },
        },
      });
    };

    beforeEach(() => {
      vi.clearAllMocks();
      vi.mocked(inferenceService.createDistributedInference).mockResolvedValue({
        name: "created-inference",
        requestedName: "created-inference",
        workloadId: "inference-id",
        createdBy: "user",
        createdAt: "2026-09-01T00:00:00Z",
        desiredPhase: WorkloadDesiredPhase.Running,
        clusterId: "cluster-1",
        projectId: "project-1",
        spec: {},
      });

      // Reset mock models
      mockLeaderModel.value = {
        clusterId: "cluster-1",
        projectId: "project-1",
        name: "my-workload",
        spec: {
          leader: {
            compute: { cpuCoreRequest: 4, gpuDevicesRequest: 2 },
            image: "leader-image:latest",
          },
          nodePools: ["pool-1", "pool-2"],
        },
      };

      mockWorkerModel.value = {
        clusterId: "old-cluster",
        projectId: "old-project",
        name: "old-name",
        spec: {
          worker: {
            compute: { cpuCoreRequest: 1, gpuDevicesRequest: 0 },
            image: "worker-image:v1",
          },
          nodePools: [],
        },
      };
    });

    it.each([
      [UidGidSource.FromIdpToken, UidGidSource.FromIdpToken],
      [UidGidSource.FromIdpToken, UidGidSource.Custom],
      [UidGidSource.Custom, UidGidSource.FromIdpToken],
    ])("submits leader=%s and worker=%s through the real serializer", async (leaderSource, workerSource) => {
      wrapper = createWrapper();
      await flushPromises();
      const identity = { runAsUid: 2001, runAsGid: 2002, supplementalGroups: "2003,2004" };
      mockLeaderModel.value.spec.servingPort = { protocol: "http", container: 8080 };
      mockLeaderModel.value.spec.leader = {
        ...mockLeaderModel.value.spec.leader,
        security: { uidGidSource: leaderSource, ...identity },
      };
      mockWorkerModel.value.spec.worker = {
        ...mockWorkerModel.value.spec.worker,
        security: { uidGidSource: workerSource, ...identity },
      };
      const before = JSON.stringify([mockLeaderModel.value, mockWorkerModel.value]);

      await wrapper.vm.createInference();

      expect(inferenceService.createDistributedInference).toHaveBeenCalledOnce();
      const request = JSON.parse(
        JSON.stringify(vi.mocked(inferenceService.createDistributedInference).mock.calls[0][0]),
      );
      expect(request.spec.leader.security).toEqual({
        uidGidSource: leaderSource,
        ...(leaderSource === UidGidSource.FromIdpToken ? {} : identity),
      });
      expect(request.spec.worker.security).toEqual({
        uidGidSource: workerSource,
        ...(workerSource === UidGidSource.FromIdpToken ? {} : identity),
      });
      expect(JSON.stringify([mockLeaderModel.value, mockWorkerModel.value])).toBe(before);
      wrapper.unmount();
    });

    describe("parseServerType", () => {
      it("accepts a valid server type", () => {
        wrapper = createWrapper();

        expect(wrapper.vm.parseServerType(EServerType.Nim)).toBe(EServerType.Nim);
      });

      it("uses the first value when the query parameter is repeated", () => {
        wrapper = createWrapper();

        expect(wrapper.vm.parseServerType([EServerType.Nim, EServerType.Custom])).toBe(EServerType.Nim);
      });

      it("rejects an unknown server type", () => {
        wrapper = createWrapper();

        expect(wrapper.vm.parseServerType("unknown")).toBeUndefined();
      });
    });

    describe("when policy is null or undefined", () => {
      it("should copy leader data to worker when policy is null", async () => {
        wrapper = createWrapper();
        await flushPromises();

        // Set policy to null
        wrapper.vm.policy = null;

        await wrapper.vm.continueToWorkers();

        expect(wrapper.vm.hasPolicyMismatch).toBe(false);
        expect(mockWorkerModel.value.spec.worker).toEqual(mockLeaderModel.value.spec.leader);
      });

      it("should copy leader data to worker when policy is undefined", async () => {
        wrapper = createWrapper();
        await flushPromises();

        // Set policy to undefined
        wrapper.vm.policy = undefined;

        await wrapper.vm.continueToWorkers();

        expect(wrapper.vm.hasPolicyMismatch).toBe(false);
        expect(mockWorkerModel.value.spec.worker).toEqual(mockLeaderModel.value.spec.leader);
      });
    });

    describe("when no worker policy exists", () => {
      it("should copy leader data to worker when worker policy is missing", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.policy = {
          master: { defaults: { compute: { cpuCoreRequest: 2 } } },
        };

        await wrapper.vm.continueToWorkers();

        expect(wrapper.vm.hasPolicyMismatch).toBe(false);
        expect(mockWorkerModel.value.spec.worker).toEqual(mockLeaderModel.value.spec.leader);
      });

      it("should copy leader data to worker when worker has empty policy", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.policy = {
          master: { defaults: { compute: { cpuCoreRequest: 2 } } },
          worker: {},
        };

        await wrapper.vm.continueToWorkers();

        expect(wrapper.vm.hasPolicyMismatch).toBe(false);
        expect(mockWorkerModel.value.spec.worker).toEqual(mockLeaderModel.value.spec.leader);
      });
    });

    describe("when policies are equal", () => {
      it("should copy leader data to worker when defaults and rules are equal", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.policy = {
          worker: {
            defaults: {
              leader: { compute: { cpuCoreRequest: 2 } },
              worker: { compute: { cpuCoreRequest: 2 } },
            },
            rules: {
              leader: { compute: { cpuCoreRequest: { min: 1, max: 10 } } },
              worker: { compute: { cpuCoreRequest: { min: 1, max: 10 } } },
            },
          },
        };

        await wrapper.vm.continueToWorkers();

        expect(wrapper.vm.hasPolicyMismatch).toBe(false);
        expect(mockWorkerModel.value.spec.worker).toEqual(mockLeaderModel.value.spec.leader);
      });
    });

    describe("when copy flow (isCopyFlow is true)", () => {
      it("keeps the copied worker without a policy notice when both policies match", async () => {
        wrapper = createWrapper();
        await flushPromises();
        wrapper.vm.isCopyFlow = true;
        wrapper.vm.policy = { worker: { defaults: { leader: {}, worker: {} } } };
        mockLeaderModel.value.spec.worker = { image: "copied-worker" };

        await wrapper.vm.continueToWorkers();

        expect(mockWorkerModel.value.spec.worker).toEqual({ image: "copied-worker" });
        expect(wrapper.vm.hasPolicyMismatch).toBe(false);
      });

      it("should NOT copy leader spec into worker spec (do not overwrite worker with leader)", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.policy = null;
        wrapper.vm.isCopyFlow = true;

        await wrapper.vm.continueToWorkers();

        expect(mockWorkerModel.value.spec.worker).not.toEqual(mockLeaderModel.value.spec.leader);
      });

      it("should still copy shared fields (clusterId, projectId, name, nodePools) in copy flow", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.isCopyFlow = true;

        await wrapper.vm.continueToWorkers();

        expect(mockWorkerModel.value.clusterId).toBe("cluster-1");
        expect(mockWorkerModel.value.projectId).toBe("project-1");
        expect(mockWorkerModel.value.name).toBe("my-workload");
        expect(mockWorkerModel.value.spec.nodePools).toEqual(["pool-1", "pool-2"]);
      });
    });

    describe("when policies are NOT equal", () => {
      it.each([true, false])(
        "describes the policy difference without claiming a reset (copy=%s)",
        async (isCopyFlow) => {
          wrapper = createWrapper();
          await flushPromises();
          wrapper.vm.isCopyFlow = isCopyFlow;
          wrapper.vm.policy = { worker: { defaults: { worker: { compute: { cpuMemoryRequest: "750M" } } } } };
          await wrapper.vm.continueToWorkers();
          mockWorkerModel.value.spec.worker = { compute: { cpuMemoryRequest: "1500M" } };
          wrapper.vm.onBackToLeader();
          await wrapper.vm.continueToWorkers();

          expect(mockWorkerModel.value.spec.worker?.compute).toMatchObject({ cpuMemoryRequest: "1500M" });
          expect(wrapper.vm.hasPolicyMismatch).toBe(true);
          expect(wrapper.vm.policyMismatchMessage).toBe(
            "Different policies apply to the leader and workers. Review the worker settings before continuing.",
          );
        },
      );

      it("should NOT copy spec.leader to spec.worker and set hasPolicyMismatch to true when defaults differ", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.policy = {
          worker: {
            defaults: {
              leader: { compute: { cpuCoreRequest: 2 } },
              worker: { compute: { cpuCoreRequest: 8 } },
            },
            rules: { leader: {}, worker: {} },
          },
        };

        await wrapper.vm.continueToWorkers();

        expect(wrapper.vm.hasPolicyMismatch).toBe(true);
        // spec.worker should NOT be copied from spec.leader
        expect(mockWorkerModel.value.spec.worker).not.toEqual(mockLeaderModel.value.spec.leader);
        // But shared fields ARE copied
        expect(mockWorkerModel.value.clusterId).toBe(mockLeaderModel.value.clusterId);
        expect(mockWorkerModel.value.spec.nodePools).toEqual(mockLeaderModel.value.spec.nodePools);
      });

      it("should NOT copy spec.leader to spec.worker and set hasPolicyMismatch to true when rules differ", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.policy = {
          worker: {
            defaults: { leader: {}, worker: {} },
            rules: {
              leader: { compute: { cpuCoreRequest: { min: 1, max: 10 } } },
              worker: { compute: { cpuCoreRequest: { min: 5, max: 50 } } },
            },
          },
        };

        await wrapper.vm.continueToWorkers();

        expect(wrapper.vm.hasPolicyMismatch).toBe(true);
        expect(mockWorkerModel.value.spec.worker).not.toEqual(mockLeaderModel.value.spec.leader);
      });
    });

    describe("returning to the leader", () => {
      it("retains edited worker resources and count in the review, saved form and submitted request", async () => {
        wrapper = createWrapper();
        await flushPromises();
        const leader = {
          image: "leader-image:latest",
          gpuType: "NVIDIA-A100-SXM4-40GB",
          compute: {
            gpuDevicesRequest: 2,
            gpuRequestType: "memory",
            gpuMemoryRequest: "10000M",
            cpuMemoryRequest: "1000M",
            cpuMemoryLimit: "2000M",
          },
        };
        const worker = {
          image: "worker-image:v1",
          gpuType: "NVIDIA-A100-SXM4-80GB",
          compute: {
            gpuDevicesRequest: 1,
            gpuRequestType: "memory",
            gpuMemoryRequest: "20000M",
            gpuMemoryLimit: "25000M",
            cpuMemoryRequest: "1000M",
            cpuMemoryLimit: "1000M",
          },
        };
        Object.assign(mockLeaderModel.value.spec, {
          leader,
          workers: 1,
          servingPort: { protocol: "http", container: 8080 },
        });
        await wrapper.vm.continueToWorkers();
        wrapper.vm.updateWorkerSpec({ ...mockWorkerModel.value.spec, workers: 3, worker });
        wrapper.vm.continueToWorkloadSetup();
        wrapper.vm.onWorkloadSetupModelChanged({ replicas: 2 });
        wrapper.vm.onBackToWorkers();
        wrapper.vm.onBackToLeader();
        mockLeaderModel.value.spec.nodePools = ["pool-2"];
        await wrapper.vm.continueToWorkers();

        const expected = { leader, worker, workers: 3, replicas: 2, nodePools: ["pool-2"] };
        expect(wrapper.vm.summarySpec).toMatchObject(expected);
        expect(wrapper.vm.workloadSetupModel).toMatchObject({ workers: 3, workerCompute: worker.compute, replicas: 2 });
        expect(mockSaveDistributedFormState.mock.lastCall?.[0].worker.workloadModel.spec).toMatchObject({
          worker,
          workers: 3,
          nodePools: ["pool-2"],
        });
        expect(wrapper.vm.hasPolicyMismatch).toBe(false);

        await wrapper.vm.createInference();
        expect(vi.mocked(inferenceService.createDistributedInference).mock.calls[0][0].spec).toMatchObject(expected);
      });

      it("inherits changed leader defaults for untouched workers while keeping a separately entered count", async () => {
        wrapper = createWrapper();
        await flushPromises();
        mockLeaderModel.value.spec.workers = 1;
        await wrapper.vm.continueToWorkers();
        mockWorkerModel.value.spec.workers = 4;
        wrapper.vm.onBackToLeader();
        mockLeaderModel.value.spec.leader = { image: "leader:v2", compute: { gpuDevicesRequest: 3 } };
        await wrapper.vm.continueToWorkers();

        expect(mockWorkerModel.value.spec.workers).toBe(4);
        expect(mockWorkerModel.value.spec.worker).toEqual(mockLeaderModel.value.spec.leader);
        expect(mockWorkerModel.value.spec.worker?.compute).not.toBe(mockLeaderModel.value.spec.leader?.compute);
      });

      it("keeps a selected worker asset even when its values originally matched the leader", async () => {
        wrapper = createWrapper();
        await flushPromises();
        await wrapper.vm.continueToWorkers();
        wrapper.vm.workerContext.selectedTemplates.value["compute-resource"] = { id: "worker-preset" };
        wrapper.vm.onBackToLeader();
        mockLeaderModel.value.spec.leader = { compute: { gpuDevicesRequest: 3 } };
        await wrapper.vm.continueToWorkers();

        expect(mockWorkerModel.value.spec.worker?.compute).toMatchObject({ gpuDevicesRequest: 2 });
      });

      it.each(["copy", "different policies"])("preserves worker edits for %s", async (flow) => {
        wrapper = createWrapper();
        await flushPromises();
        wrapper.vm.isCopyFlow = flow === "copy";
        if (!wrapper.vm.isCopyFlow) {
          wrapper.vm.policy = { worker: { defaults: { worker: { compute: { gpuDevicesRequest: 2 } } } } };
        }
        mockLeaderModel.value.spec.worker = { image: "initial-worker" };
        await wrapper.vm.continueToWorkers();
        expect(mockWorkerModel.value.spec.worker).toEqual({ image: "initial-worker" });
        mockWorkerModel.value.spec.worker = { image: "edited-worker" };
        wrapper.vm.onBackToLeader();
        await wrapper.vm.continueToWorkers();

        expect(mockWorkerModel.value.spec.worker).toEqual({ image: "edited-worker" });
      });
    });

    describe("returning from nested asset creation", () => {
      const restoreSavedForm = async () => {
        const saved = mockSaveDistributedFormState.mock.lastCall?.[0];
        wrapper.unmount();
        wrapper = createWrapper();
        await flushPromises();
        wrapper.vm.loadFormState(saved);
      };

      it("restores the worker default and the shared preemptibility lock before leaving the leader", async () => {
        wrapper = createWrapper();
        await flushPromises();
        const worker = { compute: { cpuMemoryRequest: "750M", gpuDevicesRequest: 1 } };
        mockLeaderModel.value.spec.worker = worker;
        mockWorkerModel.value.spec = {};
        wrapper.vm.policy = {
          worker: {
            defaults: { worker },
            rules: { preemptibility: { canEdit: false } },
          },
        };
        wrapper.vm.saveFormState();
        wrapper.vm.policy.worker.rules.preemptibility.canEdit = true;
        await restoreSavedForm();

        expect(wrapper.vm.policyData.distributedPolicy.worker?.rules.preemptibility.canEdit).toBe(false);
        await wrapper.vm.continueToWorkers();
        expect(mockWorkerModel.value.spec.worker).toEqual(worker);
        expect(wrapper.vm.hasPolicyMismatch).toBe(true);
      });

      it("restores a worker-only memory lock and policy notice without resetting the edited count", async () => {
        wrapper = createWrapper();
        await flushPromises();
        const rules = { worker: { compute: { cpuMemoryRequest: { canEdit: false } } } };
        wrapper.vm.policy = { worker: { rules } };
        mockLeaderModel.value.spec.worker = { compute: { cpuMemoryRequest: "750M" } };
        await wrapper.vm.continueToWorkers();
        mockWorkerModel.value.spec.workers = 3;
        wrapper.vm.saveFormState();
        await restoreSavedForm();

        expect(wrapper.vm.policyData.distributedPolicy.worker?.rules).toEqual(rules);
        expect(wrapper.vm.hasPolicyMismatch).toBe(true);
        expect(wrapper.vm.summarySpec).toMatchObject({ workers: 3, worker: { compute: { cpuMemoryRequest: "750M" } } });
      });

      it("restores each role's selected assets and protects a worker preset matching the original leader", async () => {
        wrapper = createWrapper();
        await flushPromises();
        const defaults = { compute: { gpuDevicesRequest: 2 } };
        wrapper.vm.policy = { worker: { defaults: { leader: defaults, worker: defaults } } };
        wrapper.vm.leaderContext.selectedTemplates.value.environment = { id: "leader-env" };
        await wrapper.vm.continueToWorkers();
        wrapper.vm.workerContext.selectedTemplates.value["compute-resource"] = { id: "worker-preset" };
        wrapper.vm.saveFormState();
        await restoreSavedForm();

        expect(wrapper.vm.hasPolicyMismatch).toBe(false);
        expect(wrapper.vm.leaderContext.selectedTemplates.value.environment?.id).toBe("leader-env");
        expect(wrapper.vm.workerContext.selectedTemplates.value["compute-resource"]?.id).toBe("worker-preset");
        wrapper.vm.onBackToLeader();
        mockLeaderModel.value.spec.leader = { compute: { gpuDevicesRequest: 4 } };
        await wrapper.vm.continueToWorkers();
        expect(mockWorkerModel.value.spec.worker?.compute).toMatchObject({ gpuDevicesRequest: 2 });
      });

      it("still inherits a changed leader with no policy or selected worker preset", async () => {
        wrapper = createWrapper();
        await flushPromises();
        wrapper.vm.policy = null;
        await wrapper.vm.continueToWorkers();
        await restoreSavedForm();
        wrapper.vm.onBackToLeader();
        mockLeaderModel.value.spec.leader = { compute: { gpuDevicesRequest: 4 } };
        await wrapper.vm.continueToWorkers();

        expect(wrapper.vm.hasPolicyMismatch).toBe(false);
        expect(mockWorkerModel.value.spec.worker).toEqual(mockLeaderModel.value.spec.leader);
      });
    });

    describe("shared fields always copied", () => {
      it("should always copy clusterId from leader to worker", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.policy = {
          worker: {
            defaults: {
              leader: { compute: { cpuCoreRequest: 2 } },
              worker: { compute: { cpuCoreRequest: 8 } },
            },
          },
        };

        await wrapper.vm.continueToWorkers();

        expect(mockWorkerModel.value.clusterId).toBe("cluster-1");
      });

      it("should always copy projectId from leader to worker", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.policy = {
          worker: {
            defaults: {
              leader: { compute: { cpuCoreRequest: 2 } },
              worker: { compute: { cpuCoreRequest: 8 } },
            },
          },
        };

        await wrapper.vm.continueToWorkers();

        expect(mockWorkerModel.value.projectId).toBe("project-1");
      });

      it("should always copy name from leader to worker", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.policy = {
          worker: {
            defaults: {
              leader: { compute: { cpuCoreRequest: 2 } },
              worker: { compute: { cpuCoreRequest: 8 } },
            },
          },
        };

        await wrapper.vm.continueToWorkers();

        expect(mockWorkerModel.value.name).toBe("my-workload");
      });

      it("should always copy nodePools from leader to worker", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.policy = {
          worker: {
            defaults: {
              leader: { compute: { cpuCoreRequest: 2 } },
              worker: { compute: { cpuCoreRequest: 8 } },
            },
          },
        };

        await wrapper.vm.continueToWorkers();

        expect(mockWorkerModel.value.spec.nodePools).toEqual(["pool-1", "pool-2"]);
      });
    });

    describe("side effects", () => {
      it("should always mark Leader step as complete", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.policy = null;

        await wrapper.vm.continueToWorkers();

        expect(mockMarkStepComplete).toHaveBeenCalledWith(EDistributedInferenceType.Leader);
      });

      it("should always call nextStep on wizard layout", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.policy = null;

        await wrapper.vm.continueToWorkers();

        expect(mockNextStep).toHaveBeenCalledTimes(1);
      });

      it("should call all side effects even when policy mismatch occurs", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.policy = {
          worker: {
            defaults: {
              leader: { compute: { cpuCoreRequest: 2 } },
              worker: { compute: { cpuCoreRequest: 8 } },
            },
          },
        };

        await wrapper.vm.continueToWorkers();

        expect(mockMarkStepComplete).toHaveBeenCalledWith(EDistributedInferenceType.Leader);
        expect(mockNextStep).toHaveBeenCalledTimes(1);
      });

      it("should save form state with isCopyFlow so copy flow is persisted across navigation", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.isCopyFlow = true;
        wrapper.vm.policy = null;

        await wrapper.vm.continueToWorkers();

        expect(mockSaveDistributedFormState).toHaveBeenCalledWith(expect.objectContaining({ isCopyFlow: true }));
      });
    });

    describe("deep copy verification", () => {
      it("should create a deep copy of leader data (not reference)", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.policy = null;

        await wrapper.vm.continueToWorkers();

        // Modify the original leader spec after copying
        mockLeaderModel.value.spec.leader = { compute: { cpuCoreRequest: 999 } };

        // Worker spec should not be affected
        expect(mockWorkerModel.value.spec.worker).not.toEqual(mockLeaderModel.value.spec.leader);
      });

      it("should copy entire workload model structure when shouldCopyLeaderToWorker is true", async () => {
        mockLeaderModel.value = {
          clusterId: "cluster-1",
          projectId: "project-1",
          name: "my-workload",
          spec: {
            leader: {
              compute: { cpuCoreRequest: 4, gpuDevicesRequest: 2 },
              image: "test-image",
              environment: { variables: [{ name: "VAR1", value: "value1" }] },
            },
            nodePools: ["pool-1"],
          },
        };

        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.policy = null;

        await wrapper.vm.continueToWorkers();

        expect(mockWorkerModel.value.spec.worker).toEqual({
          compute: { cpuCoreRequest: 4, gpuDevicesRequest: 2 },
          image: "test-image",
          environment: { variables: [{ name: "VAR1", value: "value1" }] },
        });
      });

      it("should always copy model structure even when policies mismatch", async () => {
        wrapper = createWrapper();
        await flushPromises();

        wrapper.vm.policy = {
          worker: {
            defaults: {
              leader: { compute: { cpuCoreRequest: 2 } },
              worker: { compute: { cpuCoreRequest: 8 } },
            },
          },
        };

        await wrapper.vm.continueToWorkers();

        // Model structure is copied (includes spec.leader from leader)
        expect(mockWorkerModel.value.spec.leader).toEqual(mockLeaderModel.value.spec.leader);
      });
    });
  });
});
