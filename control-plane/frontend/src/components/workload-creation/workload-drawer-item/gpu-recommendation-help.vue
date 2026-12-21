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
    width="300px"
    popup-class="gpu-recommendation-tooltip"
    :tooltip-text="title"
    :aria-label="title"
    @click.stop
  >
    <template #content>
      <strong>{{ title }}</strong>
      <div>Estimated based on model size, KV cache, and overhead</div>
    </template>
  </runai-tooltip>
</template>

<script setup lang="ts">
import { RunaiTooltip } from "@/components/common/runai-tooltip";

const title = "Minimum recommended GPU resources for the selected model";
</script>

<style>
.q-tooltip.gpu-recommendation-tooltip {
  padding: var(--space-s);
  border-radius: var(--b-border-radius-radius-xs);
  box-shadow: -1px 0 7px rgb(0 0 0 / 15%);
}

.gpu-recommendation-tooltip strong {
  display: block;
  line-height: 1.4;
}
</style>
