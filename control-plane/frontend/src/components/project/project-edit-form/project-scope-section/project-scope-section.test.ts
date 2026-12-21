// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

import { describe, it, expect, beforeEach } from "vitest";
import { mount, type VueWrapper } from "@vue/test-utils";
import { createTestingPinia } from "@pinia/testing";
import ProjectScopeSection from "./project-scope-section.vue";
import { ScopeInput } from "@/components/rbac/common/scope-input";
import { useAuthStore } from "@/stores/auth.store";
import { ScopeType } from "@/swagger-models/authorization-client";
import type { OrgUnit } from "@/swagger-models/org-unit-service-client";

const CLUSTER_ID = "cluster-1";
const orgUnits = [
  { id: "tenant-1", type: ScopeType.Tenant, name: "tenant" },
  { id: CLUSTER_ID, type: ScopeType.Cluster, name: "cluster", parentId: "tenant-1", parentType: ScopeType.Tenant },
  { id: "dept-a", type: ScopeType.Department, name: "dept-a", parentId: CLUSTER_ID, parentType: ScopeType.Cluster },
  { id: "dept-b", type: ScopeType.Department, name: "dept-b", parentId: CLUSTER_ID, parentType: ScopeType.Cluster },
] as unknown as OrgUnit[];

const slotStub = { template: "<div><slot /></div>" };

describe("ProjectScopeSection", () => {
  let wrapper: VueWrapper;
  const scopeInput = () => wrapper.findComponent(ScopeInput);
  const selectedId = () => scopeInput().props("selectedScope")?.id;
  const select = async (id: string) => {
    scopeInput().vm.$emit("update-selected", { id, type: ScopeType.Department, path: id });
    await wrapper.vm.$nextTick();
  };
  const loadScope = async () => {
    await wrapper.setProps({ isLoading: true });
    await wrapper.setProps({ isLoading: false });
  };

  beforeEach(() => {
    const pinia = createTestingPinia({ stubActions: false });
    useAuthStore(pinia).orgUnits = orgUnits;
    wrapper = mount(ProjectScopeSection, {
      props: { departmentId: "dept-a", clusterId: CLUSTER_ID, isNewProject: true },
      global: { plugins: [pinia], stubs: { ScopeInput: true, RunaiExpansionItem: slotStub, RunaiSection: slotStub } },
    });
  });

  it("goes back to the project's department when the chosen one didn't load", async () => {
    await select("dept-b");
    const emitted = wrapper.emitted("update-scope")?.length;

    await loadScope();

    expect(selectedId()).toBe("dept-a");
    expect(wrapper.emitted("update-scope")).toHaveLength(emitted ?? 0);
  });

  it("keeps the chosen department once the project moved under it", async () => {
    await select("dept-b");
    await wrapper.setProps({ isLoading: true });
    await wrapper.setProps({ departmentId: "dept-b", isLoading: false });

    expect(selectedId()).toBe("dept-b");
  });

  it("asks for the scope again after going back", async () => {
    await select("dept-b");
    await loadScope();
    const emitted = wrapper.emitted("update-scope")?.length ?? 0;

    await select("dept-b");

    expect(wrapper.emitted("update-scope")).toHaveLength(emitted + 1);
  });
});
