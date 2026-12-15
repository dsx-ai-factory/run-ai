<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <runai-expansion-item
    class="installation-section"
    label="Installation instructions"
    default-opened
    :section-invalid="false"
  >
    <template v-if="!isGuidedView">
      <div class="installation-intro" aid="installation-prerequisites-intro">
        Before installing the Run:ai cluster, refer to the
        <template v-if="isManualHelmView">
          <a
            aid="preparations-link"
            v-if="DOCS.INSTALLATION.MANUAL_HELM_PREPARATIONS"
            :href="DOCS.INSTALLATION.MANUAL_HELM_PREPARATIONS"
            target="_blank"
            >Preparations</a
          >
          <span v-else>Preparations</span>
          guide and follow the instructions.
        </template>
        <template v-else>
          <a
            aid="system-requirements-link"
            v-if="DOCS.INSTALLATION.PREREQUISITES"
            :href="DOCS.INSTALLATION.PREREQUISITES"
            target="_blank"
            >system</a
          >
          <span v-else>system</span>
          and
          <a
            aid="network-requirements-link"
            v-if="DOCS.INSTALLATION.NETWORK_REQUIREMENTS"
            :href="DOCS.INSTALLATION.NETWORK_REQUIREMENTS"
            target="_blank"
          >
            network
          </a>
          <span v-else>network</span>
          requirements and follow the instructions.
        </template>
      </div>
      <div class="dashed-seperator"></div>
      <div class="installation-run-commands" aid="installation-run-commands-text">
        Once all the requirements are met, run the following commands:
      </div>
    </template>

    <notification-alert-bar
      aid="bootstrap-token-expiry-notice"
      :class="isGuidedView ? 'q-mb-md' : 'installation-notice'"
      :variant="ENotificationBarVariant.Info"
      orientation="vertical"
      show-h1-content
      title="Bootstrap token expires after 2 hours."
    >
      For a new one, go to the Clusters table, select the cluster, and click "Get installation instructions".
    </notification-alert-bar>

    <template v-if="isGuidedView">
      <installation-command-box aid="guided-download-box" preserve-whitespace>
        <template #top>1. Download the installer by running the following command:</template>
        <template #commands>{{ guidedDownloadStr }}</template>
        <template #bottom>
          <div class="italic">
            For more information, see the
            <a
              aid="guided-preparations-link"
              v-if="DOCS.INSTALLATION.GUIDED_PREPARATIONS"
              :href="DOCS.INSTALLATION.GUIDED_PREPARATIONS"
              target="_blank"
              >Preparations</a
            >
            <span v-else>Preparations</span>
            guide
          </div>
        </template>
      </installation-command-box>
      <installation-command-box aid="guided-install-box" preserve-whitespace>
        <template #top>2. Install the cluster by running the following command:</template>
        <template #commands>{{ installationInfo?.installationStr }}</template>
        <template #bottom>
          <div class="italic">
            For more information, see the
            <a
              aid="guided-installation-link"
              v-if="DOCS.INSTALLATION.GUIDED_INSTALL"
              :href="DOCS.INSTALLATION.GUIDED_INSTALL"
              target="_blank"
              >Guided Installation</a
            >
            <span v-else>Guided Installation</span>
          </div>
        </template>
      </installation-command-box>
    </template>

    <!-- HELM -->
    <template v-else>
      <template v-if="showHelmInstructions">
        <installation-command-box :max-height="60">
          <template #top>Download the Run:ai Helm values file by running the following command:</template>

          <template #commands>
            curl '{{ currentURL }}/v1/k8s/clusters/{{ createdCluster?.uuid }}/installfile?cloud={{ k8sDist
            }}{{ clusterURL }}' --header 'Authorization: Bearer {{ authBearer }}' > runai-{{
              selectedInstallationModel.name
            }}.yaml
          </template>

          <template #bottom>
            <div class="italic">
              Optional: To customize the cluster installation,
              <a aid="helm-values-guide-link" v-if="helmLink" :href="helmLink" target="_blank">
                edit the Helm values file</a
              >
              <span v-else> edit the Helm values file</span>
            </div>
          </template>
        </installation-command-box>
      </template>

      <!-- RUN COMMAND -->
      <installation-command-box>
        <template #top>Install the cluster by running the following command:</template>
        <template #bottom>
          <div class="italic">
            For more information, see the
            <a aid="manual-helm-guide-link" target="_blank" :href="DOCS.INSTALLATION.MANUAL_HELM_PREPARATIONS"
              >Manual Helm</a
            >
            guide
          </div>
        </template>

        <template #commands>
          {{ installationInfo?.installationStr }}
        </template>
      </installation-command-box>
    </template>
  </runai-expansion-item>
</template>
<script lang="ts">
// cmps
import { RunaiExpansionItem } from "@/components/common/runai-expansion-item";
import { NotificationAlertBar, ENotificationBarVariant } from "@/components/common/notification-alert-bar";
import { InstallationCommandBox } from "./installation-command-box";
import { clusterK8SDistributionOptions } from "@/models/cluster.model";
import { EClusterInstallVariant } from "@/models/cluster.model";
import type { IClusterInstallationInfo, IClusterInstalltionModel, TInstallerPlatform } from "@/models/cluster.model";
import { buildInstallerDownloadCommand, detectInstallerPlatform, getInstallVariant } from "@/utils/cluster-install.util";
// types
import type { PropType } from "vue";
import { useAuthStore } from "@/stores/auth.store";
import { defineComponent } from "vue";
import { installationService } from "@/services/control-plane/installation.service/installation.service";
import type { ClustersMinimalData } from "@/swagger-models/cluster-service-client";
import { DOCS } from "@/constants/docs";

export default defineComponent({
  name: "cluster-installation-section",
  components: {
    RunaiExpansionItem,
    InstallationCommandBox,
    NotificationAlertBar,
  },
  props: {
    createdCluster: {
      type: [Object, null] as PropType<ClustersMinimalData | null>,
      required: true,
    },
    showCertificateInstructions: {
      type: Boolean as PropType<boolean>,
      required: true,
    },
    isHigherClusterVersion: {
      type: Boolean as PropType<boolean>,
      required: true,
    },
    isMultiTenant: {
      type: Boolean as PropType<boolean>,
      required: true,
    },
    selectedInstallationModel: {
      type: Object as PropType<IClusterInstalltionModel>,
      required: true,
    },
    versionsMap: {
      type: Object as PropType<Record<string, string>>,
      required: true,
    },
    preloadedInfo: {
      type: Object as PropType<IClusterInstallationInfo>,
      required: false,
    },
  },
  data() {
    return {
      authStore: useAuthStore(),
      installationInfo: this.preloadedInfo as IClusterInstallationInfo | undefined,
      installerPlatform: undefined as TInstallerPlatform | undefined,
      DOCS,
      ENotificationBarVariant,
    };
  },
  async created() {
    this.installerPlatform = await detectInstallerPlatform();
    if (this.preloadedInfo !== undefined) return;
    this.installationInfo = await this.getInstallationInfo();
  },
  computed: {
    installVariant(): EClusterInstallVariant {
      return getInstallVariant(
        this.selectedInstallationModel.version,
        this.selectedInstallationModel.installationType,
        this.isMultiTenant,
      );
    },
    guidedDownloadStr(): string {
      return buildInstallerDownloadCommand(this.getClusterVersion, this.installerPlatform);
    },
    isGuidedView(): boolean {
      return (
        this.installVariant === EClusterInstallVariant.GUIDED &&
        !!this.installationInfo?.installationStr &&
        this.installationInfo.installationType !== "helm"
      );
    },
    isManualHelmView(): boolean {
      return !this.isGuidedView && this.installVariant !== EClusterInstallVariant.LEGACY_HELM;
    },
    helmLink(): string | undefined {
      return DOCS.INSTALLATION.CUSTOM_INSTALL;
    },
    showHelmInstructions(): boolean {
      return !this.isHigherClusterVersion;
    },
    clusterURL(): string {
      return this.selectedInstallationModel.prerequisites.clusterUrl
        ? `&clusterip=${this.selectedInstallationModel.prerequisites.clusterUrl}`
        : "";
    },
    k8sDist(): string {
      return (
        clusterK8SDistributionOptions.find(
          (dist) => dist.id === this.selectedInstallationModel.prerequisites.k8sDistribution,
        )?.value || ""
      );
    },
    currentURL(): string {
      return window.location.origin;
    },
    authBearer(): string {
      return this.authStore.accessToken;
    },
    getClusterVersion(): string {
      if (!this.selectedInstallationModel.version) return "";
      return this.versionsMap[this.selectedInstallationModel.version];
    },
  },
  methods: {
    async getInstallationInfo(): Promise<IClusterInstallationInfo | undefined> {
      return installationService.fetchClusterInstallationInfo(
        this.createdCluster?.uuid as string,
        String(this.getClusterVersion),
        this.selectedInstallationModel.prerequisites.clusterUrl,
        this.installVariant === EClusterInstallVariant.GUIDED,
      );
    },
  },
});
</script>
<style lang="scss">
.installation-section {
  .dev-mode-span {
    color: blue;
  }
  .dashed-seperator {
    border: 1px solid $black-12;
  }
  .installation-intro {
    padding-bottom: 32px;
  }
  .installation-run-commands {
    margin: 32px 0;
  }
  .installation-notice {
    margin-bottom: 26px;
  }
  .list {
    li {
      display: list-item;
      list-style-type: circle;
    }
  }
}
</style>
