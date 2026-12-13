<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <runai-expansion-wrapper no-first-top-padding>
    <cluster-name-section
      :model-value="clusterFormModel.name"
      @update:model-value="updateClusterName"
      :is-cluster-edit-mode="isClusterEditMode"
    />

    <cluster-version-section
      :model-value="clusterFormModel.version"
      @update:model-value="updateVersion"
      :allowed-versions="versions"
      :show-installation-type="isGuidedSupported"
      :installation-type="clusterFormModel.installationType"
      @update:installation-type="updateInstallationType"
    />

    <cluster-prerequisites-section
      v-if="clusterFormModel.version && showSettings"
      :is-higher-cluster-version="isHigherClusterVersion"
      :is-multi-tenant="isMultiTenant"
      :prerequisites="clusterFormModel.prerequisites"
      @update:model-value="updatePrerequisites"
    />
  </runai-expansion-wrapper>
</template>
<script lang="ts">
// cmps
import { RunaiExpansionWrapper } from "@/components/common/runai-expansion-wrapper";
import { ClusterNameSection } from "@/components/cluster/cluster-name-section";
import { ClusterVersionSection } from "@/components/cluster/cluster-version-section";
import { ClusterPrerequisitesSection } from "@/components/cluster/cluster-prerequisites-section";
// utils
import { isNewerVersion } from "@/utils/version.util";
import { getInstallVariant, isGuidedInstallerSupported } from "@/utils/cluster-install.util";
// type
import {
  EClusterDistIds,
  EClusterInstallationTypes,
  EClusterInstallVariant,
  EClusterLocations,
  type IClusterInstalltionModel,
  type IPrerequisites,
  type IK8sDistributionCardData,
  clusterK8SDistributionOptions,
  clusterNewInstallerThreshold,
} from "@/models/cluster.model";
import type { PropType } from "vue";
import { defineComponent } from "vue";

export default defineComponent({
  components: {
    ClusterNameSection,
    RunaiExpansionWrapper,
    ClusterVersionSection,
    ClusterPrerequisitesSection,
  },
  emits: ["update-form-model"],
  props: {
    isMultiTenant: {
      type: Boolean as PropType<boolean>,
      required: true,
    },
    isClusterEditMode: {
      type: Boolean as PropType<boolean>,
      required: true,
    },
    clusterFormModel: {
      type: Object as PropType<IClusterInstalltionModel>,
      required: true,
    },
    versions: {
      type: Array as PropType<string[]>,
      required: true,
    },
    isHigherClusterVersion: {
      type: Boolean as PropType<boolean>,
      required: true,
    },
  },
  data() {
    return {
      k8sDistributions: clusterK8SDistributionOptions as IK8sDistributionCardData[],
      clusterForm: null as HTMLFormElement | null,
    };
  },
  computed: {
    isGuidedSupported(): boolean {
      return !this.isMultiTenant && isGuidedInstallerSupported(this.clusterFormModel.version);
    },
    // The guided installer takes everything from the control plane, so there are no Settings to fill in.
    showSettings(): boolean {
      return (
        getInstallVariant(this.clusterFormModel.version, this.clusterFormModel.installationType, this.isMultiTenant) !==
        EClusterInstallVariant.GUIDED
      );
    },
  },
  methods: {
    updateInstallationType(installationType: EClusterInstallationTypes): void {
      this.updateFormModel({ ...this.clusterFormModel, installationType });
    },
    updateClusterName(name: string): void {
      const newModel: IClusterInstalltionModel = { ...this.clusterFormModel, name: name };
      this.updateFormModel(newModel);
    },
    updateVersion(val: string): void {
      const newModel: IClusterInstalltionModel = {
        ...this.clusterFormModel,
        version: val,
        installationType:
          !this.isMultiTenant && isGuidedInstallerSupported(val)
            ? (this.clusterFormModel.installationType ?? EClusterInstallationTypes.GUIDED)
            : undefined,
        prerequisites: this.resetModelPrerequisites(val),
      };
      this.updateFormModel(newModel);
    },
    updatePrerequisites(prerequisites: IPrerequisites): void {
      const newModel: IClusterInstalltionModel = { ...this.clusterFormModel, prerequisites };
      this.updateFormModel(newModel);
    },
    resetModelPrerequisites(selectedVersion: string): IPrerequisites {
      let dist: string;
      if (selectedVersion) {
        dist = isNewerVersion(selectedVersion, clusterNewInstallerThreshold) ? EClusterDistIds.OPEN_SHIFT : "";
      } else {
        dist = "";
      }
      return {
        location: this.isMultiTenant ? EClusterLocations.REMOTE : EClusterLocations.CONTROL_PLANE,
        clusterUrl: this.clusterFormModel?.prerequisites?.clusterUrl ?? "",
        k8sDistribution: dist,
      };
    },
    updateFormModel(newModel: IClusterInstalltionModel): void {
      this.$emit("update-form-model", newModel);
    },
  },
});
</script>
<style lang="scss"></style>
