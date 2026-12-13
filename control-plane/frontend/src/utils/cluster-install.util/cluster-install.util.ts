/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import {
  clusterGuidedInstallerThreshold,
  EClusterInstallationTypes,
  EClusterInstallVariant,
  type TInstallerPlatform,
} from "@/models/cluster.model";
import { isNewerVersion } from "@/utils/version.util";

interface INavigatorUAData {
  platform?: string;
  getHighEntropyValues?: (hints: string[]) => Promise<{ platform?: string; architecture?: string }>;
}

export function isGuidedInstallerSupported(version?: string): boolean {
  return !!version && isNewerVersion(version, clusterGuidedInstallerThreshold);
}

// Multi-tenant (SaaS) keeps the Helm instructions: the guided installer is offered for self-hosted control planes only.
export function getInstallVariant(
  version: string | undefined,
  installationType: EClusterInstallationTypes | undefined,
  isMultiTenant = false,
): EClusterInstallVariant {
  if (isMultiTenant || !isGuidedInstallerSupported(version)) return EClusterInstallVariant.LEGACY_HELM;
  return installationType === EClusterInstallationTypes.MANUAL
    ? EClusterInstallVariant.MANUAL_HELM
    : EClusterInstallVariant.GUIDED;
}

function toPlatform(os: string, architecture: string): TInstallerPlatform | undefined {
  const isArm = /arm|aarch64/i.test(architecture);
  if (/mac/i.test(os)) {
    // Browsers that hide the architecture (Safari, Firefox) report Intel on Apple Silicon too, so default to arm.
    return !architecture || isArm ? "mac-arm" : "mac-x86";
  }
  if (/linux/i.test(os) && !/android/i.test(os)) {
    return isArm ? "linux-arm" : "linux-x86";
  }
  return undefined;
}

// Best-effort guess of the machine that will run runai-installer. Returns undefined when it can't be determined,
// in which case the caller omits `platform` and the server picks its default.
export async function detectInstallerPlatform(): Promise<TInstallerPlatform | undefined> {
  const uaData = (navigator as Navigator & { userAgentData?: INavigatorUAData }).userAgentData;
  if (uaData?.getHighEntropyValues) {
    try {
      const { platform, architecture } = await uaData.getHighEntropyValues(["platform", "architecture"]);
      const detected = toPlatform(platform ?? uaData.platform ?? "", architecture ?? "");
      if (detected) return detected;
    } catch {
      // fall through to the user agent string
    }
  }
  const userAgent = navigator.userAgent ?? "";
  if (/android/i.test(userAgent)) return undefined;
  const os = /mac/i.test(userAgent) ? "mac" : /linux/i.test(userAgent) ? "linux" : "";
  return toPlatform(os, /\b(arm|aarch64)/i.test(userAgent) ? "arm" : "");
}
