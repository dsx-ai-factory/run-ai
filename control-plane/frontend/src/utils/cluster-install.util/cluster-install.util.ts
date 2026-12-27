/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import {
  clusterGuidedInstallerThreshold,
  EClusterInstallVariant,
  INSTALLER_RELEASES_URL,
  type TInstallerPlatform,
} from "@/models/cluster.model";
import { ClusterInstallationTypeEnum } from "@/swagger-models/cluster-service-client";
import { isNewerVersion } from "@/utils/version.util";
import { storageUtil } from "@/utils/storage.util";
import { CLUSTER_INSTALLATION_TYPES } from "@/common/storage.constant";

interface INavigatorUAData {
  platform?: string;
  getHighEntropyValues?: (hints: string[]) => Promise<{ platform?: string; architecture?: string }>;
}

export function isGuidedInstallerSupported(version?: string): boolean {
  return !!version && isNewerVersion(version, clusterGuidedInstallerThreshold);
}

function canChooseInstallationType(version: string | undefined, isMultiTenant: boolean): boolean {
  return !isMultiTenant && isGuidedInstallerSupported(version);
}

export function getDefaultInstallationType(
  version: string | undefined,
  isMultiTenant: boolean,
  current?: ClusterInstallationTypeEnum,
): ClusterInstallationTypeEnum | undefined {
  if (!canChooseInstallationType(version, isMultiTenant)) return undefined;
  return current ?? ClusterInstallationTypeEnum.Installer;
}

// The cluster record has no installation type, so the last type a user loaded instructions for is
// kept per cluster in this browser. Editing the cluster preselects it instead of the default.
type TSavedInstallationTypes = Record<string, ClusterInstallationTypeEnum>;

function getSavedInstallationTypes(): Map<string, ClusterInstallationTypeEnum> {
  return new Map(Object.entries(storageUtil.get<TSavedInstallationTypes>(CLUSTER_INSTALLATION_TYPES) ?? {}));
}

function setSavedInstallationTypes(saved: Map<string, ClusterInstallationTypeEnum>): void {
  storageUtil.save<TSavedInstallationTypes>(CLUSTER_INSTALLATION_TYPES, Object.fromEntries(saved));
}

export function getSavedInstallationType(clusterUuid: string): ClusterInstallationTypeEnum | undefined {
  const saved = getSavedInstallationTypes().get(clusterUuid);
  return saved && Object.values(ClusterInstallationTypeEnum).includes(saved) ? saved : undefined;
}

export function saveInstallationType(clusterUuid: string, installationType: ClusterInstallationTypeEnum): void {
  setSavedInstallationTypes(getSavedInstallationTypes().set(clusterUuid, installationType));
}

export function removeSavedInstallationType(clusterUuid: string): void {
  const saved = getSavedInstallationTypes();
  if (saved.delete(clusterUuid)) setSavedInstallationTypes(saved);
}

export function getInstallVariant(
  version: string | undefined,
  installationType: ClusterInstallationTypeEnum | undefined,
  isMultiTenant = false,
): EClusterInstallVariant {
  if (!canChooseInstallationType(version, isMultiTenant)) return EClusterInstallVariant.LEGACY_HELM;
  return installationType === ClusterInstallationTypeEnum.Installer
    ? EClusterInstallVariant.GUIDED
    : EClusterInstallVariant.MANUAL_HELM;
}

function toPlatform(os: string, architecture: string): TInstallerPlatform | undefined {
  const isArm = /arm|aarch64/i.test(architecture);
  if (/mac/i.test(os)) {
    return !architecture || isArm ? "mac-arm" : "mac-x86";
  }
  if (/windows/i.test(os) || (/linux/i.test(os) && !/android/i.test(os))) {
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
  return toPlatform(userAgent, /\b(arm|aarch64)/i.test(userAgent) ? "arm" : "");
}

const DEFAULT_INSTALLER_PLATFORM: TInstallerPlatform = "mac-arm";
const INSTALLER_PLATFORMS: Record<TInstallerPlatform, { label: string; asset: string }> = {
  "linux-x86": { label: "Linux, AMD64 (x86_64)", asset: "linux-amd64" },
  "linux-arm": { label: "Linux, ARM64", asset: "linux-arm64" },
  "mac-x86": { label: "macOS, AMD64 (Intel)", asset: "darwin-amd64" },
  "mac-arm": { label: "macOS, ARM64 (Apple Silicon)", asset: "darwin-arm64" },
};

export function buildInstallerDownloadCommand(version?: string, platform?: TInstallerPlatform): string {
  const { label, asset } = INSTALLER_PLATFORMS[platform ?? DEFAULT_INSTALLER_PLATFORM];
  const release = version && /^\d+\.\d+\.\d+/.test(version) ? version : "<VERSION>";
  return [
    `# ${label}`,
    `curl -fLo runai-installer ${INSTALLER_RELEASES_URL}/${release}/runai-installer-${asset} && chmod +x runai-installer`,
  ].join("\n");
}

export function resolveInstallationClusterUrl(
  installationType: ClusterInstallationTypeEnum | undefined,
  formClusterUrl: string | undefined,
  savedDomain: string | null | undefined,
): string | undefined {
  if (installationType === ClusterInstallationTypeEnum.Installer) return savedDomain || undefined;
  return formClusterUrl;
}
