/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, expect, it } from "vitest";
import { OVERVIEW_GUIDED_TOUR_STEPS } from "./guided-tours";

describe("overview guided tour", () => {
  it("centers the opening hint next to the node pool filter", () => {
    expect(OVERVIEW_GUIDED_TOUR_STEPS[0]).toMatchObject({
      element: ".runai-page-filter",
      popover: { side: "right", align: "center" },
    });
  });

  it("targets the workload drilldown labels in step 3", () => {
    const drilldownStep = OVERVIEW_GUIDED_TOUR_STEPS[2];

    expect(drilldownStep.element).toBe('[aid="workload-by-type-drilldown-label"]');
    expect(drilldownStep.beforeShowStep?.waitForElement).toBe('[aid="workload-by-type-drilldown-label"]');
  });
});
