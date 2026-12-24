/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { describe, expect, it } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { Quasar } from "quasar";
import { ProjectNamespaceSection, ENamespaceCreationMethod } from "./index";

const render = async (props: Record<string, unknown> = {}) => {
  const wrapper = mount(ProjectNamespaceSection, {
    props: { projectName: "", ...props },
    global: { plugins: [Quasar] },
  });
  await wrapper.get('[aid="namespace-section-toggle"]').trigger("click");
  await flushPromises();
  return wrapper;
};

describe("ProjectNamespaceSection", () => {
  it("derives the namespace from a valid project name, leaving it to the server", async () => {
    const wrapper = await render();
    await wrapper.setProps({ projectName: "team-a" });

    expect(wrapper.emitted("update:namespace")?.at(-1)).toEqual([undefined]);
    expect((wrapper.get('input[aid="existing-namespace-input"]').element as HTMLInputElement).value).toBe(
      "runai-team-a",
    );
    expect(wrapper.emitted("is-invalid")?.at(-1)).toEqual([false]);
  });

  it("asks for an existing namespace once chosen, and sends what is typed", async () => {
    const wrapper = await render({ projectName: "team-a" });
    wrapper
      .findAllComponents({ name: "QRadio" })[1]
      .vm.$emit("update:modelValue", ENamespaceCreationMethod.EXISTING_NAMESPACE);
    await flushPromises();
    expect(wrapper.emitted("update:namespace")?.at(-1)).toEqual([""]);

    await wrapper.get('input[aid="existing-namespace-input"]').setValue("team-ns");
    expect(wrapper.emitted("update:namespace")?.at(-1)).toEqual(["team-ns"]);
    await wrapper.setProps({ namespace: "team-ns" });
    expect(wrapper.emitted("is-invalid")?.at(-1)).toEqual([false]);
    expect(wrapper.text()).toContain("kubectl label ns team-ns runai/queue=team-a");
  });

  it("opens an existing project on its saved namespace, which can't change", async () => {
    const wrapper = await render({ projectName: "team-a", namespace: "team-ns", isNewProject: false });

    expect((wrapper.get('input[aid="existing-namespace-input"]').element as HTMLInputElement).value).toBe("team-ns");
    expect(wrapper.get('input[aid="existing-namespace-input"]').attributes("disabled")).toBeDefined();
  });
});
