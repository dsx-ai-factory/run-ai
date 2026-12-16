/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { Quasar } from "quasar";
import { createTestingPinia } from "@pinia/testing";
import ClusterInstallationSection from "./cluster-installation-section.vue";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { getInstallVariant } from "@/utils/cluster-install.util";
import {
  ClusterInstallationTypeEnum,
  type ClusterInstallationInfoResponse,
} from "@/swagger-models/cluster-service-client";

vi.mock("@/services/control-plane/cluster.service/cluster.service", () => ({
  clusterService: { getClusterInstallationInfo: vi.fn() },
}));

const GUIDED_INFO = {
  installationStr: "cat > cluster.yaml <<'EOF'\ninstall:\n  mode: runai_cluster_only\nEOF",
} as ClusterInstallationInfoResponse;

const HELM_INFO = { installationStr: "helm upgrade -i runai-cluster" } as ClusterInstallationInfoResponse;

const notify = vi.fn();

function mountSection(
  version: string,
  installationType?: ClusterInstallationTypeEnum,
  info: ClusterInstallationInfoResponse | null = HELM_INFO,
) {
  return mount(ClusterInstallationSection, {
    props: {
      createdCluster: { uuid: "cluster-uuid", name: "c1" } as never,
      showCertificateInstructions: false,
      isHigherClusterVersion: true,
      isMultiTenant: false,
      selectedInstallationModel: { name: "c1", version, installationType, prerequisites: {} } as never,
      versionsMap: { [version]: `${version}.0` },
      installVariant: getInstallVariant(version, installationType),
      preloadedInfo: info ?? undefined,
    },
    global: {
      // Swap in a spy on Quasar's own $q, which the component calls from created().
      plugins: [
        Quasar,
        { install: (app) => (app.config.globalProperties.$q.notify = notify) },
        createTestingPinia({ stubActions: false }),
      ],
    },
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
    const wrapper = mountSection("3.0", ClusterInstallationTypeEnum.Helm);
    const intro = wrapper.find('[aid="installation-prerequisites-intro"]').text();

    expect(intro).toContain("Preparations");
    expect(intro).not.toContain("network");
    expect(wrapper.find('[aid="installation-run-commands-text"]').exists()).toBe(true);
    expect(wrapper.text()).toContain("helm upgrade -i runai-cluster");
    expect(wrapper.find('[aid="guided-install-box"]').exists()).toBe(false);
  });

  it(">=3.0 guided: no intro sentence, divider or run-commands line; two numbered blocks from the server", () => {
    const wrapper = mountSection("3.0", ClusterInstallationTypeEnum.Installer, GUIDED_INFO);

    expect(wrapper.find('[aid="installation-prerequisites-intro"]').exists()).toBe(false);
    expect(wrapper.find('[aid="installation-run-commands-text"]').exists()).toBe(false);
    expect(wrapper.find(".dashed-seperator").exists()).toBe(false);
    expect(wrapper.find('[aid="bootstrap-token-expiry-notice"]').exists()).toBe(true);
    expect(wrapper.find('[aid="guided-download-box"]').text()).toContain("1. Download the installer");
    expect(wrapper.find('[aid="guided-download-box"]').text()).toContain(
      "curl -fLo runai-installer https://github.com/dsx-ai-factory/run-ai/releases/download/3.0.0/runai-installer-",
    );
    expect(wrapper.find('[aid="guided-install-box"]').text()).toContain("2. Install the cluster");
    expect(wrapper.find('[aid="guided-install-box"]').text()).toContain("cat > cluster.yaml");
    expect(wrapper.find('[aid="guided-install-box"] pre').classes()).toContain("preserve-whitespace");
    expect(wrapper.text()).not.toContain("helm upgrade -i runai-cluster");
  });

  it("guided selected but the server returned no commands: retries once, then shows an error instead of an empty box", async () => {
    vi.mocked(clusterService.getClusterInstallationInfo).mockResolvedValueOnce({ data: {} } as Awaited<
      ReturnType<typeof clusterService.getClusterInstallationInfo>
    >);
    const wrapper = mountSection("3.0", ClusterInstallationTypeEnum.Installer, {} as ClusterInstallationInfoResponse);
    await flushPromises();

    expect(clusterService.getClusterInstallationInfo).toHaveBeenCalledWith(
      "cluster-uuid",
      "3.0.0",
      undefined,
      ClusterInstallationTypeEnum.Installer,
    );
    expect(wrapper.find('[aid="installation-info-error"]').exists()).toBe(true);
    expect(wrapper.find('[aid="guided-install-box"]').exists()).toBe(false);
    expect(wrapper.find('[aid="bootstrap-token-expiry-notice"]').exists()).toBe(false);
  });

  it("guided with no preloaded commands: shows a loading state, not the Helm intro or empty boxes", async () => {
    vi.mocked(clusterService.getClusterInstallationInfo).mockReturnValueOnce(new Promise(() => {}));
    const wrapper = mountSection("3.0", ClusterInstallationTypeEnum.Installer, null);
    await flushPromises();

    expect(wrapper.find('[aid="installation-info-loading"]').exists()).toBe(true);
    expect(wrapper.find('[aid="installation-prerequisites-intro"]').exists()).toBe(false);
    expect(wrapper.find('[aid="guided-install-box"]').exists()).toBe(false);
  });

  it("guided request fails: the Helm intro is not shown above the error", async () => {
    vi.mocked(clusterService.getClusterInstallationInfo).mockRejectedValueOnce(new Error("boom"));
    vi.spyOn(console, "error").mockImplementation(() => {});
    const wrapper = mountSection("3.0", ClusterInstallationTypeEnum.Installer, null);
    await flushPromises();

    expect(wrapper.find('[aid="installation-info-error"]').exists()).toBe(true);
    expect(wrapper.find('[aid="installation-prerequisites-intro"]').exists()).toBe(false);
  });

  it("the installation-info request fails: shows the error inline only", async () => {
    vi.mocked(clusterService.getClusterInstallationInfo).mockRejectedValueOnce(new Error("boom"));
    vi.spyOn(console, "error").mockImplementation(() => {});
    const wrapper = mountSection("3.0", ClusterInstallationTypeEnum.Installer, null);
    await flushPromises();

    expect(wrapper.find('[aid="installation-info-error"]').text()).toContain(
      "Couldn't load the installation instructions.",
    );
    expect(wrapper.find('[aid="guided-install-box"]').exists()).toBe(false);
    expect(notify).not.toHaveBeenCalled();
  });
});
