/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dra

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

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
			for _, node := range []string{testNode, testNode2} {
				models := NodeGpuInventories(tt.slices, node)

				want, expected := tt.want[node]
				if !expected {
					if len(models) != 0 {
						t.Fatalf("node %s must have no GPUs, got %v", node, models)
					}
					continue
				}
				if len(models) != 1 {
					t.Fatalf("node %s: want one GPU model, got %v", node, models)
				}
				for _, actual := range models {
					if actual.Count != want.Count || actual.Product != want.Product ||
						ptr.Deref(actual.MemoryBytes, -1) != ptr.Deref(want.MemoryBytes, -1) {
						t.Errorf("node %s: got %+v (memory %d), want %+v (memory %d)", node, actual,
							ptr.Deref(actual.MemoryBytes, -1), want, ptr.Deref(want.MemoryBytes, -1))
					}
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
			inventories, err := NewNodeGpuInventoryReader(tt.reader).GetNodeGpuInventory(context.Background(), testNode)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(inventories) != 1 || inventories[0].Count != 1 || inventories[0].Product != "Tesla-T4" ||
				ptr.Deref(inventories[0].MemoryBytes, 0) != 15*1024*1024*1024 {
				t.Fatalf("unexpected inventory: %+v", inventories)
			}
		})
	}
}

func TestNodeGpuInventoryReaderWithoutDRA(t *testing.T) {
	reader := servedOnly("none")

	inventories, err := NewNodeGpuInventoryReader(reader).GetNodeGpuInventory(context.Background(), testNode)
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
}

// poolOf builds the slices of one pool published as `count` slices: slice i holds `perSlice` GPUs.
func poolOf(node string, generation, count int64, perSlice int) []*resourcev1.ResourceSlice {
	slices := make([]*resourcev1.ResourceSlice, 0, count)
	for i := int64(0); i < count; i++ {
		devices := make([]resourcev1.Device, 0, perSlice)
		for gpu := 0; gpu < perSlice; gpu++ {
			devices = append(devices, gpuDevice(fmt.Sprintf("g%d-s%d-gpu%d", generation, i, gpu), "gpu", "Tesla T4", "15Gi"))
		}
		slice := nodeSlice(fmt.Sprintf("%s-g%d-s%d", node, generation, i), node, generation, devices...)
		slice.Spec.Pool.ResourceSliceCount = count
		slices = append(slices, &slice)
	}
	return slices
}

// readerThatLatesSlices returns a reader over `slices` whose cache has not received the slices named
// in `late` during its first `lateReads` reads, the way the cache fills as the driver writes a pool.
// It reads again almost at once, and gives up after `wait`.
func readerThatLatesSlices(wait time.Duration, lateReads int, late map[string]bool, slices ...*resourcev1.ResourceSlice) (*NodeGpuInventoryReader, *int) {
	reads := 0
	objects := make([]client.Object, 0, len(slices))
	for _, slice := range slices {
		objects = append(objects, slice)
	}

	cache := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(objects...).
		WithInterceptorFuncs(interceptor.Funcs{
			List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
				if err := c.List(ctx, list, opts...); err != nil {
					return err
				}
				sliceList, isSlices := list.(*resourcev1.ResourceSliceList)
				if !isSlices {
					return nil
				}
				reads++
				if reads <= lateReads {
					received := sliceList.Items[:0]
					for _, slice := range sliceList.Items {
						if !late[slice.Name] {
							received = append(received, slice)
						}
					}
					sliceList.Items = received
				}
				return nil
			},
		}).Build()

	reader := NewNodeGpuInventoryReader(cache)
	reader.completePoolsWait = wait
	reader.completePoolsPollInterval = time.Millisecond
	return reader, &reads
}

func TestListSlicesWaitsForTheRestOfAPool(t *testing.T) {
	pool := poolOf(testNode, 1, 2, 4)
	reader, reads := readerThatLatesSlices(5*time.Second, 3, map[string]bool{pool[1].Name: true}, pool...)

	inventories, err := reader.GetNodeGpuInventory(context.Background(), testNode)

	if err != nil || len(inventories) != 1 || inventories[0].Count != 8 {
		t.Fatalf("want all 8 GPUs of both slices, got %+v and %v", inventories, err)
	}
	if *reads != 4 {
		t.Fatalf("want 3 reads that saw half of the pool and a 4th that saw all of it, got %d", *reads)
	}
}

func TestListSlicesWaitsForTheNewGenerationOfAPool(t *testing.T) {
	// 8 GPUs in generation 1. Generation 2 has 6, in two slices, and its second slice is late.
	old, current := poolOf(testNode, 1, 2, 4), poolOf(testNode, 2, 2, 3)
	reader, _ := readerThatLatesSlices(5*time.Second, 3, map[string]bool{current[1].Name: true}, append(old, current...)...)

	inventories, err := reader.GetNodeGpuInventory(context.Background(), testNode)

	if err != nil || len(inventories) != 1 || inventories[0].Count != 6 {
		t.Fatalf("want the 6 GPUs of the complete generation 2, not 3 of its first slice, got %+v and %v", inventories, err)
	}
}

func TestListSlicesFailsWhenAPoolStaysIncomplete(t *testing.T) {
	pool := poolOf(testNode, 1, 2, 4)
	reader, reads := readerThatLatesSlices(30*time.Millisecond, 1<<30, map[string]bool{pool[1].Name: true}, pool...)

	inventories, err := reader.GetNodeGpuInventory(context.Background(), testNode)

	if err == nil || inventories != nil {
		t.Fatalf("a pool that never completes must not give a partial inventory, got %+v and %v", inventories, err)
	}
	if !strings.Contains(err.Error(), testNode) || *reads < 2 {
		t.Fatalf("want an error naming the pool after several reads, got %v after %d reads", err, *reads)
	}
	if _, err := reader.ListNodeGpuInventories(context.Background(), testNode); err == nil {
		t.Fatal("want every caller of listSlices to get the error, not a partial list")
	}
}

func TestListSlicesStopsWaitingWhenTheContextEnds(t *testing.T) {
	pool := poolOf(testNode, 1, 2, 4)
	reader, _ := readerThatLatesSlices(time.Hour, 1<<30, map[string]bool{pool[1].Name: true}, pool...)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := reader.GetNodeGpuInventory(ctx, testNode)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want the context error while waiting for the pool, got %v", err)
	}
}

func TestListSlicesDoesNotWaitWhenNothingIsMissing(t *testing.T) {
	foreignPool := nodeSlice("other-driver", testNode2, 1, gpuDevice("gpu-0", "gpu", "Tesla T4", "15Gi"))
	foreignPool.Spec.Driver = "example.com"
	foreignPool.Spec.Pool.ResourceSliceCount = 5 // another driver's incomplete pool is not our concern

	noCount := nodeSlice("no-count", "node-3", 1, gpuDevice("gpu-0", "gpu", "Tesla T4", "15Gi"))
	noCount.Spec.Pool.ResourceSliceCount = 0

	complete := poolOf(testNode, 1, 2, 4)
	reader, reads := readerThatLatesSlices(time.Hour, 0, nil, append(complete, &foreignPool, &noCount)...)

	if _, err := reader.ListNodeGpuInventories(context.Background(), testNode); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *reads != 1 {
		t.Fatalf("want one read when no NVIDIA pool is missing a slice, got %d", *reads)
	}
}

func TestListSlicesWaitsForTheIncompletePoolAmongManyNodes(t *testing.T) {
	complete, lateNode := poolOf(testNode, 1, 2, 4), poolOf(testNode2, 1, 2, 2)
	reader, _ := readerThatLatesSlices(5*time.Second, 3, map[string]bool{lateNode[1].Name: true}, append(complete, lateNode...)...)

	first, firstErr := reader.GetNodeGpuInventory(context.Background(), testNode)
	second, secondErr := reader.GetNodeGpuInventory(context.Background(), testNode2)

	if firstErr != nil || secondErr != nil || len(first) != 1 || len(second) != 1 || first[0].Count != 8 || second[0].Count != 4 {
		t.Fatalf("want both nodes complete, 8 and 4 GPUs, got %v (%v) and %v (%v)", first, firstErr, second, secondErr)
	}
}

func TestIncompletePools(t *testing.T) {
	slice := func(name, pool string, generation, count int64, driver string) resourcev1.ResourceSlice {
		return resourcev1.ResourceSlice{
			ObjectMeta: metav1.ObjectMeta{Name: name},
			Spec: resourcev1.ResourceSliceSpec{
				Driver:   driver,
				NodeName: ptr.To("n"),
				Pool:     resourcev1.ResourcePool{Name: pool, Generation: generation, ResourceSliceCount: count},
			},
		}
	}

	otherNode := func(s resourcev1.ResourceSlice) resourcev1.ResourceSlice {
		s.Spec.NodeName = ptr.To("another-node")
		return s
	}

	tests := []struct {
		name   string
		slices []resourcev1.ResourceSlice
		want   []string
	}{
		{name: "no slices", want: nil},
		{name: "every slice of the pool", slices: []resourcev1.ResourceSlice{
			slice("a", "p", 1, 2, nvidiaGpuDeviceClassName), slice("b", "p", 1, 2, nvidiaGpuDeviceClassName)}, want: nil},
		{name: "a missing slice", slices: []resourcev1.ResourceSlice{slice("a", "p", 1, 2, nvidiaGpuDeviceClassName)}, want: []string{"p"}},
		{name: "only the latest generation counts, so a complete old one does not hide a missing slice", slices: []resourcev1.ResourceSlice{
			slice("a", "p", 1, 1, nvidiaGpuDeviceClassName), slice("b", "p", 2, 2, nvidiaGpuDeviceClassName)}, want: []string{"p"}},
		{name: "a complete latest generation is complete whatever an old one held", slices: []resourcev1.ResourceSlice{
			slice("a", "p", 1, 3, nvidiaGpuDeviceClassName), slice("b", "p", 2, 1, nvidiaGpuDeviceClassName)}, want: nil},
		{name: "an unset count is complete", slices: []resourcev1.ResourceSlice{slice("a", "p", 1, 0, nvidiaGpuDeviceClassName)}, want: nil},
		{name: "other drivers are ignored", slices: []resourcev1.ResourceSlice{slice("a", "p", 1, 2, "example.com")}, want: nil},
		{name: "a pool of another node is not the node's concern", slices: []resourcev1.ResourceSlice{
			otherNode(slice("a", "p", 1, 2, nvidiaGpuDeviceClassName))}, want: nil},
		{name: "only the pools of the node are listed", slices: []resourcev1.ResourceSlice{
			slice("a", "mine", 1, 2, nvidiaGpuDeviceClassName), otherNode(slice("b", "theirs", 1, 2, nvidiaGpuDeviceClassName))}, want: []string{"mine"}},
		{name: "several pools are listed in name order", slices: []resourcev1.ResourceSlice{
			slice("a", "z-pool", 1, 2, nvidiaGpuDeviceClassName), slice("b", "a-pool", 1, 2, nvidiaGpuDeviceClassName),
			slice("c", "ok-pool", 1, 1, nvidiaGpuDeviceClassName)}, want: []string{"a-pool", "z-pool"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := incompletePools(tt.slices, "n"); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNodeGpuInventoriesMemory(t *testing.T) {
	t4 := func(name, memory string) resourcev1.Device { return gpuDevice(name, "gpu", "Tesla T4", memory) }
	gib := int64(1024 * 1024 * 1024)

	t.Run("the memory of a model is the largest published, whatever the order of the devices", func(t *testing.T) {
		for name, devices := range map[string][]resourcev1.Device{
			"smaller first": {t4("gpu-0", "15Gi"), t4("gpu-1", "16Gi")},
			"larger first":  {t4("gpu-0", "16Gi"), t4("gpu-1", "15Gi")},
		} {
			slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, devices...)}

			got := NodeGpuInventories(slices, testNode)["Tesla T4"]

			if got.Count != 2 || ptr.Deref(got.MemoryBytes, 0) != 16*gib {
				t.Errorf("%s: want 2 GPUs with 16Gi, got %+v (memory %d)", name, got, ptr.Deref(got.MemoryBytes, 0))
			}
		}
	})

	t.Run("a first device without memory does not stop a later one from setting it", func(t *testing.T) {
		withoutMemory := resourcev1.Device{Name: "gpu-0", Attributes: t4("x", "1Gi").Attributes}
		slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, withoutMemory, t4("gpu-1", "15Gi"))}

		got := NodeGpuInventories(slices, testNode)["Tesla T4"]

		if got.Count != 2 || ptr.Deref(got.MemoryBytes, 0) != 15*gib {
			t.Fatalf("want 2 GPUs with 15Gi, got %+v", got)
		}
	})

	t.Run("a model whose devices publish no memory has none", func(t *testing.T) {
		withoutMemory := resourcev1.Device{Name: "gpu-0", Attributes: t4("x", "1Gi").Attributes}
		slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, withoutMemory)}

		got := NodeGpuInventories(slices, testNode)["Tesla T4"]

		if got.Count != 1 || got.MemoryBytes != nil {
			t.Fatalf("want 1 GPU without memory, got %+v", got)
		}
	})
}

func TestGetNodeGpuInventoryListsTheModelsInProductOrder(t *testing.T) {
	slice := nodeSlice("s", testNode, 1,
		gpuDevice("gpu-0", "gpu", "Tesla T4", "15Gi"), gpuDevice("gpu-1", "gpu", "NVIDIA H100", "80Gi"),
		gpuDevice("gpu-2", "gpu", "NVIDIA A100", "80Gi"))
	reader := NewNodeGpuInventoryReader(servedOnly("v1", &slice))

	for run := 0; run < 20; run++ {
		inventories, err := reader.GetNodeGpuInventory(context.Background(), testNode)
		if err != nil || len(inventories) != 3 ||
			inventories[0].Product != "NVIDIA-A100" || inventories[1].Product != "NVIDIA-H100" || inventories[2].Product != "Tesla-T4" {
			t.Fatalf("run %d: want the three models in product name order, got %+v and %v", run, inventories, err)
		}
	}
}

func TestGetNodeGpuInventoryOfANodeWithoutGpus(t *testing.T) {
	reader := NewNodeGpuInventoryReader(servedOnly("v1"))

	inventories, err := reader.GetNodeGpuInventory(context.Background(), testNode)

	if err != nil || len(inventories) != 0 {
		t.Fatalf("want an empty list and no error, got %+v and %v", inventories, err)
	}
}

func TestListSlicesIgnoresAnIncompletePoolOfAnotherNode(t *testing.T) {
	mine, theirs := poolOf(testNode, 1, 2, 4), poolOf(testNode2, 1, 2, 4)
	reader, reads := readerThatLatesSlices(time.Hour, 1<<30, map[string]bool{theirs[1].Name: true}, append(mine, theirs...)...)

	inventories, err := reader.GetNodeGpuInventory(context.Background(), testNode)

	if err != nil || len(inventories) != 1 || inventories[0].Count != 8 {
		t.Fatalf("want the node's 8 GPUs although another node's pool is incomplete, got %+v and %v", inventories, err)
	}
	if *reads != 1 {
		t.Fatalf("want one read, as no pool of this node is missing a slice, got %d", *reads)
	}
}

func TestListSlicesStillRejectsAPartialInventoryOfTheRequestedNode(t *testing.T) {
	mine, theirs := poolOf(testNode, 1, 2, 4), poolOf(testNode2, 1, 2, 4)
	reader, _ := readerThatLatesSlices(30*time.Millisecond, 1<<30, map[string]bool{theirs[1].Name: true}, append(mine, theirs...)...)

	inventories, err := reader.GetNodeGpuInventory(context.Background(), testNode2)

	if err == nil || inventories != nil {
		t.Fatalf("want an error, not 4 of the node's 8 GPUs, got %+v and %v", inventories, err)
	}
}

func TestIncompletePoolsOfAPoolThatSpansNodes(t *testing.T) {
	// One pool of two slices. Each slice holds the devices of a different node.
	device := func(name, node string) resourcev1.Device {
		d := gpuDevice(name, "gpu", "Tesla T4", "15Gi")
		d.NodeName = ptr.To(node)
		return d
	}
	shared := func(name string, devices ...resourcev1.Device) resourcev1.ResourceSlice {
		return resourcev1.ResourceSlice{
			ObjectMeta: metav1.ObjectMeta{Name: name},
			Spec: resourcev1.ResourceSliceSpec{
				Driver:                 nvidiaGpuDeviceClassName,
				PerDeviceNodeSelection: ptr.To(true),
				Pool:                   resourcev1.ResourcePool{Name: "shared", Generation: 1, ResourceSliceCount: 2},
				Devices:                devices,
			},
		}
	}
	onlyFirst := []resourcev1.ResourceSlice{shared("a", device("gpu-0", testNode))}

	if got := incompletePools(onlyFirst, testNode); !reflect.DeepEqual(got, []string{"shared"}) {
		t.Fatalf("want the pool incomplete for the node whose slice arrived, got %v", got)
	}
	if got := incompletePools(onlyFirst, testNode2); !reflect.DeepEqual(got, []string{"shared"}) {
		t.Fatalf("want the pool incomplete for a node it may describe in the slice not received yet, got %v", got)
	}

	both := append(onlyFirst, shared("b", device("gpu-1", testNode2)))
	if got := incompletePools(both, testNode); got != nil {
		t.Fatalf("want the pool complete once both slices arrived, got %v", got)
	}
}

func TestListSlicesWaitsForTheSliceOfAPerDevicePoolThatHoldsTheNode(t *testing.T) {
	// One pool of two slices that select nodes per device. The slice with the devices of testNode2 is
	// the one that arrives late, so nothing received yet says that the pool describes testNode2.
	shared := func(name string, devices ...resourcev1.Device) *resourcev1.ResourceSlice {
		return &resourcev1.ResourceSlice{
			ObjectMeta: metav1.ObjectMeta{Name: name},
			Spec: resourcev1.ResourceSliceSpec{
				Driver:                 nvidiaGpuDeviceClassName,
				PerDeviceNodeSelection: ptr.To(true),
				Pool:                   resourcev1.ResourcePool{Name: "shared", Generation: 1, ResourceSliceCount: 2},
				Devices:                devices,
			},
		}
	}
	device := func(name, node string) resourcev1.Device {
		d := gpuDevice(name, "gpu", "Tesla T4", "15Gi")
		d.NodeName = ptr.To(node)
		return d
	}
	first, second := shared("a", device("gpu-0", testNode)), shared("b", device("gpu-1", testNode2), device("gpu-2", testNode2))

	t.Run("the node is read once the slice that holds its devices arrived", func(t *testing.T) {
		reader, reads := readerThatLatesSlices(5*time.Second, 3, map[string]bool{second.Name: true}, first, second)

		inventories, err := reader.GetNodeGpuInventory(context.Background(), testNode2)

		if err != nil || len(inventories) != 1 || inventories[0].Count != 2 {
			t.Fatalf("want the node's 2 GPUs from the late slice, not no GPUs, got %+v and %v", inventories, err)
		}
		if *reads != 4 {
			t.Fatalf("want 3 reads that waited for the pool and a 4th that saw it complete, got %d", *reads)
		}
	})

	t.Run("a pool that stays incomplete is an error, not an empty inventory", func(t *testing.T) {
		reader, _ := readerThatLatesSlices(30*time.Millisecond, 1<<30, map[string]bool{second.Name: true}, first, second)

		inventories, err := reader.GetNodeGpuInventory(context.Background(), testNode2)

		if err == nil || inventories != nil {
			t.Fatalf("want an error while the node's devices may be in a missing slice, got %+v and %v", inventories, err)
		}
	})
}
