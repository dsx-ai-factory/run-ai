/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createTestingPinia } from "@pinia/testing";
import { Quasar } from "quasar";
import CpuAllocationStep from "./cpu-allocation-step.vue";
import { CpuQuotaInput } from "@/components/org-unit/v2/common/cpu-quota-input";
import { CpuMemoryQuotaInput } from "@/components/org-unit/v2/common/cpu-memory-quota-input";
import { QuotaInput } from "@/components/org-unit/v2/common/quota-input";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { EQuotaInputState } from "@/models/org-unit.model";
import { Units, type AggregatedResources, type Resources } from "@/swagger-models/org-unit-service-client";

vi.mock("@/services/control-plane/org-unit.service/org-unit.service", () => ({
  orgUnitService: { batchPatchDepartmentNodePoolResources: vi.fn() },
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
      departmentId: "dep-1",
      nodePoolId: POOL.id,
      nodePoolName: POOL.name,
      resources: [resource()],
      ...props,
    },
    global: {
      plugins: [
        Quasar,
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

describe("CpuAllocationStep", () => {
  beforeEach(() => {
    vi.mocked(orgUnitService.batchPatchDepartmentNodePoolResources)
      .mockReset()
      .mockResolvedValue({ failed: [], totalFailed: 0 } as never);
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

  it("saves only the CPU and memory quotas, leaving their limits and weights to the server", async () => {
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
              cpu: { deserved: 6000 },
              memory: { deserved: 3, units: Units.Gb },
            },
          },
        ],
      },
      { resolveRowFailures: true },
    );
    expect(wrapper.emitted("saved")).toHaveLength(1);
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
            resources: { cpu: { deserved: -1 }, memory: { deserved: -1, units: Units.Mb } },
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
    expect(wrapper.get('[aid="save-cpu-allocation"]').attributes("disabled")).toBeDefined();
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
});
