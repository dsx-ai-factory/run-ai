/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { IUISuperWorkloadSpec } from "@/models/workload.model";
import type { ComputeAssetSpec } from "@/swagger-models/assets-service-client";
import { DistributedFramework, GpuRequestType, type Preemptibility } from "@/swagger-models/workloads-client";
import { legacyComputeForForm } from "@/utils/gpu-memory-compat.util/gpu-memory-compat.util";
import { resourceUtil } from "@/utils/resource.util";

export interface IComputeSummaryInput {
  groups: IComputeSummaryGroup[];
  nodePools: string[];
  preemptibility?: Preemptibility;
}

export interface IComputeSummaryGroup {
  role?: "master" | "worker" | "leader";
  unit?: "worker" | "replica" | "pod";
  // Counts include all worker pods across every distributed inference replica.
  count: number;
  min: number;
  max: number;
  elastic: boolean;
  workersPerReplica?: number;
  nodePools: string[];
  gpuType?: string;
  devices: number;
  memory: { type: "whole" } | { type: "portion"; fraction: number } | { type: "memory"; bytes: number };
  cpuCores: number;
  cpuMemoryBytes: number;
  higherGpuLimit: boolean;
  higherCpuLimit: boolean;
}

export function computeSummaryInput(spec: IUISuperWorkloadSpec, master?: IUISuperWorkloadSpec): IComputeSummaryInput {
  const groups = requestGroups(spec, master);
  return {
    groups,
    nodePools: [...new Set(groups.flatMap((group) => group.nodePools))],
    preemptibility: spec.preemptibility ?? undefined,
  };
}

// Submission inherits worker pools for an omitted master selection. Without worker pools both roles use project defaults.
export function masterPoolNames(workerPools?: string[] | null, masterPools?: string[] | null) {
  return workerPools?.length && masterPools?.length ? masterPools : (workerPools ?? []);
}

function requestGroups(spec: IUISuperWorkloadSpec, master?: IUISuperWorkloadSpec): IComputeSummaryGroup[] {
  if (spec.leader || spec.worker) {
    const replicas = spec.replicas ?? 1;
    const workers = spec.workers ?? 1;
    const leader = podGroup(spec.leader ?? {}, replicas, spec.nodePools);
    leader.role = "leader";
    leader.unit = "replica";
    if (!workers) return [leader];

    const worker = podGroup(spec.worker ?? {}, workers * replicas, spec.nodePools);
    worker.role = "worker";
    worker.unit = "replica";
    worker.workersPerReplica = workers;
    return [leader, worker];
  }

  if (spec.numWorkers != null || master) {
    const worker = podGroup(spec, spec.numWorkers ?? 1);
    worker.role = "worker";
    worker.unit = "worker";
    if (spec.distributedFramework === DistributedFramework.PyTorch) {
      worker.elastic = spec.minReplicas != null || spec.maxReplicas != null;
      worker.min = spec.minReplicas ?? worker.count;
      worker.max = spec.maxReplicas ?? worker.count;
    }
    if (!master) return [worker];

    const launcher = podGroup(master, 1, masterPoolNames(spec.nodePools, master.nodePools));
    launcher.role = "master";
    // The MPI launcher strips GPU requests at submission even when initialized from a worker preset.
    if (spec.distributedFramework === DistributedFramework.Mpi) {
      launcher.devices = 0;
      launcher.memory = { type: "whole" };
      launcher.higherGpuLimit = false;
      launcher.gpuType = undefined;
    }
    return [worker, launcher];
  }

  if (spec.autoscaling) {
    const group = podGroup(spec, spec.autoscaling.minReplicas ?? 1);
    group.unit = "replica";
    group.max = spec.autoscaling.maxReplicas ?? Math.max(1, group.min);
    return [group];
  }

  const group = podGroup(spec, spec.parallelism ?? 1);
  if (group.count > 1) group.unit = "pod";
  return [group];
}

function podGroup(spec: IUISuperWorkloadSpec, count: number, nodePools = spec.nodePools): IComputeSummaryGroup {
  const compute: ComputeAssetSpec = legacyComputeForForm(spec.compute) ?? {};
  const gpuType = spec.gpuType ?? compute.gpuType;
  // Older workspace presets encoded a whole-device count in gpuPortionRequest.
  // Respect an explicit zero when the user clears the device field.
  const portion = compute.gpuPortionRequest ?? 0;
  const legacyDevices = compute.gpuDevicesRequest == null && Number.isInteger(portion) && portion >= 1;
  const devices = compute.gpuDevicesRequest ?? (legacyDevices ? portion : 0);
  const cpuMemoryBytes = memoryBytes(compute.cpuMemoryRequest);
  let memory: IComputeSummaryGroup["memory"] = { type: "whole" };
  let higherGpuLimit = false;

  if (devices && !legacyDevices && compute.gpuRequestType === GpuRequestType.Portion) {
    memory = { type: "portion", fraction: compute.gpuPortionRequest ?? 0 };
    higherGpuLimit = (compute.gpuPortionLimit ?? 0) > memory.fraction;
  } else if (devices && compute.gpuRequestType === GpuRequestType.Memory) {
    memory = { type: "memory", bytes: memoryBytes(compute.gpuMemoryRequest) };
    higherGpuLimit = memoryBytes(compute.gpuMemoryLimit) > memory.bytes;
  }

  return {
    count,
    min: count,
    max: count,
    elastic: false,
    nodePools: nodePools ?? [],
    gpuType: gpuType && gpuType !== "any" ? gpuType : undefined,
    devices,
    memory,
    cpuCores: compute.cpuCoreRequest ?? 0,
    cpuMemoryBytes,
    higherGpuLimit,
    higherCpuLimit: memoryBytes(compute.cpuMemoryLimit) > cpuMemoryBytes,
  };
}

function memoryBytes(quantity?: string | null): number {
  if (!quantity) return 0;
  try {
    const bytes = resourceUtil.parseK8sResourceSizeToBytes(quantity);
    return Number.isFinite(bytes) && bytes > 0 ? bytes : 0;
  } catch {
    // Clearing a quantity input may temporarily leave only its suffix.
    return 0;
  }
}
