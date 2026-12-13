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
    return !architecture || isArm ? "mac-arm" : "mac-x86";
  }
  if (/linux/i.test(os) && !/android/i.test(os)) {
    return isArm ? "linux-arm" : "linux-x86";
  }
  return undefined;
}

export async function detectInstallerPlatform(): Promise<TInstallerPlatform | undefined> {
  const uaData = (navigator as Navigator & { userAgentData?: INavigatorUAData }).userAgentData;
  const hints = await uaData?.getHighEntropyValues?.(["platform", "architecture"]).catch(() => undefined);
  if (hints) {
    const detected = toPlatform(hints.platform ?? uaData?.platform ?? "", hints.architecture ?? "");
    if (detected) return detected;
  }
  const userAgent = navigator.userAgent ?? "";
  if (/android/i.test(userAgent)) return undefined;
  const os = /mac/i.test(userAgent) ? "mac" : /linux/i.test(userAgent) ? "linux" : "";
  return toPlatform(os, /\b(arm|aarch64)/i.test(userAgent) ? "arm" : "");
}
