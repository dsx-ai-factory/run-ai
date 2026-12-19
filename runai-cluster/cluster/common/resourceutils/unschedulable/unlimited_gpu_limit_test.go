/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package unschedulable

import (
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/resourceutils/resources"
	"github.com/kai-scheduler/KAI-scheduler/pkg/apis/scheduling/v2alpha2"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

const gpuResource v1.ResourceName = "nvidia.com/gpu"

// KAI 0.18 writes QueueResourceLimits with ResourceRequirementsFromQuantities(...).ToResourceList():
// an unlimited CPU or memory limit becomes "-1m" / "-1", but an unlimited GPU limit becomes "0",
// because NewGpuResourceRequirementWithGpus(-1) leaves the device count at 0.
func kaiLimitsWithUnlimitedGpu(cpuLimit string) v1.ResourceList {
	return v1.ResourceList{
		gpuResource:       resource.MustParse("0"),
		v1.ResourceCPU:    resource.MustParse(cpuLimit),
		v1.ResourceMemory: resource.MustParse("-1"),
	}
}

func TestParseExceedingResourcesUnlimitedGpuLimit(t *testing.T) {
	for _, tc := range []struct {
		name          string
		limits        v1.ResourceList
		unlimited     []v1.ResourceName
		podGroupReq   v1.ResourceList
		queueAlloc    v1.ResourceList
		wantExceeding v1.ResourceList
	}{
		{
			name:          "GPU workload over the CPU limit, GPU limit unlimited",
			limits:        kaiLimitsWithUnlimitedGpu("4"),
			unlimited:     []v1.ResourceName{gpuResource},
			podGroupReq:   v1.ResourceList{gpuResource: resource.MustParse("1"), v1.ResourceCPU: resource.MustParse("6")},
			queueAlloc:    v1.ResourceList{gpuResource: resource.MustParse("2"), v1.ResourceCPU: resource.MustParse("1")},
			wantExceeding: v1.ResourceList{v1.ResourceCPU: resource.MustParse("3")},
		},
		{
			name:          "CPU-only workload over the CPU limit in a project that already holds GPUs",
			limits:        kaiLimitsWithUnlimitedGpu("4"),
			podGroupReq:   v1.ResourceList{gpuResource: resource.MustParse("0"), v1.ResourceCPU: resource.MustParse("6")},
			queueAlloc:    v1.ResourceList{gpuResource: resource.MustParse("2"), v1.ResourceCPU: resource.MustParse("1")},
			wantExceeding: v1.ResourceList{v1.ResourceCPU: resource.MustParse("3")},
		},
		{
			name: "GPU workload over a finite GPU limit",
			limits: v1.ResourceList{
				gpuResource:       resource.MustParse("2"),
				v1.ResourceCPU:    resource.MustParse("-1m"),
				v1.ResourceMemory: resource.MustParse("-1"),
			},
			podGroupReq:   v1.ResourceList{gpuResource: resource.MustParse("1"), v1.ResourceCPU: resource.MustParse("6")},
			queueAlloc:    v1.ResourceList{gpuResource: resource.MustParse("2"), v1.ResourceCPU: resource.MustParse("1")},
			wantExceeding: v1.ResourceList{gpuResource: resource.MustParse("1")},
		},
		{
			name:          "GPU workload over a real GPU limit of 0",
			limits:        kaiLimitsWithUnlimitedGpu("-1m"),
			podGroupReq:   v1.ResourceList{gpuResource: resource.MustParse("1"), v1.ResourceCPU: resource.MustParse("1")},
			queueAlloc:    v1.ResourceList{v1.ResourceCPU: resource.MustParse("1")},
			wantExceeding: v1.ResourceList{gpuResource: resource.MustParse("1")},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			explanation := v2alpha2.UnschedulableExplanation{
				Reason: v2alpha2.OverLimit,
				Details: &v2alpha2.UnschedulableExplanationDetails{
					QueueDetails: &v2alpha2.QuotaDetails{
						Name:                       "project-a",
						QueueResourceLimits:        tc.limits,
						QueueAllocatedResources:    tc.queueAlloc,
						PodGroupRequestedResources: tc.podGroupReq,
					},
				},
			}
			got, err := ParseExceedingResources(explanation, tc.unlimited...)
			if err != nil {
				t.Fatalf("ParseExceedingResources returned error: %v", err)
			}
			if err := resources.EqualResourceLists(got, tc.wantExceeding); err != nil {
				t.Errorf("wrong exceeding resources: %v", err)
			}
		})
	}
}
