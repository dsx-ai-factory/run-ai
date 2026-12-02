/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { describe, expect, it } from "vitest";
import { schedulerWeight } from "./scheduler-weight.util";

describe("schedulerWeight", () => {
  it.each([
    { name: "adjustable weight as stored", gpu: { overQuotaWeight: 3, deserved: 0 }, adjustable: true, want: 3 },
    { name: "adjustable explicit zero", gpu: { overQuotaWeight: 0 }, adjustable: true, want: 0 },
    { name: "adjustable missing weight", gpu: { overQuotaWeight: null }, adjustable: true, want: 1 },
    { name: "adjustable negative weight", gpu: { overQuotaWeight: -1 }, adjustable: true, want: 0 },
    { name: "quota weight", gpu: { deserved: 4, overQuotaWeight: 9 }, adjustable: false, want: 4 },
    { name: "zero quota", gpu: { deserved: 0 }, adjustable: false, want: 0.01 },
    { name: "unlimited quota", gpu: { deserved: -1 }, adjustable: false, want: 0 },
    { name: "negative quota", gpu: { deserved: -5 }, adjustable: false, want: 0 },
    { name: "quota not set", gpu: { deserved: null }, adjustable: false, want: 1 },
  ])("$name", ({ gpu, adjustable, want }) => {
    expect(schedulerWeight(gpu, adjustable)).toBe(want);
  });
});
