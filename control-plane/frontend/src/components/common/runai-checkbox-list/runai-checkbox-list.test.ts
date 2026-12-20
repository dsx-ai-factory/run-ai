/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import { Quasar } from "quasar";

import RunaiCheckboxList from "./runai-checkbox-list.vue";

const options = [
  { label: "Name", value: "name" },
  { label: "Status", value: "status" },
  { label: "CPU quota", value: "cpu-quota" },
];

describe("RunaiCheckboxList", () => {
  const mountList = (selected: string[]) =>
    mount(RunaiCheckboxList, { props: { options, selected }, global: { plugins: [Quasar] } });
  const selectedItems = (wrapper: ReturnType<typeof mountList>) =>
    (wrapper.vm as unknown as { selectedItems: string[] }).selectedItems;

  it("follows a selection the parent changes while the list is shown", async () => {
    const wrapper = mountList(["name"]);

    await wrapper.setProps({ selected: ["name", "cpu-quota"] });

    expect(selectedItems(wrapper)).toEqual(["name", "cpu-quota"]);
    expect(wrapper.emitted("changed")).toBeUndefined();
  });

  it("keeps the user's picks when the parent echoes them back", async () => {
    const wrapper = mountList(["name"]);
    const picked = ["status", "name"];
    (wrapper.vm as unknown as { selectedItems: string[] }).selectedItems = picked;

    await wrapper.setProps({ selected: ["name", "status"] });

    expect(selectedItems(wrapper)).toEqual(["status", "name"]);
  });
});
