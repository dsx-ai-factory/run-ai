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
    { name: "shows only Close in view mode", props: { readOnly: true }, want: ["Close"] },
    {
      name: "lets view mode move to the next step when asked",
      props: { readOnly: true, continueInReadOnly: true },
      want: ["Close", "Continue"],
    },
    {
      name: "shows only Close on the last step in view mode",
      props: { readOnly: true, continueInReadOnly: true, isFirstStep: false, isLastStep: true },
      want: ["Close"],
    },
  ])("$name", ({ props, want }) => {
    expect(labels(props)).toEqual(want);
  });

  it("makes the save buttons unavailable when disabled", async () => {
    const wrapper = mount(OrgUnitFormFooter, {
      props: { entityType: "Project", isNewEntity: true, isFirstStep: true, isLastStep: false, disabled: true },
      global: { plugins: [Quasar] },
    });

    const buttons = wrapper.findAll(".q-btn");
    expect(buttons.map((button) => button.attributes("disabled"))).toEqual(["", ""]);
    await Promise.all(buttons.map((button) => button.trigger("click")));
    expect(wrapper.emitted()).not.toHaveProperty("submit-and-close");
    expect(wrapper.emitted()).not.toHaveProperty("submit-and-continue");
  });

  it("emits next from Continue in view mode", async () => {
    const wrapper = mount(OrgUnitFormFooter, {
      props: {
        entityType: "Department",
        isNewEntity: false,
        isFirstStep: true,
        isLastStep: false,
        readOnly: true,
        continueInReadOnly: true,
      },
      global: { plugins: [Quasar] },
    });
    await wrapper.get('[aid="wizard-primary-btn"]').trigger("click");
    expect(wrapper.emitted("next")).toHaveLength(1);
    expect(wrapper.emitted("submit-and-continue")).toBeUndefined();
  });
});
