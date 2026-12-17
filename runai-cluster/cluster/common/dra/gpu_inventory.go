/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dra

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	resourcev1 "k8s.io/api/resource/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	draclient "k8s.io/dynamic-resource-allocation/client"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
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

// NodeGpuInventory is the NVIDIA GPUs of one GPU model on one node, derived from the node's ResourceSlices
// the way GFD derives the nvidia.com/gpu.count, gpu.product and gpu.memory node labels.
type NodeGpuInventory struct {
	// Count is the number of full GPUs of this GPU model, always greater than zero.
	Count int32
	// Product is the GPU model in GFD's gpu.product label format, for example "Tesla-T4". Empty
	// when the driver published no product name.
	Product string
	// MemoryBytes is the memory of one GPU. Nil when the driver published none.
	MemoryBytes *int64
}

// NodeGpuInventoryReader derives per-node GPU inventory from ResourceSlices. It exists for nodes
// that run the NVIDIA GPU Operator in GPUCluster (DRA-only) mode, where GPU Feature Discovery is
// not deployed and so the GPU node labels are absent.
type NodeGpuInventoryReader struct {
	draClient *draclient.Client
}

// NewNodeGpuInventoryReader serves slices from the cache, never from the API server, and negotiates
// the API version (v1, v1beta2, v1beta1) the same way as for claims.
func NewNodeGpuInventoryReader(cachedReader client.Reader) *NodeGpuInventoryReader {
	return &NodeGpuInventoryReader{draClient: draclient.New(newCachedKubeClient(cachedReader, nil))}
}

// ListNodeGpuInventories returns the GPU inventory of one node per GPU model, keyed by the device
// name the driver publishes. It is empty when the node has no full GPU or DRA is not served.
func (r *NodeGpuInventoryReader) ListNodeGpuInventories(ctx context.Context, nodeName string) (map[string]NodeGpuInventory, error) {
	slices, err := r.listSlices(ctx)
	if err != nil {
		return nil, err
	}
	return NodeGpuInventories(slices, nodeName), nil
}

// GetNodeGpuInventory returns the GPU model GFD would label the node with, or nil when the node
// has no full GPU.
func (r *NodeGpuInventoryReader) GetNodeGpuInventory(ctx context.Context, nodeName string) (*NodeGpuInventory, error) {
	models, err := r.ListNodeGpuInventories(ctx, nodeName)
	if err != nil {
		return nil, err
	}
	return selectGpuModel(models), nil
}

// ListAllNodeGpuInventories returns, for every node with at least one full GPU, the GPU model GFD
// would label it with. It lists ResourceSlices once, so a full sync of N nodes costs one pass
// rather than N.
func (r *NodeGpuInventoryReader) ListAllNodeGpuInventories(ctx context.Context) (map[string]NodeGpuInventory, error) {
	slices, err := r.listSlices(ctx)
	if err != nil {
		return nil, err
	}

	return selectedNodeGpuInventories(slices), nil
}

// selectedNodeGpuInventories applies selectGpuModel to every node that has a full GPU.
func selectedNodeGpuInventories(slices []resourcev1.ResourceSlice) map[string]NodeGpuInventory {
	selected := map[string]NodeGpuInventory{}
	for nodeName, models := range nodeGpuModels(slices, nil) {
		selected[nodeName] = *selectGpuModel(models)
	}
	return selected
}

func (r *NodeGpuInventoryReader) listSlices(ctx context.Context) ([]resourcev1.ResourceSlice, error) {
	slices, err := r.draClient.ResourceSlices().List(ctx, metav1.ListOptions{})
	if err != nil {
		if meta.IsNoMatchError(err) || apierrors.IsNotFound(err) {
			// No resource.k8s.io version is served (DRA is off), so there is no inventory to report.
			return nil, nil
		}
		return nil, fmt.Errorf("list ResourceSlices: %w", err)
	}
	return slices.Items, nil
}

// NodeGpuInventories returns the full GPUs of one node grouped by GPU model, keyed by the device
// name the driver publishes, as GFD groups them. Count is the number of GPUs of the model. Memory
// is the memory of one GPU of the model: like GFD, the last device overwrites it, and a device
// without memory leaves the earlier value.
func NodeGpuInventories(slices []resourcev1.ResourceSlice, nodeName string) map[string]NodeGpuInventory {
	models := nodeGpuModels(slices, func(name string) bool { return name == nodeName })
	if inventories, found := models[nodeName]; found {
		return inventories
	}
	return map[string]NodeGpuInventory{}
}

// nodeGpuModels groups the full GPUs of every node accepted by keepNode (all nodes when nil) by
// GPU model. Nodes without a full GPU are absent.
func nodeGpuModels(slices []resourcev1.ResourceSlice, keepNode func(string) bool) map[string]map[string]NodeGpuInventory {
	nodes := map[string]map[string]NodeGpuInventory{}

	for _, slice := range currentPoolSlices(slices) {
		for _, device := range slice.Spec.Devices {
			nodeName, found := deviceNodeName(slice, device)
			if !found || !isGpu(device) || (keepNode != nil && !keepNode(nodeName)) {
				continue
			}

			if nodes[nodeName] == nil {
				nodes[nodeName] = map[string]NodeGpuInventory{}
			}
			deviceName := stringAttribute(device, productNameAttribute)
			inventory := nodes[nodeName][deviceName]
			inventory.Product = sanitizeProductName(deviceName)
			inventory.Count++
			if memory := memoryBytes(device); memory != nil {
				inventory.MemoryBytes = memory
			}
			nodes[nodeName][deviceName] = inventory
		}
	}
	return nodes
}

// selectGpuModel picks the model a node is described by. GFD writes one set of labels per model and
// lets the later one overwrite the earlier, walking the models in Go map order, so its winner on a
// mixed node varies from run to run. Walking them in device-name order makes it stable: the last
// model by device name wins. It returns nil for a node without a full GPU.
func selectGpuModel(models map[string]NodeGpuInventory) *NodeGpuInventory {
	if len(models) == 0 {
		return nil
	}

	deviceNames := make([]string, 0, len(models))
	for deviceName := range models {
		deviceNames = append(deviceNames, deviceName)
	}
	sort.Strings(deviceNames)
	selected := models[deviceNames[len(deviceNames)-1]]
	return &selected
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
