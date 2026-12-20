/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { createTestingPinia, type TestingPinia } from "@pinia/testing";
import { Quasar } from "quasar";
import type { VueWrapper } from "@vue/test-utils";

// Components
import { NodePoolsModal } from "@/components/node-pools/node-pools-modal";
import { flushPromises, mount } from "@vue/test-utils";
import { unitTestUtil } from "@/utils/unit-test.util";

// Mock data and services
import type { INodePoolModalOptions } from "@/models/project.model";
import { EQuotaEntity } from "@/models/resource.model";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import type { NodepoolMinimal } from "@/swagger-models/cluster-service-client";

const pinia: TestingPinia = createTestingPinia({ createSpy: vi.fn });

const mockNodePools = [
  {
    nodePool: { name: "default", id: "1" },
    allocatedGpus: 2,
    allocatedCpu: 4,
    allocatedMemory: 8,
  },
  {
    nodePool: { name: "high-performance", id: "2" },
    allocatedGpus: 4,
    allocatedCpu: 8,
    allocatedMemory: 16,
  },
];

const modalOptions: INodePoolModalOptions = {
  resources: [
    {
      nodePool: { id: "100001", name: "node-pool-2" },
      gpu: { deserved: 150, limit: -1, overQuotaWeight: 2 },
    },
    {
      nodePool: { id: "100000", name: "default" },
      gpu: { deserved: 150, limit: -1, overQuotaWeight: 2 },
    },
  ],
  entityType: EQuotaEntity.department,
  header: "Node Pools Associated with department default",
  nodePoolQuotaStatuses: [
    { allocated: {}, allocatedNonPreemptible: {}, requested: {}, nodePoolName: "default", nodePoolId: "100000" },
    {
      allocated: {},
      allocatedNonPreemptible: {},
      requested: {},
      nodePoolName: "node-pool-2",
      nodePoolId: "100001",
    },
  ],
  loading: false,
  defaultNodePools: ["node-pool-2", "default"],
};

describe("node-pools-modal component", () => {
  let wrapper: VueWrapper<InstanceType<typeof NodePoolsModal>>;

  const createComponent = (props: { modalOptions: INodePoolModalOptions }): void => {
    wrapper = mount(NodePoolsModal, {
      global: {
        plugins: [Quasar, pinia],
        directives: {
          permission: vi.fn(),
        },
      },
      props: props,
    });
    wrapper.vm.$q.notify = vi.fn(); // Disable notify to prevent test failures
  };

  beforeEach(() => {
    createComponent({
      modalOptions,
    });
  });

  afterEach(() => {
    wrapper.unmount();
    vi.clearAllMocks();
  });

  test("Modal loads correctly", () => {
    expect(wrapper.findComponent(NodePoolsModal).exists()).toBe(true);
  });

  test("Table renders with correct data", () => {
    const modalEl = unitTestUtil.getModalElement();
    expect(modalEl.find(".runai-table").exists()).toBe(true);
    expect(modalEl.findAll(".runai-table-row").length).toBe(mockNodePools.length);
  });

  test("Search functionality works", async () => {
    const modalEl = unitTestUtil.getModalElement();
    await modalEl.find("[aid=runai-list-modal-search]").setValue("test");
    await flushPromises();
    expect(modalEl.findAll(".runai-table-row").length).toBe(0);
  });

  test("Close button emits close event", async () => {
    const modalEl = unitTestUtil.getModalElement();
    await modalEl.find("[aid=close-node-pools-modal-btn]").trigger("click");
    expect(wrapper.emitted("close")).toBeTruthy();
  });

  test("Filtering renders only prioritized node pools", async () => {
    const modalEl = unitTestUtil.getModalElement();
    // Simulate setting a filter that prioritizes certain node pools
    wrapper.vm.tableFilter = {
      searchTerm: "",
      columnFilters: [
        {
          field: "priorityOrder",
          name: "Priority Order",
          term: "1",
        },
      ],
    };
    await flushPromises();

    // Verify that only the prioritized node pools are rendered
    const visibleRows = modalEl.findAll(".runai-table-row");
    expect(visibleRows.length).toBe(2);
    expect(visibleRows.at(0)?.text()).toContain("node-pool-2");
  });

  describe("node pool capabilities", () => {
    const pool = (id: string, cpuQuota: boolean, adjustableWeights: boolean): NodepoolMinimal =>
      ({
        id,
        schedulingCapabilities: { cpuQuota, adjustableWeights, quota: true, ranks: false, limits: true },
      }) as NodepoolMinimal;
    const columnNames = () => wrapper.vm.columns.map((column) => column.name);
    const openFor = async (pools: NodepoolMinimal[]): Promise<void> => {
      wrapper.unmount();
      const getPools = vi.spyOn(clusterService, "getAllNodepoolsMinimal").mockResolvedValue(pools);
      createComponent({ modalOptions: { ...modalOptions, clusterId: "cluster-1" } });
      await flushPromises();
      expect(getPools).toHaveBeenCalledWith(["clusterId==cluster-1"]);
    };

    test("shows the CPU columns when one of the node pools has CPU quota", async () => {
      await openFor([pool("100000", true, false), pool("100001", false, false)]);
      expect(columnNames()).toContain("cpu-quota");
    });

    test("hides the CPU columns when none of the node pools has CPU quota", async () => {
      await openFor([pool("100000", false, false), pool("100001", false, false)]);
      expect(columnNames()).not.toContain("cpu-quota");
    });

    test("shows each node pool's over quota value by whether its weights are adjustable", async () => {
      await openFor([pool("100000", false, true), pool("100001", false, false)]);
      const weightColumn = wrapper.vm.columns.find((column) => column.name === "over-quota-weight");
      expect(weightColumn?.label).toBe("Over quota weight");
      const labelOf = (id: string) => wrapper.vm.nodePools.find((row) => row.nodePool?.id === id)?.overQuotaWeightLabel;
      expect(labelOf("100000")).toBe("2");
      expect(labelOf("100001")).toBe("Enabled");
    });

    test("keeps a node pool's weight when the capabilities arrive after the dialog opens", async () => {
      wrapper.unmount();
      let resolvePools: (pools: NodepoolMinimal[]) => void = () => undefined;
      vi.spyOn(clusterService, "getAllNodepoolsMinimal").mockReturnValue(
        new Promise((resolve) => (resolvePools = resolve)),
      );
      const resources = [
        { nodePool: { id: "100000", name: "default" }, gpu: { deserved: 150, limit: -1, overQuotaWeight: 3 } },
      ];
      createComponent({ modalOptions: { ...modalOptions, resources, clusterId: "cluster-1" } });
      await flushPromises();
      expect(wrapper.vm.nodePools[0].overQuotaWeightLabel).toBe("Enabled");

      resolvePools([pool("100000", false, true)]);
      await flushPromises();
      expect(wrapper.vm.nodePools[0].overQuotaWeightLabel).toBe("3");
      expect(resources[0].gpu.overQuotaWeight).toBe(3);
    });

    test.each([4, 7, 20])("shows weight %i as a number for a node pool with adjustable weights", async (weight) => {
      wrapper.unmount();
      vi.spyOn(clusterService, "getAllNodepoolsMinimal").mockResolvedValue([pool("100000", false, true)]);
      const resources = [
        { nodePool: { id: "100000", name: "default" }, gpu: { deserved: 150, limit: -1, overQuotaWeight: weight } },
      ];
      createComponent({ modalOptions: { ...modalOptions, resources, clusterId: "cluster-1" } });
      await flushPromises();
      expect(wrapper.vm.nodePools[0].overQuotaWeightLabel).toBe(String(weight));
    });

    test("labels the column Over quota when no node pool has adjustable weights", async () => {
      await openFor([pool("100000", false, false), pool("100001", false, false)]);
      const weightColumn = wrapper.vm.columns.find((column) => column.name === "over-quota-weight");
      expect(weightColumn?.label).toBe("Over quota");
    });
  });
});
