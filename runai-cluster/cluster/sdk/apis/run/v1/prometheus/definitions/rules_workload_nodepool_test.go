//go:build prometheus_rules
// +build prometheus_rules

/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package definitions

import (
	"fmt"
	"testing"
)

func podInfoEnriched(podUUID, podName, nodepool, workloadID string) Input {
	return Input{
		Series: fmt.Sprintf(`runai_pod_info_enriched{pod_uuid="%s", node="n1", nodepool="%s", project="p1", department="d1", queue_name="q-%s", pod_name="%s", pod_namespace="ns1", workload_name="wl1", workload_type="train", workload_id="%s", service="svc1"}`,
			podUUID, nodepool, nodepool, podName, workloadID),
		Values: "1x5",
	}
}

func workloadInfoUnique(workloadID, nodepool string) Input {
	return Input{
		Series: fmt.Sprintf(`runai_workload_info_unique{workload_id="%s", nodepool="%s", queue_name="q-%s", project="p1", department="d1", workload_name="wl1", workload_type="train"}`, workloadID, nodepool, nodepool),
		Values: "1x5",
	}
}

func allocatedGpusPerPod(podUUID string, gpus int) Input {
	return Input{
		Series: fmt.Sprintf(`runai_scheduler_allocated_gpus_per_pod_unique{pod_uuid="%s"}`, podUUID),
		Values: fmt.Sprintf("%dx5", gpus),
	}
}

// A distributed workload whose GPU-less master is in a CPU pool and whose GPU workers are in a GPU pool.
// The pods of the workload's own node pool must be used, not an arbitrary one of the pools.
func TestAllocatedGpuCountPerPodForWorkloadSpanningNodepools(t *testing.T) {
	newTester(t).Test(TestCase{
		Interval: "1m",
		Inputs: []Input{
			workloadInfoUnique("wid-1", "gpu-pool"),
			podInfoEnriched("pod-m", "wl1-master-0", "cpu-pool", "wid-1"),
			podInfoEnriched("pod-w0", "wl1-worker-0", "gpu-pool", "wid-1"),
			podInfoEnriched("pod-w1", "wl1-worker-1", "gpu-pool", "wid-1"),
			allocatedGpusPerPod("pod-m", 0),
			allocatedGpusPerPod("pod-w0", 1),
			allocatedGpusPerPod("pod-w1", 1),
		},
		Tests: []Test{
			{Expr: `count(runai_pod_info_enriched_workload_nodepool{workload_id="wid-1"})`, EvalTime: "2m", Samples: []Sample{{Value: 2}}},
			{Expr: `count(runai_pod_info_enriched_workload_nodepool{workload_id="wid-1", nodepool="cpu-pool"})`, EvalTime: "2m"},
			{Expr: `sum(runai_allocated_gpu_count_per_pod{nodepool="gpu-pool"})`, EvalTime: "2m", Samples: []Sample{{Value: 2}}},
			{Expr: `sum(runai_allocated_gpu_count_per_pod{nodepool="cpu-pool"})`, EvalTime: "2m"},
		},
	})
}

// A workload whose pods are all in its node pool behaves as before.
func TestAllocatedGpuCountPerPodForSingleNodepoolWorkload(t *testing.T) {
	newTester(t).Test(TestCase{
		Interval: "1m",
		Inputs: []Input{
			workloadInfoUnique("wid-1", "gpu-pool"),
			podInfoEnriched("pod-m", "wl1-master-0", "gpu-pool", "wid-1"),
			podInfoEnriched("pod-w0", "wl1-worker-0", "gpu-pool", "wid-1"),
			podInfoEnriched("pod-w1", "wl1-worker-1", "gpu-pool", "wid-1"),
			allocatedGpusPerPod("pod-m", 0),
			allocatedGpusPerPod("pod-w0", 1),
			allocatedGpusPerPod("pod-w1", 1),
		},
		Tests: []Test{
			{Expr: `count(runai_pod_info_enriched_workload_nodepool{workload_id="wid-1"})`, EvalTime: "2m", Samples: []Sample{{Value: 3}}},
			{Expr: `sum(runai_allocated_gpu_count_per_pod{nodepool="gpu-pool"})`, EvalTime: "2m", Samples: []Sample{{Value: 2}}},
		},
	})
}

// When no pod is in the workload's node pool (e.g. its pods are not placed yet) the previous behavior is kept,
// so the workload's pod series are not lost.
func TestPodInfoWorkloadNodepoolFallsBackWhenNoPodInWorkloadNodepool(t *testing.T) {
	newTester(t).Test(TestCase{
		Interval: "1m",
		Inputs: []Input{
			workloadInfoUnique("wid-1", "other-pool"),
			podInfoEnriched("pod-w0", "wl1-worker-0", "gpu-pool", "wid-1"),
			podInfoEnriched("pod-w1", "wl1-worker-1", "gpu-pool", "wid-1"),
			allocatedGpusPerPod("pod-w0", 1),
			allocatedGpusPerPod("pod-w1", 1),
		},
		Tests: []Test{
			{Expr: `count(runai_pod_info_enriched_workload_nodepool{workload_id="wid-1"})`, EvalTime: "2m", Samples: []Sample{{Value: 2}}},
			{Expr: `sum(runai_allocated_gpu_count_per_pod{nodepool="gpu-pool"})`, EvalTime: "2m", Samples: []Sample{{Value: 2}}},
		},
	})
}

// A workload with no runai_workload_info_unique series keeps the previous behavior too.
func TestPodInfoWorkloadNodepoolFallsBackWithoutWorkloadInfo(t *testing.T) {
	newTester(t).Test(TestCase{
		Interval: "1m",
		Inputs: []Input{
			podInfoEnriched("pod-w0", "wl1-worker-0", "gpu-pool", "wid-1"),
		},
		Tests: []Test{
			{Expr: `count(runai_pod_info_enriched_workload_nodepool{workload_id="wid-1"})`, EvalTime: "2m", Samples: []Sample{{Value: 1}}},
		},
	})
}
