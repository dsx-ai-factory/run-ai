/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { onScopeDispose, ref, watch, type Ref } from "vue";
import {
  buildSimulationRequest,
  mapSimulationResponse,
  type ISimulationScenario,
} from "@/utils/node-pool-scheduling.util/node-pool-simulation.util";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
export enum ESimulationStatus {
  Idle = "idle",
  Loading = "loading",
  Ready = "ready",
  Error = "error",
  Unavailable = "unavailable",
}
export function useNodePoolSimulation(source: Ref<ISimulationScenario | undefined>) {
  const results = ref<ReturnType<typeof mapSimulationResponse>>();
  const status = ref<ESimulationStatus>(ESimulationStatus.Idle);
  const message = ref("");
  const validationMessage = ref("");
  let requestKey: string | undefined;
  type Mode = ISimulationScenario["draft"]["mode"];
  const lastResultByMode = new Map<Mode, { key: string; rows: ReturnType<typeof mapSimulationResponse> }>();
  let activeMode: Mode;
  let resultContext: string | undefined;
  let revision = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let controller: AbortController | undefined;
  function cancel() {
    revision++;
    clearTimeout(timer);
    controller?.abort();
  }
  function update() {
    const scenario = source.value;
    if (!scenario) {
      cancel();
      requestKey = undefined;
      resultContext = undefined;
      activeMode = undefined;
      lastResultByMode.clear();
      results.value = undefined;
      message.value = "";
      validationMessage.value = "";
      status.value = ESimulationStatus.Idle;
      return;
    }
    let request: ReturnType<typeof buildSimulationRequest>;
    try {
      request = buildSimulationRequest(scenario);
    } catch (error) {
      cancel();
      requestKey = undefined;
      resultContext = undefined;
      activeMode = undefined;
      lastResultByMode.clear();
      results.value = undefined;
      status.value = ESimulationStatus.Unavailable;
      message.value = "";
      validationMessage.value = error instanceof Error ? error.message : "";
      return;
    }
    validationMessage.value = "";
    const key = JSON.stringify([scenario.poolId, request]);
    // Draft settings outside the API payload must not cancel or restart a simulation.
    if (key === requestKey) return;
    cancel();
    requestKey = key;
    message.value = "";
    const context = JSON.stringify([scenario.poolId, scenario.capacity, scenario.draft.mode]);
    const mode = scenario.draft.mode;
    const delay = mode === activeMode ? 300 : 0;
    activeMode = mode;
    if (context !== resultContext) {
      const cached = lastResultByMode.get(mode);
      results.value = cached?.key === key ? cached.rows : undefined;
      resultContext = context;
    }
    const current = revision;
    status.value = ESimulationStatus.Loading;
    timer = setTimeout(async () => {
      controller = new AbortController();
      try {
        const response = await orgUnitService.simulateNodePoolFairShare(scenario.poolId, request, controller.signal);
        if (current !== revision) return;
        const rows = mapSimulationResponse(response, request.orgUnits);
        lastResultByMode.set(mode, { key, rows });
        results.value = rows;
        status.value = ESimulationStatus.Ready;
      } catch (error) {
        if (current !== revision) return;
        results.value = undefined;
        lastResultByMode.delete(mode);
        const { statusCode, response } = (error ?? {}) as {
          statusCode?: number;
          response?: { status?: number };
        };
        const code = statusCode ?? response?.status;
        const unavailable = code === 404;
        status.value = unavailable ? ESimulationStatus.Unavailable : ESimulationStatus.Error;
        message.value =
          code === 400
            ? "Simulation inputs are invalid."
            : code === 403
              ? "You’re missing permissions to simulate GPU allocation."
              : unavailable
                ? "Simulation is unavailable."
                : "Simulation failed.";
      }
    }, delay);
  }
  watch(source, update, { deep: true, immediate: true, flush: "sync" });
  onScopeDispose(cancel);
  return { results, status, message, validationMessage };
}
