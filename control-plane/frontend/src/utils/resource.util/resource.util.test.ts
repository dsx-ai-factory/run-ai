/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, expect, it } from "vitest";
import { EResourceType } from "@/models/resource.model";
import { resourceUtil } from "@/utils/resource.util";

describe("resource.util", () => {
  describe("getResourceDisplayValue", () => {
    it("should return 'Unlimited' if value is null and the resource is CPU", () => {
      expect(resourceUtil.getResourceDisplayValue(null, EResourceType.CPU)).toEqual("Unlimited");
    });

    it("should return 'Unlimited' if value is null and the resource is MEMORY", () => {
      expect(resourceUtil.getResourceDisplayValue(null, EResourceType.MEMORY)).toEqual("Unlimited");
    });

    it("should not return 'Unlimited' if the resource is GPU", () => {
      expect(resourceUtil.getResourceDisplayValue(null, EResourceType.GPU)).not.toEqual("Unlimited");
    });

    it("should return '0.00' if value is null and the resource is GPU", () => {
      expect(resourceUtil.getResourceDisplayValue(null, EResourceType.GPU)).toEqual("0.00");
    });

    it("should return 'Unlimited' if value is -1 and the resource is GPU", () => {
      expect(resourceUtil.getResourceDisplayValue(-1, EResourceType.GPU)).toEqual("Unlimited");
    });

    it("should return 'Unlimited' if value is -1 and the resource is GPU_LIMIT", () => {
      expect(resourceUtil.getResourceDisplayValue(-1, EResourceType.GPU_LIMIT)).toEqual("Unlimited");
    });

    it("should return the value.toFixed(2)", () => {
      expect(resourceUtil.getResourceDisplayValue(5.5555555, EResourceType.GPU)).toEqual("5.56");
    });
  });
});
