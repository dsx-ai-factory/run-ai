/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, expect, it, vi } from "vitest";
import { mount } from "@vue/test-utils";
import { Quasar } from "quasar";
import { createTestingPinia } from "@pinia/testing";
import ClusterInstallationSection from "./cluster-installation-section.vue";
import { EClusterInstallationTypes, type IClusterInstallationInfo } from "@/models/cluster.model";

vi.mock("@/services/control-plane/cluster.service/cluster.service", () => ({
  clusterService: { getClusterInstallationInfo: vi.fn() },
}));

const GUIDED_INFO: IClusterInstallationInfo = {
  installationStr: "cat > cluster.yaml <<'EOF'\ninstall:\n  mode: runai_cluster_only\nEOF",
};

const HELM_INFO: IClusterInstallationInfo = { installationStr: "helm upgrade -i runai-cluster" };

function mountSection(version: string, installationType?: EClusterInstallationTypes, info = HELM_INFO) {
  return mount(ClusterInstallationSection, {
    props: {
      createdCluster: { uuid: "cluster-uuid", name: "c1" } as never,
      showCertificateInstructions: false,
      isHigherClusterVersion: true,
      isMultiTenant: false,
      selectedInstallationModel: { name: "c1", version, installationType, prerequisites: {} } as never,
      versionsMap: { [version]: `${version}.0` },
      preloadedInfo: info,
    },
    global: { plugins: [Quasar, createTestingPinia({ stubActions: false })] },
  });
}

describe("cluster-installation-section variants", () => {
  it("<3.0: system and network requirements sentence, run-commands line and the Helm command", () => {
    const wrapper = mountSection("2.26");

    expect(wrapper.find('[aid="installation-prerequisites-intro"]').text()).toContain("system");
    expect(wrapper.find('[aid="installation-prerequisites-intro"]').text()).toContain("network");
    expect(wrapper.find('[aid="installation-run-commands-text"]').exists()).toBe(true);
    expect(wrapper.text()).toContain("helm upgrade -i runai-cluster");
    expect(wrapper.find('[aid="guided-install-box"]').exists()).toBe(false);
  });

  it(">=3.0 manual: Preparations sentence instead of system/network, same Helm command", () => {
    const wrapper = mountSection("3.0", EClusterInstallationTypes.MANUAL);
    const intro = wrapper.find('[aid="installation-prerequisites-intro"]').text();

    expect(intro).toContain("Preparations");
    expect(intro).not.toContain("network");
    expect(wrapper.find('[aid="installation-run-commands-text"]').exists()).toBe(true);
    expect(wrapper.text()).toContain("helm upgrade -i runai-cluster");
    expect(wrapper.find('[aid="guided-install-box"]').exists()).toBe(false);
  });

  it(">=3.0 guided: no intro sentence, divider or run-commands line; two numbered blocks from the server", () => {
    const wrapper = mountSection("3.0", EClusterInstallationTypes.GUIDED, GUIDED_INFO);

    expect(wrapper.find('[aid="installation-prerequisites-intro"]').exists()).toBe(false);
    expect(wrapper.find('[aid="installation-run-commands-text"]').exists()).toBe(false);
    expect(wrapper.find(".dashed-seperator").exists()).toBe(false);
    expect(wrapper.find('[aid="bootstrap-token-expiry-notice"]').exists()).toBe(true);
    expect(wrapper.find('[aid="guided-download-box"]').text()).toContain("1. Download the installer");
    expect(wrapper.find('[aid="guided-download-box"]').text()).toContain(
      "curl -Lo runai-installer https://github.com/dsx-ai-factory/run-ai/releases/download/3.0.0/runai-installer-",
    );
    expect(wrapper.find('[aid="guided-install-box"]').text()).toContain("2. Install the cluster");
    expect(wrapper.find('[aid="guided-install-box"]').text()).toContain("cat > cluster.yaml");
    expect(wrapper.find('[aid="guided-install-box"] pre').classes()).toContain("preserve-whitespace");
    expect(wrapper.text()).not.toContain("helm upgrade -i runai-cluster");
  });

  it("guided selected but the server returned no commands: falls back to the Helm instructions", () => {
    const wrapper = mountSection("3.0", EClusterInstallationTypes.GUIDED, {});

    expect(wrapper.find('[aid="guided-install-box"]').exists()).toBe(false);
    expect(wrapper.find('[aid="installation-prerequisites-intro"]').text()).toContain("Preparations");
  });

  it("guided selected but the Helm commands were loaded instead: shows them in the Manual Helm view", () => {
    const wrapper = mountSection("3.0", EClusterInstallationTypes.GUIDED, {
      installationStr: "helm upgrade -i runai-cluster",
      installationType: "helm",
    });

    expect(wrapper.find('[aid="guided-install-box"]').exists()).toBe(false);
    expect(wrapper.text()).toContain("helm upgrade -i runai-cluster");
    expect(wrapper.find('[aid="manual-helm-guide-link"]').exists()).toBe(true);
  });
});
