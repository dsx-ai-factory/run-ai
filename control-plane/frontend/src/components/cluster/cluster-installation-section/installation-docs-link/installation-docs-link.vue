<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <a v-if="href" :href="href" target="_blank">{{ label }}</a>
  <span v-else>{{ label }}</span>
</template>
<script lang="ts">
import { defineComponent, type PropType } from "vue";

export default defineComponent({
  name: "installation-docs-link",
  props: {
    href: {
      type: [String, null] as PropType<string | null | undefined>,
      required: false,
    },
    label: {
      type: String as PropType<string>,
      required: true,
    },
  },
});
</script>
