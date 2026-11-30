/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import { Quasar } from "quasar";
import OrgUnitFormFooter, { type Props } from "./org-unit-form-footer.vue";

const labels = (props: Partial<Props>) =>
  mount(OrgUnitFormFooter, {
    props: { entityType: "Department", isNewEntity: false, isFirstStep: true, isLastStep: false, ...props },
    global: { plugins: [Quasar] },
  })
    .findAll(".q-btn")
    .map((button) => button.text());

describe("OrgUnitFormFooter", () => {
  it.each([
    {
      name: "names the entity when creating",
      props: { isNewEntity: true },
      want: ["Create Department & Close", "Create Department & Continue"],
    },
    { name: "names the entity when saving", props: {}, want: ["Save Department & Close", "Save Department & Continue"] },
    {
      name: "can leave the entity out when saving",
      props: { omitEntityWhenSaving: true },
      want: ["Save & Close", "Save & Continue"],
    },
    {
      name: "keeps the entity when creating even if asked to leave it out when saving",
      props: { isNewEntity: true, omitEntityWhenSaving: true },
      want: ["Create Department & Close", "Create Department & Continue"],
    },
  ])("$name", ({ props, want }) => {
    expect(labels(props)).toEqual(want);
  });
});
