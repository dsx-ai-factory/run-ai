/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { InjectionKey, Ref } from "vue";
import RunaiViewOnlyBadge from "./runai-view-only-badge.vue";

// RunaiExpansionItem reads it to show the badge in its header.
export const VIEW_ONLY_SECTIONS_KEY: InjectionKey<Ref<boolean>> = Symbol("view-only-sections");

export { RunaiViewOnlyBadge };
