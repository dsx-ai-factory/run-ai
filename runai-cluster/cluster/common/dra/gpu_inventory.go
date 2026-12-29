/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dra

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	resourcev1 "k8s.io/api/resource/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/dynamic-resource-allocation/resourceclaim"
	"k8s.io/utils/ptr"
)

const (
	// Only full GPUs are counted: GFD's nvidia.com/gpu.count does not include MIG or VFIO devices either.
	nvidiaDeviceTypeGpu = "gpu"

	typeAttribute        resourcev1.QualifiedName = "type"
	productNameAttribute resourcev1.QualifiedName = "productName"
	memoryCapacity       resourcev1.QualifiedName = "memory"
)

// gfdProductUnsafeChars mirrors the character class GFD strips from the product name before it
// writes nvidia.com/gpu.product (k8s-device-plugin internal/lm/resource.go).
var gfdProductUnsafeChars = regexp.MustCompile(`[^A-Za-z0-9-_. ]`)

var celProductNameRegex = regexp.MustCompile(`device\.attributes\[['"]gpu\.nvidia\.com['"]\]\.productName\s*==\s*(?:'([^']+)'|"([^"]+)")`)

// GpuInventory is the NVIDIA GPUs of one GPU model on one node, derived from the node's ResourceSlices
// the way GFD derives the nvidia.com/gpu.count, gpu.product and gpu.memory node labels.
type GpuInventory struct {
	// Count is the number of full GPUs of this GPU model, always greater than zero.
	Count int32
	// Product is the GPU model in GFD's gpu.product label format, for example "Tesla-T4". Empty
	// when the driver published no product name.
	Product string
	// MemoryBytes is the memory of one GPU. Nil when the driver published none.
	MemoryBytes *int64
}

// GetNodeGpuInventory returns the GPU inventory of one node, one entry per GPU model in product
// name order, so the same node gives the same list every time. It is empty when the node has no
// full GPU or DRA is not served.
func (r *DRAParser) GetNodeGpuInventory(ctx context.Context, nodeName string) ([]GpuInventory, error) {
	resourceSlices, err := r.listResourceSlices(ctx, nodeName)
	if err != nil {
		return nil, err
	}

	models := nodeGpuInventories(resourceSlices, nodeName)
	return sortedInventories(models), nil
}

// GetPodGpuInventories returns the NVIDIA GPU inventory for a pod through its DRA claims.
// For scheduled pods it prefers allocated claims (which include GPU memory from ResourceSlices),
// falling back to requested claims when no allocated inventory is found.
// A pod without spec.resourceClaims can still hold the claim Kubernetes created for its extended resource
// request (nvidia.com/gpu on a DRA node); that claim is only named in status.extendedResourceClaimStatus.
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
	if len(pod.Spec.ResourceClaims) == 0 && pod.Status.ExtendedResourceClaimStatus == nil {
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

func sortedInventories(models map[string]GpuInventory) []GpuInventory {
	inventories := slices.Collect(maps.Values(models))
	slices.SortFunc(inventories, func(a, b GpuInventory) int { return strings.Compare(a.Product, b.Product) })
	return inventories
}

func (r *DRAParser) listResourceSlices(ctx context.Context, nodeName string) ([]resourcev1.ResourceSlice, error) {
	deadline := time.After(r.completePoolsWait)
	for {
		resourceSlices, err := r.draClient.ResourceSlices().List(ctx, metav1.ListOptions{})
		if err != nil {
			if meta.IsNoMatchError(err) || apierrors.IsNotFound(err) {
				// No resource.k8s.io version is served (DRA is off), so there is no inventory to report.
				return nil, nil
			}
			return nil, fmt.Errorf("list ResourceSlices: %w", err)
		}

		incomplete := incompletePools(resourceSlices.Items, nodeName)
		if len(incomplete) == 0 {
			return resourceSlices.Items, nil
		}

		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("wait for the ResourceSlices of pools %v to be complete: %w", incomplete, ctx.Err())
		case <-deadline:
			return nil, fmt.Errorf("the ResourceSlices of pools %v are still incomplete after %s: not all slices of their latest generation were received", incomplete, r.completePoolsWait)
		case <-time.After(r.completePoolsPollInterval):
		}
	}
}

func nodeGpuInventories(slices []resourcev1.ResourceSlice, nodeName string) map[string]GpuInventory {
	models := nodeGpuModels(slices, nodeName)
	if inventories, found := models[nodeName]; found {
		return inventories
	}
	return map[string]GpuInventory{}
}

func incompletePools(slices []resourcev1.ResourceSlice, nodeName string) []string {
	type poolState struct {
		generation         int64
		received, expected int64
		relevant           bool
	}
	pools := map[string]*poolState{}

	for _, slice := range slices {
		if slice.Spec.Driver != nvidiaGpuDeviceClassName {
			continue
		}
		pool := slice.Spec.Pool
		state := pools[pool.Name]
		switch {
		case state == nil:
			state = &poolState{generation: pool.Generation, received: 1, expected: pool.ResourceSliceCount}
			pools[pool.Name] = state
		case pool.Generation > state.generation:
			state.generation = pool.Generation
			state.received = 1
			state.expected = pool.ResourceSliceCount
		case pool.Generation == state.generation:
			state.received++
			state.expected = max(state.expected, pool.ResourceSliceCount)
		}
		// A pool that selects nodes per device can hold the node's devices in a slice that was not
		// received yet, so until it is complete it can describe any node. Only a pool proven to belong
		// to other nodes is left out.
		if describesNode(slice, nodeName) || ptr.Deref(slice.Spec.PerDeviceNodeSelection, false) {
			state.relevant = true
		}
	}

	var incomplete []string
	for name, state := range pools {
		if state.relevant && state.received < state.expected {
			incomplete = append(incomplete, name)
		}
	}
	sort.Strings(incomplete)
	return incomplete
}

func nodeGpuModels(slices []resourcev1.ResourceSlice, desiredNodeName string) map[string]map[string]GpuInventory {
	nodes := map[string]map[string]GpuInventory{}

	for _, slice := range currentPoolSlices(slices) {
		for _, device := range slice.Spec.Devices {
			nodeName, found := deviceNodeName(slice, device)
			if !found || !isGpu(device) || nodeName != desiredNodeName {
				continue
			}

			if nodes[nodeName] == nil {
				nodes[nodeName] = map[string]GpuInventory{}
			}
			deviceName := stringAttribute(device, productNameAttribute)
			inventory := nodes[nodeName][deviceName]
			inventory.Product = sanitizeProductName(deviceName)
			inventory.Count++
			if memory := memoryBytes(device); memory != nil && (inventory.MemoryBytes == nil || *memory > *inventory.MemoryBytes) {
				inventory.MemoryBytes = memory
			}
			nodes[nodeName][deviceName] = inventory
		}
	}
	return nodes
}

// currentPoolSlices keeps the NVIDIA driver's slices and, per pool, only the slices of the highest
// generation: the driver publishes a new generation to replace the previous one, and until the
// old slices are deleted both are visible. A pool can span several slices of the same generation
// (Pool.ResourceSliceCount), and all of them are kept.
func currentPoolSlices(slices []resourcev1.ResourceSlice) []resourcev1.ResourceSlice {
	highestGeneration := map[string]int64{}
	for _, slice := range slices {
		if slice.Spec.Driver != nvidiaGpuDeviceClassName {
			continue
		}
		if generation, found := highestGeneration[slice.Spec.Pool.Name]; !found || slice.Spec.Pool.Generation > generation {
			highestGeneration[slice.Spec.Pool.Name] = slice.Spec.Pool.Generation
		}
	}

	var current []resourcev1.ResourceSlice
	for _, slice := range slices {
		if slice.Spec.Driver == nvidiaGpuDeviceClassName &&
			slice.Spec.Pool.Generation == highestGeneration[slice.Spec.Pool.Name] {
			current = append(current, slice)
		}
	}
	sort.Slice(current, func(i, j int) bool { return current[i].Name < current[j].Name })
	return current
}

func describesNode(slice resourcev1.ResourceSlice, nodeName string) bool {
	if ptr.Deref(slice.Spec.NodeName, "") == nodeName {
		return true
	}
	for _, device := range slice.Spec.Devices {
		if name, found := deviceNodeName(slice, device); found && name == nodeName {
			return true
		}
	}
	return false
}

// deviceNodeName returns the node a device is bound to. Slices that are not tied to one node,
// that is AllNodes and NodeSelector slices, do not describe the hardware of a specific node.
func deviceNodeName(slice resourcev1.ResourceSlice, device resourcev1.Device) (string, bool) {
	if nodeName := ptr.Deref(slice.Spec.NodeName, ""); nodeName != "" {
		return nodeName, true
	}
	if ptr.Deref(slice.Spec.PerDeviceNodeSelection, false) {
		if nodeName := ptr.Deref(device.NodeName, ""); nodeName != "" {
			return nodeName, true
		}
	}
	return "", false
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

type deviceKey struct {
	pool   string
	device string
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
			switch memory := memoryBytes(device); {
			case memory == nil || missingMemory[deviceName]:
				missingMemory[deviceName] = true
				inventory.MemoryBytes = nil
			case inventory.MemoryBytes == nil || *memory > *inventory.MemoryBytes:
				inventory.MemoryBytes = memory
			}
			models[deviceName] = inventory
		}
	}
	return models
}

func (r *DRAParser) getAllocatedDevices(ctx context.Context, pod *corev1.Pod) (map[deviceKey]struct{}, error) {
	allocatedDevices := map[deviceKey]struct{}{}
	seenClaims := map[string]bool{}

	claimRefs := pod.Spec.ResourceClaims
	if extended := pod.Status.ExtendedResourceClaimStatus; len(claimRefs) == 0 && extended != nil {
		claimRefs = []corev1.PodResourceClaim{{Name: extended.ResourceClaimName, ResourceClaimName: &extended.ResourceClaimName}}
	}
	for _, claimRef := range claimRefs {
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

func isGpu(device resourcev1.Device) bool {
	return stringAttribute(device, typeAttribute) == nvidiaDeviceTypeGpu
}

func stringAttribute(device resourcev1.Device, name resourcev1.QualifiedName) string {
	for _, key := range []resourcev1.QualifiedName{name, qualified(name)} {
		if attribute, found := device.Attributes[key]; found && attribute.StringValue != nil {
			return *attribute.StringValue
		}
	}
	return ""
}

// memoryBytes returns nil when the memory is missing or not positive, so a node still reports its
// GPU count and product without it.
func memoryBytes(device resourcev1.Device) *int64 {
	for _, key := range []resourcev1.QualifiedName{memoryCapacity, qualified(memoryCapacity)} {
		if capacity, found := device.Capacity[key]; found {
			if bytes := capacity.Value.Value(); bytes > 0 {
				return ptr.To(bytes)
			}
		}
	}
	return nil
}

func qualified(name resourcev1.QualifiedName) resourcev1.QualifiedName {
	return resourcev1.QualifiedName(nvidiaGpuDeviceClassName + "/" + string(name))
}

func sanitizeProductName(name string) string {
	return strings.Join(strings.Fields(gfdProductUnsafeChars.ReplaceAllString(name, "")), "-")
}
