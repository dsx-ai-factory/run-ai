<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <runai-tooltip
    aid="gpu-recommendation-help"
    class="runai-icon-btn--xsmall q-ml-xs"
    interactive
    tooltip-position="left"
    :tooltip-text="title"
    :aria-label="title"
    @click.stop
  >
    <template #content>
      <strong>{{ title }}</strong>
      <div>The least GPU resources needed for the selected model to start.</div>
      <div v-if="estimated">The amount of GPU memory shown is an estimate.</div>
    </template>
  </runai-tooltip>
</template>

<script setup lang="ts">
import { RunaiTooltip } from "@/components/common/runai-tooltip";

defineProps<{ estimated: boolean }>();
const title = "Minimum recommended GPU resources";
</script>
