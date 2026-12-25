<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <q-list
    :class="{
      'runai-expansion-wrapper--no-first-top-padding': noFirstTopPadding,
      'runai-expansion-wrapper--no-last-bottom-padding': noLastBottomPadding,
    }"
    ><slot
  /></q-list>
</template>

<script setup lang="ts">
withDefaults(
  defineProps<{
    noFirstTopPadding?: boolean;
    noLastBottomPadding?: boolean;
  }>(),
  {
    noFirstTopPadding: false,
    noLastBottomPadding: false,
  },
);
</script>

<style scoped lang="scss">
.runai-expansion-wrapper--no-first-top-padding {
  :deep(> .q-expansion-item:first-child) {
    padding-top: 0 !important;
  }
}
.runai-expansion-wrapper--no-last-bottom-padding {
  :deep(> .q-expansion-item:last-child) {
    padding-bottom: 0 !important;
  }
}
</style>
