<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <installation-command-box v-if="showValuesFile" :max-height="60">
    <template #top>Download the Run:ai Helm values file by running the following command:</template>

    <template #commands>
      curl '{{ currentURL }}/v1/k8s/clusters/{{ createdCluster?.uuid }}/installfile?cloud={{ k8sDist }}{{ clusterURL }}'
      --header 'Authorization: Bearer {{ authBearer }}' > runai-{{ selectedInstallationModel.name }}.yaml
    </template>

    <template #bottom>
      <div class="italic">
        Optional: To customize the cluster installation,
        <installation-docs-link
          aid="helm-values-guide-link"
          :href="DOCS.INSTALLATION.CUSTOM_INSTALL"
          label="edit the Helm values file"
        />
      </div>
    </template>
  </installation-command-box>

  <installation-command-box>
    <template #top>Install the cluster by running the following command:</template>
    <template #bottom>
      <div class="italic">
        For more information, see the
        <installation-docs-link
          aid="manual-helm-guide-link"
          :href="DOCS.INSTALLATION.MANUAL_HELM_PREPARATIONS"
          label="Manual Helm"
        />
        guide
      </div>
    </template>

    <template #commands>
      {{ installCommand }}
    </template>
  </installation-command-box>
</template>
<script lang="ts">
import { defineComponent, type PropType } from "vue";
import { DOCS } from "@/constants/docs";
import { useAuthStore } from "@/stores/auth.store";
import { clusterK8SDistributionOptions, type IClusterInstalltionModel } from "@/models/cluster.model";
import type { ClustersMinimalData } from "@/swagger-models/cluster-service-client";
import { InstallationCommandBox } from "../installation-command-box";
import { InstallationDocsLink } from "../installation-docs-link";

export default defineComponent({
  name: "helm-installation-commands",
  components: { InstallationCommandBox, InstallationDocsLink },
  props: {
    createdCluster: {
      type: [Object, null] as PropType<ClustersMinimalData | null>,
      required: true,
    },
    selectedInstallationModel: {
      type: Object as PropType<IClusterInstalltionModel>,
      required: true,
    },
    showValuesFile: {
      type: Boolean as PropType<boolean>,
      default: false,
    },
    installCommand: {
      type: String as PropType<string>,
      default: "",
    },
  },
  data() {
    return {
      authStore: useAuthStore(),
      DOCS,
    };
  },
  computed: {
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
  },
});
</script>
