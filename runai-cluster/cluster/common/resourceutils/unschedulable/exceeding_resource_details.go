/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package unschedulable

import (
	"fmt"
	"slices"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/resourceutils/resources"
	"github.com/kai-scheduler/KAI-scheduler/pkg/apis/scheduling/v2alpha2"
	v1 "k8s.io/api/core/v1"
)

// ParseExceedingResources returns the resources by which the pod group goes over the queue's capacity.
// unlimited names resources the caller knows have no cap: KAI encodes an unlimited GPU limit or quota as 0,
// so that cannot be read from the explanation itself.
func ParseExceedingResources(reason v2alpha2.UnschedulableExplanation, unlimited ...v1.ResourceName) (v1.ResourceList, error) {
	var (
		requested v1.ResourceList
		used      v1.ResourceList
		capacity  v1.ResourceList
	)
	switch reason.Reason {
	case v2alpha2.NonPreemptibleOverQuota:
		requested = reason.Details.QueueDetails.PodGroupRequestedNonPreemptibleResources
		used = reason.Details.QueueDetails.QueueAllocatedNonPreemptibleResources
		capacity = reason.Details.QueueDetails.QueueDeservedResources
	case v2alpha2.OverLimit:
		requested = reason.Details.QueueDetails.PodGroupRequestedResources
		used = reason.Details.QueueDetails.QueueAllocatedResources
		capacity = reason.Details.QueueDetails.QueueResourceLimits
	default:
		return nil, fmt.Errorf("unsupported reason %s", reason.Reason)
	}

	// Like KAI's own check, only the resources the pod group asks for can put it over the capacity.
	totalRequest := v1.ResourceList{}
	for name, quantity := range requested {
		if quantity.Sign() <= 0 || slices.Contains(unlimited, name) {
			continue
		}
		total := quantity.DeepCopy()
		if usedQuantity, found := used[name]; found {
			total.Add(usedQuantity)
		}
		totalRequest[name] = total
	}

	return resources.GetExceedingResources(totalRequest, capacity), nil
}
