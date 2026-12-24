/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { mount } from "@vue/test-utils";
import type { VueWrapper } from "@vue/test-utils";
import ClusterVersionSection from "./cluster-version-section.vue";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { Quasar } from "quasar";
import { ClusterInstallationTypeEnum } from "@/swagger-models/cluster-service-client";

describe("cluster-version-section.vue", () => {
  let clusterVersionSectionCmp: VueWrapper<InstanceType<typeof ClusterVersionSection>>;

  beforeEach(() => {
    clusterVersionSectionCmp = mount(ClusterVersionSection, {
      global: {
        plugins: [Quasar],
      },
      props: {
        allowedVersions: ["2.8", "2.9", "2.10", "2.11"],
        modelValue: "",
      },
    });
  });
  afterEach(() => {
    vi.clearAllMocks();
    vi.resetAllMocks();
  });

  test("component is loading properly", () => {
    expect(clusterVersionSectionCmp.html()).toContain("Run:ai version");
    expect(clusterVersionSectionCmp.classes()).toContain("runai-version");
  });

  test("emits an update the update version whena new version is select changes", async () => {
    const versionSelect = clusterVersionSectionCmp.findComponent(".cluster-version-select");
    const version = "2.10";
    await (versionSelect as VueWrapper).vm.$emit("update:model-value", version);

    const expectedEmit: string[][] = [[version]];
    expect(clusterVersionSectionCmp.emitted("update:model-value")).toBeTruthy();
    expect(clusterVersionSectionCmp.emitted("update:model-value")).toEqual(expectedEmit);
  });

  test("displays the selected version in the select", async () => {
    const version = "2.8";
    await clusterVersionSectionCmp.setProps({ modelValue: version });
    const versionSelect = clusterVersionSectionCmp.findComponent(".cluster-version-select");
    expect(versionSelect.text()).toContain(version);
  });

  test('displays "None" in the subheader when modelValue is null', async () => {
    await clusterVersionSectionCmp.find(".runai-expansion-header-content").trigger("click"); // Clicking the section header to close it.
    expect(clusterVersionSectionCmp.text()).toContain("None");
  });

  test("sets sectionInvalid to true when modelValue is empty", () => {
    expect(clusterVersionSectionCmp.vm.sectionInvalid).toBe(true);
  });

  test("sets sectionInvalid to false when modelValue is not empty", async () => {
    await clusterVersionSectionCmp.setProps({ modelValue: "2.8" });
    expect(clusterVersionSectionCmp.vm.sectionInvalid).toBe(false);
  });
});

describe("cluster-version-section.vue installation type", () => {
  function mountWith(props: Record<string, unknown>) {
    return mount(ClusterVersionSection, {
      global: { plugins: [Quasar] },
      props: { allowedVersions: ["3.1"], modelValue: "3.1", ...props },
    });
  }

  test("does not render the installation type when the version doesn't support the guided installer", () => {
    expect(mountWith({ showInstallationType: false }).find('[aid="installation-type-section"]').exists()).toBe(false);
  });

  test("renders Guided (recommended) and Manual Helm with tooltips and emits the selected type", async () => {
    const wrapper = mountWith({ showInstallationType: true, installationType: ClusterInstallationTypeEnum.Installer });
    const section = wrapper.find('[aid="installation-type-section"]');

    expect(section.text()).toContain("Installation type");
    expect(section.text()).toContain("Guided (recommended)");
    expect(section.text()).toContain("Manual Helm");

    await wrapper
      .findComponent({ name: "runai-radio-options" })
      .vm.$emit("update:model-value", ClusterInstallationTypeEnum.Helm);
    expect(wrapper.emitted("update:installation-type")).toEqual([[ClusterInstallationTypeEnum.Helm]]);
  });
});
