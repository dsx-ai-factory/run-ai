/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package parsers_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	resourcev1 "k8s.io/api/resource/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/config"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/handlers/parsers"
)

const (
	readerTestA100Label = "A100-SXM4-80GB"
	readerTestGib       = int64(1024 * 1024 * 1024)
)

func readerTestDevice(name, deviceType, product, memory string) resourcev1.Device {
	return resourcev1.Device{
		Name: name,
		Attributes: map[resourcev1.QualifiedName]resourcev1.DeviceAttribute{
			"type":        {StringValue: ptr.To(deviceType)},
			"productName": {StringValue: ptr.To(product)},
		},
		Capacity: map[resourcev1.QualifiedName]resourcev1.DeviceCapacity{
			"memory": {Value: resource.MustParse(memory)},
		},
	}
}

func readerTestT4(name string) resourcev1.Device {
	return readerTestDevice(name, "gpu", "Tesla T4", "15Gi")
}

func readerTestA100(name string) resourcev1.Device {
	return readerTestDevice(name, "gpu", "NVIDIA A100", "80Gi")
}

func readerTestH100(name string) resourcev1.Device {
	return readerTestDevice(name, "gpu", "NVIDIA H100", "80Gi")
}

func readerTestSlice(name, nodeName, driver string, devices ...resourcev1.Device) *resourcev1.ResourceSlice {
	return &resourcev1.ResourceSlice{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: resourcev1.ResourceSliceSpec{
			Driver:   driver,
			NodeName: ptr.To(nodeName),
			Pool:     resourcev1.ResourcePool{Name: nodeName, Generation: 1, ResourceSliceCount: 1},
			Devices:  devices,
		},
	}
}

// readerTestNode is an NVIDIA GPU node, which is the one that has ResourceSlices to read.
func readerTestNode(name string, labels map[string]string) *corev1.Node {
	nodeLabels := map[string]string{config.Config().NvidiaGPULabel: "true"}
	for key, value := range labels {
		nodeLabels[key] = value
	}
	return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: nodeLabels}}
}

// listCalls records what the ResourceSlice List interceptor was asked on each call.
type listCalls struct {
	count       int
	hadDeadline bool
	deadline    time.Time
}

func readerFailingListsWith(t *testing.T, calls *listCalls, err error) parsers.NodeGpuInfoReader {
	cached := fake.NewClientBuilder().WithScheme(readerTestScheme(t)).WithInterceptorFuncs(interceptor.Funcs{
		List: func(ctx context.Context, _ client.WithWatch, _ client.ObjectList, _ ...client.ListOption) error {
			calls.count++
			calls.deadline, calls.hadDeadline = ctx.Deadline()
			return err
		},
	}).Build()
	return parsers.NewNodeGpuInfoReader(cached)
}

func readerTestScheme(t *testing.T) *runtime.Scheme {
	scheme := runtime.NewScheme()
	require.NoError(t, resourcev1.AddToScheme(scheme))
	return scheme
}

func readerOver(t *testing.T, slices ...*resourcev1.ResourceSlice) parsers.NodeGpuInfoReader {
	builder := fake.NewClientBuilder().WithScheme(readerTestScheme(t))
	for _, slice := range slices {
		builder = builder.WithObjects(slice)
	}
	return parsers.NewNodeGpuInfoReader(builder.Build())
}

func TestNodeGpuInfoReaderReadsTheTypeCountAndMemoryFromTheNodesResourceSlices(t *testing.T) {
	reader := readerOver(t, readerTestSlice("s", "node-1", "gpu.nvidia.com", readerTestT4("gpu-0"), readerTestT4("gpu-1")))

	info := reader.GpuInfo(readerTestNode("node-1", nil))

	require.NotNil(t, info)
	require.Equal(t, "Tesla-T4", info.GpuType)
	require.Equal(t, int32(2), info.GpuCount)
	require.Equal(t, ptr.To(15*readerTestGib), info.GpuMemoryBytes)
}

func TestNodeGpuInfoReaderReportsTheGpuTypeInTheSameFormAsTheGfdLabel(t *testing.T) {
	fromLabel := readerOver(t).GpuInfo(readerTestNode("node-1", map[string]string{parsers.NvidiaGpuTypeLabelKey: "Tesla-T4"}))
	reader := readerOver(t, readerTestSlice("s", "node-1", "gpu.nvidia.com", readerTestT4("gpu-0")))

	fromSlices := reader.GpuInfo(readerTestNode("node-1", nil))

	require.NotNil(t, fromLabel)
	require.NotNil(t, fromSlices)
	require.Equal(t, fromLabel.GpuType, fromSlices.GpuType)
}

func TestNodeGpuInfoReaderPrefersTheGfdLabelsOverTheResourceSlices(t *testing.T) {
	reader := readerOver(t, readerTestSlice("s", "node-1", "gpu.nvidia.com", readerTestT4("gpu-0")))
	node := readerTestNode("node-1", map[string]string{parsers.NvidiaGpuTypeLabelKey: readerTestA100Label, parsers.NvidiaGpuCountLabelKey: "4"})

	info := reader.GpuInfo(node)

	require.NotNil(t, info)
	require.Equal(t, readerTestA100Label, info.GpuType)
	require.Equal(t, int32(4), info.GpuCount)
	require.Nil(t, info.GpuMemoryBytes)
}

func TestNodeGpuInfoReaderPrefersTheAmdLabelsOverTheResourceSlices(t *testing.T) {
	reader := readerOver(t, readerTestSlice("s", "node-1", "gpu.nvidia.com", readerTestT4("gpu-0")))
	node := readerTestNode("node-1", map[string]string{parsers.AmdGpuTypeLabelPrefix + "VI": "2"})

	info := reader.GpuInfo(node)

	require.NotNil(t, info)
	require.Equal(t, int32(2), info.GpuCount)
	require.NotEqual(t, "Tesla-T4", info.GpuType)
}

func TestNodeGpuInfoReaderFallsBackToTheSlicesWhenAnAmdLabelKeyIsMalformed(t *testing.T) {
	reader := readerOver(t, readerTestSlice("s", "node-1", "gpu.nvidia.com", readerTestT4("gpu-0")))
	node := readerTestNode("node-1", map[string]string{parsers.AmdGpuTypeLabelPrefix + parsers.AmdGpuTypeLabelPrefix + "X": "1"})

	info := reader.GpuInfo(node)

	require.NotNil(t, info)
	require.Equal(t, "Tesla-T4", info.GpuType)
	require.Equal(t, int32(1), info.GpuCount)
	require.Equal(t, ptr.To(15*readerTestGib), info.GpuMemoryBytes)
}

func TestNodeGpuInfoReaderReportsNoGpuInfoForANodeWithNoGpuLabelsAndNoSlices(t *testing.T) {
	require.Nil(t, readerOver(t).GpuInfo(readerTestNode("node-1", nil)))
}

func TestNodeGpuInfoReaderDoesNotReadTheSlicesOfANodeThatIsNotAnNvidiaGpuNode(t *testing.T) {
	reader := readerOver(t, readerTestSlice("s", "node-1", "gpu.nvidia.com", readerTestT4("gpu-0")))
	node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "node-1"}}

	require.Nil(t, reader.GpuInfo(node))
}

func TestNodeGpuInfoReaderIgnoresTheSlicesOfOtherNodes(t *testing.T) {
	reader := readerOver(t, readerTestSlice("s", "another-node", "gpu.nvidia.com", readerTestT4("gpu-0")))

	require.Nil(t, reader.GpuInfo(readerTestNode("node-1", nil)))
}

func TestNodeGpuInfoReaderIgnoresTheSlicesOfOtherDraDrivers(t *testing.T) {
	reader := readerOver(t, readerTestSlice("s", "node-1", "example.com", readerTestT4("gpu-0")))

	require.Nil(t, reader.GpuInfo(readerTestNode("node-1", nil)))
}

func TestNodeGpuInfoReaderDoesNotCountMigDevicesAsGpus(t *testing.T) {
	reader := readerOver(t, readerTestSlice("s", "node-1", "gpu.nvidia.com", readerTestDevice("mig-0", "mig", "Tesla T4", "5Gi")))

	require.Nil(t, reader.GpuInfo(readerTestNode("node-1", nil)))
}

func TestNodeGpuInfoReaderGivesEachNodeItsOwnSlices(t *testing.T) {
	reader := readerOver(t,
		readerTestSlice("first", "node-1", "gpu.nvidia.com", readerTestT4("gpu-0")),
		readerTestSlice("second", "node-2", "gpu.nvidia.com", readerTestT4("gpu-0"), readerTestT4("gpu-1"), readerTestT4("gpu-2")))

	info1 := reader.GpuInfo(readerTestNode("node-1", nil))
	require.NotNil(t, info1)
	require.Equal(t, "Tesla-T4", info1.GpuType)
	require.Equal(t, int32(1), info1.GpuCount)
	require.Equal(t, ptr.To(15*readerTestGib), info1.GpuMemoryBytes)

	info2 := reader.GpuInfo(readerTestNode("node-2", nil))
	require.NotNil(t, info2)
	require.Equal(t, "Tesla-T4", info2.GpuType)
	require.Equal(t, int32(3), info2.GpuCount)
	require.Equal(t, ptr.To(15*readerTestGib), info2.GpuMemoryBytes)

	require.Nil(t, reader.GpuInfo(&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "cpu-node"}}))
}

func TestNodeGpuInfoReaderReportsNoGpuInfoWhenTheResourceSlicesCannotBeListed(t *testing.T) {
	reader := readerFailingListsWith(t, &listCalls{}, errors.New("cache is not ready"))

	require.Nil(t, reader.GpuInfo(readerTestNode("node-1", nil)))
}

func TestNodeGpuInfoReaderDescribesAMixedNodeByTheModelWithTheMostGpusEvenWhenItSortsFirst(t *testing.T) {
	reader := readerOver(t, readerTestSlice("s", "node-1", "gpu.nvidia.com",
		readerTestA100("gpu-0"), readerTestA100("gpu-1"), readerTestA100("gpu-2"), readerTestT4("gpu-3")))

	info := reader.GpuInfo(readerTestNode("node-1", nil))

	require.NotNil(t, info)
	require.Equal(t, "NVIDIA-A100", info.GpuType)
	require.Equal(t, int32(3), info.GpuCount)
	require.Equal(t, ptr.To(80*readerTestGib), info.GpuMemoryBytes)
}

func TestNodeGpuInfoReaderDescribesAMixedNodeByOneModelWithItsOwnCountAndMemory(t *testing.T) {
	reader := readerOver(t, readerTestSlice("s", "node-1", "gpu.nvidia.com",
		readerTestA100("gpu-0"), readerTestT4("gpu-1"), readerTestT4("gpu-2")))

	info := reader.GpuInfo(readerTestNode("node-1", nil))

	require.NotNil(t, info)
	require.Equal(t, "Tesla-T4", info.GpuType)
	require.Equal(t, int32(2), info.GpuCount)
	require.Equal(t, ptr.To(15*readerTestGib), info.GpuMemoryBytes)
}

func TestNodeGpuInfoReaderPicksTheMostGpusAmongThreeModels(t *testing.T) {
	reader := readerOver(t, readerTestSlice("s", "node-1", "gpu.nvidia.com",
		readerTestA100("gpu-0"), readerTestH100("gpu-1"), readerTestH100("gpu-2"),
		readerTestT4("gpu-3"), readerTestT4("gpu-4"), readerTestT4("gpu-5")))

	info := reader.GpuInfo(readerTestNode("node-1", nil))

	require.NotNil(t, info)
	require.Equal(t, "Tesla-T4", info.GpuType)
	require.Equal(t, int32(3), info.GpuCount)
	require.Equal(t, ptr.To(15*readerTestGib), info.GpuMemoryBytes)
}

func TestNodeGpuInfoReaderGivesATieBetweenModelsToTheLowerProductNameInAnyOrderOfTheDevices(t *testing.T) {
	for _, devices := range [][]resourcev1.Device{
		{readerTestA100("gpu-0"), readerTestT4("gpu-1")},
		{readerTestT4("gpu-0"), readerTestA100("gpu-1")},
	} {
		reader := readerOver(t, readerTestSlice("s", "node-1", "gpu.nvidia.com", devices...))

		for run := 0; run < 10; run++ {
			info := reader.GpuInfo(readerTestNode("node-1", nil))

			require.NotNil(t, info)
			require.Equal(t, "NVIDIA-A100", info.GpuType)
			require.Equal(t, int32(1), info.GpuCount)
			require.Equal(t, ptr.To(80*readerTestGib), info.GpuMemoryBytes)
		}
	}
}

func TestNodeGpuInfoReaderKeepsTheTypeWhenAnNvidiaCountIsNotANumber(t *testing.T) {
	node := readerTestNode("node-1", map[string]string{parsers.NvidiaGpuTypeLabelKey: readerTestA100Label, parsers.NvidiaGpuCountLabelKey: "two"})

	info := readerOver(t).GpuInfo(node)

	require.NotNil(t, info)
	require.Equal(t, readerTestA100Label, info.GpuType)
	require.Equal(t, int32(0), info.GpuCount)
	require.Nil(t, info.GpuMemoryBytes)
}

func TestNodeGpuInfoReaderDoesNotWrapAroundAnNvidiaCountThatDoesNotFitIn32Bits(t *testing.T) {
	node := readerTestNode("node-1", map[string]string{parsers.NvidiaGpuTypeLabelKey: readerTestA100Label, parsers.NvidiaGpuCountLabelKey: "4294967297"})

	info := readerOver(t).GpuInfo(node)

	require.NotNil(t, info)
	require.Equal(t, readerTestA100Label, info.GpuType)
	require.Equal(t, int32(0), info.GpuCount)
	require.Nil(t, info.GpuMemoryBytes)
}

func TestNodeGpuInfoReaderDoesNotWrapAroundAnAmdCountThatDoesNotFitIn32Bits(t *testing.T) {
	node := readerTestNode("node-1", map[string]string{parsers.AmdGpuTypeLabelPrefix + "VI": "4294967297"})

	info := readerOver(t).GpuInfo(node)

	require.NotNil(t, info)
	require.Zero(t, info.GpuCount)
}

// wantUnusableMemoryLabelIgnored checks that a memory label that cannot be used leaves the memory
// empty while the type and the count are still reported.
func wantUnusableMemoryLabelIgnored(t *testing.T, memory string) {
	node := readerTestNode("node-1", map[string]string{
		parsers.NvidiaGpuTypeLabelKey:   readerTestA100Label,
		parsers.NvidiaGpuCountLabelKey:  "2",
		parsers.NvidiaGpuMemoryLabelKey: memory,
	})

	info := readerOver(t).GpuInfo(node)

	require.NotNil(t, info)
	require.Equal(t, readerTestA100Label, info.GpuType)
	require.Equal(t, int32(2), info.GpuCount)
	require.Nil(t, info.GpuMemoryBytes)
}

func TestNodeGpuInfoReaderLeavesTheMemoryEmptyWhenTheNvidiaMemoryLabelIsZero(t *testing.T) {
	wantUnusableMemoryLabelIgnored(t, "0")
}

func TestNodeGpuInfoReaderLeavesTheMemoryEmptyWhenTheNvidiaMemoryLabelIsNegative(t *testing.T) {
	wantUnusableMemoryLabelIgnored(t, "-1024")
}

func TestNodeGpuInfoReaderLeavesTheMemoryEmptyWhenTheNvidiaMemoryLabelIsNotANumber(t *testing.T) {
	wantUnusableMemoryLabelIgnored(t, "80GB")
}

func TestNodeGpuInfoReaderBoundsTheResourceSliceRead(t *testing.T) {
	var calls listCalls
	reader := readerFailingListsWith(t, &calls, errors.New("informer cannot sync: forbidden"))
	before := time.Now()

	info := reader.GpuInfo(readerTestNode("gpu-node", nil))

	require.Nil(t, info, "a read that fails must report no GPU info")
	require.NotZero(t, calls.count, "the ResourceSlices were never read")
	require.True(t, calls.hadDeadline, "the ResourceSlice read has no deadline, so it can wait forever on an informer that cannot sync")
	remaining := calls.deadline.Sub(before)
	require.Positive(t, remaining)
	require.LessOrEqual(t, remaining, 5*time.Minute, "want a bounded read of a few minutes at most")
}

func TestNodeGpuInfoReaderDoesNotReadResourceSlicesOfANodeThatCannotHaveNvidiaGpus(t *testing.T) {
	var calls listCalls
	reader := readerFailingListsWith(t, &calls, errors.New("must not be called"))
	cpuNode := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "cpu-node"}}

	info := reader.GpuInfo(cpuNode)

	require.Nil(t, info)
	require.Zero(t, calls.count, "a node that cannot have NVIDIA GPUs must not read ResourceSlices")
}
