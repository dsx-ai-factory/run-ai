/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { afterEach, describe, expect, it, vi } from "vitest";
import { EClusterInstallVariant } from "@/models/cluster.model";
import { ClusterInstallationTypeEnum } from "@/swagger-models/cluster-service-client";
import {
  buildInstallerDownloadCommand,
  detectInstallerPlatform,
  getDefaultInstallationType,
  getInstallVariant,
  getSavedInstallationType,
  isGuidedInstallerSupported,
  removeSavedInstallationType,
  resolveInstallationClusterUrl,
  saveInstallationType,
} from "./cluster-install.util";
import { CLUSTER_INSTALLATION_TYPES } from "@/common/storage.constant";

describe("isGuidedInstallerSupported", () => {
  it.each([
    ["3.0", true],
    ["3.0.26", true],
    ["3.1", true],
    ["3.2.1", true],
    ["2.26", false],
    ["2.24", false],
    ["master", true],
    ["", false],
    [undefined, false],
  ])("version %s -> %s", (version, expected) => {
    expect(isGuidedInstallerSupported(version)).toBe(expected);
  });
});

describe("getInstallVariant", () => {
  it("uses the legacy Helm instructions below the guided threshold, whatever the type", () => {
    expect(getInstallVariant("2.26", ClusterInstallationTypeEnum.Installer)).toBe(EClusterInstallVariant.LEGACY_HELM);
    expect(getInstallVariant("2.24", undefined)).toBe(EClusterInstallVariant.LEGACY_HELM);
  });

  it("offers guided and manual Helm from the guided threshold, matching the type sent to the API", () => {
    expect(getInstallVariant("3.0", ClusterInstallationTypeEnum.Installer)).toBe(EClusterInstallVariant.GUIDED);
    expect(getInstallVariant("3.0", ClusterInstallationTypeEnum.Helm)).toBe(EClusterInstallVariant.MANUAL_HELM);
    expect(getInstallVariant("3.0", undefined)).toBe(EClusterInstallVariant.MANUAL_HELM);
  });

  it("keeps the legacy Helm instructions for multi-tenant", () => {
    expect(getInstallVariant("3.1", ClusterInstallationTypeEnum.Installer, true)).toBe(
      EClusterInstallVariant.LEGACY_HELM,
    );
  });
});

describe("getDefaultInstallationType", () => {
  it("defaults to the installer from the guided threshold and keeps an existing choice", () => {
    expect(getDefaultInstallationType("3.0", false)).toBe(ClusterInstallationTypeEnum.Installer);
    expect(getDefaultInstallationType("3.1", false, ClusterInstallationTypeEnum.Helm)).toBe(
      ClusterInstallationTypeEnum.Helm,
    );
  });

  it("has no installation type below the threshold or for multi-tenant", () => {
    expect(getDefaultInstallationType("2.26", false, ClusterInstallationTypeEnum.Installer)).toBeUndefined();
    expect(getDefaultInstallationType("3.0", true)).toBeUndefined();
  });
});

describe("saved installation type", () => {
  afterEach(() => localStorage.clear());

  it("keeps one type per cluster and forgets a removed cluster", () => {
    saveInstallationType("a", ClusterInstallationTypeEnum.Helm);
    saveInstallationType("b", ClusterInstallationTypeEnum.Installer);
    saveInstallationType("a", ClusterInstallationTypeEnum.Installer);

    expect(getSavedInstallationType("a")).toBe(ClusterInstallationTypeEnum.Installer);
    expect(getSavedInstallationType("b")).toBe(ClusterInstallationTypeEnum.Installer);

    removeSavedInstallationType("a");
    expect(getSavedInstallationType("a")).toBeUndefined();
    expect(getSavedInstallationType("b")).toBe(ClusterInstallationTypeEnum.Installer);
  });

  it("ignores a missing cluster and a value that is not a known type", () => {
    localStorage.setItem(CLUSTER_INSTALLATION_TYPES, JSON.stringify({ a: "guided" }));

    expect(getSavedInstallationType("a")).toBeUndefined();
    expect(getSavedInstallationType("unknown")).toBeUndefined();
  });
});

describe("detectInstallerPlatform", () => {
  afterEach(() => vi.unstubAllGlobals());

  function stubNavigator(userAgent: string, uaData?: unknown): void {
    vi.stubGlobal("navigator", { userAgent, userAgentData: uaData });
  }

  it("uses the high entropy client hints when available", async () => {
    stubNavigator("", {
      getHighEntropyValues: async () => ({ platform: "macOS", architecture: "x86" }),
    });
    expect(await detectInstallerPlatform()).toBe("mac-x86");

    stubNavigator("", {
      getHighEntropyValues: async () => ({ platform: "Linux", architecture: "arm" }),
    });
    expect(await detectInstallerPlatform()).toBe("linux-arm");
  });

  it("falls back to the user agent and assumes Apple Silicon for macOS", async () => {
    stubNavigator("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Safari/605.1.15");
    expect(await detectInstallerPlatform()).toBe("mac-arm");
  });

  it("detects Linux from the user agent", async () => {
    stubNavigator("Mozilla/5.0 (X11; Linux x86_64) Firefox/120.0");
    expect(await detectInstallerPlatform()).toBe("linux-x86");
    stubNavigator("Mozilla/5.0 (X11; Linux aarch64) Firefox/120.0");
    expect(await detectInstallerPlatform()).toBe("linux-arm");
  });

  it("offers the Linux installer on Windows, which has no installer of its own", async () => {
    stubNavigator("Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120.0");
    expect(await detectInstallerPlatform()).toBe("linux-x86");

    stubNavigator("", { getHighEntropyValues: async () => ({ platform: "Windows", architecture: "arm" }) });
    expect(await detectInstallerPlatform()).toBe("linux-arm");
  });

  it("returns undefined when it can't tell, so the server default applies", async () => {
    stubNavigator("Mozilla/5.0 (Linux; Android 14) Chrome/120.0 Mobile");
    expect(await detectInstallerPlatform()).toBeUndefined();
  });

  it("falls back to the user agent when the client hints throw", async () => {
    stubNavigator("Mozilla/5.0 (X11; Linux x86_64)", {
      getHighEntropyValues: async () => {
        throw new Error("blocked");
      },
    });
    expect(await detectInstallerPlatform()).toBe("linux-x86");
  });
});

describe("buildInstallerDownloadCommand", () => {
  it("renders the download for the requested platform", () => {
    expect(buildInstallerDownloadCommand("3.1.0", "linux-x86")).toBe(
      "# Linux, AMD64 (x86_64)\ncurl -fLo runai-installer https://github.com/dsx-ai-factory/run-ai/releases/download/3.1.0/runai-installer-linux-amd64 && chmod +x runai-installer",
    );
  });

  it.each([
    ["linux-arm", "linux-arm64"],
    ["mac-x86", "darwin-amd64"],
    ["mac-arm", "darwin-arm64"],
  ] as const)("maps %s to the %s asset", (platform, asset) => {
    expect(buildInstallerDownloadCommand("3.1.0", platform)).toContain(
      `/runai-installer-${asset} && chmod +x runai-installer`,
    );
  });

  it("defaults to macOS ARM64 when the platform is unknown", () => {
    expect(buildInstallerDownloadCommand("3.1.0")).toContain("# macOS, ARM64 (Apple Silicon)");
  });

  it("keeps a <VERSION> placeholder when the version is not a release", () => {
    expect(buildInstallerDownloadCommand(">0.0.0-0", "mac-arm")).toContain("/download/<VERSION>/");
    expect(buildInstallerDownloadCommand(undefined, "mac-arm")).toContain("/download/<VERSION>/");
  });
});

describe("resolveInstallationClusterUrl", () => {
  it("never sends the form URL for Guided, only the saved domain of an existing cluster", () => {
    const guided = ClusterInstallationTypeEnum.Installer;

    expect(resolveInstallationClusterUrl(guided, "wrong.example.org:invalid", undefined)).toBeUndefined();
    expect(resolveInstallationClusterUrl(guided, "wrong.example.org:invalid", "")).toBeUndefined();
    expect(resolveInstallationClusterUrl(guided, "wrong.example.org:invalid", "remote.example.com")).toBe(
      "remote.example.com",
    );
  });

  it("sends the form URL for Manual Helm and when no type is chosen", () => {
    expect(resolveInstallationClusterUrl(ClusterInstallationTypeEnum.Helm, "remote.example.com", "old.com")).toBe(
      "remote.example.com",
    );
    expect(resolveInstallationClusterUrl(undefined, "remote.example.com", undefined)).toBe("remote.example.com");
  });
});
