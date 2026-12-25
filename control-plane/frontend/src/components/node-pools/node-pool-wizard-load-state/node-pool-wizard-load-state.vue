<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->
<template>
  <runai-form-wrapper :form-state="{}" full-width>
    <runai-default-loader v-if="loading" />
  </runai-form-wrapper>
</template>
<script setup lang="ts">
import { RunaiDefaultLoader } from "@/components/common/runai-default-loader";
import RunaiFormWrapper from "@/components/common/runai-form-wrapper/runai-form-wrapper.vue";
import { useNodePoolErrorNotification } from "@/composables/node-pool/use-node-pool-error-notification.composable";
import { ErrorAlert } from "@/utils/error-alert.util";

const props = defineProps<{ loading: boolean; error: string }>();

useNodePoolErrorNotification(() =>
  !props.loading && props.error ? ErrorAlert.failedLoadingMessage("node pool") : undefined,
);
</script>
