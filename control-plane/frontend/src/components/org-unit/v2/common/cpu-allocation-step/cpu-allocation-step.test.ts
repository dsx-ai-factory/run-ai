/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createTestingPinia } from "@pinia/testing";
import { Notify, Quasar } from "quasar";
import CpuAllocationStep from "./cpu-allocation-step.vue";
import { CpuQuotaInput } from "@/components/org-unit/v2/common/cpu-quota-input";
import { CpuMemoryQuotaInput } from "@/components/org-unit/v2/common/cpu-memory-quota-input";
import { QuotaInput } from "@/components/org-unit/v2/common/quota-input";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { EQuotaInputState } from "@/models/org-unit.model";
import { EQuotaEntity } from "@/models/resource.model";
import { Units, type AggregatedResources, type Resources } from "@/swagger-models/org-unit-service-client";

vi.mock("@/services/control-plane/org-unit.service/org-unit.service", () => ({
  orgUnitService: {
    batchPatchDepartmentNodePoolResources: vi.fn(),
    batchPatchProjectNodePoolResources: vi.fn(),
    getDepartmentNodePoolResources: vi.fn(),
    getProjectNodePoolResources: vi.fn(),
    nodePoolResourcesWritesSettled: vi.fn(),
  },
}));

const POOL = { id: "pool-1", name: "default" };
const resource = (overrides: Partial<Resources> = {}): Resources =>
  ({
    nodePool: POOL,
    gpu: { deserved: 2, limit: -1, overQuotaWeight: 2 },
    cpu: { deserved: 4000, limit: 8000, overQuotaWeight: 3 },
    memory: { deserved: 1024, limit: 2048, overQuotaWeight: 3, units: Units.Mb },
    ...overrides,
  }) as Resources;

let wrapper: VueWrapper;

const mountStep = async (props: Record<string, unknown> = {}, overSubscription = false) => {
  wrapper = mount(CpuAllocationStep, {
    props: {
      orgUnitId: "dep-1",
      nodePoolId: POOL.id,
      nodePoolName: POOL.name,
      resources: [resource()],
      ...props,
    },
    global: {
      plugins: [
        [Quasar, { plugins: { Notify } }],
        createTestingPinia({
          createSpy: vi.fn,
          initialState: {
            Setting: { settings: new Map(), limitQuotaOverSubscription: { value: overSubscription } },
          },
        }),
      ],
    },
  });
  await flushPromises();
};

const cpuInput = () => wrapper.findComponent(CpuQuotaInput);
const memoryInput = () => wrapper.findComponent(CpuMemoryQuotaInput);
const step = () =>
  wrapper.vm as unknown as { save: () => Promise<void>; isDirty: boolean; savesInFooter: boolean; discard: () => void };
const setCpu = async (value: number | null) => {
  cpuInput().vm.$emit("update:model-value", value);
  await flushPromises();
};

// Unless a test says otherwise, the row as saved now is the one the step shows.
const savedRowPage = async () => {
  const saved = (wrapper.props() as { resources: Resources[] }).resources.find(
    (candidate) => candidate.nodePool?.id === POOL.id,
  );
  return {
    nodePoolResources: saved
      ? [{ orgUnitName: "vision", resources: { gpu: saved.gpu, cpu: saved.cpu, memory: saved.memory } }]
      : [],
  };
};
const latestRow = (resources: Partial<Resources>) => ({
  nodePoolResources: [{ resources: { ...resource(), ...resources } }],
});

describe("CpuAllocationStep", () => {
  beforeEach(() => {
    document.querySelectorAll(".q-notification").forEach((element) => element.remove());
    vi.mocked(orgUnitService.batchPatchDepartmentNodePoolResources)
      .mockReset()
      .mockResolvedValue({ failed: [], totalFailed: 0 } as never);
    vi.mocked(orgUnitService.getDepartmentNodePoolResources)
      .mockReset()
      .mockImplementation(savedRowPage as never);
    vi.mocked(orgUnitService.getProjectNodePoolResources)
      .mockReset()
      .mockImplementation(savedRowPage as never);
    vi.mocked(orgUnitService.nodePoolResourcesWritesSettled).mockReset().mockResolvedValue();
  });

  afterEach(() => wrapper?.unmount());

  it("shows the pool's saved CPU quota in cores and its memory quota in its unit", async () => {
    await mountStep();

    expect(wrapper.text()).toContain("Set the CPU quota for the department in the selected node pool");
    expect(cpuInput().props("modelValue")).toBe(4);
    expect(memoryInput().props()).toMatchObject({ modelValue: 1024, unit: Units.Mb });
    expect(step().isDirty).toBe(false);
  });

  it.each([null, -1])("shows a %s quota as unlimited", async (deserved) => {
    await mountStep({
      resources: [resource({ cpu: { deserved }, memory: { deserved, units: Units.Gb } } as Partial<Resources>)],
    });

    expect(cpuInput().props("modelValue")).toBeNull();
    expect(memoryInput().props()).toMatchObject({ modelValue: null, unit: Units.Gb });
  });

  it("keeps Save available without writing unchanged allocations", async () => {
    await mountStep();
    const save = wrapper.get('[aid="save-cpu-allocation"]');
    expect(save.attributes("disabled")).toBeUndefined();
    await save.trigger("click");
    await flushPromises();
    expect(orgUnitService.batchPatchDepartmentNodePoolResources).not.toHaveBeenCalled();
    expect(wrapper.emitted("saved")).toBeUndefined();
  });

  it("saves the CPU and memory quotas with unlimited limits while GPU over-quota is on", async () => {
    await mountStep();
    await setCpu(6);
    memoryInput().vm.$emit("update:unit", Units.Gb);
    memoryInput().vm.$emit("update:model-value", 3);
    await flushPromises();
    expect(step().isDirty).toBe(true);

    await wrapper.get('[aid="save-cpu-allocation"]').trigger("click");
    await flushPromises();

    expect(orgUnitService.batchPatchDepartmentNodePoolResources).toHaveBeenCalledWith(
      {
        patchRequests: [
          {
            orgUnitId: "dep-1",
            nodePoolId: POOL.id,
            resources: {
              cpu: { deserved: 6000, limit: -1 },
              memory: { deserved: 3, limit: -1, units: Units.Gb },
            },
          },
        ],
      },
      { resolveRowFailures: true },
    );
    expect(wrapper.emitted("saved")).toHaveLength(1);
    expect(document.querySelector(".q-notification__message")?.textContent).toBe("Department vision saved");
  });

  it("sends an unlimited quota as -1, since the server skips a null one", async () => {
    await mountStep();
    await setCpu(null);
    memoryInput().vm.$emit("update:model-value", -1);
    await flushPromises();

    await step().save();

    expect(orgUnitService.batchPatchDepartmentNodePoolResources).toHaveBeenCalledWith(
      {
        patchRequests: [
          expect.objectContaining({
            resources: {
              cpu: { deserved: -1, limit: -1 },
              memory: { deserved: -1, limit: -1, units: Units.Mb },
            },
          }),
        ],
      },
      { resolveRowFailures: true },
    );
  });

  it("treats what it saved as unchanged until its resources catch up", async () => {
    await mountStep();
    await setCpu(6);

    await step().save();
    await flushPromises();

    expect(step().isDirty).toBe(false);
    expect(cpuInput().props("modelValue")).toBe(6);
    expect(wrapper.get('[aid="save-cpu-allocation"]').attributes("disabled")).toBeUndefined();
  });

  it("keeps the edit and shows why when the server rejects it", async () => {
    vi.mocked(orgUnitService.batchPatchDepartmentNodePoolResources).mockResolvedValue({
      totalFailed: 1,
      failed: [{ message: "CPU quota exceeds the node pool's total" }],
    } as never);
    await mountStep();
    await setCpu(6);

    await expect(step().save()).rejects.toThrow("CPU quota exceeds the node pool's total");
    await flushPromises();

    expect(wrapper.get('[role="alert"]').text()).toBe("CPU quota exceeds the node pool's total");
    expect(step().isDirty).toBe(true);
    expect(wrapper.emitted("saved")).toBeUndefined();

    await setCpu(5);
    expect(wrapper.find('[role="alert"]').exists()).toBe(false);
  });

  it("doesn't measure the quota against a pool that reports no CPU cores", async () => {
    await mountStep({
      resources: [resource({ cpu: { deserved: -1 } } as Partial<Resources>)],
      nodePoolTotals: { [POOL.name]: { cpuCores: 0, memoryBytes: 0, totalGpus: 8 } },
    });

    expect(cpuInput().props("state")).toBe(EQuotaInputState.Default);
    expect(cpuInput().props("message")).toBe("");
    await setCpu(4);
    expect(cpuInput().props("state")).toBe(EQuotaInputState.Default);
  });

  it("warns when an unlimited quota meets a pool with a known CPU total", async () => {
    await mountStep({
      resources: [resource({ cpu: { deserved: -1 } } as Partial<Resources>)],
      nodePoolTotals: { [POOL.name]: { cpuCores: 64, memoryBytes: 0, totalGpus: 8 } },
    });

    expect(cpuInput().props("state")).toBe(EQuotaInputState.Warning);
    expect(cpuInput().props("message")).toContain("exceeds the node pool's total");
  });

  it("blocks saving a quota below what the department's projects are assigned", async () => {
    const subordinateResources = [
      { nodePool: POOL, cpu: { deserved: 8000 }, memory: { deserved: 0, units: Units.Mb } },
    ] as AggregatedResources[];
    await mountStep({ subordinateResources }, true);
    await setCpu(2);

    expect(cpuInput().props("state")).toBe(EQuotaInputState.Error);
    expect(wrapper.get('[aid="save-cpu-allocation"]').attributes("disabled")).toBeDefined();
    await expect(step().save()).rejects.toThrow();
    expect(orgUnitService.batchPatchDepartmentNodePoolResources).not.toHaveBeenCalled();
  });

  it("says why it can't save only while a value is invalid", async () => {
    const subordinateResources = [
      { nodePool: POOL, cpu: { deserved: 8000 }, memory: { deserved: 0, units: Units.Mb } },
    ] as AggregatedResources[];
    await mountStep(
      { resources: [resource({ cpu: { deserved: 10000, limit: -1, overQuotaWeight: 3 } })], subordinateResources },
      true,
    );
    const showInvalid = () => (wrapper.vm as unknown as { showInvalid: () => void }).showInvalid();

    showInvalid();
    await flushPromises();
    expect(wrapper.find("[role='alert']").exists()).toBe(false);

    await setCpu(2);
    showInvalid();
    await flushPromises();
    expect(wrapper.find("[role='alert']").text()).toBe("Fix the CPU quota before saving.");
  });

  it("takes newly saved values from its resources and discards edits back to them", async () => {
    await mountStep();
    await setCpu(6);
    step().discard();
    await flushPromises();
    expect(cpuInput().props("modelValue")).toBe(4);

    await wrapper.setProps({ resources: [resource({ cpu: { deserved: 6000, limit: 8000 } })] });
    expect(cpuInput().props("modelValue")).toBe(6);
    expect(step().isDirty).toBe(false);
  });

  it.each([
    { isOnlyNodePool: false, readOnly: false, savesInFooter: false, saveButton: true },
    { isOnlyNodePool: true, readOnly: false, savesInFooter: true, saveButton: false },
    { isOnlyNodePool: false, readOnly: true, savesInFooter: false, saveButton: false },
  ])(
    "saves from the footer only for a single editable node pool: single $isOnlyNodePool, read-only $readOnly",
    async ({ isOnlyNodePool, readOnly, savesInFooter, saveButton }) => {
      await mountStep({ isOnlyNodePool, readOnly });

      expect(step().savesInFooter).toBe(savesInFooter);
      expect(wrapper.find('[aid="save-cpu-allocation"]').exists()).toBe(saveButton);
      expect(cpuInput().vm.$attrs.disable).toBe(readOnly);
      expect(memoryInput().vm.$attrs.disable).toBe(readOnly);
    },
  );

  it("keeps the recommendation visible as one paragraph and doesn't take focus", async () => {
    await mountStep({
      resources: [resource({ cpu: { deserved: 50000, limit: -1, overQuotaWeight: 3 } })],
      nodePoolQuotaStatuses: [{ nodePoolName: POOL.name, allocatedNonPreemptible: { cpu: 10000 } }],
      nodePoolTotals: { [POOL.name]: { cpuCores: 192 } },
    });

    expect(cpuInput().props("state")).toBe(EQuotaInputState.Default);
    expect(cpuInput().props("message")).toBe(
      "Recommended: From 10 to 192. Non-preemptible workload usage: 10 cores. Node pool's total: 192 cores",
    );
    for (const input of [cpuInput(), memoryInput()]) {
      const quotaInput = input.findComponent(QuotaInput);
      expect(quotaInput.props("alwaysShowHint")).toBe(true);
      expect(quotaInput.props("autofocus")).toBe(false);
    }
  });

  it("names the memory unit MiB in its messages", async () => {
    await mountStep({
      resources: [resource({ memory: { deserved: 4096, limit: -1, overQuotaWeight: 3, units: Units.Mib } })],
      nodePoolTotals: { [POOL.name]: { memoryBytes: 2048 * 1048576 } },
    });

    expect(memoryInput().props("state")).toBe(EQuotaInputState.Warning);
    expect(memoryInput().props("message")).toContain("up to 2048 MiB.");
  });

  it("says 'for the department' with a single node pool", async () => {
    await mountStep({ isOnlyNodePool: true });

    expect(wrapper.text()).toContain("Set the CPU quota for the department");
    expect(wrapper.text()).not.toContain("in the selected node pool");
  });

  const sentResources = () =>
    vi.mocked(orgUnitService.batchPatchDepartmentNodePoolResources).mock.calls[0]?.[0].patchRequests[0]?.resources;

  it.each([
    { gpu: { deserved: 2, limit: 2 }, cpuLimit: 6000, memoryLimit: 3 },
    { gpu: { deserved: 2, limit: 1 }, cpuLimit: 6000, memoryLimit: 3 },
    { gpu: { deserved: 2, limit: 4 }, cpuLimit: -1, memoryLimit: -1 },
    { gpu: { deserved: 2, limit: null }, cpuLimit: -1, memoryLimit: -1 },
  ])("sends limits that follow GPU over-quota: GPU $gpu.deserved/$gpu.limit", async ({ gpu, cpuLimit, memoryLimit }) => {
    await mountStep({ resources: [resource({ gpu } as Partial<Resources>)] });
    await setCpu(6);
    memoryInput().vm.$emit("update:unit", Units.Gb);
    memoryInput().vm.$emit("update:model-value", 3);
    await flushPromises();

    await step().save();

    expect(sentResources()).toEqual({
      cpu: { deserved: 6000, limit: cpuLimit },
      memory: { deserved: 3, limit: memoryLimit, units: Units.Gb },
    });
  });

  it.each([
    { from: { deserved: 2, limit: 2 }, to: { deserved: 2, limit: -1 }, cpuLimit: -1, memoryLimit: -1 },
    { from: { deserved: 2, limit: -1 }, to: { deserved: 2, limit: 2 }, cpuLimit: 6000, memoryLimit: 4 },
  ])(
    "sends limits that follow a GPU maximum changed after the step opened: $from.limit → $to.limit",
    async ({ from, to, cpuLimit, memoryLimit }) => {
      await mountStep({ resources: [resource({ gpu: from })] });
      await wrapper.setProps({ resources: [resource({ gpu: to })] });
      await setCpu(6);
      memoryInput().vm.$emit("update:model-value", 4);
      await flushPromises();

      await step().save();

      expect(sentResources()).toEqual({
        cpu: { deserved: 6000, limit: cpuLimit },
        memory: { deserved: 4, limit: memoryLimit, units: Units.Mb },
      });
    },
  );

  it.each([
    { from: { deserved: 0, limit: 0 }, to: { deserved: 0, limit: -1 }, cpuLimit: -1, memoryLimit: -1 },
    { from: { deserved: 0, limit: -1 }, to: { deserved: 0, limit: 0 }, cpuLimit: 6000, memoryLimit: 4 },
  ])(
    "saves nothing until the latest GPU maximum loads, then sends limits for it: $from.limit → $to.limit",
    async ({ from, to, cpuLimit, memoryLimit }) => {
      await mountStep({ resources: [resource({ gpu: from })], resourcesPending: true });
      await setCpu(6);
      memoryInput().vm.$emit("update:model-value", 4);
      await flushPromises();

      await expect(step().save()).rejects.toThrow();
      expect(orgUnitService.batchPatchDepartmentNodePoolResources).not.toHaveBeenCalled();
      expect(wrapper.text()).toContain("Wait for the latest GPU allocation to load before saving.");

      await wrapper.setProps({ resources: [resource({ gpu: to })], resourcesPending: false });
      expect(wrapper.text()).not.toContain("Wait for the latest GPU allocation");
      await step().save();

      expect(sentResources()).toEqual({
        cpu: { deserved: 6000, limit: cpuLimit },
        memory: { deserved: 4, limit: memoryLimit, units: Units.Mb },
      });
    },
  );

  it("saves nothing and asks for a refresh when the latest GPU maximum couldn't load", async () => {
    await mountStep({ resourcesLoadFailed: true });
    await setCpu(6);

    await expect(step().save()).rejects.toThrow();
    expect(orgUnitService.batchPatchDepartmentNodePoolResources).not.toHaveBeenCalled();
    expect(wrapper.get('[aid="save-cpu-allocation"]').attributes("disabled")).toBeDefined();
    expect(wrapper.text()).toContain("The latest GPU allocation couldn't be loaded");
    expect(wrapper.text()).toContain("Try refreshing the page.");
    expect(wrapper.find('[aid="retry-cpu-allocation-resources"]').exists()).toBe(false);
  });

  it("sends an unlimited quota's limit as -1 even without GPU over-quota", async () => {
    await mountStep({ resources: [resource({ gpu: { deserved: 2, limit: 2 } } as Partial<Resources>)] });
    await setCpu(null);
    await step().save();

    expect(sentResources()?.cpu).toEqual({ deserved: -1, limit: -1 });
  });

  it("rounds cores to whole millicores", async () => {
    await mountStep();
    await setCpu(1.0005);
    await step().save();

    expect(sentResources()?.cpu?.deserved).toBe(1001);
  });

  it("rejects a CPU quota between -1 and 0", async () => {
    await mountStep();
    await setCpu(-0.5);

    expect(cpuInput().props("state")).toBe(EQuotaInputState.Error);
    await expect(step().save()).rejects.toThrow();
    expect(orgUnitService.batchPatchDepartmentNodePoolResources).not.toHaveBeenCalled();
  });

  it("rejects a fractional GB memory quota, which the server would truncate", async () => {
    await mountStep();
    memoryInput().vm.$emit("update:unit", Units.Gb);
    memoryInput().vm.$emit("update:model-value", 1.5);
    await flushPromises();

    expect(memoryInput().props("state")).toBe(EQuotaInputState.Error);
    expect(memoryInput().props("message")).toBe("Enter a whole number of GB, or switch to MB");
    expect(wrapper.get('[aid="save-cpu-allocation"]').attributes("disabled")).toBeDefined();
  });

  it("isn't dirty after switching the memory unit away and back", async () => {
    await mountStep();
    const select = () => memoryInput().findComponent({ name: "QSelect" });
    await select().vm.$emit("update:modelValue", Units.Gb);
    await flushPromises();
    expect(memoryInput().props()).toMatchObject({ modelValue: 1.024, unit: Units.Gb });

    await select().vm.$emit("update:modelValue", Units.Mb);
    await flushPromises();

    expect(memoryInput().props()).toMatchObject({ modelValue: 1024, unit: Units.Mb });
    expect(step().isDirty).toBe(false);
  });

  it("shows the node pool's total over the unlimited projects warning", async () => {
    const subordinateResources: AggregatedResources[] = [{ nodePool: POOL, cpu: { deserved: null } }];
    await mountStep({ subordinateResources, nodePoolTotals: { [POOL.name]: { cpuCores: 192 } } });
    await setCpu(5000);

    expect(cpuInput().props("state")).toBe(EQuotaInputState.Warning);
    expect(cpuInput().props("message")).toContain("exceeds the node pool's total");
  });

  it("falls back to MiB, as the server does, when the stored memory has no unit", async () => {
    await mountStep({ resources: [resource({ memory: { deserved: 1024 } } as Partial<Resources>)] });

    expect(memoryInput().props("unit")).toBe(Units.Mib);
    expect(step().isDirty).toBe(false);
  });

  it("shares one request between a save and a second save asked while it is in flight", async () => {
    let finishRequest: (result: unknown) => void = () => undefined;
    vi.mocked(orgUnitService.batchPatchDepartmentNodePoolResources).mockReturnValue(
      new Promise((resolve) => (finishRequest = resolve)) as never,
    );
    await mountStep();
    await setCpu(6);

    const fromCard = step().save();
    const fromDialog = step().save();
    finishRequest({ failed: [], totalFailed: 0 });
    await Promise.all([fromCard, fromDialog]);

    expect(orgUnitService.batchPatchDepartmentNodePoolResources).toHaveBeenCalledTimes(1);
    expect(wrapper.emitted("saved")).toHaveLength(1);
  });

  it("sends a new request for a save asked after the previous one finished", async () => {
    await mountStep();
    await setCpu(6);
    await step().save();
    await setCpu(7);
    await step().save();

    expect(orgUnitService.batchPatchDepartmentNodePoolResources).toHaveBeenCalledTimes(2);
  });

  describe("builds its request from the row as saved now", () => {
    it("keeps memory that another tab saved when only the CPU quota changed", async () => {
      await mountStep();
      vi.mocked(orgUnitService.getDepartmentNodePoolResources).mockResolvedValue(
        latestRow({ memory: { deserved: 12288, limit: -1, units: Units.Mb } } as Partial<Resources>) as never,
      );
      await setCpu(6);

      await step().save();
      await flushPromises();

      expect(sentResources()).toEqual({
        cpu: { deserved: 6000, limit: -1 },
        memory: { deserved: 12288, limit: -1, units: Units.Mb },
      });
      expect(memoryInput().props("modelValue")).toBe(12288);
      expect(step().isDirty).toBe(false);
    });

    it("keeps the CPU quota that another tab saved when only memory changed", async () => {
      await mountStep();
      vi.mocked(orgUnitService.getDepartmentNodePoolResources).mockResolvedValue(
        latestRow({ cpu: { deserved: 9000, limit: -1 } } as Partial<Resources>) as never,
      );
      memoryInput().vm.$emit("update:model-value", 4096);
      await flushPromises();

      await step().save();

      expect(sentResources()).toEqual({
        cpu: { deserved: 9000, limit: -1 },
        memory: { deserved: 4096, limit: -1, units: Units.Mb },
      });
    });

    it("waits for earlier writes, then caps the limits at a GPU maximum they set", async () => {
      let settle: () => void = () => undefined;
      vi.mocked(orgUnitService.nodePoolResourcesWritesSettled).mockReturnValue(
        new Promise<void>((resolve) => (settle = resolve)),
      );
      await mountStep({ resources: [resource({ gpu: { deserved: 0, limit: -1 } } as Partial<Resources>)] });
      await setCpu(6);

      const saving = step().save();
      await flushPromises();
      expect(orgUnitService.getDepartmentNodePoolResources).not.toHaveBeenCalled();
      expect(orgUnitService.batchPatchDepartmentNodePoolResources).not.toHaveBeenCalled();

      vi.mocked(orgUnitService.getDepartmentNodePoolResources).mockResolvedValue(
        latestRow({ gpu: { deserved: 0, limit: 0 } } as Partial<Resources>) as never,
      );
      settle();
      await saving;

      expect(sentResources()).toEqual({
        cpu: { deserved: 6000, limit: 6000 },
        memory: { deserved: 1024, limit: 1024, units: Units.Mb },
      });
    });

    it("saves nothing and shows why when the saved row comes back empty", async () => {
      await mountStep();
      vi.mocked(orgUnitService.getDepartmentNodePoolResources).mockResolvedValue({ nodePoolResources: [] } as never);
      await setCpu(6);

      await expect(step().save()).rejects.toThrow();
      await flushPromises();

      expect(orgUnitService.batchPatchDepartmentNodePoolResources).not.toHaveBeenCalled();
      expect(wrapper.text()).toContain("The department's saved allocation in this node pool couldn't be loaded.");
      expect(cpuInput().props("modelValue")).toBe(6);
    });

    it("looks the row up by node pool and org unit", async () => {
      await mountStep();
      await setCpu(6);

      await step().save();

      expect(orgUnitService.getDepartmentNodePoolResources).toHaveBeenCalledWith(
        ["nodePoolId==pool-1", "orgUnitId==dep-1"],
        "orgUnitId",
        "asc",
        0,
        1,
      );
    });
  });

  describe("when the parent reloads after a save", () => {
    const saveCpu = async (value: number) => {
      await setCpu(value);
      await step().save();
      await flushPromises();
    };

    it("keeps what the user typed after the save when the reload lands", async () => {
      await mountStep();
      await saveCpu(6);
      await setCpu(7);

      await wrapper.setProps({ resources: [resource({ cpu: { deserved: 6000, limit: -1 } })] });

      expect(cpuInput().props("modelValue")).toBe(7);
      expect(step().isDirty).toBe(true);
    });

    it("keeps the saved values when the reload brings back the pre-save resources", async () => {
      await mountStep();
      await saveCpu(6);

      await wrapper.setProps({ resources: [resource()] });

      expect(cpuInput().props("modelValue")).toBe(6);
      expect(step().isDirty).toBe(false);
    });

    it("takes values someone else saved when the user hasn't edited since", async () => {
      await mountStep();
      await saveCpu(6);

      await wrapper.setProps({ resources: [resource({ cpu: { deserved: 9000, limit: -1 } })] });

      expect(cpuInput().props("modelValue")).toBe(9);
      expect(step().isDirty).toBe(false);
    });
  });

  describe("for a project", () => {
    const mountProjectStep = (props: Record<string, unknown> = {}, overSubscription = false) =>
      mountStep({ entityType: EQuotaEntity.project, orgUnitId: "project-1", ...props }, overSubscription);

    beforeEach(() => {
      document.querySelectorAll(".q-notification").forEach((element) => element.remove());
      vi.mocked(orgUnitService.batchPatchProjectNodePoolResources)
        .mockReset()
        .mockResolvedValue({ failed: [], totalFailed: 0 } as never);
    });

    it("describes the project's quota", async () => {
      await mountProjectStep();

      expect(wrapper.text()).toContain("Set the CPU quota for the project in the selected node pool");
      expect(wrapper.find('[aid="project-cpu-allocation-default"]').exists()).toBe(true);
    });

    it("saves through the projects API", async () => {
      await mountProjectStep();
      await setCpu(6);

      await step().save();

      expect(orgUnitService.batchPatchProjectNodePoolResources).toHaveBeenCalledWith(
        { patchRequests: [expect.objectContaining({ orgUnitId: "project-1", nodePoolId: POOL.id })] },
        { resolveRowFailures: true },
      );
      expect(orgUnitService.batchPatchDepartmentNodePoolResources).not.toHaveBeenCalled();
      expect(orgUnitService.getProjectNodePoolResources).toHaveBeenCalledWith(
        ["nodePoolId==pool-1", "orgUnitId==project-1"],
        "orgUnitId",
        "asc",
        0,
        1,
      );
    });

    it.each([{ resourcesPending: true }, { resourcesLoadFailed: true }])(
      "saves nothing until the latest GPU maximum loads: %o",
      async (loadState) => {
        await mountProjectStep(loadState);
        await setCpu(6);

        await expect(step().save()).rejects.toThrow();

        expect(orgUnitService.batchPatchProjectNodePoolResources).not.toHaveBeenCalled();
      },
    );

    it("warns when the quota goes above the department's quota in the node pool", async () => {
      await mountProjectStep({ parentResources: [resource({ cpu: { deserved: 5000 } } as Partial<Resources>)] });
      expect(cpuInput().props("state")).toBe(EQuotaInputState.Default);

      await setCpu(6);

      expect(cpuInput().props("state")).toBe(EQuotaInputState.Warning);
    });
  });
});
