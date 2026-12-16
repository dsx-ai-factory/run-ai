/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { getSchedulingMode } from "@/models/scheduling-mode.model";
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import { Quasar } from "quasar";
import NodePoolWizardSummary from "./node-pool-wizard-summary.vue";
import { nodePoolUtil } from "@/utils/node-pool.util/node-pool.util";
const { createNodePoolDraft } = nodePoolUtil;
import { NodepoolGPUNetworkAccelerationDetection, PlacementStrategy } from "@/swagger-models/cluster-service-client";

describe("node pool wizard summary", () => {
  it("distinguishes guaranteed quota and custom settings from proportional", () => {
    expect(getSchedulingMode({ quota: true, ranks: true, adjustableWeights: false, cpuQuota: false })).toBe(
      "Guaranteed quota",
    );
    expect(getSchedulingMode({ quota: false, ranks: false, adjustableWeights: false, cpuQuota: false })).toBe("Custom");
  });
  function render() {
    return mount(NodePoolWizardSummary, {
      props: {
        pool: createNodePoolDraft("cluster"),
        clusterName: "Tokyo",
        supports: { mnnvl: true, numa: true, gpuDevice: true },
      },
      global: { plugins: [Quasar] },
    });
  }
  function summaryValues(wrapper: ReturnType<typeof render>) {
    return Object.fromEntries(wrapper.findAll("dl > div").map((row) => [row.get("dt").text(), row.get("dd").text()]));
  }
  it("shows initial configuration and unknown resources without claiming zero capacity", () => {
    const wrapper = render();
    expect(wrapper.text()).toContain("Tokyo");
    expect(wrapper.text()).toContain("Guaranteed quota");
    expect(summaryValues(wrapper)).toMatchObject({
      Nodes: "None",
      "GPU types": "None",
      MNNVL: "Auto detect",
      "NUMA-aware scheduling": "Disabled",
      "GPU device placement strategy": "Bin-pack",
    });
    wrapper.unmount();
  });
  it("updates from changed draft or saved configuration including false values", async () => {
    const wrapper = render();
    await wrapper.setProps({
      pool: {
        ...createNodePoolDraft("cluster"),
        networkTopologyId: "topology-id",
        networkTopologyName: "Fabric",
        schedulingCapabilities: { adjustableWeights: true, quota: false, ranks: true, cpuQuota: false },
        gpuNetworkAccelerationDetection: NodepoolGPUNetworkAccelerationDetection.Use,
        schedulingConfiguration: {
          numaAwareScheduling: true,
          gpuPodsPlacementStrategy: { node: PlacementStrategy.Spread, device: PlacementStrategy.Spread },
          cpuPodsPlacementStrategy: { node: PlacementStrategy.Spread },
        },
      },
    });
    expect(wrapper.text()).toContain("Ranked");
    expect(wrapper.text()).not.toContain("Proportional");
    expect(summaryValues(wrapper)).toMatchObject({
      "Network topology": "Fabric",
      MNNVL: "Is present",
      "NUMA-aware scheduling": "Enabled",
      "GPU device placement strategy": "Spread",
    });
    await wrapper.setProps({
      pool: {
        ...createNodePoolDraft(),
        schedulingCapabilities: undefined,
        gpuNetworkAccelerationDetection: NodepoolGPUNetworkAccelerationDetection.DontUse,
      },
    });
    expect(wrapper.text()).toContain("Scheduling modeUnknown");
    expect(summaryValues(wrapper)).toMatchObject({
      MNNVL: "Is not present",
      "NUMA-aware scheduling": "Disabled",
    });
    wrapper.unmount();
  });
  it("shows the saved placement from pools with only legacy strategies", async () => {
    const wrapper = render();
    await wrapper.setProps({
      pool: {
        ...createNodePoolDraft("cluster"),
        schedulingConfiguration: { placementStrategy: { gpu: PlacementStrategy.Spread, cpu: PlacementStrategy.Spread } },
      },
    });
    expect(summaryValues(wrapper)).toMatchObject({
      "GPU node placement strategy": "Spread",
      "CPU node placement strategy": "Spread",
    });
    wrapper.unmount();
  });
  it("omits configuration unsupported by the selected cluster on all steps", async () => {
    const wrapper = render();
    await wrapper.setProps({ supports: { mnnvl: false, numa: false, gpuDevice: false } });
    const values = summaryValues(wrapper);
    expect(values).not.toHaveProperty("MNNVL");
    expect(values).not.toHaveProperty("NUMA-aware scheduling");
    expect(values).not.toHaveProperty("GPU device placement strategy");
    expect(values["GPU node placement strategy"]).toBe("Bin-pack");
    wrapper.unmount();
  });
  it("renders measured zero and supplied resource totals distinctly from unknown", async () => {
    const wrapper = render();
    await wrapper.setProps({ resources: { nodes: 0, gpus: 0, gpuMemoryBytes: 0, gpuTypes: [] } });
    expect(summaryValues(wrapper)).toMatchObject({
      Nodes: "0",
      GPUs: "0",
      "GPU memory": "0 Bytes",
      "GPU types": "None",
    });
    await wrapper.setProps({ resources: { nodes: 2, gpus: 8, gpuTypes: ["A100"] } });
    expect(summaryValues(wrapper)).toMatchObject({
      Nodes: "2",
      GPUs: "8",
      "GPU types": "A100",
      "GPU memory": "None",
    });
    wrapper.unmount();
  });
  it("lists multiple GPU types on separate lines under the label and keeps a single type inline", async () => {
    const wrapper = render();
    const gpuTypes = ["NVIDIA-A100-SXM4-40GB", "NVIDIA-A100-SXM4-80GB", "Tesla-P100"];
    await wrapper.setProps({ resources: { gpuTypes } });
    const row = wrapper.get(".resource-rows .stacked-resource");
    expect(row.get("dt").text()).toBe("GPU types");
    expect(row.get("dd").text()).toBe("NVIDIA-A100-SXM4-40GB,\nNVIDIA-A100-SXM4-80GB,\nTesla-P100");
    await wrapper.setProps({ resources: { gpuTypes: ["Tesla-P100"] } });
    expect(wrapper.find(".stacked-resource").exists()).toBe(false);
    expect(summaryValues(wrapper)["GPU types"]).toBe("Tesla-P100");
    wrapper.unmount();
  });
});
