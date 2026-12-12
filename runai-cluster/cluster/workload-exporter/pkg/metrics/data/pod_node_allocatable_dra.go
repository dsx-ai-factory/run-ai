/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package data

import (
	"context"
	"encoding/json"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// draNodeAllocatableStatus is the part of the Pod status in which the scheduler records the node-allocatable
// resources (cpu, memory) that DRA claims give to the Pod. It is alpha (feature gate DRANodeAllocatableResources)
// and its field was renamed between Kubernetes releases, so both names are read.
type draNodeAllocatableStatus struct {
	// ClaimStatuses is the Kubernetes 1.36 field, with the aggregated amounts of each claim.
	ClaimStatuses []struct {
		Resources map[corev1.ResourceName]resource.Quantity `json:"resources"`
	} `json:"nodeAllocatableResourceClaimStatuses"`

	// Additional is the field of later releases, with the amounts a claim maps onto node resources.
	Additional []struct {
		Mapping []struct {
			Name     corev1.ResourceName `json:"name"`
			Quantity *resource.Quantity  `json:"quantity"`
		} `json:"mapping"`
	} `json:"additionalNodeAllocatableResources"`
}

// AddDRANodeAllocatableResources adds the CPU and memory that the Pod got through DRA claims to its allocated
// resources. The scheduler records them in the Pod status when it binds the Pod, so only active Pods that
// reference claims are read. A lookup error is returned without changing the allocated resources.
func AddDRANodeAllocatableResources(ctx context.Context, pod *corev1.Pod, podDetailedPhase PodDetailedPhase,
	reader client.Reader, allocatedResources *ResourcesInfo) error {
	if reader == nil || len(pod.Spec.ResourceClaims) == 0 || !isActive(podDetailedPhase) {
		return nil
	}

	draResources, err := getDRANodeAllocatableResources(ctx, pod, reader)
	if err != nil {
		return fmt.Errorf("failed reading the DRA node allocatable resources of pod <%s/%s>: %w",
			pod.Namespace, pod.Name, err)
	}

	allocatedResources.CpuMilliCores += float64(draResources.Cpu().MilliValue())
	allocatedResources.CpuMemoryBytes += draResources.Memory().AsApproximateFloat64()
	return nil
}

// getDRANodeAllocatableResources reads the Pod as unstructured because the typed Pod, which is
// pinned to an older API version, drops the status field. An unstructured read bypasses the cache of the
// controller-runtime client and goes to the API server.
func getDRANodeAllocatableResources(ctx context.Context, pod *corev1.Pod, reader client.Reader) (corev1.ResourceList, error) {
	podObject := &unstructured.Unstructured{}
	podObject.SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind("Pod"))
	if err := reader.Get(ctx, client.ObjectKeyFromObject(pod), podObject); err != nil {
		if apierrors.IsNotFound(err) {
			// The Pod is gone, its deletion will be reconciled.
			return nil, nil
		}
		return nil, err
	}

	rawStatus, found, err := unstructured.NestedMap(podObject.Object, "status")
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	statusJSON, err := json.Marshal(rawStatus)
	if err != nil {
		return nil, err
	}
	var status draNodeAllocatableStatus
	if err = json.Unmarshal(statusJSON, &status); err != nil {
		return nil, err
	}

	total := corev1.ResourceList{}
	if len(status.ClaimStatuses) > 0 {
		for _, claimStatus := range status.ClaimStatuses {
			for name, quantity := range claimStatus.Resources {
				addNodeAllocatableQuantity(total, name, quantity)
			}
		}
		return total, nil
	}

	for _, additional := range status.Additional {
		for _, mapped := range additional.Mapping {
			if mapped.Quantity != nil {
				addNodeAllocatableQuantity(total, mapped.Name, *mapped.Quantity)
			}
		}
	}
	return total, nil
}

func addNodeAllocatableQuantity(total corev1.ResourceList, name corev1.ResourceName, quantity resource.Quantity) {
	sum := total[name]
	sum.Add(quantity)
	total[name] = sum
}
