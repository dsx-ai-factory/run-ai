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

func TestGpuInfo_ReaderReadsTheTypeCountAndMemoryFromTheNodesResourceSlices(t *testing.T) {
	reader := readerOver(t, resourceSlice("s", "node-1", "gpu.nvidia.com", device("gpu-0", "gpu", "Tesla T4", "15Gi"), device("gpu-1", "gpu", "Tesla T4", "15Gi")))

	info := reader.GpuInfo(node("node-1", nil))

	require.NotNil(t, info)
	require.Equal(t, "Tesla-T4", info.GpuType)
	require.Equal(t, int32(2), info.GpuCount)
	require.Equal(t, ptr.To(15*readerTestGib), info.GpuMemoryBytes)
}

func TestGpuInfo_ReaderReportsTheGpuTypeInTheSameFormAsTheGfdLabel(t *testing.T) {
	fromLabel := readerOver(t).GpuInfo(node("node-1", map[string]string{parsers.NvidiaGpuTypeLabelKey: "Tesla-T4"}))
	reader := readerOver(t, resourceSlice("s", "node-1", "gpu.nvidia.com", device("gpu-0", "gpu", "Tesla T4", "15Gi")))

	fromSlices := reader.GpuInfo(node("node-1", nil))

	require.NotNil(t, fromLabel)
	require.NotNil(t, fromSlices)
	require.Equal(t, fromLabel.GpuType, fromSlices.GpuType)
}

func TestGpuInfo_ReaderPrefersTheGfdLabelsOverTheResourceSlices(t *testing.T) {
	reader := readerOver(t, resourceSlice("s", "node-1", "gpu.nvidia.com", device("gpu-0", "gpu", "Tesla T4", "15Gi")))
	node := node("node-1", map[string]string{parsers.NvidiaGpuTypeLabelKey: readerTestA100Label, parsers.NvidiaGpuCountLabelKey: "4"})

	info := reader.GpuInfo(node)

	require.NotNil(t, info)
	require.Equal(t, readerTestA100Label, info.GpuType)
	require.Equal(t, int32(4), info.GpuCount)
	require.Nil(t, info.GpuMemoryBytes)
}

func TestGpuInfo_ReaderPrefersTheAmdLabelsOverTheResourceSlices(t *testing.T) {
	reader := readerOver(t, resourceSlice("s", "node-1", "gpu.nvidia.com", device("gpu-0", "gpu", "Tesla T4", "15Gi")))
	node := node("node-1", map[string]string{parsers.AmdGpuTypeLabelPrefix + "VI": "2"})

	info := reader.GpuInfo(node)

	require.NotNil(t, info)
	require.Equal(t, int32(2), info.GpuCount)
	require.NotEqual(t, "Tesla-T4", info.GpuType)
}

func TestGpuInfo_ReaderFallsBackToTheSlicesWhenAnAmdLabelKeyIsMalformed(t *testing.T) {
	reader := readerOver(t, resourceSlice("s", "node-1", "gpu.nvidia.com", device("gpu-0", "gpu", "Tesla T4", "15Gi")))
	node := node("node-1", map[string]string{parsers.AmdGpuTypeLabelPrefix + parsers.AmdGpuTypeLabelPrefix + "X": "1"})

	info := reader.GpuInfo(node)

	require.NotNil(t, info)
	require.Equal(t, "Tesla-T4", info.GpuType)
	require.Equal(t, int32(1), info.GpuCount)
	require.Equal(t, ptr.To(15*readerTestGib), info.GpuMemoryBytes)
}

func TestGpuInfo_ReaderReportsNoGpuInfoForANodeWithNoGpuLabelsAndNoSlices(t *testing.T) {
	require.Nil(t, readerOver(t).GpuInfo(node("node-1", nil)))
}

func TestGpuInfo_ReaderDoesNotReadTheSlicesOfANodeThatIsNotAnNvidiaGpuNode(t *testing.T) {
	reader := readerOver(t, resourceSlice("s", "node-1", "gpu.nvidia.com", device("gpu-0", "gpu", "Tesla T4", "15Gi")))
	node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "node-1"}}

	require.Nil(t, reader.GpuInfo(node))
}

func TestGpuInfo_ReaderIgnoresTheSlicesOfOtherNodes(t *testing.T) {
	reader := readerOver(t, resourceSlice("s", "another-node", "gpu.nvidia.com", device("gpu-0", "gpu", "Tesla T4", "15Gi")))

	require.Nil(t, reader.GpuInfo(node("node-1", nil)))
}

func TestGpuInfo_ReaderIgnoresTheSlicesOfOtherDraDrivers(t *testing.T) {
	reader := readerOver(t, resourceSlice("s", "node-1", "example.com", device("gpu-0", "gpu", "Tesla T4", "15Gi")))

	require.Nil(t, reader.GpuInfo(node("node-1", nil)))
}

func TestGpuInfo_ReaderDoesNotCountMigDevicesAsGpus(t *testing.T) {
	reader := readerOver(t, resourceSlice("s", "node-1", "gpu.nvidia.com", device("mig-0", "mig", "Tesla T4", "5Gi")))

	require.Nil(t, reader.GpuInfo(node("node-1", nil)))
}

func TestGpuInfo_ReaderGivesEachNodeItsOwnSlices(t *testing.T) {
	reader := readerOver(t,
		resourceSlice("first", "node-1", "gpu.nvidia.com", device("gpu-0", "gpu", "Tesla T4", "15Gi")),
		resourceSlice("second", "node-2", "gpu.nvidia.com", device("gpu-0", "gpu", "Tesla T4", "15Gi"), device("gpu-1", "gpu", "Tesla T4", "15Gi"), device("gpu-2", "gpu", "Tesla T4", "15Gi")))

	info1 := reader.GpuInfo(node("node-1", nil))
	require.NotNil(t, info1)
	require.Equal(t, "Tesla-T4", info1.GpuType)
	require.Equal(t, int32(1), info1.GpuCount)
	require.Equal(t, ptr.To(15*readerTestGib), info1.GpuMemoryBytes)

	info2 := reader.GpuInfo(node("node-2", nil))
	require.NotNil(t, info2)
	require.Equal(t, "Tesla-T4", info2.GpuType)
	require.Equal(t, int32(3), info2.GpuCount)
	require.Equal(t, ptr.To(15*readerTestGib), info2.GpuMemoryBytes)

	require.Nil(t, reader.GpuInfo(&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "cpu-node"}}))
}

func TestGpuInfo_ReaderReportsNoGpuInfoWhenTheResourceSlicesCannotBeListed(t *testing.T) {
	reader := readerFailingListsWith(t, &listCalls{}, errors.New("cache is not ready"))

	require.Nil(t, reader.GpuInfo(node("node-1", nil)))
}

func TestGpuInfo_ReaderDescribesAMixedNodeByTheModelWithTheMostGpusEvenWhenItSortsFirst(t *testing.T) {
	reader := readerOver(t, resourceSlice("s", "node-1", "gpu.nvidia.com",
		device("gpu-0", "gpu", "NVIDIA A100", "80Gi"), device("gpu-1", "gpu", "NVIDIA A100", "80Gi"), device("gpu-2", "gpu", "NVIDIA A100", "80Gi"), device("gpu-3", "gpu", "Tesla T4", "15Gi")))

	info := reader.GpuInfo(node("node-1", nil))

	require.NotNil(t, info)
	require.Equal(t, "NVIDIA-A100", info.GpuType)
	require.Equal(t, int32(3), info.GpuCount)
	require.Equal(t, ptr.To(80*readerTestGib), info.GpuMemoryBytes)
}

func TestGpuInfo_ReaderDescribesAMixedNodeByOneModelWithItsOwnCountAndMemory(t *testing.T) {
	reader := readerOver(t, resourceSlice("s", "node-1", "gpu.nvidia.com",
		device("gpu-0", "gpu", "NVIDIA A100", "80Gi"), device("gpu-1", "gpu", "Tesla T4", "15Gi"), device("gpu-2", "gpu", "Tesla T4", "15Gi")))

	info := reader.GpuInfo(node("node-1", nil))

	require.NotNil(t, info)
	require.Equal(t, "Tesla-T4", info.GpuType)
	require.Equal(t, int32(2), info.GpuCount)
	require.Equal(t, ptr.To(15*readerTestGib), info.GpuMemoryBytes)
}

func TestGpuInfo_ReaderPicksTheMostGpusAmongThreeModels(t *testing.T) {
	reader := readerOver(t, resourceSlice("s", "node-1", "gpu.nvidia.com",
		device("gpu-0", "gpu", "NVIDIA A100", "80Gi"), device("gpu-1", "gpu", "NVIDIA H100", "80Gi"), device("gpu-2", "gpu", "NVIDIA H100", "80Gi"),
		device("gpu-3", "gpu", "Tesla T4", "15Gi"), device("gpu-4", "gpu", "Tesla T4", "15Gi"), device("gpu-5", "gpu", "Tesla T4", "15Gi")))

	info := reader.GpuInfo(node("node-1", nil))

	require.NotNil(t, info)
	require.Equal(t, "Tesla-T4", info.GpuType)
	require.Equal(t, int32(3), info.GpuCount)
	require.Equal(t, ptr.To(15*readerTestGib), info.GpuMemoryBytes)
}

func TestGpuInfo_ReaderGivesATieBetweenModelsToTheLowerProductNameInAnyOrderOfTheDevices(t *testing.T) {
	for _, devices := range [][]resourcev1.Device{
		{device("gpu-0", "gpu", "NVIDIA A100", "80Gi"), device("gpu-1", "gpu", "Tesla T4", "15Gi")},
		{device("gpu-0", "gpu", "Tesla T4", "15Gi"), device("gpu-1", "gpu", "NVIDIA A100", "80Gi")},
	} {
		reader := readerOver(t, resourceSlice("s", "node-1", "gpu.nvidia.com", devices...))

		for run := 0; run < 10; run++ {
			info := reader.GpuInfo(node("node-1", nil))

			require.NotNil(t, info)
			require.Equal(t, "NVIDIA-A100", info.GpuType)
			require.Equal(t, int32(1), info.GpuCount)
			require.Equal(t, ptr.To(80*readerTestGib), info.GpuMemoryBytes)
		}
	}
}

func TestGpuInfo_ReaderKeepsTheTypeWhenAnNvidiaCountIsNotANumber(t *testing.T) {
	node := node("node-1", map[string]string{parsers.NvidiaGpuTypeLabelKey: readerTestA100Label, parsers.NvidiaGpuCountLabelKey: "two"})

	info := readerOver(t).GpuInfo(node)

	require.NotNil(t, info)
	require.Equal(t, readerTestA100Label, info.GpuType)
	require.Equal(t, int32(0), info.GpuCount)
	require.Nil(t, info.GpuMemoryBytes)
}

func TestGpuInfo_ReaderDoesNotWrapAroundAnNvidiaCountThatDoesNotFitIn32Bits(t *testing.T) {
	node := node("node-1", map[string]string{parsers.NvidiaGpuTypeLabelKey: readerTestA100Label, parsers.NvidiaGpuCountLabelKey: "4294967297"})

	info := readerOver(t).GpuInfo(node)

	require.NotNil(t, info)
	require.Equal(t, readerTestA100Label, info.GpuType)
	require.Equal(t, int32(0), info.GpuCount)
	require.Nil(t, info.GpuMemoryBytes)
}

func TestGpuInfo_ReaderDoesNotWrapAroundAnAmdCountThatDoesNotFitIn32Bits(t *testing.T) {
	node := node("node-1", map[string]string{parsers.AmdGpuTypeLabelPrefix + "VI": "4294967297"})

	info := readerOver(t).GpuInfo(node)

	require.NotNil(t, info)
	require.Zero(t, info.GpuCount)
}

func TestGpuInfo_ReaderLeavesTheMemoryEmptyWhenTheNvidiaMemoryLabelIsZero(t *testing.T) {
	wantUnusableMemoryLabelIgnored(t, "0")
}

func TestGpuInfo_ReaderLeavesTheMemoryEmptyWhenTheNvidiaMemoryLabelIsNegative(t *testing.T) {
	wantUnusableMemoryLabelIgnored(t, "-1024")
}

func TestGpuInfo_ReaderLeavesTheMemoryEmptyWhenTheNvidiaMemoryLabelIsNotANumber(t *testing.T) {
	wantUnusableMemoryLabelIgnored(t, "80GB")
}

func TestGpuInfo_ReaderBoundsTheResourceSliceRead(t *testing.T) {
	var calls listCalls
	reader := readerFailingListsWith(t, &calls, errors.New("informer cannot sync: forbidden"))
	before := time.Now()

	info := reader.GpuInfo(node("gpu-node", nil))

	require.Nil(t, info, "a read that fails must report no GPU info")
	require.NotZero(t, calls.count, "the ResourceSlices were never read")
	require.True(t, calls.hadDeadline, "the ResourceSlice read has no deadline, so it can wait forever on an informer that cannot sync")
	remaining := calls.deadline.Sub(before)
	require.Positive(t, remaining)
	require.LessOrEqual(t, remaining, 5*time.Minute, "want a bounded read of a few minutes at most")
}

func TestGpuInfo_ReaderDoesNotReadResourceSlicesOfANodeThatCannotHaveNvidiaGpus(t *testing.T) {
	var calls listCalls
	reader := readerFailingListsWith(t, &calls, errors.New("must not be called"))
	cpuNode := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "cpu-node"}}

	info := reader.GpuInfo(cpuNode)

	require.Nil(t, info)
	require.Zero(t, calls.count, "a node that cannot have NVIDIA GPUs must not read ResourceSlices")
}

func device(name, deviceType, product, memory string) resourcev1.Device {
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

func resourceSlice(name, nodeName, driver string, devices ...resourcev1.Device) *resourcev1.ResourceSlice {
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

// node is an NVIDIA GPU node, which is the one that has ResourceSlices to read.
func node(name string, labels map[string]string) *corev1.Node {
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
	return parsers.NewNodeGpuInfoReader(cached, nil)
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
	return parsers.NewNodeGpuInfoReader(builder.Build(), nil)
}

// wantUnusableMemoryLabelIgnored checks that a memory label that cannot be used leaves the memory
// empty while the type and the count are still reported.
func wantUnusableMemoryLabelIgnored(t *testing.T, memory string) {
	node := node("node-1", map[string]string{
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
