/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

// Submission inherits worker pools for an omitted master selection. Without worker pools both roles use project defaults.
export function masterPoolNames(workerPools?: string[] | null, masterPools?: string[] | null) {
  return workerPools?.length && masterPools?.length ? masterPools : (workerPools ?? []);
}
