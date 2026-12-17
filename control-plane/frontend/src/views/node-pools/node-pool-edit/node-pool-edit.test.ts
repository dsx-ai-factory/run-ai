/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { mount, flushPromises } from "@vue/test-utils";
import { createTestingPinia } from "@pinia/testing";
import { createRouter, createMemoryHistory } from "vue-router";
import { Notify, Quasar } from "quasar";
import { ForbiddenError } from "@/models/http-response.model";
import { usePermissionStore } from "@/stores/permissions.store";
import { useAppStore } from "@/stores/app.store";
import { requestToLeave } from "@/services/infra/router.service/router.service";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useGuidedTourStore } from "@/stores/guided-tour.store";
import { STORAGE_KEYS } from "@/models/storage.model";
import { storageUtil } from "@/utils/storage.util";
import { Action, ResourceType } from "@/swagger-models/authorization-client";
import NodePoolApp from "../node-pool-app.vue";
import NodePoolEdit from "./node-pool-edit.vue";
import { NODE_POOL_ROUTE_NAMES } from "@/router/node-pool.routes/node-pool.routes.names";
import type { Nodepool } from "@/swagger-models/cluster-service-client";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
vi.mock("@/services/control-plane/org-unit-settings.service/org-unit-settings.service", () => ({
  orgUnitSettingsService: { getLimitQuotaOverSubscription: vi.fn().mockResolvedValue({ value: false }) },
}));
vi.mock("@/services/control-plane/cluster.service/cluster.service", () => ({
  clusterService: {
    getNodepool: vi.fn().mockResolvedValue({ id: "saved", name: "saved-pool", clusterId: "cluster" }),
    patchNodepool: vi.fn(),
    getNodepools: vi.fn().mockResolvedValue([]),
  },
}));

describe("shared node pool new/edit entry", () => {
  it.each(["identity", "scheduling", "topology"])(
    "shows a dismissible notification at the direct %s URL for an inaccessible pool",
    async (step) => {
      const poolId = "deleted-pool";
      const forbidden = new ForbiddenError();
      vi.mocked(clusterService.getNodepool).mockClear().mockRejectedValueOnce(forbidden);
      const router = createRouter({
        history: createMemoryHistory(),
        routes: [{ path: "/node-pools/edit/:id", name: NODE_POOL_ROUTE_NAMES.NODE_POOL_EDIT, component: NodePoolEdit }],
      });
      await router.push({
        name: NODE_POOL_ROUTE_NAMES.NODE_POOL_EDIT,
        params: { id: poolId },
        query: { stepName: step },
      });
      await router.isReady();
      const wrapper = mount(NodePoolApp, {
        global: { plugins: [[Quasar, { plugins: { Notify } }], createTestingPinia({ createSpy: vi.fn }), router] },
      });
      try {
        const getNotification = () => document.querySelector(".q-notification");
        const save = `[aid="${step}-save-close"]`;
        await vi.waitFor(
          () =>
            expect(getNotification()?.querySelector(".q-notification__message")?.textContent).toBe(
              "Node pool couldn't be loaded",
            ),
          { timeout: 5000 },
        );
        const notification = getNotification();
        expect(notification?.textContent).not.toContain(forbidden.message);
        expect(wrapper.find('[role="alert"]').exists()).toBe(false);
        expect(wrapper.find(save).exists()).toBe(false);
        expect(useAppStore().setPageTitleOverride).toHaveBeenLastCalledWith(null);
        expect(await requestToLeave()).toBe(true);

        const actions = notification?.querySelectorAll("button");
        expect(actions).toHaveLength(1);
        const dismiss = actions?.item(0);
        expect(dismiss?.querySelector(".ph-x")).toBeTruthy();
        dismiss?.click();
        await vi.waitFor(() => expect(getNotification()).toBeNull());
        expect(wrapper.find(save).exists()).toBe(false);
        expect(vi.mocked(clusterService.getNodepool).mock.calls).toEqual([[poolId]]);
        expect(router.currentRoute.value.query.stepName).toBe(step);
      } finally {
        wrapper.unmount();
      }
    },
  );

  it("opens saved identity, locks its four fixed fields, and saves only the description before continuing", async () => {
    const snapshot = {
      id: "saved",
      clusterId: "cluster",
      clusterName: "Cluster A",
      name: "my-pool",
      labelKey: "rack",
      labelValue: "west",
      description: "original",
    };
    vi.mocked(clusterService.getNodepool).mockResolvedValueOnce(
      snapshot as Awaited<ReturnType<typeof clusterService.getNodepool>>,
    );
    vi.mocked(clusterService.patchNodepool).mockResolvedValueOnce({ ...snapshot, description: "edited" } as Awaited<
      ReturnType<typeof clusterService.patchNodepool>
    >);
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: "/node-pools/edit/:id", name: NODE_POOL_ROUTE_NAMES.NODE_POOL_EDIT, component: NodePoolEdit }],
    });
    await router.push("/node-pools/edit/saved");
    const pinia = createTestingPinia({ createSpy: vi.fn });
    vi.mocked(usePermissionStore(pinia).hasPermission).mockReturnValue(true);
    const wrapper = mount(NodePoolApp, {
      global: { plugins: [[Quasar, { plugins: { Notify } }], pinia, router], stubs: { NodePoolScheduling: true } },
    });
    try {
      await vi.waitFor(() => expect(wrapper.find('[aid="identity-save-continue"]').exists()).toBe(true), {
        timeout: 5000,
      });
      const locked = wrapper.findAll(".locked-field input");
      expect(locked.map((field) => (field.element as HTMLInputElement).value)).toEqual([
        "Cluster A",
        "my-pool",
        "rack",
        "west",
      ]);
      expect(locked.every((field) => field.attributes("disabled") !== undefined)).toBe(true);
      const description = wrapper.get("textarea");
      expect((description.element as HTMLTextAreaElement).value).toBe("original");
      await description.setValue("edited");
      await wrapper.get('[aid="identity-save-continue"]').trigger("click");
      await vi.waitFor(() => expect(router.currentRoute.value.query.stepName).toBe("scheduling"));
      expect(vi.mocked(clusterService.patchNodepool).mock.calls).toEqual([["saved", { description: "edited" }]]);
    } finally {
      wrapper.unmount();
    }
  });

  it.each(["identity", "creation"])(
    "keeps the loaded pool visible when entering Scheduling from %s while the next read is pending",
    async (from) => {
      const pool = {
        id: "training",
        name: "training",
        clusterId: "cluster",
        clusterName: "Cluster A",
        description: "confirmed description",
        phase: "Ready",
        status: { nodes: ["worker"] },
        gpuTypes: [{ type: "H100", totalDevices: 8 }],
      } as Nodepool;
      const router = createRouter({
        history: createMemoryHistory(),
        routes: [
          { path: "/node-pools/new", name: NODE_POOL_ROUTE_NAMES.NODE_POOL_NEW, component: NodePoolEdit },
          { path: "/node-pools/edit/:id", name: NODE_POOL_ROUTE_NAMES.NODE_POOL_EDIT, component: NodePoolEdit },
        ],
      });
      await router.push(from === "identity" ? "/node-pools/edit/training" : "/node-pools/new");
      const read = vi.mocked(clusterService.getNodepool);
      if (from === "identity") {
        read.mockResolvedValueOnce({ ...pool, description: "original" });
        vi.mocked(clusterService.patchNodepool).mockResolvedValueOnce(pool);
      }
      // Any further pool read stays pending so a full-page loading flash cannot be missed.
      read.mockImplementation(() => new Promise(() => {}));
      const pinia = createTestingPinia({ createSpy: vi.fn });
      vi.mocked(usePermissionStore(pinia).hasPermission).mockImplementation(
        (resource) => resource === ResourceType.Nodepools,
      );
      const wrapper = mount(NodePoolApp, {
        global: {
          plugins: [[Quasar, { plugins: { Notify } }], pinia, router],
          stubs: {
            NodePoolEditFormV2: {
              name: "NodePoolEditFormV2",
              emits: ["created", "leave-approved"],
              template: "<div />",
            },
            ExploreNewExperienceDialog: true,
            NodePoolDepartmentTable: true,
            NetworkTopologySelection: true,
          },
        },
      });
      try {
        if (from === "identity") {
          await vi.waitFor(() => expect(wrapper.find('[aid="identity-save-continue"]').exists()).toBe(true));
          await wrapper.get("textarea").setValue(pool.description);
          await wrapper.get('[aid="identity-save-continue"]').trigger("click");
        } else {
          const form = wrapper.getComponent({ name: "NodePoolEditFormV2" });
          form.vm.$emit("leave-approved");
          form.vm.$emit("created", pool, {}, "continue");
        }
        await vi.waitFor(() => expect(router.currentRoute.value.query.stepName).toBe("scheduling"));
        await flushPromises();
        expect(wrapper.find(".runai-default-loader").exists()).toBe(false);
        expect(wrapper.get('[aria-current="step"]').attributes("aria-label")).toBe("Scheduling mode");
        expect(wrapper.get('[aid="pool-gpu-capacity"]').text()).toContain("8 GPUs");
        expect(wrapper.get(".resource-rows").text()).toContain("H100");
        await router.push("/node-pools/edit/training?stepName=topology");
        await flushPromises();
        expect(wrapper.get('[aria-current="step"]').attributes("aria-label")).toBe("Topology & placement");
        expect(wrapper.get(".resource-rows").text()).toContain("H100");
        await router.push("/node-pools/edit/training?stepName=identity");
        await flushPromises();
        expect(wrapper.get('[aria-current="step"]').attributes("aria-label")).toBe("Cluster & name");
        expect(wrapper.get(".resource-rows").text()).toContain("H100");
        expect(wrapper.get<HTMLTextAreaElement>("textarea").element.value).toBe(pool.description);
        await router.push("/node-pools/edit/another");
        await flushPromises();
        expect(wrapper.find(".runai-default-loader").exists()).toBe(true);
        expect(wrapper.text()).not.toContain("H100");
        expect(wrapper.text()).not.toContain("Cluster A");
        expect(read).toHaveBeenCalledWith("another");
      } finally {
        wrapper.unmount();
        read.mockReset();
      }
    },
  );

  it("loads the saved pool when Create & continue navigates from new to edit", async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        {
          path: "/node-pools",
          component: NodePoolApp,
          children: [
            { path: "new", name: NODE_POOL_ROUTE_NAMES.NODE_POOL_NEW, component: NodePoolEdit },
            { path: "edit/:id", name: NODE_POOL_ROUTE_NAMES.NODE_POOL_EDIT, component: NodePoolEdit },
          ],
        },
      ],
    });
    await router.push("/node-pools/new");
    await router.isReady();
    const wrapper = mount(NodePoolApp, {
      global: {
        plugins: [Quasar, createTestingPinia({ createSpy: vi.fn }), router],
        stubs: {
          NodePoolEditFormV2: {
            name: "NodePoolEditFormV2",
            emits: ["created", "leave-approved"],
            template: "<p>New node pool</p>",
          },
          NodePoolScheduling: { template: "<p>Scheduling saved-pool</p>" },
          NodePoolTopology: { template: "<p>Topology saved-pool</p>" },
          NodePoolIdentity: { template: "<p>Cluster &amp; name</p>" },
        },
      },
    });
    expect(wrapper.text()).toContain("New node pool");
    const form = wrapper.findComponent({ name: "NodePoolEditFormV2" });
    form.vm.$emit("leave-approved");
    form.vm.$emit("created", { id: "saved", name: "saved-pool", clusterId: "cluster" }, {}, "continue");
    await flushPromises();
    expect(router.currentRoute.value.query.stepName).toBe("scheduling");
    expect(wrapper.text()).toContain("Scheduling saved-pool");
    vi.mocked(clusterService.getNodepool).mockClear();
    await router.push("/node-pools/edit/saved?stepName=topology");
    await flushPromises();
    expect(wrapper.text()).toContain("Topology saved-pool");
    expect(clusterService.getNodepool).not.toHaveBeenCalled();
    await router.push("/node-pools/edit/saved");
    await flushPromises();
    expect(wrapper.text()).toContain("Cluster & name");
    await router.push("/node-pools/new");
    await flushPromises();
    expect(wrapper.text()).toContain("New node pool");
    wrapper.unmount();
  });
});

describe("node pool guided tour entry", () => {
  beforeEach(() => localStorage.clear());

  async function mountAt(path: string) {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: "/node-pools", name: NODE_POOL_ROUTE_NAMES.NODE_POOL_INDEX, component: { template: "<p>Index</p>" } },
        { path: "/node-pools/new", name: NODE_POOL_ROUTE_NAMES.NODE_POOL_NEW, component: NodePoolEdit },
        { path: "/node-pools/edit/:id", name: NODE_POOL_ROUTE_NAMES.NODE_POOL_EDIT, component: NodePoolEdit },
      ],
    });
    await router.push(path);
    await router.isReady();
    const pinia = createTestingPinia({ createSpy: vi.fn });
    const wrapper = mount(
      // Keyed like node-pool-app, so a route change remounts the view.
      { template: "<router-view :key=\"`${String($route.name)}:${$route.params.id ?? ''}`\" />" },
      {
        global: {
          plugins: [Quasar, pinia, router],
          stubs: {
            NodePoolEditFormV2: {
              name: "NodePoolEditFormV2",
              emits: ["created", "leave-approved"],
              template: "<p>New node pool</p>",
            },
            ExploreNewExperienceDialog: {
              name: "ExploreNewExperienceDialog",
              props: ["modelValue", "entityType"],
              emits: ["skip", "start-tour", "update:model-value"],
              template: "<p v-if='modelValue'>Tour dialog</p>",
            },
            NodePoolScheduling: { template: "<p>Scheduling</p>" },
            NodePoolIdentity: { template: "<p>Identity</p>" },
          },
        },
      },
    );
    await flushPromises();
    return { wrapper, router, tourStore: useGuidedTourStore(pinia), permissionStore: usePermissionStore(pinia) };
  }

  it("offers the tour on the first visit to the creation form", async () => {
    const { wrapper } = await mountAt("/node-pools/new");

    expect(wrapper.text()).toContain("Tour dialog");
    expect(wrapper.findComponent({ name: "ExploreNewExperienceDialog" }).props("entityType")).toBe("node-pool");
    wrapper.unmount();
  });

  it("doesn't offer it again once seen, unless opened from Help > Guided steps", async () => {
    storageUtil.save(STORAGE_KEYS.NODE_POOL_TOUR_SEEN, true);

    const seen = await mountAt("/node-pools/new");
    expect(seen.wrapper.text()).not.toContain("Tour dialog");
    seen.wrapper.unmount();

    const fromHelp = await mountAt("/node-pools/new?startTour=true");
    expect(fromHelp.wrapper.text()).toContain("Tour dialog");
    fromHelp.wrapper.unmount();
  });

  it("doesn't offer it when editing an existing node pool", async () => {
    const { wrapper } = await mountAt("/node-pools/edit/saved?startTour=true");

    expect(wrapper.findComponent({ name: "ExploreNewExperienceDialog" }).exists()).toBe(false);
    wrapper.unmount();
  });

  it("marks the tour as seen when it is skipped", async () => {
    const { wrapper, tourStore } = await mountAt("/node-pools/new");

    wrapper.findComponent({ name: "ExploreNewExperienceDialog" }).vm.$emit("skip");

    expect(storageUtil.get(STORAGE_KEYS.NODE_POOL_TOUR_SEEN)).toBe(true);
    expect(tourStore.openNodePoolGuidedTour).not.toHaveBeenCalled();
    wrapper.unmount();
  });

  it.each([true, false])("starts the tour with canViewDepartments=%s from the user's permissions", async (canView) => {
    const { wrapper, tourStore, permissionStore } = await mountAt("/node-pools/new");
    vi.mocked(permissionStore.hasPermission).mockImplementation(
      (resource, action) => resource === ResourceType.Department && action === Action.Read && canView,
    );

    wrapper.findComponent({ name: "ExploreNewExperienceDialog" }).vm.$emit("start-tour");

    expect(tourStore.openNodePoolGuidedTour).toHaveBeenCalledWith({ canViewDepartments: canView });
    expect(storageUtil.get(STORAGE_KEYS.NODE_POOL_TOUR_SEEN)).toBe(true);
    wrapper.unmount();
  });

  it("advances the tour on Create & continue and ends it on Create & close", async () => {
    const pool = { id: "saved", name: "saved-pool", clusterId: "cluster" };
    const continued = await mountAt("/node-pools/new");
    continued.tourStore.isNodePoolTourActive = true;
    continued.tourStore.nodePoolTourPoolId = pool.id;
    const form = continued.wrapper.findComponent({ name: "NodePoolEditFormV2" });
    form.vm.$emit("leave-approved");
    form.vm.$emit("created", pool, {}, "continue");
    await flushPromises();
    expect(continued.tourStore.continueNodePoolTourAfterCreate).toHaveBeenCalledWith(pool.id);
    expect(continued.tourStore.destroy).not.toHaveBeenCalled();
    expect(continued.router.currentRoute.value.name).toBe(NODE_POOL_ROUTE_NAMES.NODE_POOL_EDIT);
    continued.wrapper.unmount();

    const closed = await mountAt("/node-pools/new");
    closed.tourStore.isNodePoolTourActive = true;
    const closedForm = closed.wrapper.findComponent({ name: "NodePoolEditFormV2" });
    closedForm.vm.$emit("leave-approved");
    closedForm.vm.$emit("created", pool, {}, "close");
    await flushPromises();
    expect(closed.tourStore.destroy).toHaveBeenCalled();
    expect(closed.tourStore.continueNodePoolTourAfterCreate).not.toHaveBeenCalled();
    closed.wrapper.unmount();
  });

  it("ends the tour when Back returns from the created pool to the creation form", async () => {
    storageUtil.save(STORAGE_KEYS.NODE_POOL_TOUR_SEEN, true);
    const { wrapper, router, tourStore } = await mountAt("/node-pools/edit/saved?stepName=scheduling");
    tourStore.isNodePoolTourActive = true;
    tourStore.nodePoolTourPoolId = "saved";

    await router.push("/node-pools/new");
    await flushPromises();

    expect(tourStore.destroy).toHaveBeenCalled();
    wrapper.unmount();
  });

  it("ends the tour when the wizard is left", async () => {
    storageUtil.save(STORAGE_KEYS.NODE_POOL_TOUR_SEEN, true);
    const { wrapper, router, tourStore } = await mountAt("/node-pools/edit/saved?stepName=scheduling");
    tourStore.isNodePoolTourActive = true;

    await router.push("/node-pools");
    await flushPromises();

    expect(tourStore.destroy).toHaveBeenCalled();
    wrapper.unmount();
  });
});
