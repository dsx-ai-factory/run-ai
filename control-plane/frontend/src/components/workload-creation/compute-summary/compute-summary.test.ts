/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { enableAutoUnmount, mount } from "@vue/test-utils";
import { QResizeObserver, QTooltip, Quasar } from "quasar";
import { afterEach, describe, expect, it } from "vitest";
import { nextTick } from "vue";
import { RunaiDataTooltip } from "@/components/common/runai-data-tooltip";
import { RunaiTooltip } from "@/components/common/runai-tooltip";
import { ESchedulingMode } from "@/models/scheduling-mode.model";
import type { IUISuperWorkloadSpec } from "@/models/workload.model";
import { DistributedFramework, GpuRequestType } from "@/swagger-models/workloads-client";
import { estimateCompute, type TComputeEstimate, type ISubmissionQuotaPool } from "./compute-estimate";
import { computeSummaryInput } from "./compute-summary-input";
import ComputeSummary from "./compute-summary.vue";

enableAutoUnmount(afterEach);

const pool: ISubmissionQuotaPool = {
  name: "gpu-east",
  mode: ESchedulingMode.Guaranteed,
  guaranteed: 4,
  allocated: 1,
  gpuTypes: [{ type: "A100", totalDevices: 8, gpuMemoryBytes: 40e9 }],
};
const single = { compute: { gpuDevicesRequest: 1 } };
const half = { gpuDevicesRequest: 1, gpuRequestType: GpuRequestType.Portion, gpuPortionRequest: 0.5 };

function estimate(spec: IUISuperWorkloadSpec, pools = [pool]) {
  return estimateCompute(computeSummaryInput(spec), pools);
}

function render(estimate: TComputeEstimate, options: { loading?: boolean; asset?: boolean } = {}) {
  return mount(ComputeSummary, { props: { estimate, ...options }, global: { plugins: [Quasar] } });
}

describe("ComputeSummary", () => {
  it("explains guaranteed quota beside the title only while the quota bar is visible", async () => {
    const wrapper = render(estimate(single));
    const title = wrapper.get("[aid=project-quota] h3");
    const help = title.getComponent(RunaiTooltip);
    expect(help.props("tooltipText")).toBe("Shows only the project's guaranteed quota in the selected node pools.");
    expect(help.find(".ph-info").exists()).toBe(true);
    await help.trigger("focusin");
    expect(help.getComponent(QTooltip).props("modelValue")).toBe(true);
    await help.trigger("keydown.esc");
    expect(help.getComponent(QTooltip).props("modelValue")).toBe(false);

    await wrapper.setProps({ loading: true });
    expect(title.findComponent(RunaiTooltip).exists()).toBe(false);
    await wrapper.setProps({ loading: false, error: true });
    expect(title.findComponent(RunaiTooltip).exists()).toBe(false);
  });

  it("places quota help outside the sidebar and below a stacked summary", async () => {
    const wrapper = render(estimate(single));
    const help = wrapper.getComponent(RunaiTooltip);
    const bounds = { left: 500, top: 90, bottom: 460 };
    Object.defineProperty(wrapper.element, "getBoundingClientRect", { value: () => bounds });
    Object.defineProperty(help.element, "getBoundingClientRect", {
      value: () => ({ left: bounds.left + 120, top: 315, bottom: 345 }),
    });
    await help.trigger("mouseenter");
    expect(help.props()).toMatchObject({ tooltipPosition: "left", offset: [128, 0] });
    bounds.left = 20;
    await help.trigger("focusin");
    expect(help.props()).toMatchObject({ tooltipPosition: "bottom", offset: [0, 123] });
  });

  it("retains the requested total while the quota loads, fails and recovers", async () => {
    const wrapper = render(estimate(single, []), { loading: true });
    expect(wrapper.get("[role=status]").text()).toContain("Loading quota");
    expect(wrapper.get("[aid=compute-summary-total]").text()).toBe("1");
    await wrapper.setProps({ loading: false, error: true });
    expect(wrapper.get("[role=status]").text()).toContain("Project quota could not be loaded");
    expect(wrapper.get("[role=status]").text()).toBe("Project quota could not be loaded.");
    expect(wrapper.find("[aid=project-quota] button").exists()).toBe(false);
    await wrapper.setProps({ error: false, estimate: estimate(single) });
    expect(wrapper.find("[role=status]").exists()).toBe(false);
    expect(wrapper.get("[aid=project-quota]").text()).toContain("2 / 4");
  });

  it("hides only labels that cannot fit their segment and rechecks them after resizing", async () => {
    const wrapper = render(estimate({ compute: half }));
    const bar = wrapper.get("[aid=quota-breakdown]");
    const label = bar.get('[data-label="This workload"]');
    const segment = label.element.parentElement;
    if (!segment) throw new Error("Missing quota segment");
    let width = 12;
    Object.defineProperty(segment, "clientWidth", { get: () => width });
    Object.defineProperty(label.element, "getBoundingClientRect", { value: () => ({ width: 20 }) });
    const observer = bar.getComponent(QResizeObserver);
    observer.vm.$emit("resize");
    await nextTick();
    expect(label.classes()).toContain("clipped");
    expect(bar.attributes("aria-label")).toContain("This workload 0.5");
    width = 40;
    observer.vm.$emit("resize");
    await nextTick();
    expect(label.classes()).not.toContain("clipped");
  });

  it("updates fractional requests, memory, totals and the accessible quota breakdown together", async () => {
    const wrapper = render(estimate({ gpuType: "A100", compute: half }));
    expect(wrapper.get("[aid=compute-summary-total]").text()).toBe("0.5");
    expect(wrapper.text()).toContain("20 GB (50%)");
    const bar = wrapper.get("[aid=quota-breakdown]");
    expect(bar.attributes("aria-label")).toBe("Quota 4, In use 1, This workload 0.5, Free 2.5");
    await bar.trigger("focus");
    expect(bar.getComponent(QTooltip).props("modelValue")).toBe(true);
    await bar.trigger("keydown.esc");
    expect(bar.getComponent(QTooltip).props("modelValue")).toBe(false);

    await wrapper.setProps({ estimate: estimate({ compute: { gpuDevicesRequest: 4 } }) });
    expect(wrapper.get("[aid=compute-summary-total]").text()).toBe("4");
    expect(wrapper.text()).not.toContain("20 GB");
    expect(bar.attributes("aria-label")).toBe("Quota 4, In use 1, This workload 4, Free 0");
    expect(wrapper.get("[aid=project-quota]").text()).toContain("5 / 4");
    expect(wrapper.get("[aid=quota-warning]").text()).toContain("exceed the project quota");
  });

  it("shows memory per device independently of the number of devices and workers", async () => {
    const hardware = { ...pool, gpuTypes: [{ type: "H100", totalDevices: 8, gpuMemoryBytes: 80e9 }] };
    const compute = { gpuDevicesRequest: 2, gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: "40G" };
    const wrapper = render(estimate({ gpuType: "H100", compute }, [hardware]));
    expect(wrapper.get(".memory > span:last-child").text()).toBe("40 GB (50%)");
    expect(wrapper.get("[aid=compute-summary-total]").text()).toBe("1");

    await wrapper.setProps({ estimate: estimate({ numWorkers: 4, compute }, [hardware]) });
    expect(wrapper.get(".memory > span:last-child").text()).toBe("40 GB (50%)");
    expect(wrapper.get("[aid=compute-summary-total]").text()).toBe("4");
  });

  it("shows only known per-device values for Any as pool selection changes", async () => {
    const other = { ...pool, name: "west", gpuTypes: [{ type: "H100", totalDevices: 8, gpuMemoryBytes: 80e9 }] };
    const compute = { gpuDevicesRequest: 2, gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: "500M" };
    const wrapper = render(estimate({ compute }, [pool, other]));
    const memory = () => wrapper.get(".memory > span:last-child").text();
    expect(memory()).toBe("500 MB (0.625–1.25%)");
    await wrapper.setProps({ estimate: estimate({ compute, nodePools: ["west"] }, [pool, other]) });
    expect(memory()).toBe("500 MB (0.625%)");
    await wrapper.setProps({ estimate: estimate({ compute }, []) });
    expect(memory()).toBe("500 MB");
    await wrapper.setProps({ estimate: estimate({ compute: half }, [pool, other]) });
    expect(memory()).toBe("50%");
  });

  it.each([
    ["20971M", "0.499988", false],
    ["20972M", "0.500011", true],
    ["20000M", "0.477", false],
  ] as const)("distinguishes %s against a half-GPU cap when rounding hides the boundary", (memory, expected, warns) => {
    const hardware = {
      ...pool,
      allocated: 0,
      guaranteed: 0.5,
      limit: 0.5,
      gpuTypes: [{ type: "A100", totalDevices: 1, gpuMemoryBytes: 41_943_040_000 }],
    };
    const compute = { gpuDevicesRequest: 1, gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: memory };
    const wrapper = render(estimate({ gpuType: "A100", compute }, [hardware]));
    expect(wrapper.get("[aid=compute-summary-total]").text()).toBe(expected);
    expect(wrapper.get("[aid=project-quota]").text()).toContain(expected + " / 0.5");
    expect(wrapper.get("[aid=quota-breakdown]").attributes("aria-label")).toContain("This workload " + expected);
    expect(wrapper.find("[aid=quota-warning]").exists()).toBe(warns);
  });

  it("does not turn floating-point noise at an exact quota into excess demand", () => {
    const wrapper = render(
      estimate({ compute: { ...half, gpuPortionRequest: 0.1 } }, [{ ...pool, allocated: 0.2, guaranteed: 0.3 }]),
    );
    expect(wrapper.get("[aid=project-quota]").text()).toContain("0.3 / 0.3");
    expect(wrapper.find("[aid=quota-warning]").exists()).toBe(false);
  });

  it("distinguishes a zero guarantee from unavailable data and clears the warning for CPU-only requests", async () => {
    const pools = [{ ...pool, guaranteed: 0, allocated: 0 }];
    const wrapper = render(estimate(single, pools));
    expect(wrapper.get("[aid=quota-warning]").text()).toContain("no guaranteed quota");
    expect(wrapper.find("[aid=quota-breakdown]").exists()).toBe(false);
    expect(wrapper.findComponent(RunaiTooltip).exists()).toBe(false);
    await wrapper.setProps({ estimate: estimate({ compute: { cpuCoreRequest: 0.5, cpuMemoryRequest: "1G" } }, pools) });
    expect(wrapper.get("[aid=compute-summary-total]").text()).toBe("0");
    expect(wrapper.text()).toContain("500 millicores");
    expect(wrapper.text()).toContain("1 GB");
    expect(wrapper.find("[aid=quota-warning]").exists()).toBe(false);
    await wrapper.setProps({ estimate: estimate(single, [{ ...pool, allocated: undefined }]) });
    expect(wrapper.get("[aid=project-quota]").text()).toContain("— / 4");
    expect(wrapper.find("[aid=quota-breakdown]").exists()).toBe(false);
    expect(wrapper.findComponent(RunaiTooltip).exists()).toBe(false);
    await wrapper.setProps({ estimate: estimate(single, []) });
    expect(wrapper.get("[aid=project-quota] .summary-row span:last-child").text()).toBe("—");
    expect(wrapper.find("[aid=quota-warning]").exists()).toBe(false);
  });

  it("warns only until a selected pool has the requested GPU type", async () => {
    const other = { ...pool, name: "gpu-west", gpuTypes: [{ type: "H100", totalDevices: 4 }] };
    const spec = { ...single, gpuType: "H100", nodePools: [pool.name] };
    const wrapper = render(estimate(spec, [pool, other]));
    expect(wrapper.get("[aid=compute-summary-total]").text()).toBe("1");
    expect(wrapper.get("[aid=project-quota]").text()).toContain("2 / 4");
    expect(wrapper.get("[aid=quota-warning]").text()).toBe(
      "None of the selected node pools have the selected GPU type. The workload will remain pending. Change the node pools or the GPU type.",
    );
    expect(wrapper.find("[aid=quota-breakdown]").exists()).toBe(true);

    await wrapper.setProps({ estimate: estimate({ ...spec, nodePools: [pool.name, other.name] }, [pool, other]) });
    expect(wrapper.get("[aid=project-quota]").text()).toContain("2 / 4");
    expect(wrapper.find("[role=status]").exists()).toBe(false);
  });

  it("reports a missing model even when absolute GPU memory cannot be converted to a fraction", () => {
    const compute = { gpuDevicesRequest: 1, gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: "1G" };
    const wrapper = render(estimate({ compute, gpuType: "H100" }));
    expect(wrapper.get("[aid=quota-warning]").text()).toContain("None of the selected node pools");
    expect(wrapper.find("[aid=quota-breakdown]").exists()).toBe(false);
    expect(wrapper.findComponent(RunaiTooltip).exists()).toBe(false);
  });

  it("retains the quota warning when the request also exceeds per-node capacity", () => {
    const wrapper = render(estimate({ compute: { gpuDevicesRequest: 17 } }, [{ ...pool, allocated: 0 }]));
    expect(wrapper.get("[aid=project-quota]").text()).toContain("17 / 4");
    expect(wrapper.get("[aid=project-quota] .exceeded").text()).toBe("17");
    expect(wrapper.get("[aid=quota-warning]").text()).toContain("Requested GPUs exceed");
    expect(wrapper.find("[aid=quota-breakdown]").exists()).toBe(true);
  });

  it("distinguishes a request just above capacity when both round to the same GB value", () => {
    const compute = { gpuDevicesRequest: 2, gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: "12583M" };
    const gpuTypes = [{ type: "T4", totalDevices: 2, gpuMemoryBytes: 12_582_912_000 }];
    const wrapper = render(estimate({ compute }, [{ ...pool, gpuTypes }]));
    expect(wrapper.get(".memory > span:last-child").text()).toBe("12.583 GB / 12.582912 GB");
    expect(wrapper.get("[aid=compute-summary-total]").text()).toBe("—");
  });

  it("keeps the guarantee without inventing a fraction for oversized GPU memory", () => {
    const compute = { gpuDevicesRequest: 1, gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: "90G" };
    const wrapper = render(
      estimate({ compute }, [{ ...pool, gpuTypes: [{ type: "A100", totalDevices: 4, gpuMemoryBytes: 80e9 }] }]),
    );
    expect(wrapper.get(".memory .exceeded").text()).toBe("90 GB");
    expect(wrapper.get(".memory").text()).toContain("90 GB / 80 GB");
    expect(wrapper.get("[aid=compute-summary-total]").text()).toBe("—");
    expect(wrapper.get("[aid=project-quota]").text()).toContain("— / 4");
    expect(wrapper.find("[aid=quota-breakdown]").exists()).toBe(false);
    expect(wrapper.find("[aid=quota-warning]").exists()).toBe(false);
  });

  it("keeps PyTorch worker and master totals without a warning for incompatible ranked and weighted pools", () => {
    const nodePools = ["qa3988-rank", "qa3988-weight"];
    const worker = { ...single, nodePools, distributedFramework: DistributedFramework.PyTorch, numWorkers: 2 };
    const input = computeSummaryInput(worker, { ...single, nodePools });
    const wrapper = render(
      estimateCompute(input, [
        { name: nodePools[0], mode: ESchedulingMode.Ranked, gpuTypes: [] },
        { name: nodePools[1], mode: ESchedulingMode.Proportional, gpuTypes: [] },
      ]),
    );
    expect(wrapper.get("[aid=compute-summary-total]").text()).toBe("3");
    expect(wrapper.text()).toContain("2 workers × 1 GPU + master × 1 GPU");
    expect(wrapper.get("[aid=project-quota]").text()).toContain("—");
    expect(wrapper.find("[role=status]").exists()).toBe(false);
    expect(wrapper.text()).not.toContain("qa3988-");
  });

  it("checks the selected GPU type independently for each distributed inference role", async () => {
    const spec = {
      leader: { ...single, gpuType: "A100" },
      worker: { ...single, gpuType: "H100" },
      workers: 1,
      replicas: 1,
    };
    const other = { ...pool, name: "gpu-west", gpuTypes: [{ type: "H100", totalDevices: 4 }] };
    const wrapper = render(estimate(spec, [pool, other]));
    expect(wrapper.get("[aid=project-quota]").text()).toContain("4 / 8");
    expect(wrapper.find("[aid=quota-warning]").exists()).toBe(false);
    for (const eligible of [pool, other]) {
      await wrapper.setProps({ estimate: estimate(spec, [eligible]) });
      expect(wrapper.get("[aid=project-quota]").text()).toContain("3 / 4");
      expect(wrapper.get("[aid=quota-warning]").text()).toContain("None of the selected node pools");
    }
  });

  it("labels a fixed multi-replica request per replica and projects the combined usage", () => {
    const wrapper = render(estimate({ compute: half, autoscaling: { minReplicas: 3, maxReplicas: 3 } }));
    expect(wrapper.text()).toContain("GPU per replica");
    expect(wrapper.get("[aid=compute-summary-total]").text()).toBe("0.5");
    expect(wrapper.get("[aid=project-quota]").text()).toContain("2.5 / 4");
  });

  it("labels the incremental GPU demand as Max replicas in the legend, tooltip and accessible breakdown", async () => {
    const wrapper = render(estimate({ compute: half, autoscaling: { minReplicas: 2, maxReplicas: 5 } }));
    expect(wrapper.get("[aid=compute-summary-total]").text()).toBe("0.5");
    expect(wrapper.text()).toContain("GPU per replica");
    expect(wrapper.text()).not.toContain("Total requested GPU");
    expect(wrapper.text()).toContain("Replica autoscaling");
    expect(wrapper.get(".scaling-rows").text()).toContain("1 device");
    expect(wrapper.get(".scaling-rows").text()).toContain("2.5 devices");
    const bar = wrapper.get("[aid=quota-breakdown]");
    expect(bar.attributes("aria-label")).toBe("Quota 4, In use 1, Min replicas 1, Max replicas 1.5, Free 0.5");
    expect(wrapper.findAll(".legend span").map((label) => label.text())).toEqual([
      "In use",
      "Min replicas",
      "Max replicas",
      "Free",
    ]);

    await bar.trigger("mouseenter");
    const tooltip = bar.getComponent(QTooltip);
    expect(tooltip.props()).toMatchObject({ modelValue: true, anchor: "top middle", self: "bottom left" });
    expect(wrapper.getComponent(RunaiDataTooltip).props("rows")).toContainEqual(
      expect.objectContaining({ label: "Max replicas", value: "1.5" }),
    );
    await bar.trigger("mouseleave");
    expect(tooltip.props("modelValue")).toBe(false);
  });

  it.each([
    [0.6665, "1.9995", false],
    [0.6667, "2.0001", true],
  ] as const)("keeps replica and worker bounds consistent with quota at %s GPU per pod", (portion, max, warns) => {
    const compute = { ...half, gpuPortionRequest: portion };
    const bounds = { minReplicas: 1, maxReplicas: 3 };
    const pools = [{ ...pool, allocated: 0, guaranteed: 2 }];
    const replicas = render(estimate({ compute, autoscaling: bounds }, pools));
    const workers = render(
      estimate({ compute, distributedFramework: DistributedFramework.PyTorch, numWorkers: 3, ...bounds }, pools),
    );

    for (const wrapper of [replicas, workers]) {
      expect(wrapper.get("[aid=project-quota]").text()).toContain(max + " / 2");
      expect(wrapper.find("[aid=quota-warning]").exists()).toBe(warns);
      expect(wrapper.get(".scaling-rows").text()).toContain(portion + " devices");
      expect(wrapper.get(".scaling-rows").text()).toContain(max + " devices");
    }
    expect(workers.text()).toContain(`3 workers × ${portion} GPU`);
  });

  it("uses the same precision for both roles in a distributed inference formula near quota", () => {
    const leader = { compute: { ...half, gpuPortionRequest: 0.4998 } };
    const worker = { compute: { ...half, gpuPortionRequest: 0.5001 } };
    const wrapper = render(estimate({ leader, worker, workers: 1 }, [{ ...pool, allocated: 0, guaranteed: 1 }]));
    expect(wrapper.get("[aid=compute-summary-total]").text()).toBe("0.9999");
    expect(wrapper.text()).toContain("leader × 0.4998 GPU + 1 worker × 0.5001 GPU");
  });

  it("keeps precise percentages near quota without expanding CPU or memory labels", () => {
    const compute = { ...half, gpuPortionRequest: 0.4999996, cpuCoreRequest: 1.23456 };
    const wrapper = render(estimate({ gpuType: "A100", compute }, [{ ...pool, allocated: 0, guaranteed: 0.5 }]));
    expect(wrapper.get("[aid=compute-summary-total]").text()).toBe("0.4999996");
    expect(wrapper.text()).toContain("20 GB (49.99996%)");
    expect(wrapper.text()).toContain("1.235 cores");
  });

  it("shows elastic worker bounds alongside the current training total including the master", () => {
    const worker = {
      distributedFramework: DistributedFramework.PyTorch,
      numWorkers: 4,
      minReplicas: 2,
      maxReplicas: 6,
      compute: half,
    };
    const wrapper = render(estimateCompute(computeSummaryInput(worker, single), [pool]));
    expect(wrapper.text()).toContain("Workers elasticity");
    expect(wrapper.get(".scaling-rows").text()).toContain("min (2×)");
    expect(wrapper.get(".scaling-rows").text()).toContain("max (6×)");
    expect(wrapper.get("[aid=compute-summary-total]").text()).toBe("3");
    expect(wrapper.text()).toContain("4 workers × 0.5 GPU + master × 1 GPU");
    expect(wrapper.get("[aid=quota-warning]").text()).toContain("Maximum workers");
  });

  it("applies distributed inference replica count to the leader and all workers", () => {
    const wrapper = render(estimate({ replicas: 3, workers: 2, leader: single, worker: { compute: half } }));
    expect(wrapper.text()).toContain("Total requested GPU");
    expect(wrapper.get("[aid=compute-summary-total]").text()).toBe("6");
    expect(wrapper.text()).toContain("3 rep × (leader × 1 GPU + 2 workers × 0.5 GPU)");
    expect(wrapper.text()).not.toContain("Replica autoscaling");
  });

  it("shares the guide suffix only for combined memory warnings in Training and Workspace", async () => {
    const gpu = { ...half, gpuPortionLimit: 1 };
    const compute = { ...gpu, cpuMemoryRequest: "1G", cpuMemoryLimit: "2G" };
    const wrapper = render(estimate({ compute }));
    const warning = wrapper.get("[aid=memory-limit-warning]");
    expect(warning.get("a[aid=gpu-memory-fractions-guide]").text()).toBe("Dynamic GPU Memory Fractions");
    expect(warning.get("a[aid=resource-requests-limits-guide]").text()).toBe("Requests and limits guide");
    expect(warning.text()).toContain("Dynamic GPU Memory Fractions and Requests and limits guide.");
    for (const spec of [
      { compute: gpu },
      { compute, numWorkers: 2 },
      { compute, autoscaling: { minReplicas: 1, maxReplicas: 1 } },
      { leader: { compute }, worker: single },
    ]) {
      await wrapper.setProps({ estimate: estimate(spec) });
      expect(warning.get("a").text()).toBe("Dynamic GPU Memory Fractions guide");
    }
  });

  it("keeps memory warnings and relevant guides on compute assets without project quota", async () => {
    const cpu = { cpuMemoryRequest: "1G", cpuMemoryLimit: "2G" };
    const wrapper = render(estimate({ compute: { ...cpu, ...half, gpuPortionLimit: 1 } }), { asset: true });
    expect(wrapper.find("[aid=project-quota]").exists()).toBe(false);
    const warning = wrapper.get("[aid=memory-limit-warning]");
    expect(warning.text()).toContain("GPU and CPU memory limits");
    expect(warning.findAll("a")).toHaveLength(2);
    await wrapper.setProps({ estimate: estimate({ compute: cpu }) });
    expect(warning.text()).toContain("CPU memory limit");
    expect(warning.findAll("a")).toHaveLength(1);
    expect(warning.get("a").attributes("href")).toContain("kubernetes.io");
    await wrapper.setProps({ estimate: estimate(single) });
    expect(wrapper.find("[aid=memory-limit-warning]").exists()).toBe(false);
  });
});
