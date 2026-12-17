/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dra

import (
	"context"
	"errors"
	"testing"

	resourcev1 "k8s.io/api/resource/v1"
	resourcev1beta1 "k8s.io/api/resource/v1beta1"
	resourcev1beta2 "k8s.io/api/resource/v1beta2"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

const (
	testNode  = "node-1"
	testNode2 = "node-2"
)

func gpuDevice(name, deviceType, product, memory string) resourcev1.Device {
	device := resourcev1.Device{
		Name: name,
		Attributes: map[resourcev1.QualifiedName]resourcev1.DeviceAttribute{
			"type":        {StringValue: ptr.To(deviceType)},
			"productName": {StringValue: ptr.To(product)},
		},
	}
	if memory != "" {
		device.Capacity = map[resourcev1.QualifiedName]resourcev1.DeviceCapacity{
			"memory": {Value: resource.MustParse(memory)},
		}
	}
	return device
}

func nodeSlice(name, node string, generation int64, devices ...resourcev1.Device) resourcev1.ResourceSlice {
	return resourcev1.ResourceSlice{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: resourcev1.ResourceSliceSpec{
			Driver:   nvidiaGpuDeviceClassName,
			NodeName: ptr.To(node),
			Pool:     resourcev1.ResourcePool{Name: node, Generation: generation, ResourceSliceCount: 1},
			Devices:  devices,
		},
	}
}

func TestNodeGpuInventories(t *testing.T) {
	t4 := func(name string) resourcev1.Device { return gpuDevice(name, "gpu", "Tesla T4", "15Gi") }
	gib15 := int64(15 * 1024 * 1024 * 1024)

	otherDriver := nodeSlice("other-driver", testNode, 1, t4("gpu-0"))
	otherDriver.Spec.Driver = "example.com"

	allNodes := nodeSlice("all-nodes", testNode, 1, t4("gpu-0"))
	allNodes.Spec.NodeName = nil
	allNodes.Spec.AllNodes = ptr.To(true)

	perDevice := nodeSlice("per-device", testNode, 1)
	perDevice.Spec.NodeName = nil
	perDevice.Spec.PerDeviceNodeSelection = ptr.To(true)
	onNode1, onNode2 := t4("gpu-0"), t4("gpu-1")
	onNode1.NodeName = ptr.To(testNode)
	onNode2.NodeName = ptr.To(testNode2)
	perDevice.Spec.Devices = []resourcev1.Device{onNode1, onNode2}

	perDeviceWithoutFlag := nodeSlice("no-flag", testNode, 1)
	perDeviceWithoutFlag.Spec.NodeName = nil
	perDeviceWithoutFlag.Spec.Devices = []resourcev1.Device{onNode1}

	qualifiedNames := nodeSlice("qualified", testNode, 1, resourcev1.Device{
		Name: "gpu-0",
		Attributes: map[resourcev1.QualifiedName]resourcev1.DeviceAttribute{
			"gpu.nvidia.com/type":        {StringValue: ptr.To("gpu")},
			"gpu.nvidia.com/productName": {StringValue: ptr.To("NVIDIA A100")},
		},
		Capacity: map[resourcev1.QualifiedName]resourcev1.DeviceCapacity{
			"gpu.nvidia.com/memory": {Value: resource.MustParse("80Gi")},
		},
	})

	tainted := t4("gpu-0")
	tainted.Taints = []resourcev1.DeviceTaint{{Key: "gpu.nvidia.com/unhealthy", Effect: resourcev1.DeviceTaintEffectNoSchedule}}

	tests := []struct {
		name   string
		slices []resourcev1.ResourceSlice
		want   map[string]NodeGpuInventory
	}{
		{
			name:   "counts full GPUs and reads product and memory",
			slices: []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, t4("gpu-0"), t4("gpu-1"))},
			want:   map[string]NodeGpuInventory{testNode: {Count: 2, Product: "Tesla-T4", MemoryBytes: ptr.To(gib15)}},
		},
		{
			name: "skips mig and vfio devices",
			slices: []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1,
				t4("gpu-0"), gpuDevice("mig-0", "mig", "Tesla T4", "5Gi"), gpuDevice("vfio-0", "vfio", "Tesla T4", "15Gi"))},
			want: map[string]NodeGpuInventory{testNode: {Count: 1, Product: "Tesla-T4", MemoryBytes: ptr.To(gib15)}},
		},
		{
			name:   "a node with no full GPU is absent",
			slices: []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, gpuDevice("mig-0", "mig", "Tesla T4", "5Gi"))},
			want:   map[string]NodeGpuInventory{},
		},
		{
			name:   "no slices at all",
			slices: nil,
			want:   map[string]NodeGpuInventory{},
		},
		{
			name: "only the highest generation of a pool counts",
			slices: []resourcev1.ResourceSlice{
				nodeSlice("old", testNode, 1, t4("gpu-0"), t4("gpu-1")),
				nodeSlice("new", testNode, 2, t4("gpu-0")),
			},
			want: map[string]NodeGpuInventory{testNode: {Count: 1, Product: "Tesla-T4", MemoryBytes: ptr.To(gib15)}},
		},
		{
			name: "every slice of the highest generation counts",
			slices: []resourcev1.ResourceSlice{
				nodeSlice("old", testNode, 1, t4("gpu-0"), t4("gpu-1"), t4("gpu-2")),
				nodeSlice("part-a", testNode, 2, t4("gpu-0")),
				nodeSlice("part-b", testNode, 2, t4("gpu-1")),
			},
			want: map[string]NodeGpuInventory{testNode: {Count: 2, Product: "Tesla-T4", MemoryBytes: ptr.To(gib15)}},
		},
		{
			name: "generations are compared per pool",
			slices: []resourcev1.ResourceSlice{
				nodeSlice("a", testNode, 7, t4("gpu-0")),
				nodeSlice("b", testNode2, 1, t4("gpu-0")),
			},
			want: map[string]NodeGpuInventory{
				testNode:  {Count: 1, Product: "Tesla-T4", MemoryBytes: ptr.To(gib15)},
				testNode2: {Count: 1, Product: "Tesla-T4", MemoryBytes: ptr.To(gib15)},
			},
		},
		{
			name:   "matches a node through perDeviceNodeSelection",
			slices: []resourcev1.ResourceSlice{perDevice},
			want: map[string]NodeGpuInventory{
				testNode:  {Count: 1, Product: "Tesla-T4", MemoryBytes: ptr.To(gib15)},
				testNode2: {Count: 1, Product: "Tesla-T4", MemoryBytes: ptr.To(gib15)},
			},
		},
		{
			name:   "a device node name without perDeviceNodeSelection is ignored",
			slices: []resourcev1.ResourceSlice{perDeviceWithoutFlag},
			want:   map[string]NodeGpuInventory{},
		},
		{
			name:   "ignores slices that are not tied to a node",
			slices: []resourcev1.ResourceSlice{allNodes},
			want:   map[string]NodeGpuInventory{},
		},
		{
			name:   "ignores other DRA drivers",
			slices: []resourcev1.ResourceSlice{otherDriver},
			want:   map[string]NodeGpuInventory{},
		},
		{
			name:   "reads driver-qualified attribute and capacity names",
			slices: []resourcev1.ResourceSlice{qualifiedNames},
			want:   map[string]NodeGpuInventory{testNode: {Count: 1, Product: "NVIDIA-A100", MemoryBytes: ptr.To(int64(80 * 1024 * 1024 * 1024))}},
		},
		{
			name:   "a missing memory still reports count and product",
			slices: []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, gpuDevice("gpu-0", "gpu", "Tesla T4", ""))},
			want:   map[string]NodeGpuInventory{testNode: {Count: 1, Product: "Tesla-T4"}},
		},
		{
			name:   "a zero memory is treated as missing",
			slices: []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, gpuDevice("gpu-0", "gpu", "Tesla T4", "0"))},
			want:   map[string]NodeGpuInventory{testNode: {Count: 1, Product: "Tesla-T4"}},
		},
		{
			name: "a mixed node reports one GPU model with its own count and memory",
			slices: []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1,
				gpuDevice("gpu-0", "gpu", "NVIDIA A100", "80Gi"), t4("gpu-1"), t4("gpu-2"))},
			want: map[string]NodeGpuInventory{testNode: {Count: 2, Product: "Tesla-T4", MemoryBytes: ptr.To(gib15)}},
		},
		{
			name: "the last model by device name wins, even when it is the smaller group",
			slices: []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1,
				gpuDevice("gpu-0", "gpu", "NVIDIA A100", "80Gi"), gpuDevice("gpu-1", "gpu", "NVIDIA A100", "80Gi"), t4("gpu-2"))},
			want: map[string]NodeGpuInventory{testNode: {Count: 1, Product: "Tesla-T4", MemoryBytes: ptr.To(gib15)}},
		},
		{
			name: "the winner does not depend on the order of the devices",
			slices: []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1,
				t4("gpu-0"), gpuDevice("gpu-1", "gpu", "NVIDIA A100", "80Gi"))},
			want: map[string]NodeGpuInventory{testNode: {Count: 1, Product: "Tesla-T4", MemoryBytes: ptr.To(gib15)}},
		},
		{
			name: "a device without a type attribute is not a GPU",
			slices: []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1,
				resourcev1.Device{Name: "unknown-0"}, t4("gpu-0"))},
			want: map[string]NodeGpuInventory{testNode: {Count: 1, Product: "Tesla-T4", MemoryBytes: ptr.To(gib15)}},
		},
		{
			name:   "a tainted GPU is still counted",
			slices: []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, tainted)},
			want:   map[string]NodeGpuInventory{testNode: {Count: 1, Product: "Tesla-T4", MemoryBytes: ptr.To(gib15)}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := selectedNodeGpuInventories(tt.slices)
			if len(got) != len(tt.want) {
				t.Fatalf("got %d nodes %v, want %d nodes %v", len(got), got, len(tt.want), tt.want)
			}
			for node, want := range tt.want {
				actual, found := got[node]
				if !found {
					t.Fatalf("node %s is missing from %v", node, got)
				}
				if actual.Count != want.Count || actual.Product != want.Product ||
					ptr.Deref(actual.MemoryBytes, -1) != ptr.Deref(want.MemoryBytes, -1) {
					t.Errorf("node %s: got %+v (memory %d), want %+v (memory %d)", node, actual,
						ptr.Deref(actual.MemoryBytes, -1), want, ptr.Deref(want.MemoryBytes, -1))
				}
			}
		})
	}
}

func TestSanitizeProductName(t *testing.T) {
	tests := map[string]string{
		"Tesla T4":                     "Tesla-T4",
		"NVIDIA A100-SXM4-80GB":        "NVIDIA-A100-SXM4-80GB",
		"  NVIDIA   H100  80GB HBM3  ": "NVIDIA-H100-80GB-HBM3",
		"NVIDIA GeForce RTX 4090 (D)":  "NVIDIA-GeForce-RTX-4090-D",
		"NVIDIA L40S/PCIe":             "NVIDIA-L40SPCIe",
		"":                             "",
		"Tesla_T4.v2":                  "Tesla_T4.v2",
	}
	for input, want := range tests {
		if got := sanitizeProductName(input); got != want {
			t.Errorf("sanitizeProductName(%q) = %q, want %q", input, got, want)
		}
	}
}

// servedOnly builds a cached reader that serves ResourceSlices on the given API versions only,
// the way the real cache answers with NoKindMatchError for a version the cluster does not serve.
func servedOnly(version string, objects ...client.Object) client.Reader {
	servedGroupVersion := resourcev1.SchemeGroupVersion.Group + "/" + version
	return fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(objects...).
		WithInterceptorFuncs(interceptor.Funcs{
			List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
				var gvk schema.GroupVersionKind
				switch list.(type) {
				case *resourcev1.ResourceSliceList:
					gvk = resourcev1.SchemeGroupVersion.WithKind("ResourceSlice")
				case *resourcev1beta1.ResourceSliceList:
					gvk = resourcev1beta1.SchemeGroupVersion.WithKind("ResourceSlice")
				case *resourcev1beta2.ResourceSliceList:
					gvk = resourcev1beta2.SchemeGroupVersion.WithKind("ResourceSlice")
				default:
					return c.List(ctx, list, opts...)
				}
				if gvk.GroupVersion().String() != servedGroupVersion {
					return &meta.NoKindMatchError{GroupKind: gvk.GroupKind(), SearchedVersions: []string{gvk.Version}}
				}
				return c.List(ctx, list, opts...)
			},
		}).Build()
}

func TestNodeGpuInventoryReaderNegotiatesAPIVersion(t *testing.T) {
	v1Slice := nodeSlice("v1", testNode, 1, gpuDevice("gpu-0", "gpu", "Tesla T4", "15Gi"))

	v1beta2Slice := &resourcev1beta2.ResourceSlice{
		ObjectMeta: metav1.ObjectMeta{Name: "v1beta2"},
		Spec: resourcev1beta2.ResourceSliceSpec{
			Driver:   nvidiaGpuDeviceClassName,
			NodeName: ptr.To(testNode),
			Pool:     resourcev1beta2.ResourcePool{Name: testNode, Generation: 1, ResourceSliceCount: 1},
			Devices: []resourcev1beta2.Device{{
				Name: "gpu-0",
				Attributes: map[resourcev1beta2.QualifiedName]resourcev1beta2.DeviceAttribute{
					"type":        {StringValue: ptr.To("gpu")},
					"productName": {StringValue: ptr.To("Tesla T4")},
				},
				Capacity: map[resourcev1beta2.QualifiedName]resourcev1beta2.DeviceCapacity{
					"memory": {Value: resource.MustParse("15Gi")},
				},
			}},
		},
	}

	v1beta1Slice := &resourcev1beta1.ResourceSlice{
		ObjectMeta: metav1.ObjectMeta{Name: "v1beta1"},
		Spec: resourcev1beta1.ResourceSliceSpec{
			Driver:   nvidiaGpuDeviceClassName,
			NodeName: testNode,
			Pool:     resourcev1beta1.ResourcePool{Name: testNode, Generation: 1, ResourceSliceCount: 1},
			Devices: []resourcev1beta1.Device{{
				Name: "gpu-0",
				Basic: &resourcev1beta1.BasicDevice{
					Attributes: map[resourcev1beta1.QualifiedName]resourcev1beta1.DeviceAttribute{
						"type":        {StringValue: ptr.To("gpu")},
						"productName": {StringValue: ptr.To("Tesla T4")},
					},
					Capacity: map[resourcev1beta1.QualifiedName]resourcev1beta1.DeviceCapacity{
						"memory": {Value: resource.MustParse("15Gi")},
					},
				},
			}},
		},
	}

	tests := []struct {
		name   string
		reader client.Reader
	}{
		{name: "v1", reader: servedOnly("v1", &v1Slice)},
		{name: "v1beta2", reader: servedOnly("v1beta2", v1beta2Slice)},
		{name: "v1beta1", reader: servedOnly("v1beta1", v1beta1Slice)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inventory, err := NewNodeGpuInventoryReader(tt.reader).GetNodeGpuInventory(context.Background(), testNode)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if inventory == nil || inventory.Count != 1 || inventory.Product != "Tesla-T4" ||
				ptr.Deref(inventory.MemoryBytes, 0) != 15*1024*1024*1024 {
				t.Fatalf("unexpected inventory: %+v", inventory)
			}
		})
	}
}

func TestNodeGpuInventoryReaderWithoutDRA(t *testing.T) {
	reader := servedOnly("none")

	inventories, err := NewNodeGpuInventoryReader(reader).ListAllNodeGpuInventories(context.Background())
	if err != nil {
		t.Fatalf("a cluster without DRA must not be an error, got: %v", err)
	}
	if len(inventories) != 0 {
		t.Fatalf("expected no inventory, got %v", inventories)
	}
}

func TestNodeGpuInventoryReaderGetNodeWithoutGpu(t *testing.T) {
	slice := nodeSlice("s", testNode, 1, gpuDevice("gpu-0", "gpu", "Tesla T4", "15Gi"))
	inventory, err := NewNodeGpuInventoryReader(servedOnly("v1", &slice)).GetNodeGpuInventory(context.Background(), testNode2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if inventory != nil {
		t.Fatalf("a node without GPUs must return nil, got %+v", inventory)
	}
}

func TestNodeGpuInventoriesPerModel(t *testing.T) {
	a100 := func(name string) resourcev1.Device { return gpuDevice(name, "gpu", "NVIDIA A100", "80Gi") }
	t4 := func(name string) resourcev1.Device { return gpuDevice(name, "gpu", "Tesla T4", "15Gi") }
	gib := int64(1024 * 1024 * 1024)

	t.Run("groups one node's GPUs by device name and sanitizes the product", func(t *testing.T) {
		slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, a100("gpu-0"), t4("gpu-1"), t4("gpu-2"))}

		got := NodeGpuInventories(slices, testNode)

		want := map[string]NodeGpuInventory{
			"NVIDIA A100": {Count: 1, Product: "NVIDIA-A100", MemoryBytes: ptr.To(80 * gib)},
			"Tesla T4":    {Count: 2, Product: "Tesla-T4", MemoryBytes: ptr.To(15 * gib)},
		}
		assertModels(t, got, want)
	})

	t.Run("keeps only the requested node", func(t *testing.T) {
		slices := []resourcev1.ResourceSlice{
			nodeSlice("a", testNode, 1, t4("gpu-0")),
			nodeSlice("b", testNode2, 1, a100("gpu-0"), a100("gpu-1")),
		}

		assertModels(t, NodeGpuInventories(slices, testNode2),
			map[string]NodeGpuInventory{"NVIDIA A100": {Count: 2, Product: "NVIDIA-A100", MemoryBytes: ptr.To(80 * gib)}})
	})

	t.Run("a node without a full GPU has no models", func(t *testing.T) {
		slices := []resourcev1.ResourceSlice{nodeSlice("a", testNode, 1, gpuDevice("mig-0", "mig", "Tesla T4", "5Gi"))}

		assertModels(t, NodeGpuInventories(slices, testNode), map[string]NodeGpuInventory{})
		assertModels(t, NodeGpuInventories(slices, "unknown-node"), map[string]NodeGpuInventory{})
	})

	t.Run("the last device overwrites the memory of its model", func(t *testing.T) {
		slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1,
			gpuDevice("gpu-0", "gpu", "Tesla T4", "15Gi"), gpuDevice("gpu-1", "gpu", "Tesla T4", "16Gi"))}

		assertModels(t, NodeGpuInventories(slices, testNode),
			map[string]NodeGpuInventory{"Tesla T4": {Count: 2, Product: "Tesla-T4", MemoryBytes: ptr.To(16 * gib)}})
	})

	t.Run("a device without memory leaves the earlier memory", func(t *testing.T) {
		slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1,
			gpuDevice("gpu-0", "gpu", "Tesla T4", "15Gi"), gpuDevice("gpu-1", "gpu", "Tesla T4", ""))}

		assertModels(t, NodeGpuInventories(slices, testNode),
			map[string]NodeGpuInventory{"Tesla T4": {Count: 2, Product: "Tesla-T4", MemoryBytes: ptr.To(15 * gib)}})
	})

	t.Run("memory is per GPU, not a sum", func(t *testing.T) {
		slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, t4("gpu-0"), t4("gpu-1"), t4("gpu-2"), t4("gpu-3"))}

		got := NodeGpuInventories(slices, testNode)["Tesla T4"]

		if got.Count != 4 || ptr.Deref(got.MemoryBytes, 0) != 15*gib {
			t.Fatalf("want 4 GPUs of 15Gi each, got %+v (memory %d)", got, ptr.Deref(got.MemoryBytes, 0))
		}
	})
}

func TestSelectGpuModel(t *testing.T) {
	models := map[string]NodeGpuInventory{
		"NVIDIA A100": {Count: 2, Product: "NVIDIA-A100"},
		"Tesla T4":    {Count: 1, Product: "Tesla-T4"},
	}

	for run := 0; run < 20; run++ {
		if got := selectGpuModel(models); got == nil || got.Product != "Tesla-T4" || got.Count != 1 {
			t.Fatalf("run %d: the last model by device name must win, got %+v", run, got)
		}
	}
	if got := selectGpuModel(map[string]NodeGpuInventory{}); got != nil {
		t.Fatalf("a node without models must select nothing, got %+v", got)
	}
}

func assertModels(t *testing.T, got, want map[string]NodeGpuInventory) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d models %v, want %d models %v", len(got), got, len(want), want)
	}
	for name, wantModel := range want {
		gotModel, found := got[name]
		if !found {
			t.Fatalf("model %q is missing from %v", name, got)
		}
		if gotModel.Count != wantModel.Count || gotModel.Product != wantModel.Product ||
			ptr.Deref(gotModel.MemoryBytes, -1) != ptr.Deref(wantModel.MemoryBytes, -1) {
			t.Errorf("model %q: got %+v (memory %d), want %+v (memory %d)", name, gotModel,
				ptr.Deref(gotModel.MemoryBytes, -1), wantModel, ptr.Deref(wantModel.MemoryBytes, -1))
		}
	}
}

func TestNodeGpuInventoryReaderReturnsListErrors(t *testing.T) {
	cause := errors.New("informer cannot sync: forbidden")
	failing := fake.NewClientBuilder().WithScheme(testScheme()).
		WithInterceptorFuncs(interceptor.Funcs{
			List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
				return cause
			},
		}).Build()
	reader := NewNodeGpuInventoryReader(failing)

	t.Run("ListNodeGpuInventories", func(t *testing.T) {
		inventories, err := reader.ListNodeGpuInventories(context.Background(), testNode)
		if !errors.Is(err, cause) || inventories != nil {
			t.Fatalf("want the list error and no inventories, got %v and %v", err, inventories)
		}
	})

	t.Run("GetNodeGpuInventory", func(t *testing.T) {
		inventory, err := reader.GetNodeGpuInventory(context.Background(), testNode)
		if !errors.Is(err, cause) || inventory != nil {
			t.Fatalf("want the list error and no inventory, got %v and %v", err, inventory)
		}
	})

	t.Run("ListAllNodeGpuInventories", func(t *testing.T) {
		inventories, err := reader.ListAllNodeGpuInventories(context.Background())
		if !errors.Is(err, cause) || inventories != nil {
			t.Fatalf("want the list error and no inventories, got %v and %v", err, inventories)
		}
	})
}
