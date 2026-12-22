/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { VueWrapper } from "@vue/test-utils";
import { flushPromises, mount } from "@vue/test-utils";
import ClusterNew from "./cluster-new.vue";
import { FAKE_ACCESS_TOKEN_A } from "@/tests/fixtures/auth.fixtures";
import { afterEach, beforeEach, describe, expect, test, vi, type MockedFunction } from "vitest";
import { Quasar } from "quasar";
import { createTestingPinia } from "@pinia/testing";
import { useAuthStore } from "@/stores/auth.store";
import { useClusterStore } from "@/stores/cluster.store";
import { EClusterDistIds, EClusterLocations } from "@/models/cluster.model";
import { ClusterInstallationTypeEnum } from "@/swagger-models/cluster-service-client";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { CLUSTER_ROUTE_NAMES } from "@/router/cluster.routes/cluster.routes.names";
import { ClusterState, type DisplayedCluster } from "@/swagger-models/cluster-service-client";
import { useAppStore } from "@/stores/app.store";
import { getSavedInstallationType, saveInstallationType } from "@/utils/cluster-install.util";

vi.mock("@/services/control-plane/cluster.service/cluster.service");
vi.mock("@/services/cluster/cluster-api.service/cluster-api.service");

const accessToken = FAKE_ACCESS_TOKEN_A;

const pinia = createTestingPinia({ createSpy: vi.fn });
const authStore = useAuthStore(pinia);
const clusterStore = useClusterStore(pinia);
const appStore = useAppStore(pinia);

const clusters: DisplayedCluster[] = [
  {
    createdAt: "2023-06-14T11:19:48.755Z",
    domain: "https://test.example.com",
    name: "some-test",
    tenantId: 1,
    uuid: "35458207-de64-49f0-8f9b-79adf7ca2072",
    version: "2.11.0",
    status: {
      state: ClusterState.Connected,
    },
    updatedAt: "2023-06-14T11:19:48.755Z",
    lastLiveness: "2023-06-14T11:19:48.755Z",
  },
];

describe("cluster-new.vue", () => {
  let clusterNewCmp: VueWrapper<InstanceType<typeof ClusterNew>>;

  function mockWindowObject(): void {
    global.window = Object.create(window);
    global.window.location = {
      // @ts-expect-error
      ancestorOrigins: [""],
      hash: "",
      host: "dummy.com",
      port: "80",
      protocol: "http:",
      hostname: "dummy.com",
      href: "http://dummy.com?page=1&name=testing",
      origin: "http://dummy.com",
      pathname: "",
    };
  }

  function mountComponent(query = {}, params = {}, versionsMap: Record<string, string> = operatorVersionsMap) {
    mockOperatorVersions(versionsMap);
    clusterNewCmp = mount(ClusterNew, {
      global: {
        plugins: [Quasar, pinia],
        mocks: {
          $router: [],
          $route: {
            query: query,
            params: params,
          },
        },
      },
    });
    clusterNewCmp.vm.$q.notify = vi.fn(); // disabling notify to prevent it from failing tests
  }

  const operatorVersionsMap = {
    "2.16": "2.16.79",
    "2.17": "2.17.75",
    "2.18": "2.18.105",
    "2.19": "2.19.138",
    "2.20": "2.20.68",
    "2.21": "2.21.53",
    "2.22": "2.22.64",
    "2.23": "2.23.17",
  } as Record<string, string>;

  function mockOperatorVersions(versionsMap: Record<string, string> = operatorVersionsMap) {
    (clusterService.getOperatorVersions as MockedFunction<typeof clusterService.getOperatorVersions>).mockResolvedValue(
      versionsMap,
    );
  }

  async function setValidFormModel() {
    await clusterNewCmp.setData({
      clusterFormModel: {
        name: "some-name",
        version: "2.23",
        prerequisites: {
          location: EClusterLocations.CONTROL_PLANE,
          clusterUrl: "",
          k8sDistribution: EClusterDistIds.VANILLA,
        },
      },
    });
  }

  async function clickContiuneButton() {
    return clusterNewCmp.find("[aid=continue-btn]").trigger("click");
  }

  beforeEach(() => {
    authStore.$patch({ accessToken: accessToken });
    clusterStore.$patch({ clusters: clusters });
    appStore.$patch({ config: { isMultiTenant: false } });

    mockWindowObject();
  });
  afterEach(() => {
    vi.clearAllMocks();
    vi.resetAllMocks();
    localStorage.clear();
  });

  test("component is loading properly", async () => {
    mountComponent();
    await flushPromises();
    expect(clusterNewCmp.text()).toContain("Run:ai version");
    expect(clusterNewCmp.text()).toContain("Cluster name");
  });

  test("initializes with correct data when there is an id in the $route.params.id", async () => {
    const selectedCluster: DisplayedCluster = clusters[0];

    vi.mocked(clusterStore.getClusterById).mockImplementation(() => {
      return clusters[0];
    });

    mountComponent({}, { id: selectedCluster.uuid });
    await flushPromises();
    expect(clusterNewCmp.vm.clusterFormModel.name).toEqual(selectedCluster.name);
    expect(clusterNewCmp.vm.createdCluster).toEqual(selectedCluster);
    expect(clusterNewCmp.vm.isClusterEditMode).toEqual(true);
  });

  test.each([
    { name: "has no domain yet", domain: "", location: EClusterLocations.CONTROL_PLANE, clusterUrl: "" },
    { name: "has the control plane domain", domain: "dummy.com", location: EClusterLocations.CONTROL_PLANE },
    { name: "has another domain", domain: "remote.example.com", location: EClusterLocations.REMOTE },
  ])("edit mode: cluster that $name opens with location $location", async ({ domain, location, clusterUrl }) => {
    vi.mocked(clusterStore.getClusterById).mockImplementation(() => ({ ...clusters[0], domain }));

    mountComponent({}, { id: clusters[0].uuid });
    await flushPromises();

    expect(clusterNewCmp.vm.clusterFormModel.prerequisites.location).toEqual(location);
    expect(clusterNewCmp.vm.clusterFormModel.prerequisites.clusterUrl).toEqual(clusterUrl ?? domain);
  });

  test.each([
    { name: "the type saved for the cluster", saved: ClusterInstallationTypeEnum.Helm },
    { name: "Guided when nothing was saved", saved: undefined },
  ])("edit mode: preselects $name", async ({ saved }) => {
    if (saved) saveInstallationType(clusters[0].uuid, saved);
    vi.mocked(clusterStore.getClusterById).mockImplementation(() => ({ ...clusters[0], version: "3.0.1" }));

    mountComponent({}, { id: clusters[0].uuid }, { ...operatorVersionsMap, "3.0": "3.0.1" });
    await flushPromises();

    expect(clusterNewCmp.vm.clusterFormModel.version).toBe("3.0");
    expect(clusterNewCmp.vm.clusterFormModel.installationType).toBe(saved ?? ClusterInstallationTypeEnum.Installer);
  });

  test("edit mode: cluster without a domain opens as remote in multi-tenant", async () => {
    appStore.$patch({ config: { isMultiTenant: true } });
    vi.mocked(clusterStore.getClusterById).mockImplementation(() => ({ ...clusters[0], domain: "" }));

    mountComponent({}, { id: clusters[0].uuid });
    await flushPromises();

    expect(clusterNewCmp.vm.clusterFormModel.prerequisites.location).toEqual(EClusterLocations.REMOTE);
  });

  test("createCluster should be called when pressing continue button", async () => {
    mountComponent();
    await clusterNewCmp.vm.$nextTick();

    const spyCreateCluster = vi.spyOn(clusterNewCmp.vm, "createCluster");
    clickContiuneButton();

    expect(spyCreateCluster).toHaveBeenCalledOnce();
    spyCreateCluster.mockRestore();
  });

  test("when installing an existing cluster createCluster method should not run when pressing Continue button", async () => {
    const selectedCluster: DisplayedCluster = clusters[0];
    vi.mocked(clusterStore.getClusterById).mockImplementation(() => {
      return clusters[0];
    });

    mountComponent({}, { id: selectedCluster.uuid });
    await flushPromises();

    const spyCreateCluster = vi.spyOn(clusterNewCmp.vm, "createCluster");
    await clickContiuneButton();

    expect(spyCreateCluster).to.not.toHaveBeenCalled();
    spyCreateCluster.mockRestore();
  });

  test("calls setOperatorVersionMap on created lifecycle", async () => {
    mountComponent();
    await clusterNewCmp.vm.$nextTick();
    expect(clusterService.getOperatorVersions).toHaveBeenCalled();
    await clusterNewCmp.vm.$nextTick();
    expect(clusterNewCmp.vm.operatorVersionsMap).toEqual(operatorVersionsMap);
  });

  test("calls validate method when continue button is pressed and createCluster is running", async () => {
    mountComponent();
    clusterNewCmp.vm.validate = vi.fn(() => Promise.resolve(true));

    await clickContiuneButton();

    expect(clusterNewCmp.vm.validate).toHaveBeenCalled();
  });

  test("calls validate method, shows hint when validateAndNotify fails", async () => {
    mountComponent();
    clusterNewCmp.vm.validate = vi.fn(() => Promise.resolve(false));
    const spyShowHint = vi.spyOn(clusterNewCmp.vm, "showHint");

    await clickContiuneButton();

    expect(clusterNewCmp.vm.displayFormHint).toBe(true);
    expect(clusterNewCmp.vm.validate).toHaveBeenCalled();
    expect(spyShowHint).toHaveBeenCalled();

    spyShowHint.mockClear();
  });

  test("component will render the creation step and hide the installation step on once its loaded", async () => {
    expect(clusterNewCmp.find(".cluster-installation").exists()).toBeFalsy();
    expect(clusterNewCmp.find(".cluster-creation").exists()).toBeTruthy();
  });

  test("component will render the 2nd step after submitted a valid form in the first step", async () => {
    mountComponent();
    expect(clusterNewCmp.find(".cluster-installation").exists()).toBeFalsy();
    await setValidFormModel();

    await clickContiuneButton();
    await flushPromises();
    expect(clusterNewCmp.vm.currentStep).toBe(2);
    expect(clusterNewCmp.find(".cluster-installation").exists()).toBeTruthy();
  });

  test("does not offer a back button on the installation step after creating a cluster", async () => {
    mountComponent();
    await setValidFormModel();
    await clickContiuneButton();
    await flushPromises();

    expect(clusterNewCmp.vm.currentStep).toBe(2);
    expect(clusterNewCmp.find("[aid=back-btn]").exists()).toBe(false);
    expect(clusterNewCmp.find("[aid=leave-btn]").exists()).toBe(true);
  });

  test("does not offer a way back to the initial step once the cluster is created", async () => {
    mountComponent();
    await setValidFormModel();
    await clickContiuneButton();
    await flushPromises();

    expect(clusterNewCmp.find(".cluster-creation").exists()).toBe(false);
    expect(clusterNewCmp.find("[aid=continue-btn]").exists()).toBe(false);
    expect(clusterStore.create).toHaveBeenCalledTimes(1);
  });

  test("offers a back button on the installation step in edit mode and returns to the initial step", async () => {
    mountComponent();
    await clusterNewCmp.setData({ currentStep: 2, isClusterEditMode: true });
    expect(clusterNewCmp.find("[aid=back-btn]").exists()).toBe(true);

    await clusterNewCmp.find("[aid=back-btn]").trigger("click");
    expect(clusterNewCmp.vm.currentStep).toBe(1);
  });

  test("loads the installation command before moving to the installation step", async () => {
    vi.mocked(clusterStore.create).mockResolvedValue({ uuid: "new-id", name: "some-name" } as DisplayedCluster);
    vi.mocked(clusterService.getClusterInstallationInfo).mockResolvedValue({
      data: { installationStr: "preloaded-install-command" },
    } as Awaited<ReturnType<typeof clusterService.getClusterInstallationInfo>>);
    mountComponent();
    await setValidFormModel();

    await clickContiuneButton();
    await flushPromises();

    expect(clusterNewCmp.vm.currentStep).toBe(2);
    expect(clusterNewCmp.vm.installationInfo).toEqual({ installationStr: "preloaded-install-command" });
    expect(clusterNewCmp.text()).toContain("preloaded-install-command");
    expect(clusterService.getClusterInstallationInfo).toHaveBeenCalledTimes(1);
    expect(clusterService.getClusterInstallationInfo).toHaveBeenCalledWith("new-id", "2.23.17", "", undefined);
  });

  async function setGuidedRemoteFormModel() {
    await clusterNewCmp.setData({
      clusterFormModel: {
        name: "some-name",
        version: "3.0",
        installationType: ClusterInstallationTypeEnum.Installer,
        prerequisites: {
          location: EClusterLocations.REMOTE,
          clusterUrl: "remote.example.com",
          k8sDistribution: EClusterDistIds.VANILLA,
        },
      },
    });
  }

  test("guided install of a new cluster does not send the URL typed for Manual Helm", async () => {
    vi.mocked(clusterStore.create).mockResolvedValue({ uuid: "new-id", name: "some-name" } as DisplayedCluster);
    vi.mocked(clusterService.getClusterInstallationInfo).mockResolvedValue({
      data: { installationStr: "guided-command" },
    } as Awaited<ReturnType<typeof clusterService.getClusterInstallationInfo>>);
    mountComponent({}, {}, { ...operatorVersionsMap, "3.0": "3.0.1" });
    await setGuidedRemoteFormModel();

    await clickContiuneButton();
    await flushPromises();

    expect(clusterService.getClusterInstallationInfo).toHaveBeenCalledWith(
      "new-id",
      "3.0.1",
      undefined,
      ClusterInstallationTypeEnum.Installer,
    );
    expect(clusterNewCmp.vm.installationInfo).toEqual({ installationStr: "guided-command" });
    expect(getSavedInstallationType("new-id")).toBe(ClusterInstallationTypeEnum.Installer);
  });

  test("guided edit of a remote cluster sends its saved domain, not an invalid Manual Helm draft", async () => {
    vi.mocked(clusterStore.getClusterById).mockImplementation(() => ({
      ...clusters[0],
      version: "3.0.1",
      domain: "remote.example.com",
    }));
    vi.mocked(clusterService.getClusterInstallationInfo).mockResolvedValue({
      data: { installationStr: "guided-command" },
    } as Awaited<ReturnType<typeof clusterService.getClusterInstallationInfo>>);
    mountComponent({}, { id: clusters[0].uuid }, { ...operatorVersionsMap, "3.0": "3.0.1" });
    await flushPromises();
    clusterNewCmp.vm.clusterFormModel.prerequisites.clusterUrl = "wrong.example.org:invalid";
    clusterNewCmp.vm.clusterFormModel.installationType = ClusterInstallationTypeEnum.Installer;

    await clusterNewCmp.vm.loadInstallationInstructions();

    expect(clusterService.getClusterInstallationInfo).toHaveBeenCalledWith(
      clusters[0].uuid,
      "3.0.1",
      "remote.example.com",
      ClusterInstallationTypeEnum.Installer,
    );
  });

  test("drops a preloaded response when the installation type changed while it was loading", async () => {
    vi.mocked(clusterStore.create).mockResolvedValue({ uuid: "new-id", name: "some-name" } as DisplayedCluster);
    let resolveInfo!: (value: Awaited<ReturnType<typeof clusterService.getClusterInstallationInfo>>) => void;
    vi.mocked(clusterService.getClusterInstallationInfo).mockReturnValueOnce(
      new Promise((resolve) => (resolveInfo = resolve)),
    );
    mountComponent({}, {}, { ...operatorVersionsMap, "3.0": "3.0.1" });
    await setGuidedRemoteFormModel();

    await clickContiuneButton();
    await vi.waitFor(() => expect(clusterService.getClusterInstallationInfo).toHaveBeenCalled());
    clusterNewCmp.vm.clusterFormModel.installationType = ClusterInstallationTypeEnum.Helm;
    resolveInfo({ data: { installationStr: "guided-command" } } as Awaited<
      ReturnType<typeof clusterService.getClusterInstallationInfo>
    >);
    await flushPromises();

    expect(clusterNewCmp.vm.installationInfo).toBeUndefined();
  });

  test("moves to the installation step and lets it load the command itself when preloading fails", async () => {
    vi.mocked(clusterStore.create).mockResolvedValue({ uuid: "new-id", name: "some-name" } as DisplayedCluster);
    vi.mocked(clusterService.getClusterInstallationInfo)
      .mockRejectedValueOnce(new Error("boom"))
      .mockResolvedValueOnce({ data: { installationStr: "fallback-install-command" } } as Awaited<
        ReturnType<typeof clusterService.getClusterInstallationInfo>
      >);
    vi.spyOn(console, "error").mockImplementation(() => {});
    mountComponent();
    await setValidFormModel();

    await clickContiuneButton();
    await flushPromises();

    expect(clusterNewCmp.vm.currentStep).toBe(2);
    expect(clusterNewCmp.vm.installationInfo).toBeUndefined();
    expect(clusterNewCmp.text()).toContain("fallback-install-command");
  });

  test("calls leave method when leave button is pressed", async () => {
    mountComponent();
    await clusterNewCmp.setData({ currentStep: 2, createdCluster: { uuid: "some-uuid" } });
    await clusterNewCmp.find("[aid=leave-btn]").trigger("click");
    expect(clusterNewCmp.vm.$router).toContainEqual({
      name: CLUSTER_ROUTE_NAMES.CLUSTER_INDEX,
      query: { createdEntityId: "some-uuid" },
    });
  });

  describe("cancel on the installation step", () => {
    const newCluster = { uuid: "new-id", name: "some-name" } as DisplayedCluster;

    async function mountOnInstallationStep() {
      mountComponent();
      await clusterNewCmp.setData({ currentStep: 2, createdCluster: newCluster });
    }

    function mockClusterFromServer(cluster: Partial<DisplayedCluster>) {
      vi.mocked(clusterService.getClusterByUuid).mockResolvedValue({ ...newCluster, ...cluster } as DisplayedCluster);
    }

    test("offers cancel after creating a cluster, but not in edit mode", async () => {
      await mountOnInstallationStep();
      expect(clusterNewCmp.find("[aid=cancel-btn]").exists()).toBe(true);

      await clusterNewCmp.setData({ isClusterEditMode: true });
      expect(clusterNewCmp.find("[aid=cancel-btn]").exists()).toBe(false);
    });

    test.each([
      { name: "is waiting to connect", cluster: { status: { state: ClusterState.WaitingToConnect } } },
      { name: "has no status yet", cluster: {} },
    ])("deletes a cluster that $name and lands on the clusters list without the added message", async ({ cluster }) => {
      mockClusterFromServer(cluster);
      await mountOnInstallationStep();

      await clusterNewCmp.find("[aid=cancel-btn]").trigger("click");
      await flushPromises();

      expect(clusterStore.deleteCluster).toHaveBeenCalledWith("new-id");
      expect(clusterNewCmp.vm.$router).toContainEqual({ name: CLUSTER_ROUTE_NAMES.CLUSTER_INDEX });
      expect(clusterNewCmp.vm.$q.notify).not.toHaveBeenCalled();
    });

    test.each([
      { name: "is connected", cluster: { status: { state: ClusterState.Connected } } },
      {
        name: "has connected before",
        cluster: { status: { state: ClusterState.Disconnected }, lastLiveness: "2026-12-16T10:00:00Z" },
      },
    ])("does not delete a cluster that $name, shows an error and stays on the step", async ({ cluster }) => {
      mockClusterFromServer(cluster);
      await mountOnInstallationStep();

      await clusterNewCmp.find("[aid=cancel-btn]").trigger("click");
      await flushPromises();

      expect(clusterStore.deleteCluster).not.toHaveBeenCalled();
      expect(clusterNewCmp.vm.$q.notify).toHaveBeenCalledOnce();
      expect(clusterNewCmp.vm.currentStep).toBe(2);
      expect(clusterNewCmp.vm.$router).toHaveLength(0);
    });

    test("shows the error and stays on the step when the delete fails, and Done still works", async () => {
      mockClusterFromServer({ status: { state: ClusterState.WaitingToConnect } });
      vi.mocked(clusterStore.deleteCluster).mockRejectedValue(new Error("boom"));
      vi.spyOn(console, "error").mockImplementation(() => {});
      await mountOnInstallationStep();

      await clusterNewCmp.find("[aid=cancel-btn]").trigger("click");
      await flushPromises();

      expect(clusterNewCmp.vm.$q.notify).toHaveBeenCalledOnce();
      expect(clusterNewCmp.vm.currentStep).toBe(2);
      expect(clusterNewCmp.vm.cancelling).toBe(false);
      expect(clusterNewCmp.vm.$router).toHaveLength(0);

      await clusterNewCmp.find("[aid=leave-btn]").trigger("click");
      expect(clusterNewCmp.vm.$router).toContainEqual({
        name: CLUSTER_ROUTE_NAMES.CLUSTER_INDEX,
        query: { createdEntityId: "new-id" },
      });
    });
  });

  test("sets version to latest (2.23) when cluster version (2.24.x) is not in operatorVersionsMap", async () => {
    const clusterWithNewerVersion: DisplayedCluster = {
      ...clusters[0],
      uuid: "cluster-with-newer-version",
      version: "2.24.20000040-e5ca97a",
    };

    vi.mocked(clusterStore.getClusterById).mockImplementation(() => {
      return clusterWithNewerVersion;
    });

    mountComponent({}, { id: clusterWithNewerVersion.uuid });
    await flushPromises();

    // Since "2.24" is not in operatorVersionsMap (max is 2.23), it should default to the latest version (2.23)
    expect(clusterNewCmp.vm.clusterFormModel.version).toBe("2.23");
    expect(clusterNewCmp.vm.sortedVersions[0]).toBe("2.23"); // Verify 2.23 is the latest
  });

  test("sets version to cluster version when it exists in operatorVersionsMap", async () => {
    const clusterWithExistingVersion: DisplayedCluster = {
      ...clusters[0],
      uuid: "cluster-with-existing-version",
      version: "2.20.42",
    };

    vi.mocked(clusterStore.getClusterById).mockImplementation(() => {
      return clusterWithExistingVersion;
    });

    mountComponent({}, { id: clusterWithExistingVersion.uuid });
    await flushPromises();

    // Since "2.20" exists in operatorVersionsMap, it should use that version
    expect(clusterNewCmp.vm.clusterFormModel.version).toBe("2.20");
  });
});
