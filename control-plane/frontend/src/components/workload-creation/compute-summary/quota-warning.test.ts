/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { describe, expect, it } from "vitest";
import { ESchedulingMode } from "@/models/scheduling-mode.model";
import type { IUISuperWorkloadSpec } from "@/models/workload.model";
import { DistributedFramework, GpuRequestType, Preemptibility } from "@/swagger-models/workloads-client";
import { computeSummaryInput } from "./compute-summary-input";
import { estimateCompute, type ISubmissionQuotaPool } from "./compute-estimate";
import { quotaWarning } from "./quota-warning";

const pool: ISubmissionQuotaPool = {
  name: "gpu",
  mode: ESchedulingMode.Guaranteed,
  guaranteed: 4,
  allocated: 1,
  gpuTypes: [
    { type: "A100", totalDevices: 8, gpuMemoryBytes: 40e9 },
    { type: "H100", totalDevices: 8, gpuMemoryBytes: 80e9 },
  ],
};
const single = { compute: { gpuDevicesRequest: 1 } };
const request = { compute: { gpuDevicesRequest: 4 } };
const inference = { ...request, autoscaling: { minReplicas: 1, maxReplicas: 1 } };
const workers = { ...single, numWorkers: 4, distributedFramework: DistributedFramework.PyTorch };
const distributed = { replicas: 2, workers: 1, leader: single, worker: single };
const minReplicas = { ...single, autoscaling: { minReplicas: 4, maxReplicas: 6 } };
const maxReplicas = { ...single, autoscaling: { minReplicas: 1, maxReplicas: 6 } };
const minWorkers = { ...workers, minReplicas: 4, maxReplicas: 6 };
const maxWorkers = { ...workers, minReplicas: 1, maxReplicas: 6 };
const preemptible = Preemptibility.Preemptible;
const nonPreemptible = Preemptibility.NonPreemptible;
const capped = { limit: 4 };
const exhausted = { allocated: 5 };
const cappedExhausted = { ...capped, ...exhausted };
const noGuarantee = { guaranteed: 0, allocated: 0 };

function warning(spec: IUISuperWorkloadSpec, quota: Partial<ISubmissionQuotaPool> = {}, master?: IUISuperWorkloadSpec) {
  return quotaWarning(estimateCompute(computeSummaryInput(spec, master), [{ ...pool, ...quota }]));
}

describe("Compute Summary quota messages", () => {
  // Each row corresponds to a quota example in Component Behavior. The other 12 examples cover memory limits.
  it.each([
    [
      1,
      minReplicas,
      preemptible,
      {},
      "Minimum replicas exceed the project GPU quota. The workload will start only when all minimum replicas fit, and may be pending or preempted. To stay within quota, reduce minimum replicas or GPUs per replica (up to 3 GPUs in total).",
    ],
    [
      3,
      inference,
      preemptible,
      exhausted,
      "Requested GPUs exceed the project quota. The workload may be pending or preempted.",
    ],
    [
      5,
      inference,
      preemptible,
      {},
      "Requested GPUs exceed the project quota. The workload may be pending or preempted. To stay within quota, enter up to 3 GPUs.",
    ],
    [
      7,
      minReplicas,
      preemptible,
      capped,
      "Minimum replicas exceed the project GPU quota. The workload will start only when all minimum replicas fit, and will remain pending. To stay within quota, reduce minimum replicas or GPUs per replica (up to 3 GPUs in total).",
    ],
    [
      8,
      minReplicas,
      nonPreemptible,
      {},
      "Minimum replicas exceed the project GPU quota. Non-preemptible workloads can't use over-quota GPUs, so the workload will remain pending. To stay within quota, reduce minimum replicas or GPUs per replica (up to 3 GPUs in total) or set the workload as preemptible.",
    ],
    [
      9,
      inference,
      preemptible,
      cappedExhausted,
      "Requested GPUs exceed the project quota. The workload will remain pending.",
    ],
    [
      10,
      inference,
      nonPreemptible,
      exhausted,
      "Requested GPUs exceed the project quota. Non-preemptible workloads can't use over-quota GPUs and will remain pending. Set the workload as preemptible.",
    ],
    [
      11,
      inference,
      preemptible,
      capped,
      "Requested GPUs exceed the project quota. The workload will remain pending. To stay within quota, enter up to 3 GPUs.",
    ],
    [
      12,
      inference,
      nonPreemptible,
      {},
      "Requested GPUs exceed the project quota. Non-preemptible workloads can't use over-quota GPUs and will remain pending. To stay within quota, enter up to 3 GPUs or set the workload as preemptible.",
    ],
    [
      13,
      maxReplicas,
      preemptible,
      {},
      "Maximum replicas exceed the project GPU quota. Additional replicas may be pending or preempted. To stay within quota, enter up to 3 replicas.",
    ],
    [
      14,
      maxReplicas,
      nonPreemptible,
      {},
      "Maximum replicas exceed the project GPU quota. Non-preemptible workloads can't use over-quota GPUs, so additional replicas will remain pending. To stay within quota, enter up to 3 replicas or set the workload as preemptible.",
    ],
    [
      15,
      maxReplicas,
      preemptible,
      capped,
      "Maximum replicas exceed the project GPU quota. Additional replicas will remain pending. To stay within quota, enter up to 3 replicas.",
    ],
    [
      16,
      inference,
      nonPreemptible,
      noGuarantee,
      "The project has no guaranteed quota in the selected node pools. The workload will remain pending. Select node pools with guaranteed quota or set the workload as preemptible.",
    ],
    [
      17,
      inference,
      preemptible,
      noGuarantee,
      "The project has no guaranteed quota in the selected node pools. The workload may be pending or preempted.",
    ],
    [
      18,
      inference,
      nonPreemptible,
      cappedExhausted,
      "Requested GPUs exceed the project quota. Non-preemptible workloads can't use over-quota GPUs and will remain pending. To stay within quota, enter up to 0 GPUs.",
    ],
    [
      19,
      maxReplicas,
      nonPreemptible,
      capped,
      "Maximum replicas exceed the project GPU quota. Non-preemptible workloads can't use over-quota GPUs, so additional replicas will remain pending. To stay within quota, enter up to 3 replicas or set the workload as preemptible.",
    ],
    [
      20,
      inference,
      preemptible,
      capped,
      "Requested GPUs exceed the project quota. The workload will remain pending. To stay within quota, enter up to 3 GPUs.",
    ],
    [
      21,
      minReplicas,
      nonPreemptible,
      capped,
      "Minimum replicas exceed the project GPU quota. Non-preemptible workloads can't use over-quota GPUs, so the workload will remain pending. To stay within quota, reduce minimum replicas or GPUs per replica (up to 3 GPUs in total).",
    ],
    [
      24,
      request,
      preemptible,
      exhausted,
      "Requested GPUs exceed the project quota. The workload may be pending or preempted.",
    ],
    [
      25,
      request,
      nonPreemptible,
      exhausted,
      "Requested GPUs exceed the project quota. Non-preemptible workloads can't use over-quota GPUs and will remain pending. Set the workload as preemptible.",
    ],
    [
      26,
      request,
      nonPreemptible,
      cappedExhausted,
      "Requested GPUs exceed the project quota. The workload will remain pending.",
    ],
    [
      27,
      request,
      preemptible,
      {},
      "Requested GPUs exceed the project quota. The workload may be pending or preempted. To stay within quota, enter up to 3 GPUs.",
    ],
    [
      28,
      request,
      nonPreemptible,
      {},
      "Requested GPUs exceed the project quota. Non-preemptible workloads can't use over-quota GPUs and will remain pending. To stay within quota, enter up to 3 GPUs or set the workload as preemptible.",
    ],
    [
      30,
      request,
      nonPreemptible,
      noGuarantee,
      "The project has no guaranteed quota in the selected node pools. The workload will remain pending. Select node pools with guaranteed quota or set the workload as preemptible.",
    ],
    [
      31,
      request,
      preemptible,
      noGuarantee,
      "The project has no guaranteed quota in the selected node pools. The workload may be pending or preempted.",
    ],
    [
      32,
      request,
      preemptible,
      capped,
      "Requested GPUs exceed the project quota. The workload will remain pending. To stay within quota, enter up to 3 GPUs.",
    ],
    [
      33,
      request,
      nonPreemptible,
      capped,
      "Requested GPUs exceed the project quota. The workload will remain pending. To stay within quota, enter up to 3 GPUs.",
    ],
    [
      34,
      request,
      preemptible,
      cappedExhausted,
      "Requested GPUs exceed the project quota. The workload will remain pending.",
    ],
    [
      36,
      workers,
      preemptible,
      exhausted,
      "Requested GPUs exceed the project quota. The workload will be scheduled only when all its pods fit, and may be pending or preempted.",
    ],
    [
      38,
      workers,
      preemptible,
      {},
      "Requested GPUs exceed the project quota. The workload will be scheduled only when all its pods fit, and may be pending or preempted. To stay within quota, reduce workers or GPUs per pod (up to 3 GPUs in total).",
    ],
    [
      40,
      workers,
      preemptible,
      cappedExhausted,
      "Requested GPUs exceed the project quota. The workload will be scheduled only when all its pods fit, and will remain pending.",
    ],
    [
      41,
      workers,
      nonPreemptible,
      exhausted,
      "Requested GPUs exceed the project quota. Non-preemptible workloads can't use over-quota GPUs, so the workload will remain pending. Set the workload as preemptible.",
    ],
    [
      42,
      workers,
      preemptible,
      capped,
      "Requested GPUs exceed the project quota. The workload is scheduled only when all its pods fit, and will remain pending. To stay within quota, reduce workers or GPUs per pod (up to 3 GPUs in total).",
    ],
    [
      43,
      workers,
      nonPreemptible,
      {},
      "Requested GPUs exceed the project quota. Non-preemptible workloads can't use over-quota GPUs, so the workload will remain pending. To stay within quota, reduce workers or GPUs per pod (up to 3 GPUs in total) or set the workload as preemptible.",
    ],
    [
      44,
      workers,
      nonPreemptible,
      noGuarantee,
      "The project has no guaranteed quota in the selected node pools. The workload will remain pending. Select node pools with guaranteed quota or set the workload as preemptible.",
    ],
    [
      45,
      workers,
      preemptible,
      noGuarantee,
      "The project has no guaranteed quota in the selected node pools. The workload may be pending or preempted.",
    ],
    [
      46,
      minWorkers,
      preemptible,
      {},
      "Minimum workers exceed the project GPU quota. The workload will start only when all minimum workers fit, and may be pending or preempted. To stay within quota, reduce minimum workers or GPUs per pod (up to 3 GPUs in total).",
    ],
    [
      47,
      minWorkers,
      preemptible,
      capped,
      "Minimum workers exceed the project GPU quota. The workload will start only when all minimum workers fit, and will remain pending. To stay within quota, reduce minimum workers or GPUs per pod (up to 3 GPUs in total).",
    ],
    [
      48,
      minWorkers,
      nonPreemptible,
      {},
      "Minimum workers exceed the project GPU quota. Non-preemptible workloads can't use over-quota GPUs, so the workload will remain pending. To stay within quota, reduce minimum workers or GPUs per pod (up to 3 GPUs in total) or set the workload as preemptible.",
    ],
    [
      49,
      maxWorkers,
      preemptible,
      {},
      "Maximum workers exceed the project GPU quota. Additional workers may be pending or preempted. To stay within quota, enter up to 3 workers.",
    ],
    [
      50,
      maxWorkers,
      preemptible,
      capped,
      "Maximum workers exceed the project GPU quota. Additional workers will remain pending. To stay within quota, enter up to 3 workers.",
    ],
    [
      51,
      maxWorkers,
      nonPreemptible,
      {},
      "Maximum workers exceed the project GPU quota. Non-preemptible workloads can't use over-quota GPUs, so additional workers will remain pending. To stay within quota, enter up to 3 workers or set the workload as preemptible.",
    ],
    [
      52,
      minWorkers,
      nonPreemptible,
      capped,
      "Minimum workers exceed the project GPU quota. The workload starts only when all minimum workers fit, and will remain pending. To stay within quota, reduce minimum workers or GPUs per pod (up to 3 GPUs in total).",
    ],
    [
      53,
      workers,
      nonPreemptible,
      capped,
      "Requested GPUs exceed the project quota. The workload is scheduled only when all its pods fit, and will remain pending. To stay within quota, reduce workers or GPUs per pod (up to 3 GPUs in total).",
    ],
    [
      54,
      workers,
      nonPreemptible,
      cappedExhausted,
      "Requested GPUs exceed the project quota. The workload will be scheduled only when all its pods fit, and will remain pending.",
    ],
    [
      55,
      maxWorkers,
      nonPreemptible,
      capped,
      "Maximum workers exceed the project GPU quota. Additional workers will remain pending. To stay within quota, enter up to 3 workers.",
    ],
    [
      57,
      distributed,
      preemptible,
      exhausted,
      "Requested GPUs exceed the project quota. A replica is scheduled only when all its pods fit. Replicas over quota may be pending or preempted.",
    ],
    [
      59,
      distributed,
      preemptible,
      {},
      "Requested GPUs exceed the project quota. A replica is scheduled only when all its pods fit. Replicas over quota may be pending or preempted. To stay within quota, reduce replicas, workers or GPUs per pod (up to 3 GPUs in total).",
    ],
    [
      61,
      distributed,
      preemptible,
      cappedExhausted,
      "Requested GPUs exceed the project quota. A replica is scheduled only when all its pods fit. Replicas over quota will remain pending.",
    ],
    [
      62,
      distributed,
      nonPreemptible,
      exhausted,
      "Requested GPUs exceed the project quota. Non-preemptible workloads can't use over-quota GPUs, so replicas over quota will remain pending. Set the workload as preemptible.",
    ],
    [
      63,
      distributed,
      preemptible,
      capped,
      "Requested GPUs exceed the project quota. A replica is scheduled only when all its pods fit. Replicas over quota will remain pending. To stay within quota, reduce replicas, workers or GPUs per pod (up to 3 GPUs in total).",
    ],
    [
      64,
      distributed,
      nonPreemptible,
      {},
      "Requested GPUs exceed the project quota. Non-preemptible workloads can't use over-quota GPUs, so replicas over quota will remain pending. To stay within quota, reduce replicas, workers or GPUs per pod (up to 3 GPUs in total) or set the workload as preemptible.",
    ],
    [
      65,
      distributed,
      nonPreemptible,
      noGuarantee,
      "The project has no guaranteed quota in the selected node pools. The workload will stay pending. Select node pools with guaranteed quota or set the workload as preemptible.",
    ],
    [
      66,
      distributed,
      preemptible,
      noGuarantee,
      "The project has no guaranteed quota in the selected node pools. The workload may be pending or preempted.",
    ],
    [
      67,
      distributed,
      nonPreemptible,
      capped,
      "Requested GPUs exceed the project quota. The workload will remain pending/Initializing. To stay within quota, reduce replicas, workers or GPUs per pod (up to 3 GPUs in total).",
    ],
    [
      68,
      distributed,
      nonPreemptible,
      cappedExhausted,
      "Requested GPUs exceed the project quota. A replica is scheduled only when all its pods fit. Replicas over quota will remain pending.",
    ],
  ] as const)("matches case %s", (_, spec, preemptibility, quota, expected) => {
    expect(warning({ ...spec, preemptibility }, quota)).toBe(expected);
  });

  it.each([0, 2, 3])("uses the actual remaining budget with %i GPUs allocated", (allocated) => {
    const amount = 4 - allocated;
    expect(
      warning(
        { ...inference, compute: { gpuDevicesRequest: 5 }, preemptibility: nonPreemptible },
        { allocated, limit: 4 },
      ),
    ).toBe(
      `Requested GPUs exceed the project quota. The workload will remain pending. To stay within quota, enter up to ${amount} ${amount === 1 ? "GPU" : "GPUs"}.`,
    );
    expect(warning({ ...maxReplicas, preemptibility: nonPreemptible }, { allocated, limit: 4 })).toBe(
      `Maximum replicas exceed the project GPU quota. Non-preemptible workloads can't use over-quota GPUs, so additional replicas will remain pending. To stay within quota, enter up to ${amount} ${amount === 1 ? "replica" : "replicas"} or set the workload as preemptible.`,
    );
    expect(warning({ ...distributed, replicas: 3, preemptibility: nonPreemptible }, { allocated, limit: 4 })).toBe(
      `Requested GPUs exceed the project quota. The workload will remain pending/Initializing. To stay within quota, reduce replicas, workers or GPUs per pod (up to ${amount} ${amount === 1 ? "GPU" : "GPUs"} in total).`,
    );
  });

  it("accounts for the master and floors a fractional worker budget", () => {
    expect(warning(maxWorkers, { allocated: 1.25 }, single)).toBe(
      "Maximum workers exceed the project GPU quota. Additional workers may be pending or preempted. To stay within quota, enter up to 1 worker.",
    );
    expect(warning(request, { allocated: 3.5000111 })).toContain("up to 0.499988 GPUs.");
  });

  it("uses an in-use warning only for the documented autoscaling combinations", () => {
    const scaleToZero = { ...single, autoscaling: { minReplicas: 0, maxReplicas: 1 } };
    expect(warning(scaleToZero, exhausted)).toBeUndefined();
    expect(warning({ ...scaleToZero, preemptibility: nonPreemptible }, exhausted)).toBe(
      "Requested GPUs exceed the project quota. Non-preemptible workloads can't use over-quota GPUs and will remain pending. Set the workload as preemptible.",
    );
    expect(warning(scaleToZero, cappedExhausted)).toBe(
      "Requested GPUs exceed the project quota. The workload will remain pending.",
    );
    expect(warning({ ...scaleToZero, preemptibility: nonPreemptible }, cappedExhausted)).toContain(
      "enter up to 0 GPUs.",
    );
  });

  it("keeps a normal quota warning without appending a separate hard-limit prediction", () => {
    expect(warning({ ...maxReplicas, autoscaling: { minReplicas: 4, maxReplicas: 8 } }, { limit: 5 })).toBe(
      "Minimum replicas exceed the project GPU quota. The workload will start only when all minimum replicas fit, and may be pending or preempted. To stay within quota, reduce minimum replicas or GPUs per replica (up to 3 GPUs in total).",
    );
    expect(warning({ ...workers, preemptibility: nonPreemptible }, { ...noGuarantee, limit: 2 })).toBe(
      "The project has no guaranteed quota in the selected node pools. The workload will remain pending. Select node pools with guaranteed quota or set the workload as preemptible.",
    );
  });
});

describe("fully used positive guarantee", () => {
  const full = { allocated: 4, limit: 4 };

  it("keeps the pending warning without recommending zero GPUs", () => {
    const spec = { ...single, preemptibility: nonPreemptible };
    expect(warning(spec, full)).toBe("Requested GPUs exceed the project quota. The workload will remain pending.");
    expect(warning({ ...inference, preemptibility: nonPreemptible }, full)).toBe(warning(spec, full));
    expect(warning({ ...spec, compute: { gpuDevicesRequest: 2 } }, { ...full, allocated: 3 })).toContain("up to 1 GPU.");
  });

  it("keeps the preemptible outcome and skips numeric advice for scaling", () => {
    expect(warning({ ...maxReplicas, preemptibility: preemptible }, { allocated: 4 })).toBe(
      "Requested GPUs exceed the project quota. The workload may be pending or preempted.",
    );
    expect(warning({ ...maxWorkers, preemptibility: nonPreemptible }, full)).toBe(
      "Requested GPUs exceed the project quota. The workload is scheduled only when all its pods fit, and will remain pending.",
    );
    expect(warning({}, full)).toBeUndefined();
  });
});

describe("states without a quota message", () => {
  it("does not infer a missing GPU type from incomplete inventory, Any, or insufficient capacity", () => {
    const named = { ...single, gpuType: "H100" };
    expect(warning(named, { gpuTypes: undefined })).toBeUndefined();
    expect(warning({ ...named, nodePools: ["gpu", "unknown"], gpuType: "T4" })).toBeUndefined();
    expect(warning({ ...single, gpuType: "any" }, { gpuTypes: [] })).toBeUndefined();
    expect(warning({ gpuType: "T4", compute: { gpuDevicesRequest: 0 } })).toBeUndefined();
    expect(
      warning({ ...named, compute: { gpuDevicesRequest: 2 } }, { gpuTypes: [{ type: "H100", totalDevices: 1 }] }),
    ).toBeUndefined();
  });

  it("stays silent for CPU only, unknown capacity, missing guarantees and exact fits", () => {
    expect(warning({}, noGuarantee)).toBeUndefined();
    expect(warning(request, { guaranteed: undefined })).toBeUndefined();
    expect(
      warning(
        { ...request, compute: { ...request.compute, gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: "30G" } },
        { gpuTypes: undefined },
      ),
    ).toBeUndefined();
    expect(warning(request, { allocated: 0 })).toBeUndefined();
    expect(
      warning(
        { compute: { gpuDevicesRequest: 1, gpuRequestType: GpuRequestType.Portion, gpuPortionRequest: 0.1 } },
        { allocated: 0.2, guaranteed: 0.3, limit: 0.3 },
      ),
    ).toBeUndefined();
  });

  it.each([request, workers, distributed, minReplicas, maxReplicas, minWorkers, maxWorkers])(
    "does not replace missing usage with a hard-limit warning for %j",
    (spec) => {
      expect(warning(spec, { allocated: undefined, guaranteed: 1, limit: 2 })).toBeUndefined();
      expect(warning(spec, { allocated: undefined, guaranteed: 2 })).toBeUndefined();
    },
  );

  it("does not infer a warning when GPU models disagree on whether a request or a minimum fits", () => {
    const compute = { gpuDevicesRequest: 2, gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: "30G" };
    const quota = { guaranteed: 1, allocated: 0, limit: 4 };
    for (const preemptibility of [preemptible, nonPreemptible]) {
      const spec = { compute, preemptibility };
      expect(warning(spec, quota)).toBeUndefined();
      expect(warning({ ...spec, autoscaling: { minReplicas: 1, maxReplicas: 3 } }, quota)).toBeUndefined();
      expect(warning({ ...spec, gpuType: "H100" }, quota)).toBeUndefined();
      expect(warning({ ...spec, gpuType: "A100" }, quota)).toContain("exceed the project quota.");
      expect(warning(spec, { ...quota, guaranteed: 0.5 })).toContain("up to 0.5 GPUs");
    }
    expect(
      warning({ compute, autoscaling: { minReplicas: 1, maxReplicas: 5 } }, { guaranteed: 2, allocated: 0 }),
    ).toBeUndefined();
  });

  it("does not invent a zero budget for an unrepresentable remainder", () => {
    expect(warning(single, { allocated: 3.99999999 })).toBeUndefined();
  });

  it("does not replace a zero count with a custom scaling remedy", () => {
    expect(warning({ ...request, autoscaling: { minReplicas: 0, maxReplicas: 2 } })).toBeUndefined();
  });

  it("ignores a role-specific ceiling when the aggregate fits, including an unknown master", () => {
    const pools = [
      { ...pool, name: "worker", guaranteed: 1, allocated: 0, limit: 1 },
      { ...pool, name: "master", guaranteed: 8, allocated: 0, limit: 8 },
    ];
    const spec = { ...maxWorkers, nodePools: ["worker"] };
    const master = { ...single, nodePools: ["master"] };
    const estimate = estimateCompute(computeSummaryInput(spec, master), pools);
    expect(estimate.max?.high).toBe(7);
    expect(estimate.quota?.guaranteed).toBe(9);
    expect(quotaWarning(estimate)).toBeUndefined();
    expect(
      quotaWarning(
        estimateCompute(computeSummaryInput(spec, master), [pools[0], { ...pools[1], guaranteed: undefined }]),
      ),
    ).toBeUndefined();
  });

  it("does not warn against the other role's quota if no node fits the worker device count", () => {
    const spec = { ...distributed, worker: { compute: { gpuDevicesRequest: 9 } } };
    expect(warning(spec, { guaranteed: 1 })).toBeUndefined();
    expect(warning(spec, noGuarantee)).toBeUndefined();
  });
});
