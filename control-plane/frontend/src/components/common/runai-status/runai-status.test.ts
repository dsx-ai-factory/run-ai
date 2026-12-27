/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { VueWrapper } from "@vue/test-utils";
import { mount } from "@vue/test-utils";
import { RunaiStatus } from "@/components/common/runai-status";
import { RunaiTooltip } from "@/components/common/runai-tooltip";
import { Quasar } from "quasar";
import { describe, test, expect } from "vitest";
import type { IStatusColOptions } from "@/models/table.model";
import { dateUtil } from "@/utils/date.util";
import { Phase } from "@/swagger-models/workloads-client";

describe("RunaiStatus.vue", () => {
  let wrapper: VueWrapper<InstanceType<typeof RunaiStatus>>;
  const createComponent = (options: IStatusColOptions) => {
    wrapper = mount(RunaiStatus, {
      global: {
        plugins: [Quasar],
      },
      props: {
        options,
      },
    });
  };
  test("renders status text", () => {
    const options: IStatusColOptions = {
      status: Phase.Running,
      displayAnimation: false,
    };
    createComponent(options);

    expect(wrapper.text()).toBe("Running");
  });

  test("shows the legacy HTML menu and emits its existing click event", async () => {
    const legacy = mount(RunaiStatus, {
      global: {
        plugins: [Quasar],
        stubs: { QMenu: { template: "<div><slot /></div>" } },
      },
      props: {
        options: {
          status: Phase.Failed,
          tooltipText: '<a id="status-col-emit-details">View details</a>',
          displayAnimation: false,
        },
      },
    });

    expect(legacy.findComponent(RunaiTooltip).exists()).toBe(false);
    expect(legacy.find('[aria-label="Show status information"]').exists()).toBe(true);
    await legacy.get("#status-col-emit-details").trigger("click");
    expect(legacy.emitted("tooltip-clicked")).toHaveLength(1);
  });

  test("renders all divider list issues as plain text in Quasar rows", () => {
    const items = Array.from({ length: 30 }, (_, index) => `Issue <${index + 1}>`);
    const status = mount(RunaiStatus, {
      global: {
        plugins: [Quasar],
        stubs: { QTooltip: { template: "<div><slot /></div>" } },
      },
      props: {
        options: { status: "Issues found", displayAnimation: false, tooltip: { kind: "dividerList", items } },
      },
    });

    expect(
      status
        .get(".q-list--separator")
        .findAll("li")
        .map((item) => item.text()),
    ).toEqual(items);
  });

  test("shows hover text and keeps the status spinner", () => {
    const status = mount(RunaiStatus, {
      global: { plugins: [Quasar] },
      props: {
        options: {
          status: "Updating...",
          displayAnimation: true,
          tooltip: { kind: "hoverText", text: "Applying changes" },
        },
      },
    });

    expect(status.getComponent(RunaiTooltip).props("tooltipText")).toBe("Applying changes");
    expect(status.find(".q-spinner").exists()).toBe(true);
    expect(status.find(".q-list--separator").exists()).toBe(false);
  });

  test("keeps the fallback when no divider list items are available", () => {
    const status = mount(RunaiStatus, {
      global: { plugins: [Quasar] },
      props: {
        options: {
          status: "Issues found",
          displayAnimation: false,
          tooltip: { kind: "dividerList", items: [] },
          tooltipText: "Existing details",
        },
      },
    });

    expect(status.findComponent(RunaiTooltip).exists()).toBe(false);
    expect(status.find('[aria-label="Show status information"]').exists()).toBe(true);
  });

  test("renders animation when displayAnimation is true", async () => {
    const options = {
      status: Phase.Creating,
      displayAnimation: true,
    };
    createComponent(options);

    expect(wrapper.find(".q-spinner").exists()).toBe(true);
    expect(wrapper.text()).toBe("Creating");
  });

  test("applies correct status color class", () => {
    const options = {
      status: Phase.Failed,
      displayAnimation: false,
      color: "negative",
    };

    createComponent(options);
    expect(wrapper.find(".negative-color").exists()).toBe(true);
  });
  test("displays time correctly", () => {
    const options = {
      status: Phase.Pending,
      displayAnimation: false,
      statusUpdatedTimeInMs: 1234567890,
    };

    const wrapper = mount(RunaiStatus, {
      props: {
        options,
      },
    });
    const statusUpdateTimeText = `${Phase.Pending} (${dateUtil.timeAgo(1234567890)})`;

    expect(wrapper.text()).toBe(statusUpdateTimeText);
  });
});
