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
import { canSetPreemptible, quotaWarning } from "./quota-warning";

const pool: ISubmissionQuotaPool = {
  name: "pool",
  mode: ESchedulingMode.Guaranteed,
  guaranteed: 4,
  allocated: 1,
  gpuTypes: [
    { type: "A100", totalDevices: 8, gpuMemoryBytes: 40e9 },
    { type: "A100", totalDevices: 8, gpuMemoryBytes: 80e9 },
  ],
};
const single = { compute: { gpuDevicesRequest: 1 } };
const request = { compute: { gpuDevicesRequest: 4 } };
const distributed = { replicas: 2, workers: 2, leader: single, worker: single };
const nonPreemptible = { preemptibility: Preemptibility.NonPreemptible };

function warning(spec: IUISuperWorkloadSpec, quota: Partial<ISubmissionQuotaPool> = {}, master?: IUISuperWorkloadSpec) {
  return quotaWarning(estimateCompute(computeSummaryInput(spec, master), [{ ...pool, ...quota }]), true);
}

describe("preemptibility control", () => {
  it("requires a visible, editable control with the preemptible option available", () => {
    expect(canSetPreemptible(false)).toBe(false);
    expect(canSetPreemptible(true, { blocked: true })).toBe(false);
    expect(canSetPreemptible(true, { canEdit: false })).toBe(false);
    expect(canSetPreemptible(true, { options: [{ value: Preemptibility.NonPreemptible }] })).toBe(false);
    expect(canSetPreemptible(true, { options: [{ value: Preemptibility.SemiPreemptible }] })).toBe(false);
    expect(canSetPreemptible(true, { options: [{ value: Preemptibility.Preemptible }] })).toBe(true);
    expect(canSetPreemptible(true, { options: [] })).toBe(true);
    expect(canSetPreemptible(true)).toBe(true);
  });
});

describe("project quota warnings", () => {
  it("does not warn for a CPU-only workload or unavailable quota and memory data", () => {
    expect(warning({}, { guaranteed: 0 })).toBeUndefined();
    expect(warning(request, { guaranteed: undefined })).toBeUndefined();
    expect(warning(request, { allocated: undefined })).toBeUndefined();
    expect(warning(request, { guaranteed: 0, allocated: undefined })).toContain("no guaranteed quota");
    expect(
      warning(
        { compute: { ...request.compute, gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: "30G" } },
        { gpuTypes: undefined },
      ),
    ).toBeUndefined();
  });

  it("warns about a hard limit without assuming how much quota is in use", () => {
    const missingUsage = { allocated: undefined, limit: 4 };
    expect(warning({ compute: { gpuDevicesRequest: 5 } }, missingUsage)).toContain(
      "Requested GPUs exceed the project GPU limit",
    );
    expect(warning(request, missingUsage)).toBeUndefined();
    expect(warning(request, { ...missingUsage, guaranteed: 2 })).toContain("Requested GPUs exceed the project quota");
    const variable = { compute: { ...request.compute, gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: "30G" } };
    expect(warning(variable, { ...missingUsage, guaranteed: 2, limit: 2 })).toContain("may exceed the project quota");
  });

  it("warns above a known guarantee without suggesting a budget from unknown usage", () => {
    const missing = { guaranteed: 2, allocated: undefined };
    const fixed = warning({ compute: { gpuDevicesRequest: 5 } }, missing);
    expect(fixed).toContain("Requested GPUs exceed the project quota");
    expect(fixed).not.toContain("up to");
    const scaled = (minReplicas: number) =>
      warning({ ...single, autoscaling: { minReplicas, maxReplicas: 5 } }, missing);
    expect(scaled(2)).toContain("Maximum replicas exceed");
    expect(scaled(2)).not.toContain("up to");
    expect(scaled(3)).toContain("Minimum replicas exceed");
    expect(scaled(3)).not.toContain("up to");
    expect(warning(single, missing)).toBeUndefined();
  });

  it.each([0, 1])("keeps a model-dependent hard limit conditional with %i guaranteed GPUs", (guaranteed) => {
    const compute = { gpuDevicesRequest: 4, gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: "30G" };
    const missing = { guaranteed, allocated: undefined };
    // A 30 GB request on four 40 or 80 GB cards needs between 1.5 and 3 GPUs.
    for (const limit of [1.5, 2]) {
      const message = warning({ compute }, { ...missing, limit });
      expect(message).toContain("GPU model");
      expect(message).not.toContain("will remain pending");
      expect(message).not.toContain("up to");
    }
    expect(warning({ compute }, { ...missing, limit: 1 })).toContain("exceed the project GPU limit");
    expect(warning({ compute }, { ...missing, limit: 3 })).toContain("may be pending or preempted");
  });

  it.each([undefined, 0])(
    "keeps a non-preemptible request pending without a guarantee when allocated is %s",
    (allocated) => {
      const compute = { gpuDevicesRequest: 4, gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: "30G" };
      const quota = { guaranteed: 0, limit: 2, allocated };
      expect(warning({ compute, ...nonPreemptible }, quota)).toBe(
        "The project has no guaranteed quota in the selected node pools. The workload will remain pending. Select node pools with guaranteed quota.",
      );
      expect(warning({ compute, preemptibility: Preemptibility.Preemptible }, quota)).toContain("GPU model");
    },
  );

  it.each([1, 4])(
    "qualifies a pending outcome when the cheapest placement fits the remaining guarantee at limit %i",
    (limit) => {
      const compute = { gpuDevicesRequest: 2, gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: "30G" };
      const spec = { compute, ...nonPreemptible };
      const quota = { guaranteed: 1, allocated: 0, limit };
      const message = warning(spec, quota);
      expect(message).toContain("GPU model");
      expect(message).not.toContain("will remain pending");
      expect(warning(spec, { ...quota, allocated: 0.25 })).toContain("GPU model");
      expect(warning(spec, { ...quota, allocated: 0.5 })).toContain("will remain pending");
      expect(warning(spec, { ...quota, guaranteed: 1.5, limit: 4 })).toBeUndefined();
      const scaled = { ...spec, autoscaling: { minReplicas: 1, maxReplicas: 3 } };
      expect(warning(scaled, quota)).toContain("Maximum replicas exceed");
      expect(warning(scaled, quota)).not.toContain("Minimum replicas exceed");
    },
  );

  it("checks the cheapest startup and maximum separately when memory varies by card", () => {
    const compute = { gpuDevicesRequest: 4, gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: "30G" };
    const scaled = (minReplicas: number, maxReplicas: number, limit: number) =>
      warning({ compute, autoscaling: { minReplicas, maxReplicas } }, { guaranteed: 1, allocated: undefined, limit });
    expect(scaled(0, 2, 1)).toContain("Requested GPUs exceed the project GPU limit");
    expect(scaled(1, 2, 4)).toContain("GPU model");
    expect(scaled(1, 3, 4)).toContain("prevents scaling to the maximum");
    expect(scaled(1, 2, 4)).not.toContain("up to");
    const partial = warning(
      { compute: { ...compute, gpuDevicesRequest: 1 }, autoscaling: { minReplicas: 2, maxReplicas: 4 } },
      { guaranteed: 1, allocated: undefined, limit: 4 },
    );
    expect(partial).toContain("Maximum replicas exceed");
    expect(partial).toContain("GPU model");
    expect(partial).not.toContain("Minimum replicas exceed");
  });

  it("distinguishes an impossible maximum from an impossible start when usage is missing", () => {
    const missingUsage = { allocated: undefined, limit: 4 };
    const scaled = (minReplicas: number) =>
      warning({ ...single, autoscaling: { minReplicas, maxReplicas: 6 } }, missingUsage);
    expect(scaled(2)).toContain("prevents scaling to the maximum");
    expect(scaled(5)).toContain("Requested GPUs exceed the project GPU limit");
  });

  it("allows possible over-quota use when a finite limit has no allocation data", () => {
    const missing = { guaranteed: 0, allocated: undefined, limit: 4 };
    const two = { compute: { gpuDevicesRequest: 2 } };
    expect(warning(two, missing)).toContain("may be pending or preempted");
    expect(warning({ ...two, ...nonPreemptible }, missing)).toContain("will remain pending");
    expect(warning(request, { ...missing, guaranteed: 2 })).toContain("may be pending or preempted");
    expect(warning(request, { ...missing, guaranteed: 2 })).not.toContain("up to");
  });

  it("uses all known allocation as a lower bound when one pool is unavailable", () => {
    const pools = [
      { ...pool, guaranteed: 2, limit: 3 },
      { ...pool, mode: ESchedulingMode.Ranked, name: "other", guaranteed: 0, allocated: 1, limit: 2 },
      { ...pool, mode: ESchedulingMode.Proportional, name: "missing", guaranteed: 0, allocated: undefined, limit: 0 },
    ];
    const message = (gpuDevicesRequest: number) =>
      quotaWarning(estimateCompute(computeSummaryInput({ compute: { gpuDevicesRequest } }), pools), true);
    expect(message(3)).toContain("may be pending or preempted");
    expect(message(4)).toContain("will remain pending");
  });

  it.each([ESchedulingMode.Ranked, ESchedulingMode.Proportional])(
    "keeps %s usage out of the guarantee but counts it against the hard limit",
    (mode) => {
      const pools = [
        { ...pool, limit: 4 },
        { ...pool, name: "other", mode, guaranteed: 0, allocated: 4, limit: 4 },
      ];
      const input = computeSummaryInput({ compute: { gpuDevicesRequest: 3 } });
      expect(quotaWarning(estimateCompute(input, pools), true)).toBeUndefined();

      const larger = computeSummaryInput({ ...request, ...nonPreemptible });
      expect(quotaWarning(estimateCompute(larger, pools), true)).toContain("will remain pending");
      expect(quotaWarning(estimateCompute(larger, pools), true)).not.toContain("set the workload as preemptible");
      pools[1].allocated = 3;
      expect(quotaWarning(estimateCompute(larger, pools), true)).toContain("set the workload as preemptible");
    },
  );

  it("respects exact headroom including floating point noise in fractional requests", () => {
    expect(warning({ ...single, autoscaling: { minReplicas: 1, maxReplicas: 3 } })).toBeUndefined();
    expect(
      warning(
        { compute: { gpuDevicesRequest: 3, gpuRequestType: GpuRequestType.Portion, gpuPortionRequest: 0.1 } },
        { guaranteed: 0.3, allocated: 0 },
      ),
    ).toBeUndefined();
  });

  it("warns when only the high end of the memory estimate exceeds the available amount", () => {
    const message = warning({
      compute: { gpuDevicesRequest: 4, gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: "40G" },
    });
    expect(message).toContain("Requested GPUs exceed the project quota");
    expect(message).toContain("up to 3 GPUs");
  });

  it.each([
    [single, "The workload may be pending or preempted"],
    [{ ...single, autoscaling: { minReplicas: 0, maxReplicas: 4 } }, "Replicas may be pending or preempted"],
    [distributed, "Each replica starts only when all its pods fit"],
    [{ ...single, ...nonPreemptible }, "Select node pools with guaranteed quota or set the workload as preemptible"],
  ] as const)("explains zero guarantees for %j", (spec, outcome) => {
    const message = warning(spec, { guaranteed: 0, allocated: 0 });
    expect(message).toContain("no guaranteed quota");
    expect(message).toContain(outcome);
  });

  it.each([Preemptibility.Preemptible, Preemptibility.NonPreemptible])(
    "does not offer a preemptibility switch at a hard limit (%s)",
    (preemptibility) => {
      const message = warning({ ...request, preemptibility }, { limit: 4 });
      expect(message).toContain("will remain pending");
      expect(message).not.toContain("set the workload as preemptible");
    },
  );

  it.each([Preemptibility.Preemptible, Preemptibility.NonPreemptible])(
    "only recommends bursting when the next replica fits the remaining limit (%s)",
    (preemptibility) => {
      const spec = { ...single, preemptibility, autoscaling: { minReplicas: 0, maxReplicas: 1 } };
      for (const limit of [4, 5, 5.5]) {
        const pending = warning(spec, { allocated: 5, limit });
        expect(pending).toContain("will remain pending");
        expect(pending).not.toMatch(/set the workload as preemptible|may be pending or preempted/i);
        if (limit === 4 && preemptibility === Preemptibility.NonPreemptible) expect(pending).toContain("up to 0 GPUs");
        else expect(pending).not.toContain("up to");
      }
      const recovered = warning(spec, { allocated: 5, limit: 6 });
      expect(recovered?.toLowerCase()).toContain(
        preemptibility === Preemptibility.Preemptible
          ? "may be pending or preempted"
          : "set the workload as preemptible",
      );
    },
  );

  it("distinguishes temporary usage from a permanent maximum", () => {
    const spec = { ...single, autoscaling: { minReplicas: 1, maxReplicas: 3 } };
    const message = warning(spec, { guaranteed: 4, allocated: 3, limit: 5 });
    expect(message).toContain("will remain pending");
    expect(message).not.toContain("limit prevents scaling");
  });

  it("does not offer unused burst capacity when current allocations fill a zero-guarantee pool", () => {
    const message = warning({ ...single, ...nonPreemptible }, { guaranteed: 0, allocated: 1, limit: 1 });
    expect(message).toContain("will remain pending");
    expect(message).not.toContain("set the workload as preemptible");
  });

  it("does not offer burst capacity beyond a finite project limit", () => {
    expect(warning({ ...single, ...nonPreemptible }, { guaranteed: 0, allocated: 0, limit: 0 })).not.toContain(
      "set the workload as preemptible",
    );
    expect(warning({ ...request, ...nonPreemptible }, { guaranteed: 1, limit: 2 })).toContain("will remain pending");
    expect(warning({ ...request, ...nonPreemptible }, { guaranteed: 1, limit: 2 })).not.toContain(
      "set the workload as preemptible",
    );
  });

  it.each([Preemptibility.Preemptible, Preemptibility.NonPreemptible])(
    "does not suggest bursting beyond a finite limit with no guarantee (%s)",
    (preemptibility) => {
      const message = warning({ ...request, preemptibility }, { guaranteed: 0, allocated: 0, limit: 2 });
      expect(message).toContain("will remain pending");
      expect(message).not.toContain("set the workload as preemptible");
      expect(message).not.toContain("may be pending or preempted");
    },
  );

  it.each([0, 1])("distinguishes a startable minimum from a capped maximum with %i guaranteed", (guaranteed) => {
    const spec = { ...single, autoscaling: { minReplicas: 2, maxReplicas: 5 } };
    const quota = { guaranteed, limit: 2, allocated: 0 };
    const message = warning(spec, quota);
    expect(message).toContain("may be pending or preempted");
    expect(message).toContain("limit prevents scaling to the maximum");
    const nonPreemptibleMessage = warning({ ...spec, ...nonPreemptible }, quota);
    expect(nonPreemptibleMessage).toContain("set the workload as preemptible");
    expect(nonPreemptibleMessage).toContain("limit prevents scaling to the maximum");
  });

  it("does not recommend a switch for a capped maximum when the minimum already fits the guarantee", () => {
    const spec = { ...single, ...nonPreemptible, autoscaling: { minReplicas: 1, maxReplicas: 5 } };
    const message = warning(spec, { guaranteed: 1, allocated: 0, limit: 2 });
    expect(message).toContain("Maximum replicas exceed");
    expect(message).toContain("limit prevents scaling to the maximum");
    expect(message).not.toContain("set the workload as preemptible");
    expect(message).toContain("up to 1 replica.");
  });

  it("checks the first replica against the limit when the minimum is zero", () => {
    const spec = { ...request, ...nonPreemptible, autoscaling: { minReplicas: 0, maxReplicas: 3 } };
    const message = warning(spec, { guaranteed: 0, allocated: 0, limit: 2 });
    expect(message).toContain("will remain pending");
    expect(message).not.toContain("set the workload as preemptible");
  });

  it("warns about maximum replicas when other workloads have exceeded quota and the minimum is zero", () => {
    const spec = { ...single, autoscaling: { minReplicas: 0, maxReplicas: 2 } };
    const message = warning(spec, { guaranteed: 1, allocated: 2 });
    expect(message).toContain("Maximum replicas exceed");
    expect(message).not.toContain("up to");
  });

  it.each([1, 5])("keeps the capped inference wording when usage exceeds the guarantee and max is %i", (maxReplicas) => {
    const spec = { ...request, ...nonPreemptible, autoscaling: { minReplicas: 1, maxReplicas } };
    expect(warning(spec, { allocated: 5, limit: 4 })).toBe(
      "Requested GPUs exceed the project quota. Non-preemptible workloads can't use over-quota GPUs and will remain pending. To stay within quota, enter up to 0 GPUs.",
    );
    expect(warning({ ...request, ...nonPreemptible }, { allocated: 5, limit: 4 })).toBe(
      "Requested GPUs exceed the project quota. The workload will remain pending.",
    );
  });

  it("uses the capped non-preemptible replica wording and the current replica or GPU budget", () => {
    const spec = (minReplicas: number) => ({
      ...single,
      ...nonPreemptible,
      autoscaling: { minReplicas, maxReplicas: 6 },
    });
    for (const allocated of [1, 2]) {
      const quota = { allocated, limit: 4 };
      expect(warning(spec(1), quota)).toBe(
        `Maximum replicas exceed the project GPU quota. Non-preemptible workloads can't use over-quota GPUs, so additional replicas will remain pending. To stay within quota, enter up to ${4 - allocated} replicas or set the workload as preemptible.`,
      );
      expect(warning(spec(4), quota)).toBe(
        `Minimum replicas exceed the project GPU quota. Non-preemptible workloads can't use over-quota GPUs, so the workload will remain pending. To stay within quota, reduce minimum replicas or GPUs per replica (up to ${4 - allocated} GPUs in total).`,
      );
    }
  });

  it("allows a fractional request exactly at the project limit despite floating point noise", () => {
    const spec = {
      ...nonPreemptible,
      compute: { gpuDevicesRequest: 3, gpuRequestType: GpuRequestType.Portion, gpuPortionRequest: 0.1 },
    };
    expect(warning(spec, { guaranteed: 0, allocated: 0, limit: 0.3 })).toContain("set the workload as preemptible");
  });

  it("counts the master against the startup limit and uses a singular GPU budget", () => {
    const spec = {
      ...single,
      ...nonPreemptible,
      distributedFramework: DistributedFramework.PyTorch,
      numWorkers: 2,
      minReplicas: 2,
      maxReplicas: 4,
    };
    const quota = { guaranteed: 1, allocated: 0, limit: 2 };
    const message = warning(spec, quota, single);
    expect(message).toContain("Minimum workers exceed");
    expect(message).toContain("up to 1 GPU in total");
    expect(message).not.toContain("set the workload as preemptible");
    expect(warning(spec, { ...quota, limit: 3 }, single)).toContain("set the workload as preemptible");
  });

  it("offers a switch only when over-quota allocation is allowed and the workload is non-preemptible", () => {
    expect(warning(request)).toContain("may be pending or preempted");
    const message = warning({ ...request, ...nonPreemptible });
    expect(message).toContain("Non-preemptible workloads can't use over-quota GPUs");
    expect(message).toContain("or set the workload as preemptible");
  });

  it.each([
    [0.500011, "0.499989"],
    [0.50001144, "0.499988"],
    [0.999999, "0.000001"],
    [0.9, "0.1"],
  ] as const)("keeps the recommended GPU amount within quota when %s is allocated", (allocated, amount) => {
    const quota = { guaranteed: 1, limit: 1, allocated };
    const spec = (fraction: number) => ({
      compute: { gpuDevicesRequest: 1, gpuRequestType: GpuRequestType.Portion, gpuPortionRequest: fraction },
    });
    expect(warning(spec(0.5), quota)).toContain(`enter up to ${amount} GPUs`);
    expect(warning(spec(Number(amount)), quota)).toBeUndefined();
  });

  it("omits a numeric recommendation if the remaining quota is too small to express", () => {
    const message = warning(single, { guaranteed: 1, allocated: 0.9999999 });
    expect(message).toContain("exceed the project quota");
    expect(message).not.toContain("up to");
  });

  it.each([
    [request, { guaranteed: 0 }],
    [request, { guaranteed: 4 }],
    [request, { guaranteed: 1, allocated: 1 }],
    [distributed, { guaranteed: 3 }],
    [{ ...single, autoscaling: { minReplicas: 1, maxReplicas: 5 } }, { guaranteed: 4 }],
    [{ ...single, autoscaling: { minReplicas: 4, maxReplicas: 5 } }, { guaranteed: 4 }],
  ] as const)("does not suggest a policy-blocked change for %j with %j", (spec, quota) => {
    const estimate = estimateCompute(computeSummaryInput({ ...spec, ...nonPreemptible }), [{ ...pool, ...quota }]);
    const message = quotaWarning(estimate, false);
    expect(message).toContain("will remain pending");
    expect(message).not.toMatch(/set the workload as preemptible|may be pending or preempted/i);
    expect(quotaWarning(estimate, true)).toMatch(/set the workload as preemptible/i);
  });

  it.each([4, 5])("does not recommend a nonpositive GPU budget with %i already allocated", (allocated) => {
    const message = warning(single, { allocated });
    expect(message).toContain("exceed the project quota");
    expect(message).not.toContain("up to");
  });

  it("distinguishes an unschedulable minimum from a scale-out warning and floors the suggested replica count", () => {
    const compute = { gpuDevicesRequest: 2 };
    const min = warning({ compute, autoscaling: { minReplicas: 2, maxReplicas: 6 } });
    expect(min).toContain("Minimum replicas exceed");
    expect(min).toContain("reduce minimum replicas or GPUs per replica");
    const max = warning({ compute, ...nonPreemptible, autoscaling: { minReplicas: 0, maxReplicas: 6 } });
    expect(max).toContain("Maximum replicas exceed");
    expect(max).toContain("additional replicas will remain pending");
    expect(max).toContain("up to 1 ");
  });

  it("reserves the fixed master before suggesting a maximum number of elastic workers", () => {
    const spec = { ...single, distributedFramework: DistributedFramework.PyTorch, numWorkers: 2, maxReplicas: 5 };
    const max = warning({ ...spec, minReplicas: 1 }, { limit: 4 }, single);
    expect(max).toContain("Maximum workers exceed");
    expect(max).toContain("up to 2 workers");
    const min = warning({ ...spec, numWorkers: 3, minReplicas: 3, ...nonPreemptible }, {}, single);
    expect(min).toContain("Minimum workers exceed");
    expect(min).toContain("reduce minimum workers or GPUs per pod");
  });

  it.each([Preemptibility.Preemptible, Preemptibility.NonPreemptible])(
    "describes a distributed request that cannot burst (%s)",
    (preemptibility) => {
      const spec = { ...single, numWorkers: 4, preemptibility };
      expect(warning(spec, { limit: 4 })).toContain(
        "The workload is scheduled only when all its pods fit, and will remain pending.",
      );
      expect(warning(spec, { limit: 4, allocated: 5 })).toContain(
        "The workload will be scheduled only when all its pods fit",
      );
    },
  );

  it("distinguishes minimum worker warnings when bursting is disabled", () => {
    const spec = {
      ...single,
      distributedFramework: DistributedFramework.PyTorch,
      numWorkers: 4,
      minReplicas: 4,
      maxReplicas: 6,
    };
    expect(warning({ ...spec, ...nonPreemptible }, { limit: 4 })).toContain(
      "The workload starts only when all minimum workers fit, and will remain pending.",
    );
    expect(warning({ ...spec, preemptibility: Preemptibility.Preemptible }, { limit: 4 })).toContain(
      "The workload will start only when all minimum workers fit",
    );
  });

  it("uses the workload wording for distributed inference with no guarantee or a capped non-preemptible request", () => {
    const preemptible = { ...distributed, preemptibility: Preemptibility.Preemptible };
    expect(warning(preemptible, { guaranteed: 0, allocated: 0 })).toBe(
      "The project has no guaranteed quota in the selected node pools. The workload may be pending or preempted.",
    );
    const capped = { ...distributed, ...nonPreemptible };
    for (const allocated of [1, 2]) {
      expect(warning(capped, { allocated, limit: 4 })).toBe(
        `Requested GPUs exceed the project quota. The workload will remain pending. To stay within quota, reduce replicas, workers or GPUs per pod (up to ${4 - allocated} GPUs in total).`,
      );
    }
    expect(warning(preemptible, { limit: 4 })).toContain("Replicas over quota will remain pending");
    expect(warning(capped, { allocated: 5, limit: 4 })).toBe(
      "Requested GPUs exceed the project quota. A replica is scheduled only when all its pods fit. Replicas over quota will remain pending.",
    );
  });

  it("uses the distributed inference no-guarantee message when switching is available", () => {
    const quota = { guaranteed: 0, allocated: 0 };
    expect(warning({ ...distributed, ...nonPreemptible }, quota)).toContain(
      "The workload will stay pending. Select node pools with guaranteed quota or set the workload as preemptible.",
    );
    expect(warning({ ...single, ...nonPreemptible }, quota)).toContain("The workload will remain pending.");
  });

  it("describes gang scheduling and an actionable total for distributed training and inference", () => {
    const training = warning({ ...single, distributedFramework: DistributedFramework.Mpi, numWorkers: 4 }, {}, single);
    expect(training).toContain("only when all its pods fit");
    expect(training).toContain("reduce workers or GPUs per pod");
    expect(warning(distributed)).toContain("reduce replicas, workers or GPUs per pod");
    expect(warning({ ...distributed, ...nonPreemptible })).toContain("replicas over quota will remain pending");
  });
});

describe("GPU limits in the node pools that can run each role", () => {
  const a100: ISubmissionQuotaPool = { ...pool, name: "a100", guaranteed: 1, limit: 1, allocated: 0.25 };
  const h100: ISubmissionQuotaPool = {
    ...pool,
    name: "h100",
    guaranteed: 2,
    limit: 2,
    allocated: 0,
    gpuTypes: [{ type: "H100", totalDevices: 8, gpuMemoryBytes: 80e9 }],
  };
  const master = {
    gpuType: "H100",
    compute: { gpuDevicesRequest: 1, gpuRequestType: GpuRequestType.Portion, gpuPortionRequest: 0.5 },
  };
  const worker = { gpuType: "A100", compute: { ...master.compute, gpuPortionRequest: 0.75 } };
  const elastic = {
    ...worker,
    ...nonPreemptible,
    distributedFramework: DistributedFramework.PyTorch,
    numWorkers: 3,
    minReplicas: 1,
    maxReplicas: 3,
  };
  const input = computeSummaryInput(elastic, master);

  it.each([3, 4])("warns about a worker-only ceiling at max %i without changing the aggregate", (maxReplicas) => {
    const estimate = estimateCompute(computeSummaryInput({ ...elastic, maxReplicas }, master), [a100, h100]);
    expect(estimate.quota).toMatchObject({ guaranteed: 3, limit: 3, inUse: 0.25 });
    const message = quotaWarning(estimate, true);
    expect(message).toContain(
      "Maximum workers exceed the project GPU limit in the node pools that can run the workers.",
    );
    expect(message).not.toMatch(/up to 3|preemptible/);
  });

  it("identifies a minimum that cannot fit even in empty worker pools", () => {
    const estimate = estimateCompute(computeSummaryInput({ ...elastic, minReplicas: 2 }, master), [a100, h100]);
    expect(quotaWarning(estimate, true)).toContain("Minimum workers exceed the project GPU limit");
  });

  it("identifies a fixed role, including the leaders of every inference replica", () => {
    const training = computeSummaryInput({ ...worker, numWorkers: 1 }, master);
    const inference = computeSummaryInput({ replicas: 2, workers: 1, leader: master, worker });
    const pools = [
      { ...a100, limit: 3, guaranteed: 3 },
      { ...h100, limit: 0.25, guaranteed: 0.25 },
    ];
    expect(quotaWarning(estimateCompute(training, pools), true)).toContain("node pools that can run the master.");
    const leaderPools = [pools[0], { ...h100, limit: 0.5, guaranteed: 0.5 }];
    expect(quotaWarning(estimateCompute(inference, leaderPools), true)).toContain("node pools that can run the leader.");
  });

  it("prioritizes a master that cannot start over the maximum worker count", () => {
    const estimate = estimateCompute(input, [a100, { ...h100, guaranteed: 0.25, limit: 0.25 }]);
    expect(quotaWarning(estimate, true)).toContain("node pools that can run the master.");
  });

  it("prioritizes the combined startup demand when roles share a pool", () => {
    const shared = {
      ...a100,
      guaranteed: 0.8,
      limit: 0.8,
      allocated: 0,
      gpuTypes: [...(a100.gpuTypes ?? []), ...(h100.gpuTypes ?? [])],
    };
    const estimate = (limit: number) => estimateCompute(input, [shared, { ...h100, guaranteed: limit, limit }]);
    expect(quotaWarning(estimate(0.2), true)).toContain("Minimum workers exceed the project GPU quota");
    expect(quotaWarning(estimate(0.45), true)).toContain("Maximum workers exceed the project GPU limit");
  });

  it("checks a known worker limit even if the master's memory fraction is unknown", () => {
    const memory = { gpuDevicesRequest: 1, gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: "30G" };
    const training = computeSummaryInput({ ...worker, numWorkers: 2 }, { ...master, compute: memory });
    const estimate = estimateCompute(training, [a100, { ...h100, gpuTypes: [{ type: "H100", totalDevices: 8 }] }]);
    expect(estimate.max).toBeUndefined();
    expect(quotaWarning(estimate, true)).toContain("node pools that can run the workers.");
  });

  it("keeps known worker limits independent of missing guarantees without inferring a missing limit", () => {
    const pools = [a100, { ...h100, guaranteed: undefined }];
    expect(estimateCompute(input, pools).quota).toBeUndefined();
    expect(quotaWarning(estimateCompute(input, pools), true)).toContain("Maximum workers exceed");
    expect(quotaWarning(estimateCompute(input, [{ ...a100, limit: undefined }, pools[1]]), true)).toBeUndefined();
  });

  it("counts every eligible pool and allows an exact fit or an unbounded pool", () => {
    const first = { ...a100, limit: 0.75, guaranteed: 0.75, allocated: 0 };
    const second = { ...a100, name: "extra", limit: 1.5, guaranteed: 1.5, allocated: 0 };
    expect(quotaWarning(estimateCompute(input, [first, second, h100]), true)).toBeUndefined();
    expect(quotaWarning(estimateCompute(input, [a100, { ...second, limit: undefined }, h100]), true)).toBeUndefined();
    expect(quotaWarning(estimateCompute(input, [{ ...a100, limit: undefined }, h100]), true)).toBeUndefined();
  });

  it("uses the lowest possible fraction when card sizes differ", () => {
    const memory = computeSummaryInput(
      {
        gpuType: "A100",
        numWorkers: 2,
        compute: { gpuDevicesRequest: 1, gpuRequestType: GpuRequestType.Memory, gpuMemoryRequest: "30G" },
      },
      master,
    );
    const estimate = estimateCompute(memory, [a100, h100]);
    expect(estimate.groups[0].perPod).toEqual({ low: 0.375, high: 0.75 });
    expect(quotaWarning(estimate, true)).toBeUndefined();
  });
});
