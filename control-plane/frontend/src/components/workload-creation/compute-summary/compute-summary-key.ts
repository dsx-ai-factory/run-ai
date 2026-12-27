/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { inject, type ComputedRef, type InjectionKey } from "vue";

export const computeSummaryKey: InjectionKey<ComputedRef<boolean>> = Symbol("compute-summary");

// Templates and standalone resource editors still need the original inline totals and warnings.
export function useComputeSummary() {
  return inject(computeSummaryKey, null);
}
