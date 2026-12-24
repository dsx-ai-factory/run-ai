/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { mount } from "@vue/test-utils";
import { Quasar } from "quasar";
import { describe, expect, it } from "vitest";

import { RunaiStatus } from "@/components/common/runai-status";
import type { IStatusColOptions, ITableColumn } from "@/models/table.model";
import StatusCol from "../status-col.vue";

function mountCell(options: IStatusColOptions) {
  const column: ITableColumn = { name: "status", label: "Status", field: () => options, align: "left" };
  return mount(StatusCol, {
    props: { row: {}, column },
    global: { plugins: [Quasar] },
  });
}

describe("StatusCol", () => {
  it("keeps the existing status options and forwards the existing menu action", () => {
    const options = {
      status: "Failed",
      color: "negative",
      displayAnimation: false,
      tooltipText: '<a id="status-col-emit-details">View details</a>',
    };
    const wrapper = mountCell(options);
    const status = wrapper.getComponent(RunaiStatus);
    expect(status.props("options")).toEqual(options);
    expect(wrapper.find(".status-cell").exists()).toBe(false);

    const target = document.createElement("a");
    target.id = "status-col-emit-details";
    const event = new Event("click");
    Object.defineProperty(event, "target", { value: target });
    status.vm.$emit("tooltip-clicked", event);
    expect(wrapper.emitted("custom-cell-event")).toHaveLength(1);
  });

  it("passes the configured tooltip to RunaiStatus", () => {
    const options: IStatusColOptions = {
      status: "Issues found",
      displayAnimation: false,
      tooltip: { kind: "dividerList", items: ["Rule issue"] },
    };

    expect(mountCell(options).getComponent(RunaiStatus).props("options")).toEqual(options);
  });
});
