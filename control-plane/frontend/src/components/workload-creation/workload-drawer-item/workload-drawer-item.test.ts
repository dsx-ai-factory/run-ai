/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { mount } from "@vue/test-utils";
import WorkloadDrawerItem from "./workload-drawer-item.vue";
import type { IDrawerListItem } from "@/models/workload-creation-drawer-model";
import { describe, expect, it, vi } from "vitest";
import { Quasar } from "quasar";
import { AssetKind } from "@/swagger-models/assets-service-client";

describe("workload-drawer-item.vue", () => {
  const item: IDrawerListItem = {
    id: "1",
    name: "some-name",
    description: "lorem lorel lorem lorem",
    kind: AssetKind.Compute,
    policy: { compliance: true },
    icons: [{ name: "icon", icon: "s3" }],
    createdAt: "2021-01-01",
    lastUsed: "2021-01-01",
    disabled: false,
    details: [
      {
        title: "title",
        content: ["value1"],
      },
    ],
  };

  it("keeps the existing line limits for other asset types", () => {
    const wrapper = mount(WorkloadDrawerItem, {
      global: {
        plugins: [Quasar],
      },
      props: { item: { ...item, kind: AssetKind.Environment } },
    });
    expect(wrapper.find(".item-label").text()).toBe(item.name);
    expect(wrapper.find(".item-description").text()).toBe(item.description);
    expect(wrapper.get(".item-label").classes()).toContain("ellipsis");
    expect(wrapper.get(".item-description").attributes("style")).toContain("-webkit-line-clamp: 2");
  });

  it("wraps saved compute summaries without adding recommendation controls", () => {
    const description = "2 H100 GPUs 50% per device, 8 cores, 32 GB";
    const wrapper = mount(WorkloadDrawerItem, {
      global: { plugins: [Quasar] },
      props: { item: { ...item, description } },
    });

    expect(wrapper.get(".item-label").text()).toBe(item.name);
    expect(wrapper.get(".item-description").text()).toBe(description);
    expect(wrapper.get(".item-description").attributes("style") ?? "").not.toContain("line-clamp");
    expect(wrapper.find(".recommendation-badge, .recommendation-icon, .recommendation-help").exists()).toBe(false);
  });

  it("keeps long recommendation titles and descriptions free of line limits", () => {
    const name = "H100 NVIDIA Multiprocessor - Min resources";
    const description = "2 H100 GPUs 50% per device, 100 MB";
    const wrapper = mount(WorkloadDrawerItem, {
      global: { plugins: [Quasar] },
      props: { item: { ...item, name, description, recommendation: true } },
    });

    expect(wrapper.get(".item-label").text()).toBe(name);
    expect(wrapper.get(".item-description").text()).toBe(description);
    for (const label of wrapper.findAll(".item-label, .item-description")) {
      expect(label.classes()).not.toContain("ellipsis");
      expect(label.attributes("style") ?? "").not.toContain("line-clamp");
    }
  });

  it("lets users open recommendation help without selecting the recommendation", async () => {
    const wrapper = mount(WorkloadDrawerItem, {
      global: { plugins: [Quasar] },
      props: { item: { ...item, recommendation: true } },
    });

    const help = wrapper.get('button[aid="gpu-recommendation-help"]');
    const title = "Minimum recommended GPU resources for the selected model";
    expect(help.attributes("aria-label")).toBe(title);
    await help.trigger("click");
    await vi.waitFor(() => {
      const tooltip = document.querySelector(".gpu-recommendation-tooltip");
      expect(tooltip?.querySelector("strong")?.textContent).toBe(title);
      expect(tooltip?.textContent).toContain("Estimated based on model size, KV cache, and overhead");
    });
    expect(wrapper.emitted("item-clicked")).toBeUndefined();
    wrapper.unmount();
  });

  it("emits item-clicked event when item is clicked", async () => {
    const wrapper = mount(WorkloadDrawerItem, {
      global: {
        plugins: [Quasar],
      },
      props: { item },
    });
    await wrapper.trigger("click");
    expect(wrapper.emitted("item-clicked")).toBeTruthy();
    expect(wrapper.emitted("item-clicked")?.[0]).toEqual([{ id: item.id, name: item.name, kind: AssetKind.Compute }]);
  });

  it("shows policy info button when policy reason is present", () => {
    const wrapper = mount(WorkloadDrawerItem, {
      global: {
        plugins: [Quasar],
      },
      props: {
        item: { ...item, policy: { compliance: false, reason: [{ field: "bla", details: "this aint working" }] } },
      },
    });
    expect(wrapper.find("[aid='workload-drawer-item-policy-button']").exists()).toBe(true);
  });

  it("emits policy-clicked event when policy button is clicked", async () => {
    const wrapper = mount(WorkloadDrawerItem, {
      global: {
        plugins: [Quasar],
      },
      props: {
        item: { ...item, policy: { compliance: false, reason: [{ field: "bla", details: "this aint working" }] } },
      },
    });
    await wrapper.find("[aid='workload-drawer-item-policy-button']").trigger("click");
    expect(wrapper.emitted("policy-clicked")).toBeTruthy();
    expect(wrapper.emitted("policy-clicked")?.[0]).toEqual([item.id]);
  });

  it("emits details-clicked event when details button is clicked", async () => {
    const wrapper = mount(WorkloadDrawerItem, {
      global: {
        plugins: [Quasar],
      },
      props: { item },
    });
    await wrapper.find("[aid='workload-drawer-item-details-button']").trigger("click");
    expect(wrapper.emitted("details-clicked")).toBeTruthy();
    expect(wrapper.emitted("details-clicked")?.[0]).toEqual([item.id]);
  });

  it("applies disabled class when item is disabled", () => {
    const disabledItem = { ...item, disabled: true };
    const wrapper = mount(WorkloadDrawerItem, {
      global: {
        plugins: [Quasar],
      },
      props: { item: disabledItem },
    });
    expect(wrapper.find(".disabled").exists()).toBe(true);
  });
});
