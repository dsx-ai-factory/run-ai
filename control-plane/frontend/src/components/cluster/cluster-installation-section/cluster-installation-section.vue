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
    <helm-installation-intro v-if="!isGuidedView" :is-manual-helm="isManualHelmView" />

    <notification-alert-bar
      v-if="loadFailed"
      aid="installation-info-error"
      :variant="ENotificationBarVariant.Error"
      orientation="vertical"
      show-h1-content
      title="Couldn't load the installation instructions."
    >
      To try again, go to the Clusters table, select the cluster, and click "Get installation instructions".
    </notification-alert-bar>
    <div v-else-if="loading" class="row justify-center q-pa-lg">
      <!-- no RunAI wrapper -->
      <q-spinner-dots aid="installation-info-loading" size="32px" color="primary" />
    </div>
    <template v-else>
      <notification-alert-bar
        aid="bootstrap-token-expiry-notice"
        :class="isGuidedView ? 'q-mb-md' : 'q-mb-lg'"
        :variant="ENotificationBarVariant.Info"
        orientation="vertical"
        show-h1-content
        title="Bootstrap token expires after 2 hours."
      >
        For a new one, go to the Clusters table, select the cluster, and click "Get installation instructions".
      </notification-alert-bar>

      <guided-installation-commands
        v-if="isGuidedView"
        :download-command="guidedDownloadStr"
        :install-command="installationInfo?.installationStr ?? ''"
      />
      <helm-installation-commands
        v-else
        :created-cluster="createdCluster"
        :selected-installation-model="selectedInstallationModel"
        :show-values-file="showHelmInstructions"
        :install-command="installationInfo?.installationStr"
      />
    </template>
  </runai-expansion-item>
</template>
<script lang="ts">
// cmps
import { RunaiExpansionItem } from "@/components/common/runai-expansion-item";
import { NotificationAlertBar, ENotificationBarVariant } from "@/components/common/notification-alert-bar";
import { GuidedInstallationCommands } from "./guided-installation-commands";
import { HelmInstallationCommands } from "./helm-installation-commands";
import { HelmInstallationIntro } from "./helm-installation-intro";
import { EClusterInstallVariant } from "@/models/cluster.model";
import type { IClusterInstalltionModel, TInstallerPlatform } from "@/models/cluster.model";
import {
  buildInstallerDownloadCommand,
  detectInstallerPlatform,
  resolveInstallationClusterUrl,
} from "@/utils/cluster-install.util";
// types
import type { PropType } from "vue";
import { defineComponent } from "vue";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import type { ClusterInstallationInfoResponse, ClustersMinimalData } from "@/swagger-models/cluster-service-client";

export default defineComponent({
  name: "cluster-installation-section",
  components: {
    RunaiExpansionItem,
    NotificationAlertBar,
    GuidedInstallationCommands,
    HelmInstallationCommands,
    HelmInstallationIntro,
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
    installVariant: {
      type: String as PropType<EClusterInstallVariant>,
      required: true,
    },
    preloadedInfo: {
      type: Object as PropType<ClusterInstallationInfoResponse>,
      required: false,
    },
  },
  data() {
    return {
      installationInfo: this.preloadedInfo as ClusterInstallationInfoResponse | undefined,
      installerPlatform: undefined as TInstallerPlatform | undefined,
      loadFailed: false,
      loading: !this.preloadedInfo?.installationStr,
      ENotificationBarVariant,
    };
  },
  async created() {
    detectInstallerPlatform()
      .then((platform) => (this.installerPlatform = platform))
      .catch((error: unknown) => console.error("Failed to detect the installer platform:", error));
    if (this.installationInfo?.installationStr) return;
    // The parent's preload failed or came back without commands: retry once, then show an
    // error rather than an empty command box.
    try {
      this.installationInfo = await this.getInstallationInfo();
      this.loadFailed = !this.installationInfo?.installationStr;
    } catch (error: unknown) {
      console.error("Failed to load installation instructions:", error);
      this.loadFailed = true;
    } finally {
      this.loading = false;
    }
  },
  computed: {
    guidedDownloadStr(): string {
      return buildInstallerDownloadCommand(this.getClusterVersion, this.installerPlatform);
    },
    isGuidedView(): boolean {
      return this.installVariant === EClusterInstallVariant.GUIDED;
    },
    isManualHelmView(): boolean {
      return this.installVariant === EClusterInstallVariant.MANUAL_HELM;
    },
    showHelmInstructions(): boolean {
      return !this.isHigherClusterVersion;
    },
    getClusterVersion(): string {
      if (!this.selectedInstallationModel.version) return "";
      return this.versionsMap[this.selectedInstallationModel.version];
    },
  },
  methods: {
    async getInstallationInfo(): Promise<ClusterInstallationInfoResponse | undefined> {
      const response = await clusterService.getClusterInstallationInfo(
        this.createdCluster?.uuid as string,
        String(this.getClusterVersion),
        resolveInstallationClusterUrl(
          this.selectedInstallationModel.installationType,
          this.selectedInstallationModel.prerequisites.clusterUrl,
          this.createdCluster?.domain,
        ),
        this.selectedInstallationModel.installationType,
      );
      return response?.data;
    },
  },
});
</script>
<style lang="scss">
.installation-section {
  .dev-mode-span {
    color: blue;
  }
  .list {
    li {
      display: list-item;
      list-style-type: circle;
    }
  }
}
</style>
