/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { ESchedulingMode } from "@/models/scheduling-mode.model";
import { DOMWrapper, flushPromises, mount } from "@vue/test-utils";
import { nextTick } from "vue";
import { afterEach, beforeEach, describe, expect, it, onTestFinished, vi } from "vitest";
import { useClusterStore } from "@/stores/cluster.store";
import { usePermissionStore } from "@/stores/permissions.store";
import { createTestingPinia } from "@pinia/testing";
import { Notify, QCheckbox, QToggle, QResizeObserver, Quasar } from "quasar";
import {
  EOrgUnitSchedulingEntity,
  EResourceEditorKind,
  type SchedulingDraft,
} from "@/models/node-pool-scheduling.model";
import type { DepartmentNodePoolResources } from "@/swagger-models/org-unit-service-client/index";
import { SchedulingMoveToRankDialog as MoveToRankModal } from "@/components/node-pools/scheduling-move-to-rank-dialog";
import { RunaiPageActions } from "@/components/common/runai-page-actions/index";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
vi.mock("@/services/control-plane/org-unit.service/org-unit.service", async (importOriginal) => {
  const original = await importOriginal<{ orgUnitService: typeof orgUnitService }>();
  return { ...original, orgUnitService: { ...original.orgUnitService, simulateNodePoolFairShare: vi.fn() } };
});
const simulateNodePool = orgUnitService.simulateNodePoolFairShare;
import Table from "@/components/org-unit/v2/common/node-pool-department-table/node-pool-department-table.vue";
import { SchedulingFilters } from "@/components/org-unit/v2/common/scheduling-filters";
import { DepartmentResourceEditor } from "@/components/node-pools/department-resource-editor";

describe("rank group identity after filtering", () => {
  it("does not retain duplicate group rows when an edited destination survives a multi-rank filter", async () => {
    const peers: DepartmentNodePoolResources[] = Array.from({ length: 12 }, (_, index) => ({
      id: "resource-" + index,
      clusterId: "c",
      nodePoolId: "p",
      nodePoolName: "Pool",
      orgUnitId: "department-" + index,
      orgUnitName: "Department " + index,
      rank: index < 4 ? "High" : index < 8 ? "MediumLow" : "Low",
      resources: { gpu: { overQuotaWeight: 2, deserved: 0 } },
    }));
    const wrapper = mount(Table, {
      props: {
        rows: peers,
        baselineRows: peers,
        aggregates: {},
        draft: {
          mode: ESchedulingMode.Ranked,
          automaticWeights: false,
          cpuQuota: false,
          departments: {},
        },
        rankCounts: { High: 4, MediumLow: 4, Low: 4 },
        ranks: ["High", "MediumLow", "Low", "Lowest"],
        readonly: false,
        loading: false,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    try {
      for (const rank of ["High", "Low"]) {
        await wrapper.get('[aid="rank-' + rank + '"]').trigger("click");
      }
      expect(wrapper.findAll(".rank-header")).toHaveLength(3);
      await wrapper.setProps({
        draft: {
          mode: ESchedulingMode.Ranked,
          automaticWeights: false,
          cpuQuota: false,
          departments: {
            "department-0": { id: "department-0", rank: "Lowest" },
            "department-4": { id: "department-4", rank: "Lowest" },
          },
        },
      });
      await wrapper.get('[aid="rank-Lowest"]').trigger("click");
      expect(wrapper.findAll(".rank-header")).toHaveLength(4);
      wrapper.findComponent(RunaiPageActions).vm.$emit("filters-changed", {
        advancedFilters: [
          { name: "rank", type: "EnumBased", selectedValues: ["High", "Lowest"], selectOptions: [], label: "Rank" },
        ],
      });
      await wrapper.vm.$nextTick();
      expect(wrapper.findAll(".rank-header").map((group) => group.text())).toEqual([
        "High (3 departments)",
        "Lowest (2 departments)",
      ]);
      expect(wrapper.findAll(".department-name")).toHaveLength(5);
    } finally {
      wrapper.unmount();
    }
  });
});
const rows: DepartmentNodePoolResources[] = [
  {
    id: "resource-a",
    clusterId: "c",
    nodePoolId: "p",
    nodePoolName: "pool",
    orgUnitId: "a",
    orgUnitName: "Alpha",
    rank: "MediumLow",
    resources: { gpu: { overQuotaWeight: 2, deserved: 3 } },
  },
];
const draft: SchedulingDraft = {
  mode: ESchedulingMode.Proportional,
  automaticWeights: false,
  cpuQuota: false,
  departments: {},
};

function renderSimulation(capacity?: number, attachTo?: HTMLElement) {
  return mount(Table, {
    attachTo,
    props: {
      poolId: "17",
      rows,
      draft,
      capacity,
      aggregates: { all: { weightsSum: 2, deservedSum: 3 } },
      ranks: [],
      readonly: true,
      loading: false,
    },
    global: {
      plugins: [[Quasar, { plugins: { Notify } }], createTestingPinia({ createSpy: vi.fn })],
      directives: { "click-outside": {}, permission: {} },
    },
  });
}

it.each([null, "2.19.0", "2.20.0"])("checks the cluster version %s for Move to Rank", async (version) => {
  const wrapper = renderSimulation();
  onTestFinished(() => wrapper.unmount());
  vi.mocked(useClusterStore().getClusterVersion).mockReturnValue(version);
  await wrapper.setProps({ readonly: false, ranks: ["MediumLow"], draft: { ...draft, mode: ESchedulingMode.Ranked } });
  wrapper.getComponent(QCheckbox).vm.$emit("update:modelValue", true);
  await nextTick();
  const button = wrapper.get<HTMLButtonElement>('[aid="move-departments"]');
  const unsupported = version !== "2.20.0";
  expect(button.element.disabled).toBe(unsupported);
  expect(button.element.parentElement?.getAttribute("tabindex")).toBe(unsupported ? "0" : null);
  await wrapper.setProps({ nodePoolWizard: true });
  expect(wrapper.get<HTMLButtonElement>('[aid="move-departments"]').element.disabled).toBe(false);
});

it("keeps department search available without a hover tooltip in the node pool wizard", async () => {
  const wrapper = renderSimulation(16);
  try {
    await wrapper.setProps({ nodePoolWizard: true, readonly: false });
    const search = wrapper.get('.runai-general-search input[aria-label="Search"]');
    expect(wrapper.getComponent(RunaiPageActions).props("searchTooltipText")).toBe("");
    await search.setValue("Alpha");
    await vi.waitFor(() => expect(wrapper.emitted("search")).toEqual([["Alpha"]]));
  } finally {
    wrapper.unmount();
  }
});

it("explains how weight within rank allocates unused GPUs when automatic weights are enabled", () => {
  const wrapper = mount(Table, {
    props: {
      rows,
      draft: { ...draft, mode: ESchedulingMode.Guaranteed, automaticWeights: true },
      aggregates: {},
      ranks: ["MediumLow"],
      readonly: false,
      loading: false,
    },
    global: {
      plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
      directives: { "click-outside": {}, permission: {} },
      stubs: { QTooltip: { template: "<div><slot /></div>" } },
    },
  });
  try {
    const weightHeader = wrapper.get("th.column-weight");
    expect(weightHeader.text()).toContain("proportional share of the over-quota resources within its rank");
    expect(weightHeader.text()).toContain("Unused capacity flows down to the next rank");
    expect(weightHeader.text()).toContain(
      "A department with 0 guaranteed GPUs gets the minimum weight (<0.1%) and receives resources only when higher ranks or other departments in its rank leave capacity unused.",
    );
  } finally {
    wrapper.unmount();
  }
});

it("doesn't open an automatic weight from the keyboard", async () => {
  const wrapper = mount(Table, {
    attachTo: document.body,
    props: {
      rows,
      draft: { ...draft, mode: ESchedulingMode.Guaranteed, automaticWeights: true },
      aggregates: {},
      ranks: ["MediumLow"],
      readonly: false,
      loading: false,
    },
    global: {
      plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
      directives: { "click-outside": {}, permission: {} },
    },
  });
  try {
    const weightEditor = wrapper
      .findAllComponents(DepartmentResourceEditor)
      .find((editor) => editor.props("kind") === EResourceEditorKind.Weight);
    const trigger = weightEditor?.get(".cell-trigger");
    expect(trigger?.attributes("aria-disabled")).toBe("true");

    await trigger?.trigger("keydown", { key: "Enter" });
    await trigger?.trigger("keyup", { key: "Enter", keyCode: 13 });
    await flushPromises();

    expect(weightEditor?.findComponent({ name: "QMenu" }).props("modelValue")).toBe(false);
    expect(document.querySelector(".scheduling-resource-popup--weight")).toBeNull();
  } finally {
    wrapper.unmount();
  }
});

describe("header tooltips", () => {
  const mountHeaders = (mode: ESchedulingMode, entity = EOrgUnitSchedulingEntity.Department) =>
    mount(Table, {
      props: {
        rows,
        draft: { ...draft, mode },
        aggregates: {},
        ranks: ["MediumLow"],
        readonly: false,
        loading: false,
        entity,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
        stubs: { QTooltip: { template: "<div><slot /></div>" } },
      },
    });

  it("explains the node pool capacity limit for guaranteed department GPUs", () => {
    const wrapper = mountHeaders(ESchedulingMode.Guaranteed);
    try {
      expect(wrapper.get("th.column-quota").text()).toContain(
        "Across all departments, quota can’t exceed the node pool’s capacity.",
      );
    } finally {
      wrapper.unmount();
    }
  });

  it("explains the minimum weight in proportional mode", () => {
    const wrapper = mountHeaders(ESchedulingMode.Proportional, EOrgUnitSchedulingEntity.Project);
    try {
      expect(wrapper.get("th.column-weight").text()).toContain(
        "A project with 0 guaranteed GPUs gets the minimum weight (<0.1%) and receives resources only when others leave them unused.",
      );
    } finally {
      wrapper.unmount();
    }
  });

  it("calls a project's minimum weight a share in ranked mode", () => {
    const wrapper = mountHeaders(ESchedulingMode.Ranked, EOrgUnitSchedulingEntity.Project);
    try {
      expect(wrapper.get("th.column-weight").text()).toContain(
        "A project with 0 guaranteed GPUs gets the minimum weight (<0.1% share) and receives resources only when higher ranks or other projects in its rank leave capacity unused.",
      );
    } finally {
      wrapper.unmount();
    }
  });

  it.each([
    { entity: EOrgUnitSchedulingEntity.Project, says: true },
    { entity: EOrgUnitSchedulingEntity.Department, says: false },
  ])("says the $entity simulation assumes other departments are idle: $says", ({ entity, says }) => {
    const wrapper = mountHeaders(ESchedulingMode.Ranked, entity);
    try {
      const text = wrapper.get("th.column-result").text();
      expect(text.includes("Turn on Simulate workload demand")).toBe(!says);
      expect(text.includes("The simulation assumes no other department is using GPUs.")).toBe(says);
    } finally {
      wrapper.unmount();
    }
  });
});

describe("simulation capacity", () => {
  const hint = "Simulation needs the node pool’s GPU capacity.";
  const emptyPoolHint = "The demand can’t be simulated since the node pool is empty and no GPUs were found";
  let wrapper: ReturnType<typeof renderSimulation>;

  beforeEach(() => {
    vi.useFakeTimers();
    vi.mocked(simulateNodePool).mockReset().mockResolvedValue({ orgUnits: [] });
  });
  afterEach(() => {
    wrapper.unmount();
    vi.useRealTimers();
  });

  it("explains the initially disabled switch before capacity is available", async () => {
    wrapper = renderSimulation();
    const toggle = wrapper.get('[role="switch"]');
    expect(toggle.isVisible()).toBe(true);
    expect(toggle.attributes("aria-checked")).toBe("false");
    expect(toggle.attributes("aria-disabled")).toBe("true");
    const trigger = wrapper.get('.simulation-control [tabindex="0"]');
    const description = wrapper.get(`[id="${trigger.attributes("aria-describedby")}"]`);
    expect(description.text()).toBe(emptyPoolHint);
    await toggle.trigger("click");
    await vi.advanceTimersByTimeAsync(500);
    expect(wrapper.find(".demand-slider").exists()).toBe(false);
    expect(simulateNodePool).not.toHaveBeenCalled();
  });

  it("blocks a confirmed empty pool and describes why when departments can be viewed", async () => {
    wrapper = renderSimulation();
    await wrapper.setProps({ capacity: 0, canView: false });
    const toggle = wrapper.get('[role="switch"]');
    expect(toggle.attributes("aria-disabled")).toBe("true");
    expect(toggle.attributes("aria-describedby")).toBeUndefined();
    expect(wrapper.find(".simulation-toggle--empty").exists()).toBe(false);
    expect(wrapper.text()).not.toContain(hint);
    await toggle.trigger("click");
    await vi.advanceTimersByTimeAsync(500);
    expect(simulateNodePool).not.toHaveBeenCalled();

    await wrapper.setProps({ canView: true });
    expect(toggle.attributes("aria-disabled")).toBe("true");
    expect(toggle.attributes("aria-checked")).toBe("false");
    const focusTarget = wrapper.get('.simulation-control [tabindex="0"]');
    const description = wrapper.get(`[id="${focusTarget.attributes("aria-describedby")}"]`);
    expect(description.text()).toBe(emptyPoolHint);
    await toggle.trigger("click");
    await vi.advanceTimersByTimeAsync(500);
    expect(toggle.attributes("aria-checked")).toBe("false");
    expect(wrapper.find(".demand-slider").exists()).toBe(false);
    expect(simulateNodePool).not.toHaveBeenCalled();
  });

  it("shows the tooltip on the first hover and keeps it open when zero capacity arrives", async () => {
    wrapper = renderSimulation(undefined, document.body);
    await wrapper.setProps({ loading: true });
    const trigger = wrapper.get<HTMLElement>('.simulation-control [tabindex="0"]');
    const tooltip = () => document.body.querySelector('[role="tooltip"].scheduling-help-popup');
    expect(tooltip()).toBeNull();

    await trigger.trigger("mouseenter");
    await vi.advanceTimersByTimeAsync(500);
    expect(tooltip()?.textContent).toBe(emptyPoolHint);
    await wrapper.setProps({ capacity: 0, loading: false });
    expect(tooltip()?.textContent).toBe(emptyPoolHint);
    await trigger.trigger("mouseleave");
    await vi.advanceTimersByTimeAsync(500);
    expect(tooltip()).toBeNull();

    trigger.element.focus();
    await vi.advanceTimersByTimeAsync(500);
    expect(document.activeElement).toBe(trigger.element);
    expect(tooltip()?.textContent).toBe(emptyPoolHint);

    await wrapper.setProps({ capacity: 8 });
    expect(tooltip()).toBeNull();
    expect(wrapper.get('[role="switch"]').attributes("aria-disabled")).toBeUndefined();
  });

  it("simulates Custom with the same initial and edited weights as the Guaranteed grid", async () => {
    wrapper = renderSimulation(16);
    const peers = [
      { ...rows[0], resources: { gpu: { deserved: 21.5 } } },
      { ...rows[0], orgUnitId: "b", orgUnitName: "Beta" },
      { ...rows[0], orgUnitId: "c", orgUnitName: "Gamma", resources: { gpu: { deserved: 0 } } },
    ];
    await wrapper.setProps({
      rows: peers,
      baselineRows: peers,
      rawWeightsAvailable: false,
      ranks: ["MediumLow"],
      rankCounts: { MediumLow: 3 },
      draft: {
        ...draft,
        mode: ESchedulingMode.Guaranteed,
        capabilities: { adjustableWeights: false, quota: true },
        departments: { b: { id: "b", weight: 0 } },
      },
    });
    await wrapper.get('[aid="simulate-demand"]').trigger("click");
    await vi.advanceTimersByTimeAsync(500);
    const requested = vi.mocked(simulateNodePool).mock.lastCall?.[1].orgUnits;
    expect(requested?.map(({ id, gpu }) => [id, gpu?.overQuotaWeight])).toEqual([
      ["a", 21.5],
      ["b", 0],
      ["c", 0.01],
    ]);
  });

  it("scales the wizard's guaranteed quota and finite maximum independently of weight", async () => {
    wrapper = renderSimulation(16);
    const settings = (quota: number, limit: number) => ({
      ...draft,
      mode: ESchedulingMode.Guaranteed,
      maxAllocation: true,
      departments: { a: { id: "a", quota, limit } },
    });
    await wrapper.setProps({
      nodePoolWizard: true,
      draft: settings(4, 8),
      ranks: ["MediumLow"],
      totalsComplete: false,
    });
    const fill = () => (wrapper.get(".guaranteed-allocation").element as HTMLElement).style.width;
    const max = () => (wrapper.get(".result-bar").element as HTMLElement).style.getPropertyValue("--max-allocation");
    expect(fill()).toBe("25%");
    expect(max()).toBe("50%");
    expect(wrapper.find(".max-allocation-marker").exists()).toBe(true);
    expect(wrapper.find(".weight-marker").exists()).toBe(false);

    await wrapper.setProps({ draft: settings(0, 0) });
    expect(wrapper.find(".guaranteed-allocation").exists()).toBe(false);
    expect(wrapper.find(".max-allocation-marker").exists()).toBe(true);
    expect(max()).toBe("0%");
    await wrapper.setProps({ draft: settings(-1, -1) });
    expect(wrapper.find(".guaranteed-allocation").exists()).toBe(false);
    expect(wrapper.find(".max-allocation-marker").exists()).toBe(false);
    await wrapper.setProps({ draft: { ...settings(20, 24), maxAllocation: false } });
    expect(fill()).toBe("100%");
    expect(wrapper.find(".max-allocation-marker").exists()).toBe(false);
    await wrapper.setProps({ draft: settings(4, 8), capacity: 0 });
    expect(wrapper.find(".guaranteed-allocation").exists()).toBe(false);
    expect(wrapper.find(".max-allocation-marker").exists()).toBe(false);
  });

  it.each([EOrgUnitSchedulingEntity.Department, EOrgUnitSchedulingEntity.Project])(
    "restores the %s guaranteed quota bar when simulation is turned off",
    async (entity) => {
      wrapper = renderSimulation(16);
      await wrapper.setProps({ entity, draft: { ...draft, mode: ESchedulingMode.Guaranteed }, ranks: ["MediumLow"] });
      const toggle = wrapper.get('[role="switch"]');
      const fill = () => wrapper.get<HTMLElement>(".guaranteed-allocation").element.style.width;
      expect(fill()).toBe("18.75%");
      await toggle.trigger("click");
      expect(wrapper.find(".guaranteed-allocation").exists()).toBe(false);
      await toggle.trigger("click");
      expect(fill()).toBe("18.75%");
    },
  );

  it("shows a loading track until the selected mode has allocations", async () => {
    const result = {
      orgUnits: [
        {
          id: "a",
          fairShare: { gpu: 4 },
          guaranteed: { gpu: 0 },
          overQuota: { gpu: 4 },
          unmet: { gpu: 6 },
          demand: { gpu: 10 },
          weightShareInRank: 1,
        },
      ],
    };
    vi.mocked(simulateNodePool).mockResolvedValue(result);
    wrapper = renderSimulation(40);
    await wrapper.get('[role="switch"]').trigger("click");
    await vi.advanceTimersByTimeAsync(300);
    expect(wrapper.find(".simulation-values").exists()).toBe(true);
    await wrapper.setProps({ draft: { ...draft, mode: ESchedulingMode.Ranked } });
    expect(wrapper.find('.result-bar[aria-busy="true"] .q-skeleton').exists()).toBe(true);
    expect(wrapper.find(".simulation-values").exists()).toBe(false);
    await vi.advanceTimersByTimeAsync(0);
    expect(wrapper.find(".simulation-values").exists()).toBe(true);
    await wrapper.setProps({ draft });
    expect(wrapper.find(".q-skeleton").exists()).toBe(false);
    expect(wrapper.find('.result-bar[aria-busy="true"] .simulation-values').exists()).toBe(true);
  });

  it("loads the next page when the expanded rank's last row enters the viewport", async () => {
    const intersections = new Map<Element, (visible: boolean) => void>();
    class ScrollObserver {
      constructor(private callback: (entries: Partial<IntersectionObserverEntry>[]) => void) {}
      observe(element: Element) {
        intersections.set(element, (isIntersecting) => this.callback([{ isIntersecting }]));
      }
      disconnect() {}
    }
    vi.stubGlobal("IntersectionObserver", ScrollObserver);
    try {
      wrapper = renderSimulation(40);
      const members = Array.from({ length: 51 }, (_, i) => ({
        ...rows[0],
        orgUnitId: String(i),
        orgUnitName: `demo-${i}`,
        rank: "Medium",
      }));
      const pages = { nextOffset: 50, loadingAll: false, loadNext: vi.fn().mockResolvedValue(true), loadAll: vi.fn() };
      await wrapper.setProps({
        rows: [rows[0]],
        departmentPages: pages,
        rankCounts: { Medium: 51, MediumLow: 1 },
        ranks: ["Medium", "MediumLow"],
        draft: { ...draft, mode: ESchedulingMode.Ranked },
      });
      // The first page has no matching members. The group must still have a scroll target.
      await wrapper.get('[aid="rank-MediumLow"]').trigger("click");
      await wrapper.get('[aid="rank-Medium"]').trigger("click");
      expect(wrapper.findAll(".department-name")).toHaveLength(0);
      expect(wrapper.text()).toContain("Medium (51 departments)");
      const trigger = (visible: boolean) => {
        const target = wrapper.get(".department-page-end div").element;
        const intersect = intersections.get(target);
        if (!intersect) throw new Error("The scroll target was not observed.");
        intersect(visible);
      };
      trigger(false);
      expect(pages.loadNext).not.toHaveBeenCalled();
      expect(wrapper.find('[aid="page-loading-Medium"]').exists()).toBe(false);
      let finishPage: (value: boolean) => void = () => undefined;
      pages.loadNext.mockReturnValueOnce(new Promise<boolean>((resolve) => (finishPage = resolve)));
      trigger(true);
      expect(pages.loadNext).toHaveBeenCalledTimes(1);
      await nextTick();
      expect(wrapper.get('[aid="page-loading-Medium"]').attributes("aria-label")).toBe("Loading more departments");
      finishPage(true);
      await flushPromises();
      expect(wrapper.find('[aid="page-loading-Medium"]').exists()).toBe(false);
      await wrapper.setProps({
        rows: [...members.slice(0, 50), rows[0]],
        departmentPages: { ...pages, nextOffset: 100 },
      });
      expect(wrapper.findAll(".department-name")).toHaveLength(50);
      trigger(true);
      expect(pages.loadNext).toHaveBeenCalledTimes(2);
      await wrapper.setProps({ rows: [...members, rows[0]], departmentPages: { ...pages, nextOffset: undefined } });
      expect(wrapper.findAll(".department-name")).toHaveLength(51);
      expect(wrapper.find(".department-page-end").exists()).toBe(false);
      expect(wrapper.text()).not.toContain("Load more");
      expect(pages.loadAll).not.toHaveBeenCalled();
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("stops paging a rank whose last page is loaded, even when its count says more", async () => {
    vi.stubGlobal(
      "IntersectionObserver",
      class {
        observe() {}
        disconnect() {}
      },
    );
    onTestFinished(() => {
      vi.unstubAllGlobals();
    });
    wrapper = renderSimulation(40);
    const members = Array.from({ length: 3 }, (_, i) => ({
      ...rows[0],
      orgUnitId: String(i),
      orgUnitName: `demo-${i}`,
      rank: "Medium",
    }));
    const pages = { nextOffset: 50, loadingAll: false, loadNext: vi.fn().mockResolvedValue(true), loadAll: vi.fn() };
    await wrapper.setProps({
      rows: [...members, rows[0]],
      departmentPages: pages,
      rankCounts: { Medium: 4, MediumLow: 1 },
      ranks: ["Medium", "MediumLow"],
      draft: { ...draft, mode: ESchedulingMode.Ranked },
    });
    await wrapper.get('[aid="rank-MediumLow"]').trigger("click");
    await wrapper.get('[aid="rank-Medium"]').trigger("click");
    expect(wrapper.find(".department-page-end").exists()).toBe(true);

    await wrapper.setProps({ departmentPages: { ...pages, exhaustedRanks: new Set(["Medium"]) } });

    expect(wrapper.findAll(".department-name")).toHaveLength(3);
    expect(wrapper.find(".department-page-end").exists()).toBe(false);
    expect(pages.loadNext).not.toHaveBeenCalled();
  });

  it("shows a loading row under the shown rows while every page loads", async () => {
    wrapper = renderSimulation(40);
    const members = Array.from({ length: 50 }, (_, i) => ({ ...rows[0], orgUnitId: String(i), orgUnitName: `d-${i}` }));
    await wrapper.setProps({
      rows: members,
      departmentPages: { nextOffset: 50, loadingAll: true, loadNext: vi.fn(), loadAll: vi.fn() },
    });
    expect(wrapper.find('[aid="page-loading-all"]').exists()).toBe(true);

    await wrapper.setProps({
      departmentPages: { nextOffset: undefined, loadingAll: false, loadNext: vi.fn(), loadAll: vi.fn() },
    });
    expect(wrapper.find('[aid="page-loading-all"]').exists()).toBe(false);
  });

  it("waits for matching peers across pages before reporting no results or sending a simulation", async () => {
    wrapper = renderSimulation(40);
    const pages = { nextOffset: 50, loadingAll: false, loadNext: vi.fn(), loadAll: vi.fn().mockResolvedValue(true) };
    await wrapper.setProps({ departmentPages: pages, searchTerm: "Beta" });
    expect(pages.loadAll).toHaveBeenCalledOnce();
    expect(wrapper.text()).not.toContain("No departments match");
    const beta = { ...rows[0], orgUnitId: "b", orgUnitName: "Beta" };
    await wrapper.setProps({ rows: [...rows, beta], departmentPages: { ...pages, nextOffset: undefined } });
    expect(wrapper.findAll(".department-name").map((name) => name.text())).toEqual(["Beta"]);

    // A paged simulation must keep the same requested competitors as the full table.
    await wrapper.setProps({ searchTerm: "", rows, departmentPages: { ...pages, loadingAll: true } });
    await wrapper.get('[role="switch"]').trigger("click");
    await vi.advanceTimersByTimeAsync(500);
    expect(simulateNodePool).not.toHaveBeenCalled();
    await wrapper.setProps({ rows: [...rows, beta], departmentPages: { ...pages, nextOffset: undefined } });
    await vi.advanceTimersByTimeAsync(500);
    expect(vi.mocked(simulateNodePool).mock.lastCall?.[1].orgUnits.map((row) => row.id)).toEqual(["a", "b"]);
  });

  it("turns simulation off when all ranks collapse or a search hides every department", async () => {
    wrapper = renderSimulation(40);
    await wrapper.setProps({ draft: { ...draft, mode: ESchedulingMode.Ranked } });
    const toggle = wrapper.get('[role="switch"]');
    await toggle.trigger("click");
    await wrapper.get('[aid="rank-MediumLow"]').trigger("click");
    expect(toggle.attributes("aria-disabled")).toBe("true");
    expect(toggle.attributes("aria-checked")).toBe("false");
    await wrapper.get('[aid="rank-MediumLow"]').trigger("click");
    await toggle.trigger("click");
    await wrapper.setProps({ searchTerm: "no match" });
    expect(toggle.attributes("aria-disabled")).toBe("true");
    expect(toggle.attributes("aria-checked")).toBe("false");
    expect(document.querySelector(".q-notification")).toBeNull();
    await vi.advanceTimersByTimeAsync(500);
    expect(simulateNodePool).not.toHaveBeenCalled();
  });

  it("describes a rejected local draft at the simulation control without showing a notification", async () => {
    wrapper = renderSimulation(40);
    await wrapper.setProps({ draft: { ...draft, departments: { a: { id: "a", weight: -1 } } } });
    const toggle = wrapper.get('[aid="simulate-demand"]');
    await toggle.trigger("click");
    await vi.advanceTimersByTimeAsync(300);

    const description = toggle.attributes("aria-describedby");
    expect(description).toBeTruthy();
    expect(wrapper.get(`[id="${description}"]`).text()).toBe("Weight must be a whole number from 0 to 20.");
    expect(document.querySelector('.q-notification[role="alert"]')).toBeNull();
    expect(wrapper.find('[role="alert"]').exists()).toBe(false);
    expect(simulateNodePool).not.toHaveBeenCalled();
  });

  it("keeps an invalid weight in its editor without changing the active simulation", async () => {
    wrapper = renderSimulation(40, document.body);
    await wrapper.setProps({ readonly: false });
    await wrapper.get('[aid="simulate-demand"]').trigger("click");
    await vi.advanceTimersByTimeAsync(300);
    expect(simulateNodePool).toHaveBeenCalledTimes(1);

    await wrapper.getComponent(DepartmentResourceEditor).get(".cell-trigger").trigger("click");
    await vi.advanceTimersByTimeAsync(300);
    const popup = new DOMWrapper(document.body).get(".scheduling-resource-popup--weight");
    await popup.get('input[type="number"]').setValue("21");
    expect(popup.text()).toContain("Enter a whole number from 0 to 20");
    const apply = popup.findAll("button").find((button) => button.text() === "APPLY");
    expect(apply).toBeDefined();
    await apply?.trigger("click");
    await vi.advanceTimersByTimeAsync(300);
    expect(wrapper.emitted("edit")).toBeUndefined();
    expect(simulateNodePool).toHaveBeenCalledTimes(1);
    expect(document.querySelector('.q-notification[role="alert"]')).toBeNull();
  });

  it("explains the scenario limit near the simulation switch without sending a request", async () => {
    wrapper = renderSimulation(40, document.body);
    await wrapper.setProps({
      rows: Array.from({ length: 501 }, (_, index) => ({
        ...rows[0],
        orgUnitId: String(index),
        orgUnitName: `Department ${index}`,
      })),
    });
    const toggle = wrapper.get('[aid="simulate-demand"]');
    await toggle.trigger("click");
    await wrapper.get(".simulation-control > span").trigger("mouseenter");
    await vi.advanceTimersByTimeAsync(300);

    const description = toggle.attributes("aria-describedby");
    expect(description).toBeTruthy();
    expect(wrapper.get(`[id="${description}"]`).text()).toBe("Simulation supports 1–500 departments.");
    expect(document.querySelector('[role="tooltip"].scheduling-help-popup')?.textContent).toBe(
      "Simulation supports 1–500 departments.",
    );
    expect(document.querySelector('.q-notification[role="alert"]')).toBeNull();
    expect(simulateNodePool).not.toHaveBeenCalled();
  });

  it.each([undefined, 0])("cancels a queued simulation when capacity becomes %s", async (capacity) => {
    wrapper = renderSimulation(8);
    await wrapper.get('[role="switch"]').trigger("click");
    expect(wrapper.find(".demand-slider").exists()).toBe(true);
    await wrapper.setProps({ capacity });
    await vi.advanceTimersByTimeAsync(500);
    expect(simulateNodePool).not.toHaveBeenCalled();
  });

  it.each([undefined, 0])(
    "clears simulation at capacity %s and keeps demand for an explicit restart",
    async (capacity) => {
      wrapper = renderSimulation(40);
      const toggle = wrapper.get('[role="switch"]');
      await toggle.trigger("click");
      await wrapper.get('input[aria-label="Simulated GPU demand for Alpha"]').setValue("13");
      await vi.advanceTimersByTimeAsync(500);
      expect(simulateNodePool).toHaveBeenCalledTimes(1);
      expect(vi.mocked(simulateNodePool).mock.lastCall?.[1].orgUnits[0].demand?.gpu).toBe(13);

      await wrapper.setProps({ capacity });
      expect(toggle.attributes("aria-checked")).toBe("false");
      expect(toggle.attributes("aria-disabled")).toBe("true");
      expect(wrapper.text()).not.toContain(hint);
      expect(wrapper.find(".demand-slider").exists()).toBe(false);
      expect(wrapper.get(".result-bar").classes()).not.toContain("simulation-bar");
      expect(wrapper.find(".weight-marker").exists()).toBe(true);
      await vi.advanceTimersByTimeAsync(500);
      expect(simulateNodePool).toHaveBeenCalledTimes(1);

      await wrapper.setProps({ capacity: 32 });
      expect(toggle.attributes("aria-checked")).toBe("false");
      expect(toggle.attributes("aria-disabled")).toBeUndefined();
      expect(toggle.attributes("aria-describedby")).toBeUndefined();
      expect(wrapper.text()).not.toContain(hint);
      expect(wrapper.text()).not.toContain(emptyPoolHint);
      await vi.advanceTimersByTimeAsync(500);
      expect(simulateNodePool).toHaveBeenCalledTimes(1);
      await toggle.trigger("click");
      expect((wrapper.get(".demand-slider").element as HTMLInputElement).value).toBe("13");
      await vi.advanceTimersByTimeAsync(500);
      expect(vi.mocked(simulateNodePool).mock.lastCall?.[1].orgUnits[0].demand?.gpu).toBe(13);
      expect(simulateNodePool).toHaveBeenCalledTimes(2);
    },
  );
});

describe("scheduling department table", () => {
  it("keeps Reset active except while loading or read-only", async () => {
    const wrapper = renderSimulation(40);
    try {
      const reset = wrapper.get<HTMLButtonElement>('[aid="reset-scheduling"]');
      await wrapper.setProps({ readonly: false });
      expect(reset.element.disabled).toBe(false);
      await reset.trigger("click");
      expect(wrapper.emitted("discard")).toHaveLength(1);

      await wrapper.setProps({ loading: true });
      expect(reset.element.disabled).toBe(true);
      await wrapper.setProps({ loading: false, readonly: true });
      expect(reset.element.disabled).toBe(true);
      await wrapper.setProps({ readonly: false });
      expect(reset.element.disabled).toBe(false);
    } finally {
      wrapper.unmount();
    }
  });

  it("shows rank filters and row selection only for ranked scheduling modes", async () => {
    const wrapper = mount(Table, {
      props: { rows, draft, aggregates: {}, ranks: ["MediumLow"], readonly: false, canView: true, loading: false },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    try {
      expect(wrapper.findComponent(SchedulingFilters).props("ranked")).toBe(false);
      expect(wrapper.find('[aria-label="Select Alpha"]').exists()).toBe(false);
      await wrapper.setProps({ draft: { ...draft, mode: ESchedulingMode.Ranked } });
      expect(wrapper.findComponent(SchedulingFilters).props("ranked")).toBe(true);
      expect(wrapper.find('[aria-label="Select Alpha"]').exists()).toBe(true);
    } finally {
      wrapper.unmount();
    }
  });
  it("shows demand beyond a finite maximum and caps the result as limits change", async () => {
    vi.useFakeTimers();
    const response = {
      orgUnits: [
        {
          id: "a",
          demand: { gpu: 8 },
          fairShare: { gpu: 8 },
          guaranteed: { gpu: 3 },
          overQuota: { gpu: 5 },
          unmet: { gpu: 0 },
          weightShareInRank: 1,
        },
      ],
    };
    const transport = vi.mocked(simulateNodePool).mockReset().mockResolvedValue(response);
    const currentDraft = {
      ...draft,
      mode: ESchedulingMode.Guaranteed,
      maxAllocation: true,
      departments: { a: { id: "a", limit: 8 } },
    };
    const wrapper = mount(Table, {
      props: {
        poolId: "17",
        rows,
        draft: currentDraft,
        capacity: 16,
        aggregates: {},
        ranks: ["MediumLow"],
        readonly: false,
        loading: false,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
        stubs: { QTooltip: { template: "<div><slot /></div>" } },
      },
    });
    try {
      await wrapper.get('[role="switch"]').trigger("click");
      await vi.advanceTimersByTimeAsync(300);
      const input = wrapper.get('input[type="range"]');
      const markerPosition = () =>
        (wrapper.get(".max-allocation-marker").element.parentElement as HTMLElement).style.getPropertyValue(
          "--max-allocation",
        );
      const width = (part: string) => (wrapper.get(part).element as HTMLElement).style.width;
      expect(markerPosition()).toBe("50%");
      (input.element as HTMLInputElement).value = "12";
      await input.trigger("input");
      expect(wrapper.get(".demand-chip").text()).toBe("12 GPUs");
      expect(width(".unmet")).toBe("0%");
      expect(wrapper.text()).toContain("Simulated real-time GPU demand 8");
      transport.mockImplementationOnce(async () => {
        await new Promise((resolve) => setTimeout(resolve, 100));
        return response;
      });
      await input.trigger("change");
      await vi.advanceTimersByTimeAsync(300);
      expect(transport.mock.calls.at(-1)?.[1].orgUnits[0].demand?.gpu).toBe(12);
      expect(width(".unmet")).toBe("0%");
      expect(wrapper.text()).toContain("Simulated real-time GPU demand 8");
      await vi.advanceTimersByTimeAsync(100);
      expect(width(".allocated")).toBe("50%");
      expect(width(".unmet")).toBe("25%");
      expect(wrapper.get(".demand-chip").text()).toBe("12 GPUs");
      expect(wrapper.text()).toContain("Expected over-quota GPU allocation 5");
      expect(wrapper.text()).toContain("Unmet GPU demand 4");
      for (const limit of [4, 0]) {
        await wrapper.setProps({ draft: { ...currentDraft, departments: { a: { id: "a", limit } } } });
        expect(markerPosition()).toBe(`${(limit / 16) * 100}%`);
        expect(width(".allocated")).toBe(`${(limit / 16) * 100}%`);
        expect(width(".unmet")).toBe(`${((12 - limit) / 16) * 100}%`);
        expect((input.element as HTMLInputElement).value).toBe("12");
      }
      await wrapper.setProps({ draft: { ...currentDraft, departments: { a: { id: "a", limit: -1 } } } });
      expect(wrapper.find(".max-allocation-marker").exists()).toBe(false);
      await wrapper.setProps({ draft: { ...currentDraft, maxAllocation: false } });
      expect(wrapper.find(".max-allocation-marker").exists()).toBe(false);
    } finally {
      wrapper.unmount();
      vi.useRealTimers();
    }
  });
  it("commits integer demand on change, keeps drag previews local, and preserves demand across modes", async () => {
    vi.useFakeTimers();
    const transport = vi
      .mocked(simulateNodePool)
      .mockReset()
      .mockResolvedValue({
        orgUnits: [
          {
            id: "a",
            fairShare: { gpu: 10.4 },
            guaranteed: { gpu: 3.2 },
            overQuota: { gpu: 7.2 },
            unmet: { gpu: 22.1 },
            demand: { gpu: 32.5 },
            weightShareInRank: 0.25,
          },
        ],
      });
    const currentDraft: SchedulingDraft = {
      ...draft,
      mode: ESchedulingMode.Guaranteed,
      maxAllocation: true,
      departments: { a: { id: "a", limit: 40.8 } },
    };
    const wrapper = mount(Table, {
      props: {
        poolId: "17",
        rows,
        draft: currentDraft,
        capacity: 65,
        aggregates: {},
        ranks: ["MediumLow"],
        readonly: false,
        loading: false,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    try {
      wrapper.findComponent(QToggle).vm.$emit("update:modelValue", true);
      await wrapper.vm.$nextTick();
      await vi.advanceTimersByTimeAsync(300);
      expect(transport).toHaveBeenCalledTimes(1);
      expect(transport.mock.calls[0][1].orgUnits[0].demand).toBeUndefined();
      const input = wrapper.get('input[type="range"]');
      expect(input.attributes("step")).toBe("1");
      expect(input.attributes("max")).toBe("65");
      expect((input.element as HTMLInputElement).value).toBe("33");
      const chip = wrapper.get(".demand-chip");
      expect(chip.text()).toBe("33 GPUs");
      (input.element as HTMLInputElement).value = "0";
      await input.trigger("input");
      expect(chip.text()).toBe("0 GPUs");
      (input.element as HTMLInputElement).value = "1";
      await input.trigger("input");
      expect(chip.text()).toBe("1 GPU");
      (input.element as HTMLInputElement).value = "45.7";
      await input.trigger("input");
      expect((input.element as HTMLInputElement).value).toBe("46");
      expect(chip.text()).toBe("46 GPUs");
      await vi.advanceTimersByTimeAsync(600);
      expect(transport).toHaveBeenCalledTimes(1);
      await input.trigger("change");
      await vi.advanceTimersByTimeAsync(300);
      expect(transport.mock.calls.at(-1)?.[1].orgUnits[0].demand).toEqual({ gpu: 46 });
      // A native keyboard change also commits without requiring a drag/input event.
      (input.element as HTMLInputElement).value = "39";
      await input.trigger("change");
      await vi.advanceTimersByTimeAsync(300);
      expect(transport.mock.calls.at(-1)?.[1].orgUnits[0].demand).toEqual({ gpu: 39 });
      for (const mode of [ESchedulingMode.Proportional, ESchedulingMode.Ranked, ESchedulingMode.Guaranteed] as const) {
        await wrapper.setProps({ draft: { ...currentDraft, mode } });
        await vi.advanceTimersByTimeAsync(300);
        expect(wrapper.findComponent(QToggle).props("modelValue")).toBe(true);
        expect((wrapper.get('input[type="range"]').element as HTMLInputElement).value).toBe("39");
        expect(transport.mock.calls.at(-1)?.[1].orgUnits[0].demand).toEqual({ gpu: 39 });
      }
    } finally {
      wrapper.unmount();
      vi.useRealTimers();
    }
  });
  it("uses consistent integer simulation totals in labels and tooltip while retaining fractional geometry and settings", async () => {
    vi.useFakeTimers();
    vi.mocked(simulateNodePool)
      .mockReset()
      .mockResolvedValue({
        orgUnits: [
          {
            id: "a",
            fairShare: { gpu: 1.4 },
            guaranteed: { gpu: 0.6 },
            overQuota: { gpu: 0.8 },
            unmet: { gpu: 1.1 },
            demand: { gpu: 2.5 },
            weightShareInRank: 0.12345,
          },
        ],
      });
    const wrapper = mount(Table, {
      props: {
        poolId: "17",
        nodePoolWizard: true,
        rows,
        draft: {
          ...draft,
          mode: ESchedulingMode.Guaranteed,
          maxAllocation: true,
          departments: { a: { id: "a", quota: 0.6, limit: 3.7 } },
        },
        capacity: 5,
        aggregates: {},
        ranks: ["MediumLow"],
        readonly: false,
        loading: false,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
        stubs: { QTooltip: { template: '<div class="rendered-tooltip"><slot /></div>' } },
      },
    });
    try {
      expect(wrapper.findAll(".result-tooltip-description")).toHaveLength(3);
      expect(wrapper.find(".max-allocation-marker").exists()).toBe(true);
      await wrapper.setProps({ nodePoolWizard: false });
      expect(wrapper.get(".guaranteed-allocation").attributes("style")).toContain("width: 12%");
      expect(wrapper.find(".max-allocation-marker").exists()).toBe(true);
      await wrapper.setProps({ nodePoolWizard: true });
      wrapper.findComponent(QToggle).vm.$emit("update:modelValue", true);
      await wrapper.vm.$nextTick();
      await vi.advanceTimersByTimeAsync(300);
      expect(wrapper.get(".allocated").text()).toBe("1");
      expect(wrapper.get(".unmet").text()).toBe("2");
      expect(parseFloat((wrapper.get(".allocated").element as HTMLElement).style.width)).toBeCloseTo(28, 8);
      expect(parseFloat((wrapper.get(".unmet").element as HTMLElement).style.width)).toBeCloseTo(22, 8);
      expect(wrapper.find(".guaranteed-allocation").exists()).toBe(false);
      expect(wrapper.find(".allocation-marker").exists()).toBe(false);
      expect(wrapper.find(".max-allocation-marker").exists()).toBe(true);
      expect((wrapper.get(".weight-marker").element as HTMLElement).style.left).toBe("12.345%");
      const entries = wrapper.findAll(".result-tooltip-description").map((entry) => entry.text());
      expect(entries).toEqual([
        "Guaranteed GPU allocation 0.6",
        "Weight within rank 12.35%",
        "Max GPU allocation 3.7",
        "Expected over-quota GPU allocation 0",
        "Unmet GPU demand 2",
        "Simulated real-time GPU demand 3",
      ]);
      const weightCell = wrapper
        .findAllComponents({ name: "DepartmentResourceEditor" })
        .find((editor) => editor.props("title") === "Weight within rank");
      expect(weightCell?.props("displayValue")).toBe("12.35%");
      const allocationMarkers = () =>
        wrapper
          .findAll(".result-tooltip-entry")
          .filter((entry) => entry.text().includes("GPU allocation") && !entry.text().startsWith("Max"));
      for (const entry of allocationMarkers()) {
        expect(entry.get(".result-tooltip-swatch").classes()).toContain(
          entry.text().includes("over-quota") ? "swatch-over-quota" : "swatch-guaranteed",
        );
      }
      await wrapper.setProps({ draft: { ...wrapper.props("draft"), maxAllocation: false } });
      await vi.advanceTimersByTimeAsync(300);
      expect(wrapper.findAll(".result-tooltip-description")).toHaveLength(5);
      expect(wrapper.find(".max-allocation-marker").exists()).toBe(false);
      await wrapper.setProps({ nodePoolWizard: false });
      expect(wrapper.text()).not.toContain("Expected guaranteed GPU allocation");
      expect(wrapper.find(".allocation-marker").exists()).toBe(false);
      expect(wrapper.find(".weight-marker").exists()).toBe(true);
      await wrapper.setProps({ nodePoolWizard: true });
      for (const mode of [ESchedulingMode.Proportional, ESchedulingMode.Ranked]) {
        await wrapper.setProps({ draft: { ...draft, mode } });
        await vi.advanceTimersByTimeAsync(300);
        expect(wrapper.find(".allocation-marker").exists()).toBe(true);
        expect(wrapper.find(".weight-marker").exists()).toBe(false);
        const [expected] = allocationMarkers();
        expect(expected.text()).toContain("Expected GPU allocation");
        expect(expected.get(".result-tooltip-swatch").classes()).toContain("swatch-guaranteed");
      }
    } finally {
      wrapper.unmount();
      vi.useRealTimers();
    }
  });
  it.each([
    { value: 0.0003, automatic: false, display: "<0.01%", marker: "0.003%" },
    { value: 0, automatic: false, display: "0%", marker: "0%" },
    { value: 0.006, automatic: false, display: "0.06%", marker: "0.06%" },
    { value: 0.001, automatic: true, display: "0.01%", marker: "0.01%" },
    { value: 0, automatic: true, display: "0.1%", marker: "0.0999001%" },
    { value: 4.996, automatic: true, display: "49.96%", marker: "49.96%" },
    { value: 4.996, automatic: false, display: "49.96%", marker: "49.96%" },
  ])(
    "formats scheduling weight $value with automatic=$automatic without rounding geometry",
    async ({ value, automatic, display, marker }) => {
      const tiny = { ...rows[0], resources: { gpu: { deserved: value, overQuotaWeight: value } } };
      const wrapper = mount(Table, {
        props: {
          nodePoolWizard: true,
          rows: [tiny],
          baselineRows: [
            tiny,
            { ...tiny, orgUnitId: "hidden", resources: { gpu: { deserved: 10 - value, overQuotaWeight: 10 - value } } },
          ],
          draft: { ...draft, mode: ESchedulingMode.Guaranteed, automaticWeights: automatic },
          aggregates: { MediumLow: { weightsSum: 10, automaticWeightsSum: 10, deservedSum: 10 } },
          ranks: ["MediumLow"],
          readonly: false,
          loading: false,
        },
        global: {
          plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
          directives: { "click-outside": {}, permission: {} },
          stubs: { QTooltip: { template: "<div><slot /></div>" } },
        },
      });
      try {
        const editor = wrapper.findAllComponents(DepartmentResourceEditor).find((e) => e.props("kind") === "weight");
        expect(editor?.props("displayValue")).toBe(display);
        expect(wrapper.findAll(".result-tooltip-description").map((item) => item.text())).toContain(
          `Weight within rank ${display}`,
        );
        expect(parseFloat((wrapper.get(".weight-marker").element as HTMLElement).style.left)).toBeCloseTo(
          parseFloat(marker),
          8,
        );
        if (parseFloat(marker) < 0.1) {
          await wrapper.setProps({ nodePoolWizard: false });
          expect(editor?.props("displayValue")).toBe(display);
        }
      } finally {
        wrapper.unmount();
      }
    },
  );
  const weightPopup = {
    template: '<td><span class="applied-weight">{{ displayValue }}</span><slot name="input" /></td>',
    props: ["displayValue", "isSubmitDisabled"],
    emits: ["apply", "reset", "before-show"],
  };
  it.each([ESchedulingMode.Proportional, ESchedulingMode.Ranked] as const)(
    "hides maximum-allocation columns and editors in %s while the setting is off",
    (mode) => {
      const wrapper = mount(Table, {
        props: {
          rows,
          draft: { ...draft, mode, maxAllocation: false, departments: { a: { id: "a", limit: 7 } } },
          aggregates: {},
          ranks: ["MediumLow"],
          readonly: false,
          loading: false,
        },
        global: {
          plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
          directives: { "click-outside": {}, permission: {} },
        },
      });
      expect(wrapper.get("thead").text()).not.toContain("Max GPU allocation");
      expect(
        wrapper.findAllComponents(DepartmentResourceEditor).filter((editor) => editor.props("kind") === "limit"),
      ).toHaveLength(0);
      wrapper.unmount();
    },
  );
  it("preserves table space while filtering and releases it when cleared", async () => {
    const wrapper = mount(Table, {
      props: { rows, draft, aggregates: {}, ranks: [], readonly: false, loading: false },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    wrapper.findComponent(QResizeObserver).vm.$emit("resize", { height: 420, width: 1000 });
    await wrapper.setProps({ searchTerm: "missing", rows: [] });
    expect(wrapper.get(".department-table-content").attributes("style")).toContain("min-height: 420px");
    wrapper.findComponent(QResizeObserver).vm.$emit("resize", { height: 100, width: 1000 });
    await wrapper.vm.$nextTick();
    expect(wrapper.get(".department-table-content").attributes("style")).toContain("420px");
    await wrapper.setProps({ searchTerm: "", rows });
    expect(wrapper.get(".department-table-content").attributes("style") ?? "").not.toContain("min-height");
    wrapper.unmount();
  });
  it.each([
    [ESchedulingMode.Proportional, "6.09%"],
    [ESchedulingMode.Ranked, "46.67%"],
    [ESchedulingMode.Guaranteed, "46.67%"],
  ] as const)(
    "previews the proposed weight share in %s without changing applied table values",
    async (mode, proposed) => {
      const peers = [
        rows[0],
        { ...rows[0], orgUnitId: "b", orgUnitName: "Beta", resources: { gpu: { overQuotaWeight: 1 } } },
        { ...rows[0], orgUnitId: "c", orgUnitName: "Gamma", resources: { gpu: { overQuotaWeight: 7 } } },
        { ...rows[0], orgUnitId: "d", orgUnitName: "Delta", resources: { gpu: { overQuotaWeight: 0 } } },
        {
          ...rows[0],
          orgUnitId: "h",
          orgUnitName: "Higher",
          rank: "High",
          resources: { gpu: { overQuotaWeight: 100 } },
        },
      ];
      const currentDraft: SchedulingDraft = { ...draft, mode };
      const wrapper = mount(Table, {
        props: {
          rows: peers,
          baselineRows: peers,
          draft: currentDraft,
          aggregates: {
            all: { weightsSum: 110, deservedSum: 3 },
            MediumLow: { weightsSum: 10, deservedSum: 3 },
            High: { weightsSum: 100, deservedSum: 0 },
          },
          ranks: ["High", "MediumLow"],
          readonly: false,
          loading: false,
        },
        global: {
          plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
          directives: { "click-outside": {}, permission: {} },
          stubs: { EditableCellPopup: weightPopup },
        },
      });
      const editor = wrapper
        .findAllComponents(DepartmentResourceEditor)
        .find((item) => item.props("kind") === "weight" && item.props("id") === "a");
      if (!editor) throw new Error("Weight editor is unavailable.");
      const applied = editor.get(".applied-weight").text();
      const markerBefore = wrapper.findAll(".weight-marker").map((marker) => marker.attributes("style"));
      editor.findComponent(weightPopup).vm.$emit("before-show");
      await editor.get("input").setValue("7");
      expect(editor.get(".weight-percentage").text()).toBe(`(${proposed})`);
      expect(editor.get(".applied-weight").text()).toBe(applied);
      expect(wrapper.findAll(".weight-marker").map((marker) => marker.attributes("style"))).toEqual(markerBefore);
      expect(wrapper.emitted("edit")).toBeUndefined();
      editor.findComponent(weightPopup).vm.$emit("reset");
      await wrapper.vm.$nextTick();
      expect((editor.get("input").element as HTMLInputElement).value).toBe("2");
      expect(editor.get(".weight-percentage").text()).toBe(`(${applied})`);
      await editor.get("input").setValue("7");
      editor.findComponent(weightPopup).vm.$emit("apply");
      expect(wrapper.emitted("edit")).toEqual([[{ id: "a", weight: 7 }]]);
      await wrapper.setProps({ draft: { ...currentDraft, departments: { a: { id: "a", weight: 7 } } } });
      expect(editor.get(".applied-weight").text()).toBe(proposed);
      wrapper.unmount();
    },
  );
  it("previews zero weights and avoids a stale percentage for invalid input", async () => {
    const zero = { ...rows[0], resources: { gpu: { overQuotaWeight: 0 } } };
    const wrapper = mount(Table, {
      props: {
        rows: [zero],
        baselineRows: [zero],
        draft,
        aggregates: { all: { weightsSum: 0, deservedSum: 0 } },
        ranks: [],
        readonly: false,
        loading: false,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
        stubs: { EditableCellPopup: weightPopup },
      },
    });
    const editor = wrapper.findComponent(DepartmentResourceEditor);
    expect(editor.get(".weight-percentage").text()).toBe("(0%)");
    await editor.get("input").setValue("5");
    expect(editor.get(".weight-percentage").text()).toBe("(100%)");
    for (const invalid of ["", "-1", "0.5"]) {
      await editor.get("input").setValue(invalid);
      expect(editor.find(".weight-percentage").exists()).toBe(false);
      editor.findComponent(weightPopup).vm.$emit("apply");
    }
    expect(wrapper.emitted("edit")).toBeUndefined();
    wrapper.unmount();
  });
  it("previews the final unknown custom weight only when every other peer is known with full visibility", async () => {
    const peers = [rows[0], { ...rows[0], orgUnitId: "b", orgUnitName: "Beta" }];
    const currentDraft: SchedulingDraft = { ...draft, departments: { b: { id: "b", weight: 3 } } };
    const wrapper = mount(Table, {
      props: {
        rows: peers,
        baselineRows: peers,
        draft: currentDraft,
        aggregates: { all: { weightsSum: 6, deservedSum: 6, rawWeightsSum: undefined } },
        ranks: [],
        rawWeightsAvailable: false,
        readonly: false,
        loading: false,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
        stubs: { EditableCellPopup: weightPopup },
      },
    });
    const editor = wrapper.findAllComponents(DepartmentResourceEditor).find((item) => item.props("id") === "a");
    if (!editor) throw new Error("Weight editor is unavailable.");
    editor.findComponent(weightPopup).vm.$emit("before-show");
    await editor.get("input").setValue("7");
    expect(editor.get(".weight-percentage").text()).toBe("(70%)");
    expect(editor.get(".applied-weight").text()).toBe("Unknown");
    await wrapper.setProps({ totalsComplete: false });
    expect(editor.get(".weight-percentage").text()).toBe("(Unknown)");
    await wrapper.setProps({ totalsComplete: true, baselineRows: undefined });
    expect(editor.get(".weight-percentage").text()).toBe("(Unknown)");
    await wrapper.setProps({ baselineRows: peers, draft });
    expect(editor.get(".weight-percentage").text()).toBe("(Unknown)");
    expect(wrapper.emitted("edit")).toBeUndefined();
    wrapper.unmount();
  });
  it("allows quota above a preserved limit only after maximum allocation is disabled", async () => {
    const resourcePopup = {
      template: '<td><slot name="input" /></td>',
      emits: ["apply", "reset", "before-show"],
    };
    const currentDraft: SchedulingDraft = {
      ...draft,
      mode: ESchedulingMode.Guaranteed,
      maxAllocation: true,
      departments: { a: { id: "a", quota: 20, limit: 30 } },
    };
    const wrapper = mount(Table, {
      props: {
        rows,
        draft: currentDraft,
        aggregates: { all: { weightsSum: 2, deservedSum: 3 } },
        ranks: ["MediumLow"],
        capacity: 100,
        readonly: false,
        loading: false,
        loadQuotaContext: async () => ({ childQuotaSum: 0 }),
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
        stubs: { EditableCellPopup: resourcePopup },
      },
    });
    const quota = wrapper.findAllComponents(DepartmentResourceEditor).find((editor) => editor.props("kind") === "quota");
    if (!quota) throw new Error("Quota editor is unavailable.");
    quota.findComponent(resourcePopup).vm.$emit("before-show");
    await flushPromises();
    await quota.get("input").setValue("40");
    quota.findComponent(resourcePopup).vm.$emit("apply");
    expect(wrapper.emitted("edit")).toBeUndefined();
    await wrapper.setProps({ draft: { ...currentDraft, maxAllocation: false } });
    quota.findComponent(resourcePopup).vm.$emit("apply");
    expect(wrapper.emitted("edit")).toEqual([[{ id: "a", quota: 40 }]]);
    expect(wrapper.props("draft").departments.a.limit).toBe(30);
    await wrapper.setProps({ draft: currentDraft });
    quota.findComponent(resourcePopup).vm.$emit("apply");
    expect(wrapper.emitted("edit")).toHaveLength(1);
    wrapper.unmount();
  });
  it.each([ESchedulingMode.Proportional, ESchedulingMode.Ranked] as const)(
    "validates an active maximum against quota only in Guaranteed mode, starting from %s",
    async (mode) => {
      const resourcePopup = { template: '<td><slot name="input" /></td>', emits: ["apply", "reset", "before-show"] };
      const currentDraft: SchedulingDraft = {
        ...draft,
        mode,
        maxAllocation: true,
        departments: { a: { id: "a", quota: 20, limit: 30 } },
      };
      const wrapper = mount(Table, {
        props: {
          rows,
          draft: currentDraft,
          aggregates: {},
          ranks: ["MediumLow"],
          readonly: false,
          loading: false,
        },
        global: {
          plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
          directives: { "click-outside": {}, permission: {} },
          stubs: { EditableCellPopup: resourcePopup },
        },
      });
      expect(wrapper.get("thead").text()).toContain("Max GPU allocation");
      const initial = wrapper
        .findAllComponents(DepartmentResourceEditor)
        .find((editor) => editor.props("kind") === "limit");
      if (!initial) throw new Error("Maximum allocation editor is unavailable.");
      await initial.get("input").setValue("10");
      initial.findComponent(resourcePopup).vm.$emit("apply");
      expect(wrapper.emitted("edit")).toEqual([[{ id: "a", limit: 10 }]]);
      await wrapper.setProps({ draft: { ...currentDraft, mode: ESchedulingMode.Guaranteed } });
      const maximum = wrapper
        .findAllComponents(DepartmentResourceEditor)
        .find((editor) => editor.props("kind") === "limit");
      if (!maximum) throw new Error("Maximum allocation editor is unavailable.");
      await maximum.get("input").setValue("10");
      maximum.findComponent(resourcePopup).vm.$emit("apply");
      expect(wrapper.emitted("edit")).toHaveLength(1);
      await maximum.get("input").setValue("25");
      maximum.findComponent(resourcePopup).vm.$emit("apply");
      expect(wrapper.emitted("edit")).toEqual([[{ id: "a", limit: 10 }], [{ id: "a", limit: 25 }]]);
      await wrapper.setProps({ draft: currentDraft });
      expect(
        wrapper.findAllComponents(DepartmentResourceEditor).some((editor) => editor.props("kind") === "limit"),
      ).toBe(true);
      expect(wrapper.props("draft").departments.a.quota).toBe(20);
      wrapper.unmount();
    },
  );
  it("hides the rank action in Proportional and restores the selection when returning to Ranked", async () => {
    const currentDraft: SchedulingDraft = {
      ...draft,
      mode: ESchedulingMode.Ranked,
      departments: { a: { id: "a", rank: "MediumLow" } },
    };
    const wrapper = mount(Table, {
      props: {
        rows,
        draft: currentDraft,
        aggregates: {},
        ranks: ["MediumLow"],
        readonly: false,
        loading: false,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    const alpha = wrapper.findAllComponents(QCheckbox).find((item) => item.attributes("aria-label") === "Select Alpha");
    if (!alpha) throw new Error("Department selection is unavailable.");
    alpha.vm.$emit("update:modelValue", true);
    await wrapper.vm.$nextTick();
    expect(wrapper.get('[aid="move-departments"]').isVisible()).toBe(true);
    await wrapper.setProps({ draft: { ...currentDraft, mode: ESchedulingMode.Proportional } });
    expect(wrapper.find('[aid="move-departments"]').exists()).toBe(false);
    expect(wrapper.find(".selected-rows-actions").exists()).toBe(false);
    expect(wrapper.get('[aid="advanced-settings"]').isVisible()).toBe(true);
    expect(wrapper.props("draft").departments.a.rank).toBe("MediumLow");
    await wrapper.setProps({ draft: currentDraft });
    expect(wrapper.get('[aid="move-departments"]').isVisible()).toBe(true);
    expect(wrapper.get(".selected-rows-actions").text()).toContain("1 selected");
    const restored = wrapper
      .findAllComponents(QCheckbox)
      .find((item) => item.attributes("aria-label") === "Select Alpha");
    expect(restored?.props("modelValue")).toBe(true);
    wrapper.unmount();
  });
  it("recovers custom percentages only from a complete set of known draft peer weights", async () => {
    const peers = [
      rows[0],
      { ...rows[0], orgUnitId: "b", orgUnitName: "Beta" },
      { ...rows[0], orgUnitId: "c", orgUnitName: "Gamma" },
      { ...rows[0], orgUnitId: "d", orgUnitName: "Delta" },
    ];
    const currentDraft: SchedulingDraft = {
      ...draft,
      mode: ESchedulingMode.Guaranteed,
      departments: { a: { id: "a", weight: 0 }, b: { id: "b", weight: 1 }, c: { id: "c", weight: 2 } },
    };
    const wrapper = mount(Table, {
      props: {
        rows: peers,
        baselineRows: peers,
        draft: currentDraft,
        aggregates: { MediumLow: { weightsSum: 12, deservedSum: 12, rawWeightsSum: undefined } },
        ranks: ["MediumLow"],
        rawWeightsAvailable: false,
        readonly: false,
        loading: false,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    const displayedWeights = () =>
      wrapper
        .findAllComponents(DepartmentResourceEditor)
        .filter((editor) => editor.props("kind") === "weight")
        .map((editor) => editor.get('[role="button"]').text());
    expect(displayedWeights()).toEqual(["Unknown", "Unknown", "Unknown", "Unknown"]);
    const completeDraft = { ...currentDraft, departments: { ...currentDraft.departments, d: { id: "d", weight: 7 } } };
    await wrapper.setProps({ draft: completeDraft });
    expect(displayedWeights()).toEqual(["0%", "10%", "20%", "70%"]);
    await wrapper.setProps({ rows: [peers[1]], searchTerm: "Beta" });
    expect(displayedWeights()).toEqual(["10%"]);
    await wrapper.setProps({
      draft: {
        ...completeDraft,
        departments: { ...completeDraft.departments, d: { id: "d", weight: 7, rank: "High" } },
      },
    });
    expect(displayedWeights()).toEqual(["33.33%"]);
    await wrapper.setProps({ totalsComplete: false });
    expect(displayedWeights()).toEqual(["Unknown"]);
    await wrapper.setProps({ totalsComplete: true, baselineRows: undefined });
    expect(displayedWeights()).toEqual(["Unknown"]);
    wrapper.unmount();
  });
  it("shows unranked departments for a saved Guaranteed pool with ranks off", async () => {
    const wrapper = renderSimulation(8);
    try {
      await wrapper.setProps({
        draft: { ...draft, mode: ESchedulingMode.Guaranteed, capabilities: { quota: true, ranks: false } },
      });
      expect(wrapper.find(".rank-header").exists()).toBe(false);
      expect(wrapper.get(".department-name").text()).toBe("Alpha");
      expect(wrapper.get(".order-weight").text()).toBe("#2");
      expect(wrapper.text()).not.toContain("Weight within rank");
    } finally {
      wrapper.unmount();
    }
  });
  it("counts draft rank moves and shows all matching departments", async () => {
    const wrapper = mount(Table, {
      props: {
        rows: [...rows, { ...rows[0], id: "resource-b", orgUnitId: "b", orgUnitName: "Beta", rank: "High" }],
        draft: { ...draft, mode: ESchedulingMode.Ranked, departments: { a: { id: "a", rank: "High" } } },
        aggregates: {},
        ranks: ["High", "MediumLow"],
        rankCounts: { High: 1, MediumLow: 1 },
        readonly: false,
        loading: false,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    await wrapper.get('[aid="rank-High"]').trigger("click");
    expect(wrapper.text()).toContain("High (2 departments)");
    expect(wrapper.text()).toContain("Alpha");
    expect(wrapper.text()).toContain("Beta");
    expect(wrapper.find('[aid="load-rank-High"]').exists()).toBe(false);
    const beta = wrapper.props("rows")[1];
    await wrapper.setProps({ rows: [beta], baselineRows: [...rows, beta], rankFilter: "High" });
    expect(wrapper.text()).toContain("Alpha");
    await wrapper.setProps({ baselineRows: [beta] });
    expect(wrapper.text()).not.toContain("Alpha");
    expect(wrapper.text()).toContain("Beta");
    wrapper.unmount();
  });
  it("shows the app's table error state in place of the rows", async () => {
    const wrapper = mount(Table, {
      props: { rows, draft, aggregates: {}, ranks: [], readonly: false, loading: false, showErrorState: true },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    expect(wrapper.get('[aid="scheduling-error-state"]').text()).toContain("this page can't be displayed right now");
    expect(wrapper.text()).not.toContain("Alpha");
    expect(wrapper.find(".scheduling-empty").exists()).toBe(false);
    await wrapper.setProps({ showErrorState: false });
    expect(wrapper.find('[aid="scheduling-error-state"]').exists()).toBe(false);
    expect(wrapper.text()).toContain("Alpha");
    wrapper.unmount();
  });
  it("uses the reference zero-state copy and uses Show settings during search, including matching rows", async () => {
    const wrapper = mount(Table, {
      props: { rows: [], draft, aggregates: {}, ranks: [], readonly: false, loading: false },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    expect(wrapper.get(".scheduling-empty").text()).toBe("No departments yet");
    await wrapper.setProps({ hasError: true });
    expect(wrapper.find(".scheduling-empty").exists()).toBe(false);
    await wrapper.setProps({ hasError: false });
    expect(wrapper.get('[aid="advanced-settings"]').text()).toBe("Advanced settings");
    await wrapper.setProps({ searchTerm: "missing" });
    expect(wrapper.get(".scheduling-empty").text()).toBe("No departments match your filters");
    expect(wrapper.get('[aid="advanced-settings"]').text()).toBe("Show settings");
    await wrapper.setProps({ rows, searchTerm: "Alpha" });
    expect(wrapper.find(".scheduling-empty").exists()).toBe(false);
    expect(wrapper.get('[aid="advanced-settings"]').text()).toBe("Show settings");
    wrapper.unmount();
  });
  it("renders the server’s default demand and dismisses a failure without another request", async () => {
    vi.useFakeTimers();
    const transport = vi.mocked(simulateNodePool).mockResolvedValue({
      orgUnits: [
        {
          id: "a",
          fairShare: { gpu: 12 },
          guaranteed: { gpu: 0 },
          overQuota: { gpu: 12 },
          unmet: { gpu: 60 },
          demand: { gpu: 72 },
          weightShareInRank: 0.25,
        },
      ],
    });
    const wrapper = mount(Table, {
      props: { poolId: "17", rows, draft, capacity: 160, aggregates: {}, ranks: [], readonly: true, loading: false },
      global: {
        plugins: [[Quasar, { plugins: { Notify } }], createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    expect(wrapper.findComponent(QToggle).props("disable")).toBe(false);
    wrapper.findComponent(QToggle).vm.$emit("update:modelValue", true);
    await wrapper.vm.$nextTick();
    expect(wrapper.text()).not.toContain("Calculating simulation");
    await vi.advanceTimersByTimeAsync(300);
    expect((wrapper.get(".demand-slider").element as HTMLInputElement).value).toBe("72");
    expect(wrapper.get(".allocated").text()).toBe("12");
    expect(wrapper.get(".unmet").attributes("style")).toContain("37.5");
    expect(wrapper.get(".demand-slider").attributes("disabled")).toBeUndefined();
    expect(wrapper.text()).toContain("25%");
    expect(wrapper.text()).not.toContain("mock results");
    expect(wrapper.text()).not.toContain("Updating simulation");
    expect(wrapper.text()).not.toContain("Previous results shown");
    expect(wrapper.text()).not.toContain("Calculating simulation");
    expect(wrapper.text()).not.toContain("Simulation results are not available yet");
    transport.mockRejectedValueOnce({ response: { status: 501 } });
    await wrapper.setProps({ draft: { ...draft, departments: { a: { id: "a", weight: 8 } } } });
    await vi.advanceTimersByTimeAsync(300);
    expect(wrapper.find(".allocated").exists()).toBe(false);
    expect(wrapper.find('[role="alert"]').exists()).toBe(false);
    const notification = document.querySelector('.q-notification[role="alert"]');
    expect(notification?.querySelector(".q-notification__message")?.textContent).toBe("Simulation failed.");
    const actions = notification?.querySelectorAll("button");
    expect(actions).toHaveLength(1);
    expect(actions?.[0].querySelector(".ph-x")).not.toBeNull();
    expect(wrapper.text()).not.toContain("Your changes are preserved");
    expect(wrapper.props("draft").departments.a.weight).toBe(8);
    const attempts = transport.mock.calls.length;
    actions?.[0].click();
    await vi.advanceTimersByTimeAsync(500);
    expect(transport).toHaveBeenCalledTimes(attempts);
    expect(document.querySelector(".q-notification__message")).toBeNull();

    wrapper.findComponent(QToggle).vm.$emit("update:modelValue", false);
    await wrapper.vm.$nextTick();
    wrapper.findComponent(QToggle).vm.$emit("update:modelValue", true);
    await vi.advanceTimersByTimeAsync(300);
    expect(transport).toHaveBeenCalledTimes(attempts + 1);
    expect(wrapper.get(".allocated").text()).toBe("12");
    wrapper.unmount();
    vi.useRealTimers();
  });
  it("displays a whole-pool percentage and preserves pending edits when pages change", async () => {
    const wrapper = mount(Table, {
      props: {
        rows,
        draft,
        aggregates: { all: { weightsSum: 10, deservedSum: 3 } },
        ranks: [],
        readonly: false,
        loading: false,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    expect(wrapper.text()).toContain("20%");
    expect(wrapper.get(".weight-marker").attributes("style")).toContain("left: 20%");
    await wrapper.setProps({ draft: { ...draft, departments: { a: { id: "a", weight: 5 } } } });
    expect(wrapper.text()).toContain("38.46%");
    expect(parseFloat((wrapper.get(".weight-marker").element as HTMLElement).style.left)).toBeCloseTo(38.4615, 3);
    await wrapper.setProps({ rows: [] });
    await wrapper.setProps({ rows });
    expect(wrapper.text()).toContain("38.46%");
  });
  it("shows unknown totals and read-only cells", () => {
    const wrapper = mount(Table, {
      props: { rows, draft, aggregates: {}, ranks: [], readonly: true, loading: false },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    expect(wrapper.text()).toContain("Unknown");
    expect(wrapper.find('[aria-disabled="true"]').exists()).toBe(true);
  });
  it("selects departments across ranks and moves them together", async () => {
    const wrapper = mount(Table, {
      props: {
        rows: [...rows, { ...rows[0], id: "resource-b", orgUnitId: "b", orgUnitName: "Beta", rank: "High" }],
        draft: { ...draft, mode: ESchedulingMode.Ranked },
        aggregates: {},
        ranks: ["High", "MediumLow"],
        readonly: false,
        loading: false,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    vi.mocked(useClusterStore().getClusterVersion).mockReturnValue("2.20.0");
    expect(wrapper.text()).toContain("Alpha");
    expect(wrapper.text()).not.toContain("Beta");
    wrapper.findComponent(QCheckbox).vm.$emit("update:modelValue", true);
    await wrapper.get('[aid="rank-High"]').trigger("click");
    const beta = wrapper.findAllComponents(QCheckbox).find((item) => item.attributes("aria-label") === "Select Beta");
    expect(beta).toBeDefined();
    beta?.vm.$emit("update:modelValue", true);
    await wrapper.vm.$nextTick();
    await wrapper.get('[aid="move-departments"]').trigger("click");
    wrapper.findComponent(MoveToRankModal).vm.$emit("move", "Highest");
    expect(wrapper.emitted("edit")).toEqual([[{ id: "a", rank: "Highest" }], [{ id: "b", rank: "Highest" }]]);
    await wrapper.setProps({
      draft: {
        ...draft,
        mode: ESchedulingMode.Ranked,
        departments: { a: { id: "a", rank: "Highest" }, b: { id: "b", rank: "Highest" } },
      },
    });
    expect(wrapper.text()).toContain("Highest (2 departments)");
    expect(wrapper.text()).toContain("Alpha");
    expect(wrapper.text()).toContain("Beta");
    wrapper.unmount();
  });
  it.each([true, false])("explains automatic weights when node pool edit permission is %s", (canEdit) => {
    const pinia = createTestingPinia({ createSpy: vi.fn });
    vi.mocked(usePermissionStore(pinia).hasPermission).mockReturnValue(canEdit);
    const wrapper = mount(Table, {
      props: {
        rows,
        draft: { ...draft, mode: ESchedulingMode.Guaranteed, automaticWeights: true },
        aggregates: { MediumLow: { weightsSum: 2, deservedSum: 12 } },
        ranks: ["MediumLow"],
        readonly: false,
        settingsReadonly: true,
        loading: false,
      },
      global: {
        plugins: [Quasar, pinia],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    expect(wrapper.text()).toContain("25%");
    expect(wrapper.find('[aria-disabled="true"]').exists()).toBe(true);
    const weight = wrapper.findAllComponents(DepartmentResourceEditor).find((e) => e.props("kind") === "weight");
    expect(weight?.props("disabledTooltip")).toContain(
      canEdit ? "on the node pool’s form" : "contact your administrator",
    );
    wrapper.unmount();
  });
  it.each([
    { rawWeightsAvailable: false, loadsAll: false, share: "25%" },
    { rawWeightsAvailable: true, loadsAll: true, share: "Unknown" },
  ])(
    "loads every department for automatic percentages only when the server sums custom weights (raw $rawWeightsAvailable)",
    ({ rawWeightsAvailable, loadsAll, share }) => {
      vi.stubGlobal(
        "IntersectionObserver",
        class {
          observe() {}
          unobserve() {}
          disconnect() {}
        },
      );
      const loadAll = vi.fn().mockResolvedValue(true);
      const automaticRows = [{ ...rows[0], resources: { gpu: { deserved: 2 } } }];
      const wrapper = mount(Table, {
        props: {
          rows: automaticRows,
          baselineRows: automaticRows,
          draft: { ...draft, mode: ESchedulingMode.Guaranteed, automaticWeights: true },
          rawWeightsAvailable,
          departmentPages: { nextOffset: 50, loadingAll: false, loadNext: vi.fn(), loadAll },
          aggregates: { MediumLow: { weightsSum: 8, deservedSum: 8, automaticWeightsSum: 8 } },
          rankCounts: { MediumLow: 60 },
          ranks: ["MediumLow"],
          readonly: false,
          loading: false,
        },
        global: {
          plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
          directives: { "click-outside": {}, permission: {} },
        },
      });
      const weight = wrapper
        .findAllComponents(DepartmentResourceEditor)
        .find((cell) => cell.props("kind") === EResourceEditorKind.Weight);
      expect(loadAll).toHaveBeenCalledTimes(loadsAll ? 1 : 0);
      expect(weight?.props("displayValue")).toBe(share);
      wrapper.unmount();
      vi.unstubAllGlobals();
    },
  );
  it("weighs an unset adjustable weight as 1 and a negative one as 0, as the server sums them", () => {
    const peers = [
      {
        ...rows[0],
        orgUnitId: "unset",
        orgUnitName: "Unset",
        resources: { gpu: { overQuotaWeight: null, deserved: 0 } },
      },
      { ...rows[0], orgUnitId: "two", orgUnitName: "Two", resources: { gpu: { overQuotaWeight: 2, deserved: 0 } } },
      {
        ...rows[0],
        orgUnitId: "negative",
        orgUnitName: "Negative",
        resources: { gpu: { overQuotaWeight: -1, deserved: 0 } },
      },
    ];
    const wrapper = mount(Table, {
      props: {
        rows: peers,
        baselineRows: peers,
        draft: { mode: ESchedulingMode.Ranked, automaticWeights: false, cpuQuota: false, departments: {} },
        rawWeightsAvailable: true,
        totalsComplete: true,
        aggregates: { MediumLow: { weightsSum: 3, deservedSum: 0, rawWeightsSum: 3 } },
        rankCounts: { MediumLow: 3 },
        ranks: ["MediumLow"],
        readonly: false,
        loading: false,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    const shares = wrapper
      .findAllComponents(DepartmentResourceEditor)
      .filter((cell) => cell.props("kind") === EResourceEditorKind.Weight)
      .map((cell) => cell.props("displayValue"));
    expect(shares).toEqual(["33.33%", "66.67%", "0%"]);
    wrapper.unmount();
  });
  it.each([
    { quotas: [2, 6], shares: ["25%", "75%"] },
    { quotas: [1, 10], shares: ["9.09%", "90.91%"] },
  ])("retains the displayed shares $shares when switching to Custom", async ({ quotas, shares }) => {
    const saved = {
      ...draft,
      mode: ESchedulingMode.Guaranteed,
      automaticWeights: true,
      capabilities: { adjustableWeights: false, quota: true },
    };
    const total = quotas[0] + quotas[1];
    const peers = quotas.map((quota, i) => ({
      ...rows[0],
      orgUnitId: String(i),
      orgUnitName: ["Alpha", "Beta"][i],
      resources: { gpu: { deserved: quota } },
    }));
    const wrapper = mount(Table, {
      props: {
        rows: peers,
        baselineRows: peers,
        draft: saved,
        rawWeightsAvailable: false,
        ranks: ["MediumLow"],
        rankCounts: { MediumLow: 2 },
        aggregates: {
          MediumLow: { weightsSum: total, deservedSum: total, rawWeightsSum: undefined, automaticWeightsSum: total },
        },
        readonly: false,
        loading: false,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    const weights = () =>
      wrapper.findAllComponents(DepartmentResourceEditor).filter((cell) => cell.props("kind") === "weight");
    try {
      expect(weights().map((cell) => cell.props("displayValue"))).toEqual(shares);
      expect(weights().every((cell) => cell.props("disabled"))).toBe(true);
      await wrapper.setProps({ draft: { ...saved, automaticWeights: false } });
      expect(weights().map((cell) => cell.props("displayValue"))).toEqual(shares);
      expect(weights().map((cell) => cell.props("value"))).toEqual(quotas);
      expect(weights().every((cell) => !cell.props("disabled"))).toBe(true);
      await wrapper.setProps({ rows: [peers[1]], searchTerm: "Beta" });
      expect(weights().map((cell) => cell.props("displayValue"))).toEqual([shares[1]]);
      expect(weights()[0].props("previewWeightPercentage")?.(quotas[0])).toBe(50);
    } finally {
      wrapper.unmount();
    }
  });
  it("filters ranks through shared controls and hides percentages for restricted visibility", async () => {
    const wrapper = mount(Table, {
      props: {
        rows,
        draft: { ...draft, mode: ESchedulingMode.Ranked },
        aggregates: { MediumLow: { weightsSum: 10, deservedSum: 3 } },
        ranks: ["MediumLow"],
        totalsComplete: false,
        readonly: true,
        loading: false,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    wrapper.findComponent(RunaiPageActions).vm.$emit("filters-changed", {
      advancedFilters: [{ name: "rank", type: "EnumBased", selectedValues: ["High"], selectOptions: [], label: "Rank" }],
    });
    await wrapper.vm.$nextTick();
    expect(wrapper.text()).not.toContain("Alpha");
    expect(wrapper.text()).not.toContain("cannot view every department");
    wrapper.unmount();
  });
  it("does not present an automatic quota as a saved adjustable weight", () => {
    const wrapper = mount(Table, {
      props: {
        rows,
        draft,
        aggregates: { all: { weightsSum: 3, deservedSum: 3, rawWeightsSum: undefined, automaticWeightsSum: 3 } },
        ranks: [],
        rawWeightsAvailable: false,
        readonly: false,
        loading: false,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    expect(wrapper.text()).not.toContain("Raw weights are unavailable");
    expect(wrapper.text()).toContain("Unknown");
    expect(wrapper.findComponent({ name: "EditableCellPopup" }).props("displayValue")).toBe("Unknown");
    wrapper.unmount();
  });
  it("rebases hidden edits from the same complete snapshot as refreshed totals", async () => {
    const wrapper = mount(Table, {
      props: {
        rows,
        draft: { ...draft, departments: { a: { id: "a", weight: 5 } } },
        aggregates: { all: { weightsSum: 10, deservedSum: 3 } },
        ranks: [],
        readonly: false,
        loading: false,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });
    const beta = {
      ...rows[0],
      id: "rb",
      orgUnitId: "b",
      orgUnitName: "Beta",
      resources: { gpu: { overQuotaWeight: 8, deserved: 0 } },
    };
    await wrapper.setProps({ rows: [beta], searchTerm: "Beta" });
    await wrapper.setProps({
      aggregates: { all: { weightsSum: 12, deservedSum: 3 } },
      baselineRows: [{ ...rows[0], resources: { gpu: { overQuotaWeight: 4, deserved: 3 } } }, beta],
    } as never);
    expect(wrapper.text()).toContain("61.54%");
    await wrapper.setProps({
      rows: [...rows.map((row) => ({ ...row, resources: { gpu: { overQuotaWeight: 4, deserved: 3 } } })), beta],
      searchTerm: "",
    });
    expect(wrapper.text()).toContain("61.54%");
    wrapper.unmount();
  });
});

describe("the department being edited", () => {
  const twoRows: DepartmentNodePoolResources[] = [
    rows[0],
    { ...rows[0], id: "resource-b", orgUnitId: "b", orgUnitName: "Bravo" },
  ];
  const mountWith = (props: Record<string, unknown>) =>
    mount(Table, {
      props: {
        poolId: "17",
        rows: twoRows,
        draft,
        aggregates: { all: { weightsSum: 4, deservedSum: 6 } },
        ranks: [],
        readonly: false,
        loading: false,
        ...props,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });

  it("leads the table with a Current chip", () => {
    const wrapper = mountWith({ currentDepartmentId: "b" });

    const names = wrapper.findAll(".department-name").map((cell) => cell.text());
    expect(names[0]).toContain("Bravo");
    expect(names[0]).toContain("Current");
    expect(wrapper.findAll('[aid="current-department-chip"]')).toHaveLength(1);
    wrapper.unmount();
  });

  it("hides the New department action when asked", () => {
    const wrapper = mountWith({ hideNewDepartment: true });

    expect(wrapper.find('[aid="new-department"]').exists()).toBe(false);
    expect(wrapper.findComponent(RunaiPageActions).props("showPrimaryBtn")).toBe(false);
    wrapper.unmount();
  });

  it("shows placeholder rows while departments load, only when asked", () => {
    const withRows = mountWith({ rows: [], loading: true, loadingRows: 5 });
    const withoutRows = mountWith({ rows: [], loading: true });

    expect(withRows.findAll(".scheduling-loading-row")).toHaveLength(5);
    expect(withoutRows.find('[aid="scheduling-loading-rows"]').exists()).toBe(false);
    withRows.unmount();
    withoutRows.unmount();
  });

  it.each([
    { capacity: 5, excess: "1 GPU" },
    { capacity: 4, excess: "2 GPUs" },
  ])("warns when the total assigned quota exceeds capacity by $excess", ({ capacity, excess }) => {
    const guaranteed: SchedulingDraft = { ...draft, mode: ESchedulingMode.Guaranteed, automaticWeights: true };
    const over = mountWith({ draft: guaranteed, capacity, aggregates: { all: { weightsSum: 6, deservedSum: 6 } } });
    const within = mountWith({ draft: guaranteed, capacity: 8, aggregates: { all: { weightsSum: 6, deservedSum: 6 } } });

    expect(over.find(".quota-warning").text()).toContain(`exceeds the node pool's total by ${excess}.`);
    expect(within.find(".quota-warning").exists()).toBe(false);
    over.unmount();
    within.unmount();
  });

  it("moves the Current chip to its rank title when that rank collapses", async () => {
    const wrapper = mountWith({ currentDepartmentId: "b", draft: { ...draft, mode: ESchedulingMode.Ranked } });

    expect(wrapper.find('[aid="current-department-rank-chip"]').exists()).toBe(false);
    await wrapper.get('[aid="rank-MediumLow"]').trigger("click");
    expect(wrapper.get('[aid="current-department-rank-chip"]').text()).toBe("Current");
    wrapper.unmount();
  });

  it("shows only the department's own row with its rank, without grouping, search or filters", async () => {
    const wrapper = mountWith({
      rows: [twoRows[1]],
      currentDepartmentId: "b",
      ownRowOnly: true,
      draft: { ...draft, mode: ESchedulingMode.Ranked },
    });

    expect(wrapper.findAll(".rank-header")).toHaveLength(0);
    expect(wrapper.get('[aid="own-row-rank"]').text()).toBe("Medium low");
    const actions = wrapper.findComponent(RunaiPageActions);
    expect(actions.props("showSearch")).toBe(false);
    expect(actions.props("disableActions")).toBe(false);
    expect(wrapper.findComponent(SchedulingFilters).exists()).toBe(false);

    wrapper.findComponent(QCheckbox).vm.$emit("update:model-value", true);
    await flushPromises();
    expect(actions.props("selectedRowsAmount")).toBe(1);
    wrapper.unmount();
  });

  it("greys out and explains rows the user can't edit", () => {
    const wrapper = mountWith({ currentDepartmentId: "b", canEditDepartment: (id: string) => id === "b" });

    const [current, other] = wrapper
      .findAllComponents(DepartmentResourceEditor)
      .filter((editor) => editor.props("kind") === EResourceEditorKind.Weight);
    expect(current.props("disabled")).toBe(false);
    expect(other.props("disabled")).toBe(true);
    expect(other.props("disabledTooltip")).toBe("You don’t have permission to perform this action");
    expect(other.classes()).toContain("resource-cell--no-permission");
    wrapper.unmount();
  });

  it("hides the weight column when the pool's saved capabilities turn weights off, whatever the draft's mode", () => {
    const ranksOnly = { ranks: true, quota: false, adjustableWeights: false, limits: false };
    const wrapper = mountWith({
      draft: { ...draft, mode: ESchedulingMode.Ranked, capabilities: ranksOnly },
      savedCapabilities: ranksOnly,
    });

    const table = wrapper.findComponent({ name: "QTable" });
    expect((table.props("columns") as { name: string }[]).map((column) => column.name)).not.toContain("weight");
    expect(
      wrapper.findAllComponents(DepartmentResourceEditor).some((e) => e.props("kind") === EResourceEditorKind.Weight),
    ).toBe(false);
    wrapper.unmount();
  });

  it.each([
    {
      name: "keeps a saved Custom pool's limits and automatic weights",
      capabilities: { quota: true, ranks: false, adjustableWeights: false, limits: true },
      columns: ["selection", "quota", "department", "weight", "limit", "result"],
      weightDisabled: true,
    },
    {
      name: "falls back to guaranteed quota when a saved pool omits the quota flag",
      capabilities: { ranks: true, adjustableWeights: true, limits: false },
      columns: ["selection", "quota", "department", "weight", "result"],
      weightDisabled: false,
    },
  ])("$name", ({ capabilities, columns, weightDisabled }) => {
    const wrapper = mountWith({ draft: { ...draft, mode: ESchedulingMode.Custom, capabilities } });

    const table = wrapper.findComponent({ name: "QTable" });
    expect((table.props("columns") as { name: string }[]).map((column) => column.name)).toEqual(columns);
    const editors = wrapper.findAllComponents(DepartmentResourceEditor);
    expect(editors.some((editor) => editor.props("kind") === EResourceEditorKind.Quota)).toBe(true);
    expect(editors.find((editor) => editor.props("kind") === EResourceEditorKind.Weight)?.props("disabled")).toBe(
      weightDisabled,
    );
    expect(editors.some((editor) => editor.props("kind") === EResourceEditorKind.Limit)).toBe(columns.includes("limit"));
    wrapper.unmount();
  });
});

describe("projects of a department", () => {
  const mountProjects = (props: Record<string, unknown> = {}) =>
    mount(Table, {
      props: {
        poolId: "17",
        rows,
        draft,
        aggregates: { all: { weightsSum: 4, deservedSum: 6 } },
        ranks: [],
        readonly: false,
        loading: false,
        entity: EOrgUnitSchedulingEntity.Project,
        parentId: "dep-1",
        ...props,
      },
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
        directives: { "click-outside": {}, permission: {} },
      },
    });

  it("names the rows, the action and the empty state as projects", async () => {
    const wrapper = mountProjects();

    expect(wrapper.find('[aid="new-department"]').exists()).toBe(false);
    await wrapper.get('[aid="new-project"]').trigger("click");
    expect(wrapper.emitted("new-org-unit")).toHaveLength(1);
    expect(wrapper.get('[aid="new-project"]').text()).toContain("New project");
    expect(wrapper.findComponent(RunaiPageActions).props("searchTooltipText")).toBe("");
    expect(wrapper.findComponent(SchedulingFilters).props("nameLabel")).toBe("Project");
    expect(wrapper.findAll(".column-department").at(0)?.text()).toContain("Project");

    await wrapper.setProps({ rows: [], baselineRows: [] });
    expect(wrapper.get(".scheduling-empty").text()).toBe("No projects yet");
    wrapper.unmount();
  });

  it("warns when the projects' quota exceeds the department's, not the node pool's", () => {
    const guaranteed: SchedulingDraft = { ...draft, mode: ESchedulingMode.Guaranteed, automaticWeights: true };
    const totals = { all: { weightsSum: 6, deservedSum: 6 } };
    const over = mountProjects({ draft: guaranteed, capacity: 100, quotaCeiling: 4, aggregates: totals });
    const unlimited = mountProjects({ draft: guaranteed, capacity: 4, aggregates: totals });

    expect(over.get(".quota-warning").text()).toContain("exceeds the department's total by 2 GPUs");
    expect(over.get(".quota-warning").text()).toContain("Projects may not receive");
    expect(unlimited.find(".quota-warning").exists()).toBe(false);
    over.unmount();
    unlimited.unmount();
  });

  it("simulates the projects under their department", async () => {
    vi.useFakeTimers();
    vi.mocked(simulateNodePool).mockReset().mockResolvedValue({ orgUnits: [] });
    const wrapper = mountProjects({ capacity: 8 });
    try {
      await wrapper.get('[role="switch"]').trigger("click");
      await vi.advanceTimersByTimeAsync(500);

      expect(vi.mocked(simulateNodePool).mock.lastCall?.[1]).toMatchObject({
        orgUnitType: "project",
        parent: { id: "dep-1" },
        nodePool: { capacity: { gpu: 8 } },
      });
    } finally {
      wrapper.unmount();
      vi.useRealTimers();
    }
  });
});
