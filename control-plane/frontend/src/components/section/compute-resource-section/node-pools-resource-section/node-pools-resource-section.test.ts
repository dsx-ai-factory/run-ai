/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { mount } from "@vue/test-utils";
import { Quasar } from "quasar";
import { nextTick } from "vue";
import { VueDraggable } from "vue-draggable-plus";
import { describe, expect, it } from "vitest";
import { RunaiDropdown } from "@/components/common/runai-dropdown";
import { ENodePoolsListOrigin, type IComputeSectionNodePoolsPolicy } from "./node-pools-resource-section.models";
import NodePoolsResourceSection from "./node-pools-resource-section.vue";

function mountSection(selectedNodePools = ["east", "central", "west"], policy?: IComputeSectionNodePoolsPolicy) {
  const allNodePools = ["east", "central", "west", "north"];
  return mount(NodePoolsResourceSection, {
    global: { plugins: [Quasar] },
    props: {
      nodePoolsListOrigin: ENodePoolsListOrigin.Project,
      selectedNodePools,
      policy,
      allNodePools,
      gpuType: "H100",
      inventory: allNodePools.map((name) => ({
        name,
        id: name,
        clusterId: "cluster",
        gpuTypes: [{ type: name === "central" ? "A100" : "H100", totalDevices: 1 }],
      })),
    },
  });
}

describe("GPU-filtered node pool scheduling priorities", () => {
  it("keeps the first priority when saved pools repeat, including after a selection update", async () => {
    const original = ["east", "central", "west", "east"];
    const wrapper = mountSection(original);
    const ranks = () => wrapper.findAll("tbody .rank-badge").map((badge) => badge.text());
    expect(ranks()).toEqual(["1", "3"]);
    expect(original).toEqual(["east", "central", "west", "east"]);
    expect(wrapper.emitted("list-changed")).toEqual([[["east", "central", "west"]]]);
    await wrapper.setProps({ selectedNodePools: ["west", "west", "east", "central"] });
    expect(ranks()).toEqual(["1", "2"]);
    expect(wrapper.emitted("list-changed")?.at(-1)).toEqual([["west", "east", "central"]]);
    await wrapper.setProps({ selectedNodePools: ["west", "east", "central"] });
    expect(wrapper.emitted("list-changed")).toHaveLength(2);
  });

  it("deduplicates editable policy defaults when applying and resetting the order", async () => {
    const defaults = ["west", "east", "west", "central"];
    const wrapper = mountSection([], { defaults, rules: { canEdit: true } });
    expect(wrapper.emitted("list-changed")?.at(-1)).toEqual([["west", "east", "central"]]);
    await wrapper.get('button[aria-label^="Reorder east"]').trigger("keydown.up");
    expect(wrapper.emitted("list-changed")?.at(-1)).toEqual([["east", "west", "central"]]);
    wrapper.vm.onNodePoolsOrderReset();
    expect(wrapper.emitted("list-changed")?.at(-1)).toEqual([["west", "east", "central"]]);
    expect(defaults).toEqual(["west", "east", "west", "central"]);
  });

  it("renders each locked pool once without changing the policy value submitted", () => {
    const defaults = ["west", "central", "west", "east"];
    const wrapper = mountSection([], { defaults, rules: { canEdit: false } });
    expect(wrapper.findAll("tbody .rank-badge").map((badge) => badge.text())).toEqual(["1", "3"]);
    expect(wrapper.emitted("list-changed")).toEqual([[defaults]]);
  });

  it("shows each pool's full-list priority, including the stationary badges during drag", async () => {
    const wrapper = mountSection();
    const ranks = (selector: string) => wrapper.findAll(selector).map((badge) => badge.text());
    expect(ranks("tbody .rank-badge")).toEqual(["1", "3"]);

    wrapper.getComponent(VueDraggable).vm.$emit("choose");
    await nextTick();
    expect(ranks(".drag-priorities .rank-badge")).toEqual(["1", "3"]);
    wrapper.getComponent(VueDraggable).vm.$emit("unchoose");
    await nextTick();

    await wrapper.get('button[aria-label^="Reorder west"]').trigger("keydown.up");
    expect(wrapper.emitted("list-changed")?.at(-1)).toEqual([["west", "central", "east"]]);
    expect(wrapper.get('[aid="pool-row-east"] .rank-badge').text()).toBe("3");
  });

  it("reveals a hidden pool in its original slot and appends a newly selected pool", async () => {
    const wrapper = mountSection();
    const menu = wrapper.getComponent(RunaiDropdown);
    const visibleNames = () => wrapper.findAll("tbody .pool-name").map((btn) => btn.text());
    expect(visibleNames()).toEqual(["east", "west"]);

    menu.vm.$emit("on-selected", { id: "central", name: "central" });
    await nextTick();
    expect(visibleNames()).toEqual(["east", "central", "west"]);
    expect(wrapper.emitted("list-changed")).toBeUndefined();

    menu.vm.$emit("on-selected", { id: "north", name: "north" });
    await nextTick();
    expect(wrapper.emitted("list-changed")).toEqual([[["east", "central", "west", "north"]]]);
    await wrapper.setProps({ gpuType: undefined });
    expect(visibleNames()).toEqual(["east", "central", "west", "north"]);
  });
});
