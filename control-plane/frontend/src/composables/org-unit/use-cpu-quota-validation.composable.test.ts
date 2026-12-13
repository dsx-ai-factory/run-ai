/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { beforeEach, describe, expect, it } from "vitest";
import { ref } from "vue";
import { createPinia, setActivePinia } from "pinia";
import { FRACTIONAL_GB_MESSAGE, useCpuQuotaValidation } from "./use-cpu-quota-validation.composable";
import { EQuotaInputState } from "@/models/org-unit.model";
import { EQuotaEntity } from "@/models/resource.model";
import type { INodePoolTotals } from "@/models/org-unit-forms.model";
import { Units, type AggregatedResources } from "@/swagger-models/org-unit-service-client";

const POOL = "default";

const setup = (
  options: {
    cpu?: number | null;
    memory?: number | null;
    unit?: Units;
    totals?: INodePoolTotals | null;
    subordinate?: AggregatedResources[] | null;
  } = {},
) => {
  const cpuQuota = ref<number | null>(options.cpu ?? null);
  const memoryQuota = ref<number | null>(options.memory ?? null);
  const memoryUnit = ref<Units>(options.unit ?? Units.Mb);
  const validation = useCpuQuotaValidation({
    entityType: EQuotaEntity.department,
    nodePoolName: ref(POOL),
    cpuQuota,
    memoryQuota,
    memoryUnit,
    parentResources: () => null,
    nodePoolQuotaStatuses: () => null,
    subordinateResources: () => options.subordinate,
    nodePoolTotals: () => options.totals,
  });
  return { ...validation, cpuQuota, memoryQuota, memoryUnit };
};

describe("useCpuQuotaValidation", () => {
  beforeEach(() => setActivePinia(createPinia()));

  describe("node pool totals", () => {
    it("treats a pool reporting 0 cores as an unknown total, not an empty pool", () => {
      const { cpuQuotaState, cpuQuotaMessage } = setup({
        cpu: 4,
        totals: { [POOL]: { cpuCores: 0, memoryBytes: 0, totalGpus: 8 } },
      });

      expect(cpuQuotaState.value).toBe(EQuotaInputState.Default);
      expect(cpuQuotaMessage.value).toBe("");
    });

    it("warns when the CPU quota exceeds a known total", () => {
      const { cpuQuotaState, cpuQuotaMessage } = setup({
        cpu: 200,
        totals: { [POOL]: { cpuCores: 192, memoryBytes: 0, totalGpus: 0 } },
      });

      expect(cpuQuotaState.value).toBe(EQuotaInputState.Warning);
      expect(cpuQuotaMessage.value).toContain("enter a number up to 192 cores");
    });

    it.each([
      { unit: Units.Mb, total: "Node pool's total: 16000 MB" },
      { unit: Units.Gb, total: "Node pool's total: 16 GB" },
      { unit: Units.Mib, total: "Node pool's total: 15258.79 MiB" },
    ])("shows the memory total in $unit with the server's factors", ({ unit, total }) => {
      const { memoryQuotaMessage } = setup({
        memory: 1,
        unit,
        totals: { [POOL]: { cpuCores: 0, memoryBytes: 16e9, totalGpus: 0 } },
      });

      expect(memoryQuotaMessage.value).toContain(total);
    });

    it("measures the memory quota against the total in the quota's unit", () => {
      const { memoryQuotaState, memoryUnit } = setup({
        memory: 17,
        unit: Units.Gb,
        totals: { [POOL]: { cpuCores: 0, memoryBytes: 16e9, totalGpus: 0 } },
      });
      expect(memoryQuotaState.value).toBe(EQuotaInputState.Warning);

      memoryUnit.value = Units.Mb;
      expect(memoryQuotaState.value).toBe(EQuotaInputState.Default);
    });
  });

  describe("subordinate projects", () => {
    const projects = (cpuDeserved: number | null): AggregatedResources[] => [
      {
        nodePool: { id: "pool-1", name: POOL },
        cpu: { deserved: cpuDeserved },
        memory: { deserved: 2000, units: Units.Mb },
      },
    ];

    it("skips the check when there's no projects data", () => {
      const { cpuQuotaState, cpuQuotaMessage } = setup({ cpu: 4, subordinate: [] });

      expect(cpuQuotaState.value).toBe(EQuotaInputState.Default);
      expect(cpuQuotaMessage.value).toBe("");
    });

    it.each([null, -1])("warns about a limited quota when the projects' CPU is %s (unlimited)", (deserved) => {
      const { cpuQuotaState, cpuQuotaMessage } = setup({ cpu: 4, subordinate: projects(deserved) });

      expect(cpuQuotaState.value).toBe(EQuotaInputState.Warning);
      expect(cpuQuotaMessage.value).toContain("subordinate projects have unlimited quota");
    });

    it("compares the projects' memory in the quota's unit", () => {
      const { memoryQuotaState, memoryQuotaMessage } = setup({
        memory: 1,
        unit: Units.Gb,
        subordinate: projects(1000),
      });

      expect(memoryQuotaState.value).toBe(EQuotaInputState.Warning);
      expect(memoryQuotaMessage.value).toContain("enter a number above 2 GB");
    });
  });

  describe("whole GB", () => {
    it.each([1.5, 0.004])("rejects a fractional GB quota of %s", (memory) => {
      const { memoryQuotaState, memoryQuotaMessage } = setup({ memory, unit: Units.Gb });

      expect(memoryQuotaState.value).toBe(EQuotaInputState.Error);
      expect(memoryQuotaMessage.value).toBe(FRACTIONAL_GB_MESSAGE);
    });

    it.each([
      { memory: 2, unit: Units.Gb },
      { memory: 1.5, unit: Units.Mb },
      { memory: 1.5, unit: Units.Mib },
      { memory: null, unit: Units.Gb },
      { memory: -1, unit: Units.Gb },
    ])("accepts $memory $unit", ({ memory, unit }) => {
      const { memoryQuotaState } = setup({ memory, unit });

      expect(memoryQuotaState.value).toBe(EQuotaInputState.Default);
    });

    it("keeps an invalid-range error's message over the whole GB one", () => {
      const { memoryQuotaState, memoryQuotaMessage } = setup({ memory: -0.5, unit: Units.Gb });

      expect(memoryQuotaState.value).toBe(EQuotaInputState.Error);
      expect(memoryQuotaMessage.value).toContain("must be -1 (unlimited)");
    });
  });
});
