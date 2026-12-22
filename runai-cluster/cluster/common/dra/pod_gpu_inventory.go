/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dra

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	corev1 "k8s.io/api/core/v1"
	resourcev1 "k8s.io/api/resource/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/dynamic-resource-allocation/resourceclaim"
	"k8s.io/utils/ptr"
)

// celProductNameRegex extracts the productName literal from a DRA CEL selector such as:
// device.attributes['gpu.nvidia.com'].productName == 'NVIDIA H100 80GB HBM3'
var celProductNameRegex = regexp.MustCompile(`device\.attributes\[['"]gpu\.nvidia\.com['"]\]\.productName\s*==\s*(?:'([^']+)'|"([^"]+)")`)

type deviceKey struct {
	pool   string
	device string
}

// GetPodGpuInventories returns the NVIDIA GPU inventory for a pod through its DRA claims.
// For scheduled pods it prefers allocated claims (which include GPU memory from ResourceSlices),
// falling back to requested claims when no allocated inventory is found.
func (r *DRAParser) GetPodGpuInventories(ctx context.Context, pod *corev1.Pod) ([]GpuInventory, error) {
	if len(pod.Spec.NodeName) > 0 {
		if allocated, err := r.GetAllocatedGpuResourceClaims(ctx, pod); err != nil {
			return nil, fmt.Errorf("failed to resolve allocated DRA gpus of pod %s/%s: %w", pod.Namespace, pod.Name, err)
		} else if len(allocated) > 0 {
			return allocated, nil
		}
	}

	requested, err := r.GetRequestedGpuResourceClaims(ctx, pod)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve DRA gpus of pod %s/%s: %w", pod.Namespace, pod.Name, err)
	}

	return requested, nil
}

// GetAllocatedGpuResourceClaims returns the NVIDIA GPU inventory allocated to the pod through its DRA
// ResourceClaims, one entry per GPU model in product name order.
func (r *DRAParser) GetAllocatedGpuResourceClaims(ctx context.Context, pod *corev1.Pod) ([]GpuInventory, error) {
	if len(pod.Spec.ResourceClaims) == 0 {
		return nil, nil
	}

	allocatedDevices, err := r.getAllocatedDevices(ctx, pod)
	if err != nil {
		return nil, err
	}
	if len(allocatedDevices) == 0 {
		return nil, nil
	}

	resourceSlices, err := r.listResourceSlices(ctx, pod.Spec.NodeName)
	if err != nil {
		return nil, err
	}

	models := parseAllocatedResourceSlices(resourceSlices, allocatedDevices)
	return sortedInventories(models), nil
}

// GetRequestedGpuResourceClaims returns the NVIDIA GPU inventory requested by a pod through its DRA
// ResourceClaims and ResourceClaimTemplates (including pending/unscheduled pods), one entry per GPU
// model in product name order. Product is extracted from CEL selectors when specified (e.g.
// device.attributes['gpu.nvidia.com'].productName == '...').
func (r *DRAParser) GetRequestedGpuResourceClaims(ctx context.Context, pod *corev1.Pod) ([]GpuInventory, error) {
	if len(pod.Spec.ResourceClaims) == 0 {
		return nil, nil
	}

	models := map[string]GpuInventory{}
	countedClaims := map[string]bool{}
	for _, claimRef := range pod.Spec.ResourceClaims {
		claimKey, claimSpec, err := r.fetchPodClaimSpec(ctx, pod, claimRef)
		if err != nil {
			return nil, err
		}
		if claimSpec == nil || countedClaims[claimKey] {
			continue
		}

		countedClaims[claimKey] = true
		for _, request := range claimSpec.Devices.Requests {
			if !isNvidiaGpuExactCountRequest(request) {
				continue
			}

			product := extractProductNameFromSelectors(request.Exactly.Selectors)
			inventory := models[product]
			inventory.Product = product
			inventory.Count += int32(request.Exactly.Count)
			models[product] = inventory
		}
	}

	return sortedInventories(models), nil
}

func isNvidiaGpuExactCountRequest(request resourcev1.DeviceRequest) bool {
	if request.Exactly == nil {
		if request.FirstAvailable != nil {
			log.Info("Warning: DRA device request uses FirstAvailable mode; GPU count resolution is not supported for this mode", "request", request.Name)
		}
		return false
	}
	exact := request.Exactly
	if exact.DeviceClassName != nvidiaGpuDeviceClassName {
		return false
	}
	if exact.AllocationMode != "" && exact.AllocationMode != resourcev1.DeviceAllocationModeExactCount {
		log.Info("Warning: DRA device request uses unsupported allocation mode; skipping GPU count resolution",
			"request", request.Name, "allocationMode", exact.AllocationMode, "deviceClassName", exact.DeviceClassName)
		return false
	}
	if exact.Count <= 0 {
		log.Info("Warning: DRA device request has count 0; skipping", "request", request.Name)
		return false
	}
	return true
}

func extractProductNameFromSelectors(selectors []resourcev1.DeviceSelector) string {
	for _, selector := range selectors {
		if selector.CEL == nil {
			continue
		}
		if matches := celProductNameRegex.FindStringSubmatch(selector.CEL.Expression); len(matches) == 3 {
			raw := matches[1]
			if raw == "" {
				raw = matches[2]
			}
			return sanitizeProductName(raw)
		}
	}
	return ""
}

func parseAllocatedResourceSlices(resourceSlices []resourcev1.ResourceSlice, allocatedDevices map[deviceKey]struct{}) map[string]GpuInventory {
	models := map[string]GpuInventory{}
	missingMemory := map[string]bool{}
	for _, slice := range currentPoolSlices(resourceSlices) {
		for _, device := range slice.Spec.Devices {
			if _, ok := allocatedDevices[deviceKey{pool: slice.Spec.Pool.Name, device: device.Name}]; !ok || !isGpu(device) {
				continue
			}

			deviceName := stringAttribute(device, productNameAttribute)
			inventory := models[deviceName]
			inventory.Product = sanitizeProductName(deviceName)
			inventory.Count++
			if memory := memoryBytes(device); memory == nil {
				missingMemory[deviceName] = true
				inventory.MemoryBytes = nil
			} else if !missingMemory[deviceName] {
				if inventory.MemoryBytes == nil {
					inventory.MemoryBytes = ptr.To(*memory)
				} else {
					*inventory.MemoryBytes += *memory
				}
			}
			models[deviceName] = inventory
		}
	}
	return models
}

func (r *DRAParser) getAllocatedDevices(ctx context.Context, pod *corev1.Pod) (map[deviceKey]struct{}, error) {
	allocatedDevices := map[deviceKey]struct{}{}
	seenClaims := map[string]bool{}

	for _, claimRef := range pod.Spec.ResourceClaims {
		claimName, mustCheckOwner, err := resourceclaim.Name(pod, &claimRef)
		if errors.Is(err, resourceclaim.ErrClaimNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if claimName == nil || seenClaims[*claimName] {
			continue
		}

		seenClaims[*claimName] = true
		claim, err := r.draClient.ResourceClaims(pod.Namespace).Get(ctx, *claimName, metav1.GetOptions{})
		if err != nil {
			return nil, claimReadError(pod, "ResourceClaim", *claimName, err)
		}
		if mustCheckOwner {
			if err := claimIsForPod(pod, claim); err != nil {
				return nil, err
			}
		}
		if claim.Status.Allocation == nil {
			return nil, nil
		}

		for _, result := range claim.Status.Allocation.Devices.Results {
			if result.Driver != nvidiaGpuDeviceClassName {
				continue
			}
			allocatedDevices[deviceKey{pool: result.Pool, device: result.Device}] = struct{}{}
		}
	}

	return allocatedDevices, nil
}
