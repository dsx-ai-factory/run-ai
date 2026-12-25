<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <span class="runai-view-only-badge" aid="view-only-section-badge">
    <q-icon :name="VIEW_ICON" class="runai-view-only-badge__icon" aria-hidden="true" />
    <span class="runai-view-only-badge__text text-b-body1">View only</span>
    <span class="runai-view-only-badge__sr-only">{{ VIEW_ONLY_TOOLTIP }}</span>
    <q-tooltip>{{ VIEW_ONLY_TOOLTIP }}</q-tooltip>
  </span>
</template>

<script setup lang="ts">
import { runaiIcons, toQuasarIconName } from "@/plugins/runai-icons.catalog";

const VIEW_ICON = toQuasarIconName({ ...runaiIcons.action.show, weight: "regular" });
const VIEW_ONLY_TOOLTIP = "You can only view this page";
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

// The tooltip only opens on hover, so screen readers get its text here.
.runai-view-only-badge__sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

.runai-view-only-badge__icon {
  color: var(--icon-default);
  font-size: var(--icon-size-small);
}
</style>
