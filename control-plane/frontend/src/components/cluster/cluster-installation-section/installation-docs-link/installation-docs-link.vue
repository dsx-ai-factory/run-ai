<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <a v-if="href" :href="href" target="_blank">{{ label }}</a>
  <span v-else>{{ label }}</span>
</template>
<script setup lang="ts">
export interface Props {
  href?: string | null;
  label: string;
}

defineProps<Props>();
</script>
