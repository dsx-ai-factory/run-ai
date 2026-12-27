/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { flushPromises } from "@vue/test-utils";
import { reactive } from "vue";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { EWorkloadName, type IUISuperWorkloadSpec } from "@/models/workload.model";
import { workloadService } from "@/services/cluster/workload.service/workload.service";
import { Preemptibility } from "@/swagger-models/workloads-client";
import { useInferenceSummarySpec } from "./use-inference-summary-spec.composable";

const supported = vi.hoisted(() => vi.fn());
vi.mock("@/stores/cluster.store", () => ({
  useClusterStore: () => ({ isClusterVersionSufficient: supported }),
}));
vi.mock("@/services/cluster/workload.service/workload.service", () => ({
  workloadService: { getDefaultWorkloadPriorityByType: vi.fn() },
}));

const getDefault = vi.mocked(workloadService.getDefaultWorkloadPriorityByType);
const config = {
  name: "InferenceWorkload",
  group: "run.ai",
  categoryId: "deploy",
  priorityId: "high",
  preemptibility: Preemptibility.NonPreemptible,
};

function setup(spec: IUISuperWorkloadSpec = {}, isWorkloadTemplate = false) {
  const props = reactive({ modelValue: { clusterId: "cluster", spec }, uiState: { isWorkloadTemplate } });
  return { props, summary: useInferenceSummarySpec(props) };
}

describe("inference summary scheduling defaults", () => {
  beforeEach(() => {
    supported.mockReturnValue(true);
    getDefault.mockReset().mockResolvedValue(config);
  });

  it.each(Object.values(Preemptibility))(
    "uses the configured %s default only in the summary",
    async (preemptibility) => {
      getDefault.mockResolvedValue({ ...config, preemptibility });
      const { summary, props } = setup();
      await flushPromises();

      expect(getDefault).toHaveBeenCalledWith(EWorkloadName.Inference);
      expect(summary.value.preemptibility).toBe(preemptibility);
      expect(props.modelValue.spec).toEqual({});
    },
  );

  it("preserves a policy value set while the request is pending and reuses the default after clearing", async () => {
    const { summary, props } = setup();
    props.modelValue.spec = { preemptibility: Preemptibility.Preemptible };
    await flushPromises();
    expect(summary.value.preemptibility).toBe(Preemptibility.Preemptible);
    props.modelValue.spec = {};
    await flushPromises();
    expect(summary.value.preemptibility).toBe(Preemptibility.NonPreemptible);
    expect(getDefault).toHaveBeenCalledTimes(1);
  });

  it("leaves explicit scheduling, templates and unsupported clusters alone", () => {
    setup({ priorityClass: "low" });
    setup({ preemptibility: Preemptibility.SemiPreemptible });
    setup({}, true);
    supported.mockReturnValue(false);
    setup();
    expect(getDefault).not.toHaveBeenCalled();
  });

  it("keeps the draft available if the default cannot be read", async () => {
    getDefault.mockRejectedValue(new Error("Unavailable"));
    const { props, summary } = setup();
    await flushPromises();
    expect(getDefault).toHaveBeenCalledTimes(1);
    expect(summary.value).toBe(props.modelValue.spec);
  });
});
