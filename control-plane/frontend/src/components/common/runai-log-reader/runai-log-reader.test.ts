/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { VueWrapper } from "@vue/test-utils";
import { mount } from "@vue/test-utils";
import { Quasar } from "quasar";
import { describe, expect, test, vi, beforeEach, afterEach } from "vitest";
import { createTestingPinia, type TestingPinia } from "@pinia/testing";
import { setActivePinia } from "pinia";
import { nextTick } from "vue";

import RunaiLogReader from "./runai-log-reader.vue";
import type { ILogParams } from "@/models/logs.model";
import { EWorkloadType, EExternalWorkloadType } from "@/models/workload.model";
import type { DisplayedCluster } from "@/swagger-models/cluster-service-client";
import { ClusterState } from "@/swagger-models/cluster-service-client";
import type { IWebSocketSubscription } from "@/models/global.model";

// Mock services
vi.mock("@/services/infra/websockets.service/websockets.service", () => ({
  webSocketsService: {
    subscribe: vi.fn(),
  },
}));

// Import services and stores
import { useClusterStore } from "@/stores/cluster.store";
import { webSocketsService } from "@/services/infra/websockets.service/websockets.service";

describe("runai-log-reader.vue", () => {
  let logReader: VueWrapper<InstanceType<typeof RunaiLogReader>>;
  let pinia: TestingPinia;
  let clusterStore: ReturnType<typeof useClusterStore>;

  const mockLogParams: ILogParams = {
    podName: "test-pod",
    container: "test-container",
    jobName: "test-job",
    project: "test-project",
    type: EWorkloadType.Training,
    tail: 100,
    distributedFramework: EExternalWorkloadType.PyTorchJob,
  };

  const mockExternalLogParams: ILogParams = {
    podName: "test-pod",
    container: "test-container",
    jobName: "test-job",
    project: "test-project",
    type: EWorkloadType.Training,
    tail: 100,
    externalWorkloadName: "external-workload-123",
  };

  const mockCluster: DisplayedCluster = {
    uuid: "test-cluster-id",
    tenantId: 1,
    name: "test-cluster",
    domain: "https://test-cluster.example.com",
    version: "2.17.0",
    createdAt: "2023-01-01T00:00:00Z",
    status: {
      state: ClusterState.Connected,
    },
  };

  const mockWsSubscription: IWebSocketSubscription = {
    onMessage: vi.fn(),
    onError: vi.fn(),
    onOpen: vi.fn(),
    onClose: vi.fn(),
    unsubscribe: vi.fn(),
  };

  function factory(props = {}): VueWrapper<InstanceType<typeof RunaiLogReader>> {
    const defaultProps = {
      logParams: mockLogParams,
      clusterId: "test-cluster-id",
      supportClusterApiLogs: true,
      ...props,
    };

    const wrapper = mount(RunaiLogReader, {
      global: {
        plugins: [Quasar, pinia],
      },
      props: defaultProps,
    });

    return wrapper;
  }

  beforeEach(() => {
    pinia = createTestingPinia({ createSpy: vi.fn });
    clusterStore = useClusterStore(pinia);
    setActivePinia(pinia);

    // Mock cluster store methods
    vi.mocked(clusterStore.getClusterById).mockReturnValue(mockCluster);

    // Mock websocket service
    vi.mocked(webSocketsService.subscribe).mockReturnValue(mockWsSubscription);

    logReader = factory();
  });

  afterEach(() => {
    vi.clearAllMocks();
    vi.resetAllMocks();
  });

  describe("Cluster Version Checking and Initialization", () => {
    test("Should use cluster API log reader when prop is true", () => {
      const testLogReader = factory({ supportClusterApiLogs: true });

      const initClusterApiSpy = vi.spyOn(testLogReader.vm, "initClusterApiLogReader");
      const initOldSpy = vi.spyOn(testLogReader.vm, "initOldLogReader");

      testLogReader.vm.handleInitLogReader();

      expect(initClusterApiSpy).toHaveBeenCalledWith(mockCluster);
      expect(initOldSpy).not.toHaveBeenCalled();
    });

    test("Should use old log reader when prop is false", () => {
      const testLogReader = factory({ supportClusterApiLogs: false });

      const initClusterApiSpy = vi.spyOn(testLogReader.vm, "initClusterApiLogReader");
      const initOldSpy = vi.spyOn(testLogReader.vm, "initOldLogReader");

      testLogReader.vm.handleInitLogReader();

      expect(initOldSpy).toHaveBeenCalledWith(mockCluster);
      expect(initClusterApiSpy).not.toHaveBeenCalled();
    });
  });

  describe("URL Construction", () => {
    test("Should construct correct cluster API URL with container", () => {
      const logParamsWithContainer = {
        ...mockLogParams,
        type: EWorkloadType.Training,
        container: "main-container",
      };

      const testLogReader = factory({
        logParams: logParamsWithContainer,
        supportClusterApiLogs: true,
      });
      testLogReader.vm.initClusterApiLogReader(mockCluster);

      expect(webSocketsService.subscribe).toHaveBeenCalledWith(
        `${mockCluster.domain}/cluster-api/api/v1/${
          logParamsWithContainer.project
        }/workloads/${logParamsWithContainer.type.toLowerCase()}/runai/${logParamsWithContainer.jobName}`,
        "logs",
        {
          follow: true,
          pod: logParamsWithContainer.podName,
          container: "main-container",
          tailLines: logParamsWithContainer.tail,
        },
        mockCluster.version,
        true,
      );
    });

    test("Should construct correct cluster API URL without container", () => {
      const logParamsWithoutContainer = {
        ...mockLogParams,
        container: undefined,
      };

      const testLogReader = factory({
        logParams: logParamsWithoutContainer,
        supportClusterApiLogs: true,
      });
      testLogReader.vm.initClusterApiLogReader(mockCluster);

      expect(webSocketsService.subscribe).toHaveBeenCalledWith(
        `${mockCluster.domain}/cluster-api/api/v1/${
          logParamsWithoutContainer.project
        }/workloads/${logParamsWithoutContainer.type.toLowerCase()}/runai/${logParamsWithoutContainer.jobName}`,
        "logs",
        {
          follow: true,
          pod: logParamsWithoutContainer.podName,
          tailLines: logParamsWithoutContainer.tail,
        },
        mockCluster.version,
        true,
      );
    });

    test("Should construct correct URL for distributed workload with framework", () => {
      const distributedLogParams = {
        ...mockLogParams,
        type: EWorkloadType.Distributed,
        distributedFramework: EExternalWorkloadType.PyTorchJob,
      };

      const testLogReader = factory({
        logParams: distributedLogParams,
        supportClusterApiLogs: true,
      });
      testLogReader.vm.initClusterApiLogReader(mockCluster);

      expect(webSocketsService.subscribe).toHaveBeenCalledWith(
        `${mockCluster.domain}/cluster-api/api/v1/${distributedLogParams.project}/workloads/distributed/pytorch/${distributedLogParams.jobName}`,
        "logs",
        {
          follow: true,
          pod: distributedLogParams.podName,
          container: distributedLogParams.container,
          tailLines: distributedLogParams.tail,
        },
        mockCluster.version,
        true,
      );
    });

    test("Should construct correct URL for inference workload", () => {
      const inferenceLogParams = {
        ...mockLogParams,
        type: EWorkloadType.Inference,
      };

      const testLogReader = factory({
        logParams: inferenceLogParams,
        supportClusterApiLogs: true,
      });
      testLogReader.vm.initClusterApiLogReader(mockCluster);

      expect(webSocketsService.subscribe).toHaveBeenCalledWith(
        `${mockCluster.domain}/cluster-api/api/v1/${inferenceLogParams.project}/workloads/inference/knative/${inferenceLogParams.jobName}`,
        "logs",
        {
          follow: true,
          pod: inferenceLogParams.podName,
          container: inferenceLogParams.container,
          tailLines: inferenceLogParams.tail,
        },
        mockCluster.version,
        true,
      );
    });

    test("Should construct correct old API URL", () => {
      logReader.vm.initOldLogReader(mockCluster);

      expect(webSocketsService.subscribe).toHaveBeenCalledWith(
        `${mockCluster.domain}/researcher/api/v1/`,
        "logs",
        mockLogParams,
        mockCluster.version,
        false,
      );
    });

    test("Should construct correct URL for external workload", () => {
      const testLogReader = factory({
        logParams: mockExternalLogParams,
        supportClusterApiLogs: true,
      });
      testLogReader.vm.initClusterApiLogReader(mockCluster);

      expect(webSocketsService.subscribe).toHaveBeenCalledWith(
        `${mockCluster.domain}/cluster-api/api/v1/${mockExternalLogParams.project}/workloads/external/external/${mockExternalLogParams.externalWorkloadName}`,
        "logs",
        {
          follow: true,
          pod: mockExternalLogParams.podName,
          container: mockExternalLogParams.container,
          tailLines: mockExternalLogParams.tail,
        },
        mockCluster.version,
        true,
      );
    });

    test("Should construct correct URL for external workload without container", () => {
      const externalLogParamsWithoutContainer = {
        ...mockExternalLogParams,
        container: undefined,
      };

      const testLogReader = factory({
        logParams: externalLogParamsWithoutContainer,
        supportClusterApiLogs: true,
      });
      testLogReader.vm.initClusterApiLogReader(mockCluster);

      expect(webSocketsService.subscribe).toHaveBeenCalledWith(
        `${mockCluster.domain}/cluster-api/api/v1/${externalLogParamsWithoutContainer.project}/workloads/external/external/${externalLogParamsWithoutContainer.externalWorkloadName}`,
        "logs",
        {
          follow: true,
          pod: externalLogParamsWithoutContainer.podName,
          tailLines: externalLogParamsWithoutContainer.tail,
        },
        mockCluster.version,
        true,
      );
    });

    test("Should ignore jobName for external workloads", () => {
      const externalLogParamsWithDifferentJobName = {
        ...mockExternalLogParams,
        jobName: "different-job-name",
      };

      const testLogReader = factory({
        logParams: externalLogParamsWithDifferentJobName,
        supportClusterApiLogs: true,
      });
      testLogReader.vm.initClusterApiLogReader(mockCluster);

      // Verify that jobName is not used in the URL for external workloads
      expect(webSocketsService.subscribe).toHaveBeenCalledWith(
        `${mockCluster.domain}/cluster-api/api/v1/${externalLogParamsWithDifferentJobName.project}/workloads/external/external/${externalLogParamsWithDifferentJobName.externalWorkloadName}`,
        "logs",
        {
          follow: true,
          pod: externalLogParamsWithDifferentJobName.podName,
          container: externalLogParamsWithDifferentJobName.container,
          tailLines: externalLogParamsWithDifferentJobName.tail,
        },
        mockCluster.version,
        true,
      );

      // Ensure the URL doesn't contain the jobName
      const subscribeCalls = vi.mocked(webSocketsService.subscribe).mock.calls;
      const lastCall = subscribeCalls[subscribeCalls.length - 1];
      expect(lastCall[0]).not.toContain("different-job-name");
    });

    test("Should include tailLines parameter when tail is provided", () => {
      const logParamsWithTail = {
        ...mockLogParams,
        tail: 1000,
      };

      const testLogReader = factory({
        logParams: logParamsWithTail,
        supportClusterApiLogs: true,
      });
      testLogReader.vm.initClusterApiLogReader(mockCluster);

      const subscribeCalls = vi.mocked(webSocketsService.subscribe).mock.calls;
      const lastCall = subscribeCalls[subscribeCalls.length - 1];
      expect(lastCall[2]).toHaveProperty("tailLines", 1000);
    });

    test("Should not include tailLines parameter when tail is null", () => {
      const logParamsWithNullTail = {
        ...mockLogParams,
        tail: null,
      };

      const testLogReader = factory({
        logParams: logParamsWithNullTail,
        supportClusterApiLogs: true,
      });
      testLogReader.vm.initClusterApiLogReader(mockCluster);

      const subscribeCalls = vi.mocked(webSocketsService.subscribe).mock.calls;
      const lastCall = subscribeCalls[subscribeCalls.length - 1];
      expect(lastCall[2]).not.toHaveProperty("tailLines");
    });

    test("Should not include tailLines parameter when tail is undefined", () => {
      const logParamsWithUndefinedTail = {
        ...mockLogParams,
        tail: undefined,
      };

      const testLogReader = factory({
        logParams: logParamsWithUndefinedTail,
        supportClusterApiLogs: true,
      });
      testLogReader.vm.initClusterApiLogReader(mockCluster);

      const subscribeCalls = vi.mocked(webSocketsService.subscribe).mock.calls;
      const lastCall = subscribeCalls[subscribeCalls.length - 1];
      expect(lastCall[2]).not.toHaveProperty("tailLines");
    });

    test("Should include tailLines with value 0 when tail is 0", () => {
      const logParamsWithZeroTail = {
        ...mockLogParams,
        tail: 0,
      };

      const testLogReader = factory({
        logParams: logParamsWithZeroTail,
        supportClusterApiLogs: true,
      });
      testLogReader.vm.initClusterApiLogReader(mockCluster);

      const subscribeCalls = vi.mocked(webSocketsService.subscribe).mock.calls;
      const lastCall = subscribeCalls[subscribeCalls.length - 1];
      expect(lastCall[2]).toHaveProperty("tailLines", 0);
    });

    test("Should include previous parameter and set follow to false when previous is true", () => {
      const logParamsWithPrevious = {
        ...mockLogParams,
        previous: true,
      };

      const testLogReader = factory({
        logParams: logParamsWithPrevious,
        supportClusterApiLogs: true,
      });
      testLogReader.vm.initClusterApiLogReader(mockCluster);

      const subscribeCalls = vi.mocked(webSocketsService.subscribe).mock.calls;
      const lastCall = subscribeCalls[subscribeCalls.length - 1];
      expect(lastCall[2]).toHaveProperty("previous", true);
      expect(lastCall[2]).toHaveProperty("follow", false);
    });

    test("Should not include previous parameter and set follow to true when previous is not set", () => {
      const testLogReader = factory({
        logParams: mockLogParams,
        supportClusterApiLogs: true,
      });
      testLogReader.vm.initClusterApiLogReader(mockCluster);

      const subscribeCalls = vi.mocked(webSocketsService.subscribe).mock.calls;
      const lastCall = subscribeCalls[subscribeCalls.length - 1];
      expect(lastCall[2]).not.toHaveProperty("previous");
      expect(lastCall[2]).toHaveProperty("follow", true);
    });
  });

  describe("WebSocket Event Handlers", () => {
    test("Should set up correct event handlers", () => {
      logReader.vm.handleInitLogReader();

      expect(logReader.vm.wsSubscription?.onMessage).toBe(logReader.vm.appendLog);
      expect(logReader.vm.wsSubscription?.onError).toBe(logReader.vm.onError);
      expect(logReader.vm.wsSubscription?.onClose).toBe(logReader.vm.onClose);
    });
  });

  describe("Component Lifecycle", () => {
    test("Should unsubscribe on unmount", () => {
      logReader.vm.wsSubscription = mockWsSubscription;
      logReader.unmount();

      expect(mockWsSubscription.unsubscribe).toHaveBeenCalled();
    });

    test("Should reinitialize when logParams change", async () => {
      const initSpy = vi.spyOn(logReader.vm, "handleInitLogReader");

      const newLogParams = {
        ...mockLogParams,
        podName: "new-pod",
      };

      await logReader.setProps({
        logParams: newLogParams,
        supportClusterApiLogs: true,
      });

      expect(initSpy).toHaveBeenCalled();
    });

    test("Should not reinitialize when same podName and container", async () => {
      const initSpy = vi.spyOn(logReader.vm, "handleInitLogReader");
      initSpy.mockClear(); // Clear initial call

      const sameLogParams = {
        ...mockLogParams,
        jobName: "different-job", // Change something else
      };

      await logReader.setProps({
        logParams: sameLogParams,
        supportClusterApiLogs: true,
      });

      expect(initSpy).not.toHaveBeenCalled();
    });

    test("Should reinitialize when previous flag changes", async () => {
      const initSpy = vi.spyOn(logReader.vm, "handleInitLogReader");
      initSpy.mockClear();

      const logParamsWithPrevious = {
        ...mockLogParams,
        previous: true,
      };

      await logReader.setProps({
        logParams: logParamsWithPrevious,
        supportClusterApiLogs: true,
      });

      expect(initSpy).toHaveBeenCalled();
    });
  });

  describe("WebSocket Close Code Handling", () => {
    beforeEach(() => {
      // Set up component with some mock logs
      logReader.vm.lines = ["Log line 1", "Log line 2", "Error: Process failed"];
    });

    test("Should preserve logs for normal workload closure (code 1006)", () => {
      const mockCloseEvent = new CloseEvent("close", { code: 1006, reason: "abnormal_closure" });

      logReader.vm.onClose(mockCloseEvent);

      const closeEvents = logReader.emitted("close");
      const errorEvents = logReader.emitted("error");
      expect(closeEvents?.[0]).toEqual([true]);
      expect(errorEvents).toBeUndefined();
    });

    test("Should preserve logs for normal closure (code 1000)", () => {
      const mockCloseEvent = new CloseEvent("close", { code: 1000, reason: "normal_closure" });

      logReader.vm.onClose(mockCloseEvent);

      const closeEvents = logReader.emitted("close");
      const errorEvents = logReader.emitted("error");
      expect(closeEvents?.[0]).toEqual([true]);
      expect(errorEvents).toBeUndefined();
    });

    test("Should hide logs for data corruption (code 1007)", () => {
      const mockCloseEvent = new CloseEvent("close", { code: 1007, reason: "invalid_payload" });

      logReader.vm.onClose(mockCloseEvent);

      const errorEvents = logReader.emitted("error");
      const closeEvents = logReader.emitted("close");
      expect(errorEvents?.[0]).toEqual([true]);
      expect(closeEvents).toBeUndefined();
      expect(logReader.vm.error).toBe(true);
    });

    test("Should hide logs for auth failure (code 1008)", () => {
      const mockCloseEvent = new CloseEvent("close", { code: 1008, reason: "policy_violation" });

      logReader.vm.onClose(mockCloseEvent);

      const errorEvents = logReader.emitted("error");
      const closeEvents = logReader.emitted("close");
      expect(errorEvents?.[0]).toEqual([true]);
      expect(closeEvents).toBeUndefined();
      expect(logReader.vm.error).toBe(true);
    });

    test("Should hide logs for TLS handshake failure (code 1015)", () => {
      const mockCloseEvent = new CloseEvent("close", { code: 1015, reason: "tls_handshake" });

      logReader.vm.onClose(mockCloseEvent);

      const errorEvents = logReader.emitted("error");
      const closeEvents = logReader.emitted("close");
      expect(errorEvents?.[0]).toEqual([true]);
      expect(closeEvents).toBeUndefined();
      expect(logReader.vm.error).toBe(true);
    });

    test("Should emit error when no logs and error occurred", () => {
      logReader.vm.lines = []; // No logs
      logReader.vm.errorOccurred = true;
      const mockCloseEvent = new CloseEvent("close", { code: 1006 });

      logReader.vm.onClose(mockCloseEvent);

      const errorEvents = logReader.emitted("error");
      expect(errorEvents?.[0]).toEqual([true]);
      expect(logReader.vm.error).toBe(true);
    });

    test("Should emit close(false) for normal close with no logs", () => {
      logReader.vm.lines = []; // No logs
      logReader.vm.errorOccurred = false;
      const mockCloseEvent = new CloseEvent("close", { code: 1000 });

      logReader.vm.onClose(mockCloseEvent);

      const closeEvents = logReader.emitted("close");
      expect(closeEvents?.[0]).toEqual([false]);
    });

    test("Should preserve logs for unknown close codes", () => {
      const mockCloseEvent = new CloseEvent("close", { code: 9999 }); // Unknown code

      logReader.vm.onClose(mockCloseEvent);

      const closeEvents = logReader.emitted("close");
      const errorEvents = logReader.emitted("error");
      expect(closeEvents?.[0]).toEqual([true]);
      expect(errorEvents).toBeUndefined();
    });
  });

  describe("Final line flush on close", () => {
    test.each([
      {
        name: "renders an unterminated final line after a normal close",
        messages: ["hello\nfinal"],
        code: 1000,
        rows: ["hello", "final"],
        close: [[true]],
        error: undefined,
      },
      {
        name: "renders output that never ends in a newline instead of no data",
        messages: ["FINAL_LINE_WITHOUT_NEWLINE"],
        code: 1000,
        rows: ["FINAL_LINE_WITHOUT_NEWLINE"],
        close: [[true]],
        error: undefined,
      },
      {
        name: "renders a final line split across messages",
        messages: ["hel", "lo\nfi", "nal"],
        code: 1006,
        rows: ["hello", "final"],
        close: [[true]],
        error: undefined,
      },
      {
        name: "adds no empty line when the stream ends with a newline",
        messages: ["hello\n"],
        code: 1000,
        rows: ["hello"],
        close: [[true]],
        error: undefined,
      },
      {
        name: "renders the final line of a binary message still decoding at close",
        messages: [new Blob(["hello\nfinal"])],
        code: 1000,
        rows: ["hello", "final"],
        close: [[true]],
        error: undefined,
      },
      {
        name: "keeps the error and does not flush on a critical close",
        messages: ["hello\nfinal"],
        code: 1008,
        rows: ["hello"],
        close: undefined,
        error: [[true]],
      },
      {
        name: "still reports no data for an empty stream",
        messages: [],
        code: 1000,
        rows: [],
        close: [[false]],
        error: undefined,
      },
    ])("$name", async ({ messages, code, rows, close, error }) => {
      const subscription = logReader.vm.wsSubscription as IWebSocketSubscription;

      for (const data of messages) {
        subscription.onMessage(new MessageEvent("message", { data }));
      }
      subscription.onClose(new CloseEvent("close", { code }));

      await vi.waitFor(() => expect(logReader.findAll(".log-row").map((row) => row.text())).toEqual(rows));
      expect(logReader.emitted("close")).toEqual(close);
      expect(logReader.emitted("error")).toEqual(error);
    });

    test.each([
      { name: "text", data: "new\npartial" },
      { name: "binary", data: new Blob(["new\npartial"]) },
    ])("ignores late events from the previous stream after switching pods ($name message)", async ({ data }) => {
      vi.mocked(webSocketsService.subscribe).mockImplementation(() => ({ ...mockWsSubscription }));
      const reader = factory();
      const oldSubscription = reader.vm.wsSubscription as IWebSocketSubscription;
      oldSubscription.onMessage(new MessageEvent("message", { data: "old partial" }));

      await reader.setProps({ logParams: { ...mockLogParams, podName: "other-pod" } });
      const newSubscription = reader.vm.wsSubscription as IWebSocketSubscription;
      expect(newSubscription).not.toBe(oldSubscription);
      oldSubscription.onMessage(new MessageEvent("message", { data: "stale\n" }));
      newSubscription.onMessage(new MessageEvent("message", { data }));
      oldSubscription.onClose(new CloseEvent("close", { code: 1000 }));

      await vi.waitFor(() => expect(reader.findAll(".log-row").map((row) => row.text())).toEqual(["new"]));
      expect(reader.emitted("close")).toBeUndefined();

      newSubscription.onClose(new CloseEvent("close", { code: 1000 }));
      await vi.waitFor(() => expect(reader.findAll(".log-row").map((row) => row.text())).toEqual(["new", "partial"]));
      expect(reader.emitted("close")).toEqual([[true]]);
    });
  });

  describe("Stream teardown and critical close", () => {
    // FileReader whose reads finish only when the test calls release().
    function holdFileReads(): { release: () => void } {
      const held: Array<() => void> = [];
      const RealFileReader = FileReader;
      class HeldFileReader {
        onload: ((e: { target: { result: string } }) => void) | null = null;
        onloadend: (() => void) | null = null;
        readAsText(blob: Blob): void {
          held.push(() => {
            const real = new RealFileReader();
            real.onload = () => this.onload?.({ target: { result: real.result as string } });
            real.onloadend = () => this.onloadend?.();
            real.readAsText(blob);
          });
        }
      }
      vi.stubGlobal("FileReader", HeldFileReader);
      return { release: () => held.splice(0).forEach((finish) => finish()) };
    }

    const rowTexts = (reader: typeof logReader): string[] => reader.findAll(".log-row").map((row) => row.text());

    afterEach(() => {
      vi.unstubAllGlobals();
    });

    test("old stream error after pod switch leaves the new stream untouched", async () => {
      vi.mocked(webSocketsService.subscribe).mockImplementation(() => ({ ...mockWsSubscription, unsubscribe: vi.fn() }));
      const reader = factory();
      const oldSubscription = reader.vm.wsSubscription as IWebSocketSubscription;

      await reader.setProps({ logParams: { ...mockLogParams, podName: "other-pod" } });
      const newSubscription = reader.vm.wsSubscription as IWebSocketSubscription;
      expect(newSubscription).not.toBe(oldSubscription);

      oldSubscription.onError(new Event("error"));

      expect(newSubscription.unsubscribe).not.toHaveBeenCalled();
      expect(reader.vm.errorOccurred).toBe(false);
    });

    test("critical close while a Blob read is pending hides logs immediately", async () => {
      const reads = holdFileReads();
      const subscription = logReader.vm.wsSubscription as IWebSocketSubscription;
      subscription.onMessage(new MessageEvent("message", { data: "hello\n" }));
      subscription.onMessage(new MessageEvent("message", { data: new Blob(["late\n"]) }));

      subscription.onClose(new CloseEvent("close", { code: 1008 }));

      expect(logReader.emitted("error")).toEqual([[true]]);
      expect(logReader.vm.error).toBe(true);
      expect(logReader.vm.connectionClosed).toBe(true);
      reads.release();
    });

    test("a read released after a critical close publishes nothing", async () => {
      const reads = holdFileReads();
      const subscription = logReader.vm.wsSubscription as IWebSocketSubscription;
      subscription.onMessage(new MessageEvent("message", { data: "hello\n" }));
      subscription.onMessage(new MessageEvent("message", { data: new Blob(["late\n"]) }));
      subscription.onClose(new CloseEvent("close", { code: 1008 }));

      reads.release();
      await new Promise((resolve) => setTimeout(resolve, 20));

      expect(rowTexts(logReader)).toEqual(["hello"]);
      expect(logReader.emitted("close")).toBeUndefined();
      expect(logReader.emitted("error")).toEqual([[true]]);
    });

    test("critical close when the only message is an undecoded Blob", async () => {
      const reads = holdFileReads();
      const subscription = logReader.vm.wsSubscription as IWebSocketSubscription;
      subscription.onMessage(new MessageEvent("message", { data: new Blob(["late\n"]) }));

      subscription.onClose(new CloseEvent("close", { code: 1008 }));
      // With no committed lines the existing no-lines branch reports "no data", not an error.
      expect(logReader.vm.connectionClosed).toBe(true);
      expect(logReader.vm.error).toBe(false);
      expect(logReader.emitted("close")).toEqual([[false]]);

      reads.release();
      await new Promise((resolve) => setTimeout(resolve, 20));

      expect(rowTexts(logReader)).toEqual([]);
      expect(logReader.emitted("close")).toEqual([[false]]);
      expect(logReader.emitted("error")).toBeUndefined();
    });

    test("a Blob read still pending across a pod switch is dropped", async () => {
      const reads = holdFileReads();
      vi.mocked(webSocketsService.subscribe).mockImplementation(() => ({ ...mockWsSubscription, unsubscribe: vi.fn() }));
      const reader = factory();
      const oldSubscription = reader.vm.wsSubscription as IWebSocketSubscription;
      oldSubscription.onMessage(new MessageEvent("message", { data: new Blob(["stale\n"]) }));
      oldSubscription.onClose(new CloseEvent("close", { code: 1000 }));

      await reader.setProps({ logParams: { ...mockLogParams, podName: "other-pod" } });
      reads.release();
      await new Promise((resolve) => setTimeout(resolve, 20));

      expect(rowTexts(reader)).toEqual([]);
      expect(reader.vm.connectionClosed).toBe(false);
      expect(reader.emitted("close")).toBeUndefined();
    });

    test("non-critical close while a Blob read is pending waits and flushes the final line", async () => {
      const reads = holdFileReads();
      const subscription = logReader.vm.wsSubscription as IWebSocketSubscription;
      subscription.onMessage(new MessageEvent("message", { data: "hello\n" }));
      subscription.onMessage(new MessageEvent("message", { data: new Blob(["final"]) }));
      subscription.onClose(new CloseEvent("close", { code: 1000 }));
      expect(logReader.emitted("close")).toBeUndefined();

      reads.release();

      await vi.waitFor(() => expect(rowTexts(logReader)).toEqual(["hello", "final"]));
      expect(logReader.emitted("close")).toEqual([[true]]);
    });
  });

  describe("Bounded line buffer", () => {
    // One line past the default limit of 10,000
    const longFrame = Array.from({ length: 10001 }, (_, i) => `line ${i}`);

    test.each([
      {
        name: "keeps the last lines of one frame",
        maxLines: 3,
        frames: ["one\ntwo\nthree\nfour\nfive\n"],
        rows: ["three", "four", "five"],
        omitted: 2,
      },
      { name: "trims across frames", maxLines: 2, frames: ["a\nb\n", "c\n"], rows: ["b", "c"], omitted: 1 },
      { name: "keeps every line under the limit", maxLines: 10, frames: ["a\nb\n"], rows: ["a", "b"], omitted: 0 },
      ...[
        { label: "zero", maxLines: 0 },
        { label: "negative", maxLines: -1 },
        { label: "NaN", maxLines: NaN },
        { label: "non-integer", maxLines: 2.5 },
      ].map(({ label, maxLines }) => ({
        name: `falls back to the default for a ${label} limit`,
        maxLines,
        frames: ["a\nb\n"],
        rows: ["a", "b"],
        omitted: 0,
      })),
      // Only this case renders 10,000 rows; it pins the default itself
      {
        name: "keeps the last 10,000 lines by default",
        maxLines: undefined,
        frames: [longFrame.join("\n") + "\n"],
        rows: longFrame.slice(1),
        omitted: 1,
      },
    ])(
      "$name",
      async ({ maxLines, frames, rows, omitted }) => {
        const reader = factory({ maxLines });

        for (const data of frames) {
          reader.vm.wsSubscription?.onMessage(new MessageEvent("message", { data }));
        }
        await nextTick();

        expect(reader.findAll(".log-row").map((row) => row.text())).toEqual(rows);
        const notice = reader.find(".omitted-lines-notice");
        expect(notice.exists()).toBe(omitted > 0);
        if (omitted > 0) expect(notice.text()).toContain(String(omitted));
      },
      30_000,
    ); // rendering 10,000 rows in jsdom is slow on a loaded runner

    test("says line, not lines, when one line is omitted", async () => {
      const reader = factory({ maxLines: 2 });
      reader.vm.wsSubscription?.onMessage(new MessageEvent("message", { data: "a\nb\nc\n" }));
      await nextTick();

      expect(reader.find(".omitted-lines-notice").text()).toBe("1 earlier line omitted");
    });

    type Reader = VueWrapper<InstanceType<typeof RunaiLogReader>>;
    const sendFrame = (reader: Reader, data: string) =>
      reader.vm.wsSubscription?.onMessage(new MessageEvent("message", { data }));

    test.each([
      {
        name: "a new frame drops the oldest row and keeps the others on their elements",
        maxLines: 3,
        act: (reader: Reader) => sendFrame(reader, "d\n"),
        rows: ["b", "c", "d"],
        omitted: 1,
        kept: "c",
      },
      {
        name: "lowering the limit drops the oldest rows at once",
        maxLines: 3,
        act: (reader: Reader) => reader.setProps({ maxLines: 2 }),
        rows: ["b", "c"],
        omitted: 1,
        kept: "c",
      },
      {
        name: "changing to an invalid limit keeps every row under the default",
        maxLines: 3,
        act: (reader: Reader) => reader.setProps({ maxLines: -1 }),
        rows: ["a", "b", "c"],
        omitted: 0,
        kept: "c",
      },
      {
        name: "switching to another pod clears the rows and the omitted count",
        maxLines: 2,
        act: (reader: Reader) => reader.setProps({ logParams: { ...mockLogParams, podName: "other-pod" } }),
        rows: [],
        omitted: 0,
        kept: null,
      },
    ])("$name", async ({ maxLines, act, rows, omitted, kept }) => {
      const reader = factory({ maxLines });
      sendFrame(reader, "a\nb\nc\n");
      await nextTick();
      const keptRow = reader.findAll(".log-row").find((row) => row.text() === kept)?.element;

      await act(reader);
      await nextTick();

      expect(reader.findAll(".log-row").map((row) => row.text())).toEqual(rows);
      expect(reader.find(".omitted-lines-notice").exists()).toBe(omitted > 0);
      if (omitted > 0) expect(reader.find(".omitted-lines-notice").text()).toContain(String(omitted));
      // A retained row keeps its DOM element instead of being rewritten in place
      if (kept) expect(keptRow && reader.element.contains(keptRow) && keptRow.textContent).toBe(kept);
    });

    // jsdom does no layout: model a 100px viewport over a 300px list, with browser-style scrollTop clamping
    const stubLayout = (el: Element) => {
      const viewport = 100;
      let top = 0;
      let height = 300;
      const clamp = (v: number) => Math.max(0, Math.min(v, height - viewport));
      Object.defineProperty(el, "scrollTop", {
        configurable: true,
        get: () => top,
        set: (v: number) => (top = clamp(v)),
      });
      Object.defineProperty(el, "scrollHeight", { configurable: true, get: () => height });
      Object.defineProperty(el, "clientHeight", { configurable: true, get: () => viewport });
      return {
        grow: () => (height += 100),
        // A browser clamps scrollTop to the new maximum when the content gets shorter
        shrink: (by: number) => {
          height -= by;
          top = clamp(top);
        },
        scrollUp: () => (top = 0),
      };
    };

    test.each([
      { name: "a new frame", act: (reader: Reader) => sendFrame(reader, "d\n") },
      { name: "lowering the limit", act: (reader: Reader) => reader.setProps({ maxLines: 2 }) },
    ])("a following reader keeps following after $name", async ({ act }) => {
      const reader = factory({ maxLines: 3 });
      const list = reader.find(".list-container");
      const layout = stubLayout(list.element);
      sendFrame(reader, "a\nb\nc\n");
      layout.grow();
      await nextTick();
      // The browser fires a scroll event for each scrollTop change; jsdom does not, so fire it here
      await list.trigger("scroll");

      layout.grow();
      await act(reader);
      await nextTick();
      await list.trigger("scroll");

      expect(list.classes()).not.toContain("paused");
      expect(reader.find(".resume-button").exists()).toBe(false);
    });

    test("a following reader keeps following when trimmed rows shorten the list", async () => {
      const reader = factory({ maxLines: 3 });
      const list = reader.find(".list-container");
      const layout = stubLayout(list.element);
      sendFrame(reader, "a\nb\nc\n");
      layout.grow();
      await nextTick();
      await list.trigger("scroll");

      // The trimmed row shortens the list: the browser clamps scrollTop and fires its own scroll event
      layout.shrink(50);
      await reader.setProps({ maxLines: 2 });
      await nextTick();
      await list.trigger("scroll");

      expect(list.classes()).not.toContain("paused");
      expect(reader.find(".resume-button").exists()).toBe(false);
    });

    test("a user scroll still pauses after raising the limit while already at the bottom", async () => {
      const reader = factory({ maxLines: 3 });
      const list = reader.find(".list-container");
      const layout = stubLayout(list.element);
      sendFrame(reader, "a\nb\nc\n");
      await nextTick();
      await list.trigger("scroll");

      // Rows are unchanged and the list is at the bottom, so no scroll event follows
      await reader.setProps({ maxLines: 5 });
      await nextTick();
      layout.scrollUp();
      await list.trigger("scroll");

      expect(list.classes()).toContain("paused");
    });

    test("a user scroll that lands before the follow scroll's event still pauses", async () => {
      const reader = factory({ maxLines: 3 });
      const list = reader.find(".list-container");
      const layout = stubLayout(list.element);
      sendFrame(reader, "a\nb\nc\n");
      await nextTick();
      await list.trigger("scroll");

      layout.grow();
      sendFrame(reader, "d\n");
      await nextTick(); // the follow scroll moved to the bottom; its event is not delivered yet
      layout.scrollUp();
      await list.trigger("scroll"); // the browser coalesces both moves into one event

      expect(list.classes()).toContain("paused");
    });

    test("resuming a paused reader with overflowing logs keeps following", async () => {
      const reader = factory({ maxLines: 3 });
      const list = reader.find(".list-container");
      const layout = stubLayout(list.element);
      sendFrame(reader, "a\nb\nc\n");
      await nextTick();
      await list.trigger("scroll");
      layout.scrollUp();
      await list.trigger("scroll"); // user scrolls up: pauses
      expect(list.classes()).toContain("paused");

      layout.grow();
      await reader.find(".resume-button").trigger("click");
      await nextTick();
      // Resume scrolls once (moves) and once more via the watcher (no-op); the queued event arrives after both
      await list.trigger("scroll");

      expect(list.classes()).not.toContain("paused");
    });
  });
});
