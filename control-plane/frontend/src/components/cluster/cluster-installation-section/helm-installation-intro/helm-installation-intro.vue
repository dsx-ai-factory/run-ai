<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <div class="installation-intro" aid="installation-prerequisites-intro">
    Before installing the Run:ai cluster, refer to the
    <template v-if="isManualHelm">
      <installation-docs-link
        aid="preparations-link"
        :href="DOCS.INSTALLATION.MANUAL_HELM_PREPARATIONS"
        label="Preparations"
      />
      guide and follow the instructions.
    </template>
    <template v-else>
      <installation-docs-link aid="system-requirements-link" :href="DOCS.INSTALLATION.PREREQUISITES" label="system" />
      and
      <installation-docs-link
        aid="network-requirements-link"
        :href="DOCS.INSTALLATION.NETWORK_REQUIREMENTS"
        label="network"
      />
      requirements and follow the instructions.
    </template>
  </div>
  <div class="dashed-seperator"></div>
  <div class="installation-run-commands" aid="installation-run-commands-text">
    Once all the requirements are met, run the following commands:
  </div>
</template>
<script lang="ts">
import { defineComponent, type PropType } from "vue";
import { DOCS } from "@/constants/docs";
import { InstallationDocsLink } from "../installation-docs-link";

export default defineComponent({
  name: "helm-installation-intro",
  components: { InstallationDocsLink },
  props: {
    isManualHelm: {
      type: Boolean as PropType<boolean>,
      default: false,
    },
  },
  data() {
    return { DOCS };
  },
});
</script>
<style scoped lang="scss">
// Figma gap between the intro, divider and run-commands line; not on the Quasar spacing scale.
$installation-step-gap: 16px;

.installation-intro {
  padding-bottom: $installation-step-gap;
}
.dashed-seperator {
  border: 1px solid $black-12;
}
.installation-run-commands {
  margin: $installation-step-gap 0;
}
</style>
