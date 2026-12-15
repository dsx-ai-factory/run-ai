//go:build prometheus_rules
// +build prometheus_rules

/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package definitions

import (
	"strconv"
	"testing"
)

// dcgmVersionCase is one recorded DCGM series, fed by an exporter older than 4.9.0 on node n1 (old
// field names) and by 4.9.0 or later on node n2 (new field names, some in a different unit).
type dcgmVersionCase struct {
	name   string
	record string
	old    []Input
	new    []Input
	want   float64
}

// profilingCase builds a case for an advanced profiling rule. Old and new names are both 0 to 1 ratios.
func profilingCase(record, oldField, newField string) dcgmVersionCase {
	return dcgmVersionCase{
		name:   record,
		record: record,
		old:    []Input{{Series: `DCGM_FI_PROF_` + oldField + `{instance="10.0.0.1:9400", UUID="gpu-1", gpu="0", modelName="A100"}`, Values: "0.5x3"}},
		new:    []Input{{Series: `DCGM_FI_PROF_` + newField + `{instance="10.0.0.2:9400", UUID="gpu-2", gpu="0", modelName="A100"}`, Values: "0.5x3"}},
		want:   50,
	}
}

func mebibytesInBytes(mib int64) string {
	return strconv.FormatInt(mib*1024*1024, 10) + "x3"
}

// dcgm-exporter 4.9.0 renames the DCGM fields that DCGM 4.7 deprecates. During an upgrade both
// versions run at once, so each recorded series must have the same name, unit and value on both nodes.
func TestDcgmRulesReadOldAndNewExporterNames(t *testing.T) {
	groups := append(DefaultRuleGroups(testRuleGroupsConfig()), AdvancedRuleGroup())
	for _, tc := range []dcgmVersionCase{
		{
			name:   "GPU utilization: percent and ratio",
			record: "runai_dcgm_gpu_utilization",
			old:    []Input{{Series: `DCGM_FI_DEV_GPU_UTIL{instance="10.0.0.1:9400", UUID="gpu-1", gpu="0", modelName="A100"}`, Values: "50x3"}},
			new:    []Input{{Series: `DCGM_FI_DEV_GPU_UTIL_RATIO{instance="10.0.0.2:9400", UUID="gpu-2", gpu="0", modelName="A100"}`, Values: "0.5x3"}},
			want:   50,
		},
		{
			name:   "MIG instance utilization: graphics engine ratio",
			record: "runai_dcgm_gpu_utilization",
			old:    []Input{{Series: `DCGM_FI_PROF_GR_ENGINE_ACTIVE{instance="10.0.0.1:9400", UUID="gpu-1", gpu="0", GPU_I_ID="3", modelName="A100"}`, Values: "0.25x3"}},
			new:    []Input{{Series: `DCGM_FI_PROF_GR_ENGINE_UTIL_RATIO{instance="10.0.0.2:9400", UUID="gpu-2", gpu="0", GPU_I_ID="3", modelName="A100"}`, Values: "0.25x3"}},
			want:   25,
		},
		{
			name:   "used memory: MiB and bytes",
			record: "runai_dcgm_gpu_used_mebibytes",
			old:    []Input{{Series: `DCGM_FI_DEV_FB_USED{instance="10.0.0.1:9400", UUID="gpu-1", gpu="0", modelName="A100"}`, Values: "1000x3"}},
			new:    []Input{{Series: `DCGM_FI_DEV_FB_USED_BYTES{instance="10.0.0.2:9400", UUID="gpu-2", gpu="0", modelName="A100"}`, Values: mebibytesInBytes(1000)}},
			want:   1000,
		},
		{
			name:   "total memory: MiB and bytes",
			record: "runai_dcgm_gpu_total_mebibytes",
			old: []Input{
				{Series: `DCGM_FI_DEV_FB_USED{instance="10.0.0.1:9400", UUID="gpu-1", gpu="0", modelName="A100"}`, Values: "1000x3"},
				{Series: `DCGM_FI_DEV_FB_FREE{instance="10.0.0.1:9400", UUID="gpu-1", gpu="0", modelName="A100"}`, Values: "39000x3"},
			},
			new: []Input{
				{Series: `DCGM_FI_DEV_FB_USED_BYTES{instance="10.0.0.2:9400", UUID="gpu-2", gpu="0", modelName="A100"}`, Values: mebibytesInBytes(1000)},
				{Series: `DCGM_FI_DEV_FB_FREE_BYTES{instance="10.0.0.2:9400", UUID="gpu-2", gpu="0", modelName="A100"}`, Values: mebibytesInBytes(39000)},
			},
			want: 40000,
		},
		{
			// DCGM publishes the old field as the new one divided by 10^6.
			name:   "NVLink bandwidth: MB/s and bytes per second",
			record: "runai_dcgm_nvlink_bandwidth_total_bytes",
			old:    []Input{{Series: `DCGM_FI_DEV_NVLINK_BANDWIDTH_TOTAL{instance="10.0.0.1:9400", UUID="gpu-1", gpu="0", modelName="A100"}`, Values: "1500x3"}},
			new:    []Input{{Series: `DCGM_FI_DEV_NVLINK_THROUGHPUT_BYTES_PER_SECOND{instance="10.0.0.2:9400", UUID="gpu-2", gpu="0", modelName="A100"}`, Values: "1500000000x3"}},
			want:   1500,
		},
		profilingCase("runai_dcgm_gr_engine_active", "GR_ENGINE_ACTIVE", "GR_ENGINE_UTIL_RATIO"),
		profilingCase("runai_dcgm_dram_active", "DRAM_ACTIVE", "DRAM_UTIL_RATIO"),
		profilingCase("runai_dcgm_sm_active", "SM_ACTIVE", "SM_UTIL_RATIO"),
		profilingCase("runai_dcgm_sm_occupancy", "SM_OCCUPANCY", "SM_OCCUPANCY_RATIO"),
		profilingCase("runai_dcgm_pipe_tensor_active", "PIPE_TENSOR_ACTIVE", "TENSOR_UTIL_RATIO"),
		profilingCase("runai_dcgm_pipe_fp64_active", "PIPE_FP64_ACTIVE", "FP64_UTIL_RATIO"),
		profilingCase("runai_dcgm_pipe_fp32_active", "PIPE_FP32_ACTIVE", "FP32_UTIL_RATIO"),
		profilingCase("runai_dcgm_pipe_fp16_active", "PIPE_FP16_ACTIVE", "FP16_UTIL_RATIO"),
	} {
		t.Run(tc.name, func(t *testing.T) {
			inputs := []Input{
				{Series: `kube_pod_info{created_by_name="nvidia-dcgm-exporter", pod_ip="10.0.0.1", node="n1"}`, Values: "1x3"},
				{Series: `kube_pod_info{created_by_name="nvidia-dcgm-exporter", pod_ip="10.0.0.2", node="n2"}`, Values: "1x3"},
				{Series: `runai_node_nodepool_excluded{node="n1", nodepool="default"}`, Values: "1x3"},
				{Series: `runai_node_nodepool_excluded{node="n2", nodepool="default"}`, Values: "1x3"},
			}
			inputs = append(append(inputs, tc.old...), tc.new...)
			NewTester(t, groups).Test(TestCase{
				Interval: "1m",
				Inputs:   inputs,
				Tests: []Test{
					{Expr: `sum(` + tc.record + `{node="n1"})`, EvalTime: "2m", Samples: []Sample{{Value: tc.want}}},
					{Expr: `sum(` + tc.record + `{node="n2"})`, EvalTime: "2m", Samples: []Sample{{Value: tc.want}}},
					{Expr: `count(` + tc.record + `)`, EvalTime: "2m", Samples: []Sample{{Value: 2}}},
				},
			})
		})
	}
}
