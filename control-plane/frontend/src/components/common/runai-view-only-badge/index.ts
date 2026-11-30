/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { InjectionKey, Ref } from "vue";
import RunaiViewOnlyBadge from "./runai-view-only-badge.vue";

// Provided by a form to mark every section header inside it as view-only.
export const VIEW_ONLY_SECTIONS_KEY: InjectionKey<Ref<boolean>> = Symbol("view-only-sections");

export { RunaiViewOnlyBadge };
