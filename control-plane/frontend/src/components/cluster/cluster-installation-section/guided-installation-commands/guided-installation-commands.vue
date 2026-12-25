<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <installation-command-box aid="guided-download-box" preserve-whitespace>
    <template #top>1. Download the installer by running the following command:</template>
    <template #commands>{{ downloadCommand }}</template>
    <template #bottom>
      <div class="italic">
        For more information, see the
        <installation-docs-link
          aid="guided-preparations-link"
          :href="DOCS.INSTALLATION.GUIDED_PREPARATIONS"
          label="Preparations"
        />
        guide
      </div>
    </template>
  </installation-command-box>
  <installation-command-box aid="guided-install-box" preserve-whitespace>
    <template #top>2. Install the cluster by running the following command:</template>
    <template #commands>{{ installCommand }}</template>
    <template #bottom>
      <div class="italic">
        For more information, see the
        <installation-docs-link
          aid="guided-installation-link"
          :href="DOCS.INSTALLATION.GUIDED_INSTALL"
          label="Guided Installation"
        />
      </div>
    </template>
  </installation-command-box>
</template>
<script lang="ts">
import { defineComponent, type PropType } from "vue";
import { DOCS } from "@/constants/docs";
import { InstallationCommandBox } from "../installation-command-box";
import { InstallationDocsLink } from "../installation-docs-link";

export default defineComponent({
  name: "guided-installation-commands",
  components: { InstallationCommandBox, InstallationDocsLink },
  props: {
    downloadCommand: {
      type: String as PropType<string>,
      required: true,
    },
    installCommand: {
      type: String as PropType<string>,
      required: true,
    },
  },
  data() {
    return { DOCS };
  },
});
</script>
