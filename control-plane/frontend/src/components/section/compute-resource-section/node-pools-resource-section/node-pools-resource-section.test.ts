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
import { ENodePoolsListOrigin } from "./node-pools-resource-section.models";
import NodePoolsResourceSection from "./node-pools-resource-section.vue";

function mountSection() {
  const selectedNodePools = ["east", "central", "west"];
  const allNodePools = [...selectedNodePools, "north"];
  return mount(NodePoolsResourceSection, {
    global: { plugins: [Quasar] },
    props: {
      nodePoolsListOrigin: ENodePoolsListOrigin.Project,
      selectedNodePools,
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
