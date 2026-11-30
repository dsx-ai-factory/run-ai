<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <span class="runai-view-only-badge" aid="view-only-section-badge">
    <q-icon :name="VIEW_ICON" class="runai-view-only-badge__icon" aria-hidden="true" />
    <span class="runai-view-only-badge__text text-b-body1">View only</span>
    <q-tooltip>You can only view this page</q-tooltip>
  </span>
</template>

<script setup lang="ts">
import { runaiIcons, toQuasarIconName } from "@/plugins/runai-icons.catalog";

const VIEW_ICON = toQuasarIconName({ ...runaiIcons.action.show, weight: "regular" });
</script>

<style scoped lang="scss">
.runai-view-only-badge {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2xs);
  padding: var(--space-3xs) var(--space-s);
  border: 1px solid var(--border-strong);
  border-radius: var(--b-border-radius-radius-xs);
  white-space: nowrap;
}

// Other components re-declare .text-b-body1 in scoped styles, so the sub color needs the parent's weight to win.
.runai-view-only-badge .runai-view-only-badge__text {
  color: var(--b-text-sub);
}

.runai-view-only-badge__icon {
  color: var(--icon-default);
  font-size: var(--icon-size-small);
}
</style>
