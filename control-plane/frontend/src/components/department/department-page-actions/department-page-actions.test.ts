/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, it, expect, vi } from "vitest";
import { mount } from "@vue/test-utils";
import { Quasar } from "quasar";
import { createTestingPinia } from "@pinia/testing";
import DepartmentPageActions from "./department-page-actions.vue";
import { RunaiActionButton } from "@/components/common/runai-page-actions/runai-action-button";
import type { IDepartmentTable } from "@/models/department.model";

vi.mock("@/services/control-plane/policy.service/policy.service", () => ({
  policyService: { loadPolicyByMetaAndType: vi.fn().mockResolvedValue(null) },
}));

const mountActions = (canEdit: boolean) =>
  mount(DepartmentPageActions, {
    props: {
      selectedDepartment: { id: "4", name: "research", clusterId: "cluster-a" } as IDepartmentTable,
      clusterId: "cluster-a",
      canEdit,
    },
    global: {
      plugins: [Quasar, createTestingPinia({ createSpy: vi.fn })],
      directives: { permission: {} },
      stubs: { RunaiActionButton: true, RunaiSelectMenu: true, PolicyDropdown: true },
    },
  });

const actions = (wrapper: ReturnType<typeof mountActions>) =>
  wrapper.findAllComponents(RunaiActionButton).map((button) => button.props("btnAction"));

describe("DepartmentPageActions", () => {
  it("offers Edit for a department the user can edit", () => {
    const wrapper = mountActions(true);

    expect(actions(wrapper)).toContain("edit");
    expect(actions(wrapper)).not.toContain("review");
  });

  it("offers Review instead of Edit for a department the user can't edit", () => {
    const wrapper = mountActions(false);

    expect(actions(wrapper)).toContain("review");
    expect(actions(wrapper)).not.toContain("edit");
  });
});
