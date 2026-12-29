/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dra

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	resourcev1 "k8s.io/api/resource/v1"
	resourcev1beta1 "k8s.io/api/resource/v1beta1"
	resourcev1beta2 "k8s.io/api/resource/v1beta2"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

const (
	testNode  = "node-1"
	testNode2 = "node-2"

	gib15 = int64(15 * 1024 * 1024 * 1024)
	gib16 = int64(16 * 1024 * 1024 * 1024)
	gib80 = int64(80 * 1024 * 1024 * 1024)
)

func TestNodeGpuInventoriesCountsFullGpusAndReadsProductAndMemory(t *testing.T) {
	slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, t4Device("gpu-0"), t4Device("gpu-1"))}

	wantInventories(t, slices, map[string]GpuInventory{testNode: t4Inventory(2)})
}

func TestNodeGpuInventoriesSkipsMigAndVfioDevices(t *testing.T) {
	slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1,
		t4Device("gpu-0"), gpuDevice("mig-0", "mig", "Tesla T4", "5Gi"), gpuDevice("vfio-0", "vfio", "Tesla T4", "15Gi"))}

	wantInventories(t, slices, map[string]GpuInventory{testNode: t4Inventory(1)})
}

func TestNodeGpuInventoriesANodeWithNoFullGpuIsAbsent(t *testing.T) {
	slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, gpuDevice("mig-0", "mig", "Tesla T4", "5Gi"))}

	wantInventories(t, slices, map[string]GpuInventory{})
}

func TestNodeGpuInventoriesNoSlicesAtAll(t *testing.T) {
	wantInventories(t, nil, map[string]GpuInventory{})
}

func TestNodeGpuInventoriesOnlyTheHighestGenerationOfAPoolCounts(t *testing.T) {
	slices := []resourcev1.ResourceSlice{
		nodeSlice("old", testNode, 1, t4Device("gpu-0"), t4Device("gpu-1")),
		nodeSlice("new", testNode, 2, t4Device("gpu-0")),
	}

	wantInventories(t, slices, map[string]GpuInventory{testNode: t4Inventory(1)})
}

func TestNodeGpuInventoriesEverySliceOfTheHighestGenerationCounts(t *testing.T) {
	slices := []resourcev1.ResourceSlice{
		nodeSlice("old", testNode, 1, t4Device("gpu-0"), t4Device("gpu-1"), t4Device("gpu-2")),
		nodeSlice("part-a", testNode, 2, t4Device("gpu-0")),
		nodeSlice("part-b", testNode, 2, t4Device("gpu-1")),
	}

	wantInventories(t, slices, map[string]GpuInventory{testNode: t4Inventory(2)})
}

func TestNodeGpuInventoriesGenerationsAreComparedPerPool(t *testing.T) {
	slices := []resourcev1.ResourceSlice{
		nodeSlice("a", testNode, 7, t4Device("gpu-0")),
		nodeSlice("b", testNode2, 1, t4Device("gpu-0")),
	}

	wantInventories(t, slices, map[string]GpuInventory{testNode: t4Inventory(1), testNode2: t4Inventory(1)})
}

func TestNodeGpuInventoriesMatchesANodeThroughPerDeviceNodeSelection(t *testing.T) {
	slices := []resourcev1.ResourceSlice{perDeviceSlice()}

	wantInventories(t, slices, map[string]GpuInventory{testNode: t4Inventory(1), testNode2: t4Inventory(1)})
}

func TestNodeGpuInventoriesADeviceNodeNameWithoutPerDeviceNodeSelectionIsIgnored(t *testing.T) {
	wantInventories(t, []resourcev1.ResourceSlice{perDeviceWithoutFlagSlice()}, map[string]GpuInventory{})
}

func TestNodeGpuInventoriesIgnoresSlicesThatAreNotTiedToANode(t *testing.T) {
	wantInventories(t, []resourcev1.ResourceSlice{allNodesSlice()}, map[string]GpuInventory{})
}

func TestNodeGpuInventoriesIgnoresOtherDraDrivers(t *testing.T) {
	wantInventories(t, []resourcev1.ResourceSlice{otherDriverSlice()}, map[string]GpuInventory{})
}

func TestNodeGpuInventoriesReadsDriverQualifiedAttributeAndCapacityNames(t *testing.T) {
	wantInventories(t, []resourcev1.ResourceSlice{qualifiedNamesSlice()}, map[string]GpuInventory{
		testNode: {Count: 1, Product: "NVIDIA-A100", MemoryBytes: ptr.To(gib80)},
	})
}

func TestNodeGpuInventoriesAMissingMemoryStillReportsCountAndProduct(t *testing.T) {
	slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, gpuDevice("gpu-0", "gpu", "Tesla T4", ""))}

	wantInventories(t, slices, map[string]GpuInventory{testNode: {Count: 1, Product: "Tesla-T4"}})
}

func TestNodeGpuInventoriesAZeroMemoryIsTreatedAsMissing(t *testing.T) {
	slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, gpuDevice("gpu-0", "gpu", "Tesla T4", "0"))}

	wantInventories(t, slices, map[string]GpuInventory{testNode: {Count: 1, Product: "Tesla-T4"}})
}

func TestNodeGpuInventoriesADeviceWithoutATypeAttributeIsNotAGpu(t *testing.T) {
	slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, resourcev1.Device{Name: "unknown-0"}, t4Device("gpu-0"))}

	wantInventories(t, slices, map[string]GpuInventory{testNode: t4Inventory(1)})
}

func TestNodeGpuInventoriesATaintedGpuIsStillCounted(t *testing.T) {
	tainted := t4Device("gpu-0")
	tainted.Taints = []resourcev1.DeviceTaint{{Key: "gpu.nvidia.com/unhealthy", Effect: resourcev1.DeviceTaintEffectNoSchedule}}

	wantInventories(t, []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, tainted)}, map[string]GpuInventory{testNode: t4Inventory(1)})
}

func TestSanitizeProductNameReplacesSpacesWithDashes(t *testing.T) {
	wantSanitizedProductName(t, "Tesla T4", "Tesla-T4")
}

func TestSanitizeProductNameKeepsDashesAndDigits(t *testing.T) {
	wantSanitizedProductName(t, "NVIDIA A100-SXM4-80GB", "NVIDIA-A100-SXM4-80GB")
}

func TestSanitizeProductNameTrimsAndCollapsesSpaces(t *testing.T) {
	wantSanitizedProductName(t, "  NVIDIA   H100  80GB HBM3  ", "NVIDIA-H100-80GB-HBM3")
}

func TestSanitizeProductNameDropsParentheses(t *testing.T) {
	wantSanitizedProductName(t, "NVIDIA GeForce RTX 4090 (D)", "NVIDIA-GeForce-RTX-4090-D")
}

func TestSanitizeProductNameDropsSlashes(t *testing.T) {
	wantSanitizedProductName(t, "NVIDIA L40S/PCIe", "NVIDIA-L40SPCIe")
}

func TestSanitizeProductNameKeepsUnderscoresAndDots(t *testing.T) {
	wantSanitizedProductName(t, "Tesla_T4.v2", "Tesla_T4.v2")
}

func TestSanitizeProductNameOfAnEmptyNameIsEmpty(t *testing.T) {
	wantSanitizedProductName(t, "", "")
}

func TestNodeGpuInventoryReaderNegotiatesTheV1APIVersion(t *testing.T) {
	slice := nodeSlice("v1", testNode, 1, t4Device("gpu-0"))

	wantOneT4ThroughReader(t, servedOnly("v1", &slice))
}

func TestNodeGpuInventoryReaderNegotiatesTheV1beta2APIVersion(t *testing.T) {
	wantOneT4ThroughReader(t, servedOnly("v1beta2", v1beta2T4Slice()))
}

func TestNodeGpuInventoryReaderNegotiatesTheV1beta1APIVersion(t *testing.T) {
	wantOneT4ThroughReader(t, servedOnly("v1beta1", v1beta1T4Slice()))
}

func TestNodeGpuInventoryReaderWithoutDRAIsNotAnError(t *testing.T) {
	inventories, err := NewDRAParser(servedOnly("none"), nil).GetNodeGpuInventory(context.Background(), testNode)

	require.NoError(t, err, "a cluster without DRA must not be an error")
	require.Empty(t, inventories)
}

func TestNodeGpuInventoryReaderOfANodeWithoutGpusIsEmpty(t *testing.T) {
	slice := nodeSlice("s", testNode, 1, t4Device("gpu-0"))

	inventories, err := NewDRAParser(servedOnly("v1", &slice), nil).GetNodeGpuInventory(context.Background(), testNode2)

	require.NoError(t, err)
	require.Empty(t, inventories)
}

func TestNodeGpuInventoriesPerModelGroupsByDeviceNameAndSanitizesTheProduct(t *testing.T) {
	slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, a100Device("gpu-0"), t4Device("gpu-1"), t4Device("gpu-2"))}

	require.Equal(t, map[string]GpuInventory{
		"NVIDIA A100": {Count: 1, Product: "NVIDIA-A100", MemoryBytes: ptr.To(gib80)},
		"Tesla T4":    t4Inventory(2),
	}, nodeGpuInventories(slices, testNode))
}

func TestNodeGpuInventoriesPerModelKeepsOnlyTheRequestedNode(t *testing.T) {
	slices := []resourcev1.ResourceSlice{
		nodeSlice("a", testNode, 1, t4Device("gpu-0")),
		nodeSlice("b", testNode2, 1, a100Device("gpu-0"), a100Device("gpu-1")),
	}

	require.Equal(t, map[string]GpuInventory{
		"NVIDIA A100": {Count: 2, Product: "NVIDIA-A100", MemoryBytes: ptr.To(gib80)},
	}, nodeGpuInventories(slices, testNode2))
}

func TestNodeGpuInventoriesPerModelANodeWithoutAFullGpuHasNoModels(t *testing.T) {
	slices := []resourcev1.ResourceSlice{nodeSlice("a", testNode, 1, gpuDevice("mig-0", "mig", "Tesla T4", "5Gi"))}

	require.Empty(t, nodeGpuInventories(slices, testNode))
	require.Empty(t, nodeGpuInventories(slices, "unknown-node"))
}

func TestNodeGpuInventoriesPerModelADeviceWithoutMemoryLeavesTheEarlierMemory(t *testing.T) {
	slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, t4Device("gpu-0"), gpuDevice("gpu-1", "gpu", "Tesla T4", ""))}

	require.Equal(t, map[string]GpuInventory{"Tesla T4": t4Inventory(2)}, nodeGpuInventories(slices, testNode))
}

func TestNodeGpuInventoriesPerModelMemoryIsPerGpuNotASum(t *testing.T) {
	slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1,
		t4Device("gpu-0"), t4Device("gpu-1"), t4Device("gpu-2"), t4Device("gpu-3"))}

	require.Equal(t, t4Inventory(4), nodeGpuInventories(slices, testNode)["Tesla T4"])
}

func TestNodeGpuInventoryReaderGetNodeGpuInventoryReturnsTheListError(t *testing.T) {
	cause := errors.New("informer cannot sync: forbidden")

	inventories, err := failingListReader(cause).GetNodeGpuInventory(context.Background(), testNode)

	require.ErrorIs(t, err, cause)
	require.Nil(t, inventories)
}

func TestListSlicesWaitsForTheRestOfAPool(t *testing.T) {
	pool := poolOf(testNode, 1, 2, 4)
	reader, reads := readerThatLatesSlices(5*time.Second, 3, map[string]bool{pool[1].Name: true}, pool...)

	inventories, err := reader.GetNodeGpuInventory(context.Background(), testNode)

	require.NoError(t, err)
	require.Equal(t, []GpuInventory{t4Inventory(8)}, inventories, "want all 8 GPUs of both slices")
	require.Equal(t, 4, *reads, "want 3 reads that saw half of the pool and a 4th that saw all of it")
}

func TestListSlicesWaitsForTheNewGenerationOfAPool(t *testing.T) {
	// 8 GPUs in generation 1. Generation 2 has 6, in two slices, and its second slice is late.
	old, current := poolOf(testNode, 1, 2, 4), poolOf(testNode, 2, 2, 3)
	reader, _ := readerThatLatesSlices(5*time.Second, 3, map[string]bool{current[1].Name: true}, append(old, current...)...)

	inventories, err := reader.GetNodeGpuInventory(context.Background(), testNode)

	require.NoError(t, err)
	require.Equal(t, []GpuInventory{t4Inventory(6)}, inventories, "want the 6 GPUs of the complete generation 2, not 3 of its first slice")
}

func TestListSlicesFailsWhenAPoolStaysIncomplete(t *testing.T) {
	pool := poolOf(testNode, 1, 2, 4)
	reader, reads := readerThatLatesSlices(30*time.Millisecond, 1<<30, map[string]bool{pool[1].Name: true}, pool...)

	inventories, err := reader.GetNodeGpuInventory(context.Background(), testNode)

	require.Error(t, err, "a pool that never completes must not give a partial inventory")
	require.Nil(t, inventories)
	require.ErrorContains(t, err, testNode, "want an error naming the pool")
	require.GreaterOrEqual(t, *reads, 2, "want several reads before giving up")
}

func TestListSlicesStopsWaitingWhenTheContextEnds(t *testing.T) {
	pool := poolOf(testNode, 1, 2, 4)
	reader, _ := readerThatLatesSlices(time.Hour, 1<<30, map[string]bool{pool[1].Name: true}, pool...)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := reader.GetNodeGpuInventory(ctx, testNode)

	require.ErrorIs(t, err, context.Canceled, "want the context error while waiting for the pool")
}

func TestListSlicesDoesNotWaitWhenNothingIsMissing(t *testing.T) {
	foreignPool := nodeSlice("other-driver", testNode2, 1, t4Device("gpu-0"))
	foreignPool.Spec.Driver = "example.com"
	foreignPool.Spec.Pool.ResourceSliceCount = 5 // another driver's incomplete pool is not our concern

	noCount := nodeSlice("no-count", "node-3", 1, t4Device("gpu-0"))
	noCount.Spec.Pool.ResourceSliceCount = 0

	complete := poolOf(testNode, 1, 2, 4)
	reader, reads := readerThatLatesSlices(time.Hour, 0, nil, append(complete, &foreignPool, &noCount)...)

	_, err := reader.GetNodeGpuInventory(context.Background(), testNode)

	require.NoError(t, err)
	require.Equal(t, 1, *reads, "want one read when no NVIDIA pool is missing a slice")
}

func TestListSlicesWaitsForTheIncompletePoolAmongManyNodes(t *testing.T) {
	complete, lateNode := poolOf(testNode, 1, 2, 4), poolOf(testNode2, 1, 2, 2)
	reader, _ := readerThatLatesSlices(5*time.Second, 3, map[string]bool{lateNode[1].Name: true}, append(complete, lateNode...)...)

	first, firstErr := reader.GetNodeGpuInventory(context.Background(), testNode)
	second, secondErr := reader.GetNodeGpuInventory(context.Background(), testNode2)

	require.NoError(t, firstErr)
	require.NoError(t, secondErr)
	require.Equal(t, []GpuInventory{t4Inventory(8)}, first)
	require.Equal(t, []GpuInventory{t4Inventory(4)}, second)
}

func TestListSlicesIgnoresAnIncompletePoolOfAnotherNode(t *testing.T) {
	mine, theirs := poolOf(testNode, 1, 2, 4), poolOf(testNode2, 1, 2, 4)
	reader, reads := readerThatLatesSlices(time.Hour, 1<<30, map[string]bool{theirs[1].Name: true}, append(mine, theirs...)...)

	inventories, err := reader.GetNodeGpuInventory(context.Background(), testNode)

	require.NoError(t, err)
	require.Equal(t, []GpuInventory{t4Inventory(8)}, inventories, "want the node's 8 GPUs although another node's pool is incomplete")
	require.Equal(t, 1, *reads, "want one read, as no pool of this node is missing a slice")
}

func TestListSlicesStillRejectsAPartialInventoryOfTheRequestedNode(t *testing.T) {
	mine, theirs := poolOf(testNode, 1, 2, 4), poolOf(testNode2, 1, 2, 4)
	reader, _ := readerThatLatesSlices(30*time.Millisecond, 1<<30, map[string]bool{theirs[1].Name: true}, append(mine, theirs...)...)

	inventories, err := reader.GetNodeGpuInventory(context.Background(), testNode2)

	require.Error(t, err, "want an error, not 4 of the node's 8 GPUs")
	require.Nil(t, inventories)
}

func TestIncompletePoolsNoSlices(t *testing.T) {
	require.Empty(t, incompletePools(nil, "n"))
}

func TestIncompletePoolsEverySliceOfThePool(t *testing.T) {
	slices := []resourcev1.ResourceSlice{
		poolSlice("a", "p", 1, 2, nvidiaGpuDeviceClassName), poolSlice("b", "p", 1, 2, nvidiaGpuDeviceClassName)}

	require.Empty(t, incompletePools(slices, "n"))
}

func TestIncompletePoolsAMissingSlice(t *testing.T) {
	slices := []resourcev1.ResourceSlice{poolSlice("a", "p", 1, 2, nvidiaGpuDeviceClassName)}

	require.Equal(t, []string{"p"}, incompletePools(slices, "n"))
}

func TestIncompletePoolsOnlyTheLatestGenerationCountsSoACompleteOldOneDoesNotHideAMissingSlice(t *testing.T) {
	slices := []resourcev1.ResourceSlice{
		poolSlice("a", "p", 1, 1, nvidiaGpuDeviceClassName), poolSlice("b", "p", 2, 2, nvidiaGpuDeviceClassName)}

	require.Equal(t, []string{"p"}, incompletePools(slices, "n"))
}

func TestIncompletePoolsACompleteLatestGenerationIsCompleteWhateverAnOldOneHeld(t *testing.T) {
	slices := []resourcev1.ResourceSlice{
		poolSlice("a", "p", 1, 3, nvidiaGpuDeviceClassName), poolSlice("b", "p", 2, 1, nvidiaGpuDeviceClassName)}

	require.Empty(t, incompletePools(slices, "n"))
}

func TestIncompletePoolsAnUnsetCountIsComplete(t *testing.T) {
	slices := []resourcev1.ResourceSlice{poolSlice("a", "p", 1, 0, nvidiaGpuDeviceClassName)}

	require.Empty(t, incompletePools(slices, "n"))
}

func TestIncompletePoolsOtherDriversAreIgnored(t *testing.T) {
	slices := []resourcev1.ResourceSlice{poolSlice("a", "p", 1, 2, "example.com")}

	require.Empty(t, incompletePools(slices, "n"))
}

func TestIncompletePoolsAPoolOfAnotherNodeIsNotTheNodesConcern(t *testing.T) {
	slices := []resourcev1.ResourceSlice{ofAnotherNode(poolSlice("a", "p", 1, 2, nvidiaGpuDeviceClassName))}

	require.Empty(t, incompletePools(slices, "n"))
}

func TestIncompletePoolsOnlyThePoolsOfTheNodeAreListed(t *testing.T) {
	slices := []resourcev1.ResourceSlice{
		poolSlice("a", "mine", 1, 2, nvidiaGpuDeviceClassName),
		ofAnotherNode(poolSlice("b", "theirs", 1, 2, nvidiaGpuDeviceClassName))}

	require.Equal(t, []string{"mine"}, incompletePools(slices, "n"))
}

func TestIncompletePoolsSeveralPoolsAreListedInNameOrder(t *testing.T) {
	slices := []resourcev1.ResourceSlice{
		poolSlice("a", "z-pool", 1, 2, nvidiaGpuDeviceClassName), poolSlice("b", "a-pool", 1, 2, nvidiaGpuDeviceClassName),
		poolSlice("c", "ok-pool", 1, 1, nvidiaGpuDeviceClassName)}

	require.Equal(t, []string{"a-pool", "z-pool"}, incompletePools(slices, "n"))
}

func TestNodeGpuInventoriesMemoryIsTheLargestPublishedWhenTheSmallerComesFirst(t *testing.T) {
	slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, t4WithMemory("gpu-0", "15Gi"), t4WithMemory("gpu-1", "16Gi"))}

	got := nodeGpuInventories(slices, testNode)["Tesla T4"]

	require.EqualValues(t, 2, got.Count)
	require.Equal(t, ptr.To(gib16), got.MemoryBytes)
}

func TestNodeGpuInventoriesMemoryIsTheLargestPublishedWhenTheLargerComesFirst(t *testing.T) {
	slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, t4WithMemory("gpu-0", "16Gi"), t4WithMemory("gpu-1", "15Gi"))}

	got := nodeGpuInventories(slices, testNode)["Tesla T4"]

	require.EqualValues(t, 2, got.Count)
	require.Equal(t, ptr.To(gib16), got.MemoryBytes)
}

func TestNodeGpuInventoriesAFirstDeviceWithoutMemoryDoesNotStopALaterOneFromSettingIt(t *testing.T) {
	withoutMemory := resourcev1.Device{Name: "gpu-0", Attributes: t4Device("x").Attributes}
	slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, withoutMemory, t4Device("gpu-1"))}

	require.Equal(t, t4Inventory(2), nodeGpuInventories(slices, testNode)["Tesla T4"])
}

func TestNodeGpuInventoriesAModelWhoseDevicesPublishNoMemoryHasNone(t *testing.T) {
	withoutMemory := resourcev1.Device{Name: "gpu-0", Attributes: t4Device("x").Attributes}
	slices := []resourcev1.ResourceSlice{nodeSlice("s", testNode, 1, withoutMemory)}

	got := nodeGpuInventories(slices, testNode)["Tesla T4"]

	require.EqualValues(t, 1, got.Count)
	require.Nil(t, got.MemoryBytes)
}

func TestGetNodeGpuInventoryListsTheModelsInProductOrder(t *testing.T) {
	slice := nodeSlice("s", testNode, 1,
		t4Device("gpu-0"), gpuDevice("gpu-1", "gpu", "NVIDIA H100", "80Gi"), a100Device("gpu-2"))
	reader := NewDRAParser(servedOnly("v1", &slice), nil)

	for run := 0; run < 20; run++ {
		inventories, err := reader.GetNodeGpuInventory(context.Background(), testNode)

		require.NoError(t, err)
		require.Len(t, inventories, 3, "run %d", run)
		require.Equal(t, "NVIDIA-A100", inventories[0].Product, "run %d", run)
		require.Equal(t, "NVIDIA-H100", inventories[1].Product, "run %d", run)
		require.Equal(t, "Tesla-T4", inventories[2].Product, "run %d", run)
	}
}

func TestGetNodeGpuInventoryOfANodeWithoutGpusIsAnEmptyListWithNoError(t *testing.T) {
	reader := NewDRAParser(servedOnly("v1"), nil)

	inventories, err := reader.GetNodeGpuInventory(context.Background(), testNode)

	require.NoError(t, err)
	require.Empty(t, inventories)
}

func TestIncompletePoolsOfAPoolThatSpansNodesIsIncompleteForTheNodeWhoseSliceArrived(t *testing.T) {
	onlyFirst := []resourcev1.ResourceSlice{*sharedPoolSlice("a", deviceOnNode("gpu-0", testNode))}

	require.Equal(t, []string{"shared"}, incompletePools(onlyFirst, testNode))
}

func TestIncompletePoolsOfAPoolThatSpansNodesIsIncompleteForANodeItMayDescribeInTheSliceNotReceivedYet(t *testing.T) {
	onlyFirst := []resourcev1.ResourceSlice{*sharedPoolSlice("a", deviceOnNode("gpu-0", testNode))}

	require.Equal(t, []string{"shared"}, incompletePools(onlyFirst, testNode2))
}

func TestIncompletePoolsOfAPoolThatSpansNodesIsCompleteOnceBothSlicesArrived(t *testing.T) {
	both := []resourcev1.ResourceSlice{
		*sharedPoolSlice("a", deviceOnNode("gpu-0", testNode)),
		*sharedPoolSlice("b", deviceOnNode("gpu-1", testNode2)),
	}

	require.Empty(t, incompletePools(both, testNode))
}

func TestListSlicesReadsANodeOnceTheSliceOfAPerDevicePoolThatHoldsItsDevicesArrived(t *testing.T) {
	// The slice with the devices of testNode2 arrives late, so nothing received yet says that the
	// pool describes testNode2.
	first := sharedPoolSlice("a", deviceOnNode("gpu-0", testNode))
	second := sharedPoolSlice("b", deviceOnNode("gpu-1", testNode2), deviceOnNode("gpu-2", testNode2))
	reader, reads := readerThatLatesSlices(5*time.Second, 3, map[string]bool{second.Name: true}, first, second)

	inventories, err := reader.GetNodeGpuInventory(context.Background(), testNode2)

	require.NoError(t, err)
	require.Equal(t, []GpuInventory{t4Inventory(2)}, inventories, "want the node's 2 GPUs from the late slice, not no GPUs")
	require.Equal(t, 4, *reads, "want 3 reads that waited for the pool and a 4th that saw it complete")
}

func TestListSlicesFailsForAPerDevicePoolThatStaysIncompleteInsteadOfReportingNoGpus(t *testing.T) {
	first := sharedPoolSlice("a", deviceOnNode("gpu-0", testNode))
	second := sharedPoolSlice("b", deviceOnNode("gpu-1", testNode2), deviceOnNode("gpu-2", testNode2))
	reader, _ := readerThatLatesSlices(30*time.Millisecond, 1<<30, map[string]bool{second.Name: true}, first, second)

	inventories, err := reader.GetNodeGpuInventory(context.Background(), testNode2)

	require.Error(t, err, "want an error while the node's devices may be in a missing slice")
	require.Nil(t, inventories)
}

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

func t4Device(name string) resourcev1.Device   { return gpuDevice(name, "gpu", "Tesla T4", "15Gi") }
func a100Device(name string) resourcev1.Device { return gpuDevice(name, "gpu", "NVIDIA A100", "80Gi") }

func t4WithMemory(name, memory string) resourcev1.Device {
	return gpuDevice(name, "gpu", "Tesla T4", memory)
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

// readerThatLatesSlices returns a reader over `slices` whose cache has not received the slices named
// in `late` during its first `lateReads` reads, the way the cache fills as the driver writes a pool.
// It reads again almost at once, and gives up after `wait`.
func readerThatLatesSlices(wait time.Duration, lateReads int, late map[string]bool, slices ...*resourcev1.ResourceSlice) (*DRAParser, *int) {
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

	reader := NewDRAParser(cache, nil)
	reader.completePoolsWait = wait
	reader.completePoolsPollInterval = time.Millisecond
	return reader, &reads
}

// wantInventories checks the inventories of both test nodes: a node that is not in `want` has no GPUs,
// and one that is has exactly one GPU model, equal to the wanted one.
func wantInventories(t *testing.T, slices []resourcev1.ResourceSlice, want map[string]GpuInventory) {
	t.Helper()
	for _, node := range []string{testNode, testNode2} {
		models := nodeGpuInventories(slices, node)

		wantNode, expected := want[node]
		if !expected {
			require.Empty(t, models, "node %s must have no GPUs", node)
			continue
		}
		require.Len(t, models, 1, "node %s: want one GPU model", node)
		for _, actual := range models {
			require.Equal(t, wantNode, actual, "node %s", node)
		}
	}
}

func t4Inventory(count int32) GpuInventory {
	return GpuInventory{Count: count, Product: "Tesla-T4", MemoryBytes: ptr.To(gib15)}
}

func otherDriverSlice() resourcev1.ResourceSlice {
	slice := nodeSlice("other-driver", testNode, 1, t4Device("gpu-0"))
	slice.Spec.Driver = "example.com"
	return slice
}

func allNodesSlice() resourcev1.ResourceSlice {
	slice := nodeSlice("all-nodes", testNode, 1, t4Device("gpu-0"))
	slice.Spec.NodeName = nil
	slice.Spec.AllNodes = ptr.To(true)
	return slice
}

func perDeviceSlice() resourcev1.ResourceSlice {
	slice := nodeSlice("per-device", testNode, 1)
	slice.Spec.NodeName = nil
	slice.Spec.PerDeviceNodeSelection = ptr.To(true)
	onNode1, onNode2 := t4Device("gpu-0"), t4Device("gpu-1")
	onNode1.NodeName = ptr.To(testNode)
	onNode2.NodeName = ptr.To(testNode2)
	slice.Spec.Devices = []resourcev1.Device{onNode1, onNode2}
	return slice
}

func perDeviceWithoutFlagSlice() resourcev1.ResourceSlice {
	slice := nodeSlice("no-flag", testNode, 1)
	slice.Spec.NodeName = nil
	device := t4Device("gpu-0")
	device.NodeName = ptr.To(testNode)
	slice.Spec.Devices = []resourcev1.Device{device}
	return slice
}

func qualifiedNamesSlice() resourcev1.ResourceSlice {
	return nodeSlice("qualified", testNode, 1, resourcev1.Device{
		Name: "gpu-0",
		Attributes: map[resourcev1.QualifiedName]resourcev1.DeviceAttribute{
			"gpu.nvidia.com/type":        {StringValue: ptr.To("gpu")},
			"gpu.nvidia.com/productName": {StringValue: ptr.To("NVIDIA A100")},
		},
		Capacity: map[resourcev1.QualifiedName]resourcev1.DeviceCapacity{
			"gpu.nvidia.com/memory": {Value: resource.MustParse("80Gi")},
		},
	})
}

func wantSanitizedProductName(t *testing.T, input, want string) {
	t.Helper()
	require.Equal(t, want, sanitizeProductName(input), "sanitizeProductName(%q)", input)
}

func v1beta2T4Slice() *resourcev1beta2.ResourceSlice {
	return &resourcev1beta2.ResourceSlice{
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
}

func v1beta1T4Slice() *resourcev1beta1.ResourceSlice {
	return &resourcev1beta1.ResourceSlice{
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
}

func wantOneT4ThroughReader(t *testing.T, reader client.Reader) {
	t.Helper()
	inventories, err := NewDRAParser(reader, nil).GetNodeGpuInventory(context.Background(), testNode)

	require.NoError(t, err)
	require.Equal(t, []GpuInventory{t4Inventory(1)}, inventories)
}

func failingListReader(cause error) *DRAParser {
	failing := fake.NewClientBuilder().WithScheme(testScheme()).
		WithInterceptorFuncs(interceptor.Funcs{
			List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
				return cause
			},
		}).Build()
	return NewDRAParser(failing, nil)
}

// poolSlice is a slice of a pool of the node "n", for the tests of incompletePools.
func poolSlice(name, pool string, generation, count int64, driver string) resourcev1.ResourceSlice {
	return resourcev1.ResourceSlice{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: resourcev1.ResourceSliceSpec{
			Driver:   driver,
			NodeName: ptr.To("n"),
			Pool:     resourcev1.ResourcePool{Name: pool, Generation: generation, ResourceSliceCount: count},
		},
	}
}

func ofAnotherNode(slice resourcev1.ResourceSlice) resourcev1.ResourceSlice {
	slice.Spec.NodeName = ptr.To("another-node")
	return slice
}

// sharedPoolSlice is a slice of a pool of two slices that select nodes per device.
func sharedPoolSlice(name string, devices ...resourcev1.Device) *resourcev1.ResourceSlice {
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

func deviceOnNode(name, node string) resourcev1.Device {
	device := t4Device(name)
	device.NodeName = ptr.To(node)
	return device
}

func newAllocatedClaim(name string, results ...resourcev1.DeviceRequestAllocationResult) *resourcev1.ResourceClaim {
	return &resourcev1.ResourceClaim{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Status: resourcev1.ResourceClaimStatus{
			Allocation: &resourcev1.AllocationResult{
				Devices: resourcev1.DeviceAllocationResult{Results: results},
			},
		},
	}
}

func newExactDeviceRequest(class string, count int64, mode resourcev1.DeviceAllocationMode, celExpr string) resourcev1.DeviceRequest {
	req := resourcev1.DeviceRequest{
		Name: "gpu",
		Exactly: &resourcev1.ExactDeviceRequest{
			DeviceClassName: class,
			Count:           count,
			AllocationMode:  mode,
		},
	}
	if celExpr != "" {
		req.Exactly.Selectors = []resourcev1.DeviceSelector{{CEL: &resourcev1.CELDeviceSelector{Expression: celExpr}}}
	}
	return req
}

func TestGetAllocatedGpuResourceClaims_PodWithoutResourceClaims(t *testing.T) {
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "default"}, Spec: corev1.PodSpec{NodeName: testNode}}
	reader := fake.NewClientBuilder().WithScheme(testScheme()).Build()

	got, err := NewDRAParser(reader, nil).GetAllocatedGpuResourceClaims(context.Background(), pod)
	require.NoError(t, err)
	require.Nil(t, got)
}

func TestGetAllocatedGpuResourceClaims_TwoAllocatedGpusOfSameModelSumCountAndKeepPerGpuMemory(t *testing.T) {
	t4Slice := nodeSlice("slice-1", testNode, 1, t4Device("gpu-0"), t4Device("gpu-1"))
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "default"},
		Spec: corev1.PodSpec{
			NodeName:       testNode,
			ResourceClaims: []corev1.PodResourceClaim{{Name: "c1", ResourceClaimName: ptr.To("claim-1")}},
		},
	}
	reader := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(
		&t4Slice,
		newAllocatedClaim("claim-1",
			resourcev1.DeviceRequestAllocationResult{Driver: nvidiaGpuDeviceClassName, Pool: testNode, Device: "gpu-0"},
			resourcev1.DeviceRequestAllocationResult{Driver: nvidiaGpuDeviceClassName, Pool: testNode, Device: "gpu-1"},
		),
	).Build()

	got, err := NewDRAParser(reader, nil).GetAllocatedGpuResourceClaims(context.Background(), pod)
	require.NoError(t, err)
	require.Equal(t, []GpuInventory{{Count: 2, Product: "Tesla-T4", MemoryBytes: ptr.To(gib15)}}, got)
}

func TestGetAllocatedGpuResourceClaims_MixedGpuModelsAcrossClaims(t *testing.T) {
	t4Slice := nodeSlice("slice-1", testNode, 1,
		t4Device("gpu-0"),
		gpuDevice("gpu-2", "gpu", "NVIDIA H100 80GB", "80Gi"),
	)
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "default"},
		Spec: corev1.PodSpec{
			NodeName: testNode,
			ResourceClaims: []corev1.PodResourceClaim{
				{Name: "c1", ResourceClaimName: ptr.To("claim-1")},
				{Name: "c2", ResourceClaimName: ptr.To("claim-2")},
			},
		},
	}
	reader := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(
		&t4Slice,
		newAllocatedClaim("claim-1", resourcev1.DeviceRequestAllocationResult{Driver: nvidiaGpuDeviceClassName, Pool: testNode, Device: "gpu-0"}),
		newAllocatedClaim("claim-2", resourcev1.DeviceRequestAllocationResult{Driver: nvidiaGpuDeviceClassName, Pool: testNode, Device: "gpu-2"}),
	).Build()

	got, err := NewDRAParser(reader, nil).GetAllocatedGpuResourceClaims(context.Background(), pod)
	require.NoError(t, err)
	require.ElementsMatch(t, []GpuInventory{
		{Count: 1, Product: "Tesla-T4", MemoryBytes: ptr.To(gib15)},
		{Count: 1, Product: "NVIDIA-H100-80GB", MemoryBytes: ptr.To(gib80)},
	}, got)
}

func TestGetAllocatedGpuResourceClaims_MissingMemoryOnOneDeviceClearsMemoryBytes(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "default"},
		Spec: corev1.PodSpec{
			NodeName:       testNode,
			ResourceClaims: []corev1.PodResourceClaim{{Name: "c1", ResourceClaimName: ptr.To("claim-1")}},
		},
	}
	reader := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(
		ptr.To(nodeSlice("slice-partial-mem", testNode, 1,
			t4Device("gpu-0"),
			gpuDevice("gpu-1", "gpu", "Tesla T4", ""),
		)),
		newAllocatedClaim("claim-1",
			resourcev1.DeviceRequestAllocationResult{Driver: nvidiaGpuDeviceClassName, Pool: testNode, Device: "gpu-0"},
			resourcev1.DeviceRequestAllocationResult{Driver: nvidiaGpuDeviceClassName, Pool: testNode, Device: "gpu-1"},
		),
	).Build()

	got, err := NewDRAParser(reader, nil).GetAllocatedGpuResourceClaims(context.Background(), pod)
	require.NoError(t, err)
	require.Equal(t, []GpuInventory{{Count: 2, Product: "Tesla-T4", MemoryBytes: nil}}, got)
}

func TestGetAllocatedGpuResourceClaims_PartiallyAllocatedClaimsReturnsNil(t *testing.T) {
	t4Slice := nodeSlice("slice-1", testNode, 1, t4Device("gpu-0"))
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "default"},
		Spec: corev1.PodSpec{
			NodeName: testNode,
			ResourceClaims: []corev1.PodResourceClaim{
				{Name: "c1", ResourceClaimName: ptr.To("claim-1")},
				{Name: "c2", ResourceClaimName: ptr.To("claim-2")},
			},
		},
	}
	reader := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(
		&t4Slice,
		newAllocatedClaim("claim-1", resourcev1.DeviceRequestAllocationResult{Driver: nvidiaGpuDeviceClassName, Pool: testNode, Device: "gpu-0"}),
		&resourcev1.ResourceClaim{ObjectMeta: metav1.ObjectMeta{Name: "claim-2", Namespace: "default"}},
	).Build()

	got, err := NewDRAParser(reader, nil).GetAllocatedGpuResourceClaims(context.Background(), pod)
	require.NoError(t, err)
	require.Nil(t, got)
}

func TestGetAllocatedGpuResourceClaims_DuplicateClaimRefAndNonNvidiaDriverIgnored(t *testing.T) {
	t4Slice := nodeSlice("slice-1", testNode, 1, t4Device("gpu-0"), t4Device("gpu-1"))
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "default"},
		Spec: corev1.PodSpec{
			NodeName: testNode,
			ResourceClaims: []corev1.PodResourceClaim{
				{Name: "c1", ResourceClaimName: ptr.To("claim-1")},
				{Name: "c2", ResourceClaimName: ptr.To("claim-1")},
			},
		},
	}
	reader := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(
		&t4Slice,
		newAllocatedClaim("claim-1",
			resourcev1.DeviceRequestAllocationResult{Driver: nvidiaGpuDeviceClassName, Pool: testNode, Device: "gpu-0"},
			resourcev1.DeviceRequestAllocationResult{Driver: "other.driver", Pool: testNode, Device: "gpu-1"},
		),
	).Build()

	got, err := NewDRAParser(reader, nil).GetAllocatedGpuResourceClaims(context.Background(), pod)
	require.NoError(t, err)
	require.Equal(t, []GpuInventory{{Count: 1, Product: "Tesla-T4", MemoryBytes: ptr.To(gib15)}}, got)
}

func TestGetAllocatedGpuResourceClaims_UnallocatedClaimReturnsNil(t *testing.T) {
	t4Slice := nodeSlice("slice-1", testNode, 1, t4Device("gpu-0"))
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "default"},
		Spec: corev1.PodSpec{
			NodeName:       testNode,
			ResourceClaims: []corev1.PodResourceClaim{{Name: "c1", ResourceClaimName: ptr.To("claim-1")}},
		},
	}
	reader := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(
		&t4Slice,
		&resourcev1.ResourceClaim{ObjectMeta: metav1.ObjectMeta{Name: "claim-1", Namespace: "default"}},
	).Build()

	got, err := NewDRAParser(reader, nil).GetAllocatedGpuResourceClaims(context.Background(), pod)
	require.NoError(t, err)
	require.Nil(t, got)
}

func TestGetRequestedGpuResourceClaims_PodWithoutResourceClaims(t *testing.T) {
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "default"}}
	reader := fake.NewClientBuilder().WithScheme(testScheme()).Build()

	got, err := NewDRAParser(reader, nil).GetRequestedGpuResourceClaims(context.Background(), pod)
	require.NoError(t, err)
	require.Nil(t, got)
}

func TestGetRequestedGpuResourceClaims_PendingPodWithClaimAndNoProductSelector(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "default"},
		Spec:       corev1.PodSpec{ResourceClaims: []corev1.PodResourceClaim{{Name: "c1", ResourceClaimName: ptr.To("claim-1")}}},
	}
	reader := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(
		&resourcev1.ResourceClaim{
			ObjectMeta: metav1.ObjectMeta{Name: "claim-1", Namespace: "default"},
			Spec: resourcev1.ResourceClaimSpec{
				Devices: resourcev1.DeviceClaim{Requests: []resourcev1.DeviceRequest{newExactDeviceRequest(nvidiaGpuDeviceClassName, 2, "", "")}},
			},
		},
	).Build()

	got, err := NewDRAParser(reader, nil).GetRequestedGpuResourceClaims(context.Background(), pod)
	require.NoError(t, err)
	require.Equal(t, []GpuInventory{{Count: 2}}, got)
}

func TestGetRequestedGpuResourceClaims_TemplateWithSingleQuotedCelProductSelector(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "default"},
		Spec:       corev1.PodSpec{ResourceClaims: []corev1.PodResourceClaim{{Name: "c1", ResourceClaimTemplateName: ptr.To("tmpl-1")}}},
	}
	reader := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(
		&resourcev1.ResourceClaimTemplate{
			ObjectMeta: metav1.ObjectMeta{Name: "tmpl-1", Namespace: "default"},
			Spec: resourcev1.ResourceClaimTemplateSpec{
				Spec: resourcev1.ResourceClaimSpec{
					Devices: resourcev1.DeviceClaim{Requests: []resourcev1.DeviceRequest{
						newExactDeviceRequest(nvidiaGpuDeviceClassName, 4, resourcev1.DeviceAllocationModeExactCount, "device.attributes['gpu.nvidia.com'].productName == 'NVIDIA H100 80GB HBM3'"),
					}},
				},
			},
		},
	).Build()

	got, err := NewDRAParser(reader, nil).GetRequestedGpuResourceClaims(context.Background(), pod)
	require.NoError(t, err)
	require.Equal(t, []GpuInventory{{Count: 4, Product: "NVIDIA-H100-80GB-HBM3"}}, got)
}

func TestGetRequestedGpuResourceClaims_DoubleQuotedCelSelectorAndSkippedRequests(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "default"},
		Spec: corev1.PodSpec{ResourceClaims: []corev1.PodResourceClaim{
			{Name: "c1", ResourceClaimName: ptr.To("claim-1")},
			{Name: "c2", ResourceClaimName: ptr.To("claim-1")},
		}},
	}
	reader := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(
		&resourcev1.ResourceClaim{
			ObjectMeta: metav1.ObjectMeta{Name: "claim-1", Namespace: "default"},
			Spec: resourcev1.ResourceClaimSpec{
				Devices: resourcev1.DeviceClaim{Requests: []resourcev1.DeviceRequest{
					newExactDeviceRequest(nvidiaGpuDeviceClassName, 1, "", `device.attributes["gpu.nvidia.com"].productName == "Tesla T4"`),
					newExactDeviceRequest("other.driver", 3, "", ""),
					newExactDeviceRequest(nvidiaGpuDeviceClassName, 2, resourcev1.DeviceAllocationModeAll, ""),
					{Name: "fallback", FirstAvailable: []resourcev1.DeviceSubRequest{{Name: "sub"}}},
				}},
			},
		},
	).Build()

	got, err := NewDRAParser(reader, nil).GetRequestedGpuResourceClaims(context.Background(), pod)
	require.NoError(t, err)
	require.Equal(t, []GpuInventory{{Count: 1, Product: "Tesla-T4"}}, got)
}

const extendedClaimName = "extended-resources-claim"

// extendedResourcePod is a scheduled pod whose GPU is allocated through the claim Kubernetes creates for its
// nvidia.com/gpu request. The claim is named in status.extendedResourceClaimStatus, not in spec.resourceClaims.
func extendedResourcePod() *corev1.Pod {
	pod := newPodWithClaims(nil)
	pod.Spec.NodeName = testNode
	pod.Status.ExtendedResourceClaimStatus = &corev1.PodExtendedResourceClaimStatus{ResourceClaimName: extendedClaimName}
	return pod
}

// allocatedExtendedClaim is the claim of extendedResourcePod, allocated the given devices of the node's pool.
func allocatedExtendedClaim(ownerPodUID types.UID, devices ...string) *resourcev1.ResourceClaim {
	claim := testGeneratedClaim(extendedClaimName, 1, ownerPodUID)
	claim.Status.Allocation = &resourcev1.AllocationResult{}
	for _, device := range devices {
		claim.Status.Allocation.Devices.Results = append(claim.Status.Allocation.Devices.Results,
			resourcev1.DeviceRequestAllocationResult{Driver: nvidiaGpuDeviceClassName, Pool: testNode, Device: device, Request: "container-0-request-0"})
	}
	return claim
}

func TestGetPodGpuInventoriesUsesTheExtendedResourceClaimWhenThePodHasNoSpecClaims(t *testing.T) {
	slice := nodeSlice("s", testNode, 1, gpuDevice("gpu-0", "gpu", "NVIDIA A10G", "23028Mi"), gpuDevice("gpu-1", "gpu", "NVIDIA A10G", "23028Mi"))
	parser := newPodTestParser(nil, allocatedExtendedClaim(podTestUID, "gpu-0"), &slice)

	inventories, err := parser.GetPodGpuInventories(context.Background(), extendedResourcePod())

	require.NoError(t, err)
	require.Equal(t, []GpuInventory{{Count: 1, Product: "NVIDIA-A10G", MemoryBytes: ptr.To(int64(23028) * 1024 * 1024)}}, inventories,
		"only the allocated device counts, not every GPU of the node")
}

func TestGetPodGpuInventoriesWithoutAnyClaimIsEmpty(t *testing.T) {
	slice := nodeSlice("s", testNode, 1, t4Device("gpu-0"))
	pod := extendedResourcePod()
	pod.Status.ExtendedResourceClaimStatus = nil

	inventories, err := newPodTestParser(nil, allocatedExtendedClaim(podTestUID, "gpu-0"), &slice).GetPodGpuInventories(context.Background(), pod)

	require.NoError(t, err)
	require.Empty(t, inventories)
}

func TestGetPodGpuInventoriesOfAnUnscheduledPodWithAnExtendedResourceClaimIsEmpty(t *testing.T) {
	slice := nodeSlice("s", testNode, 1, t4Device("gpu-0"))
	pod := extendedResourcePod()
	pod.Spec.NodeName = ""

	inventories, err := newPodTestParser(nil, allocatedExtendedClaim(podTestUID, "gpu-0"), &slice).GetPodGpuInventories(context.Background(), pod)

	require.NoError(t, err)
	require.Empty(t, inventories)
}

func TestGetPodGpuInventoriesOfAnExtendedResourceClaimThatIsNotAllocatedIsEmpty(t *testing.T) {
	slice := nodeSlice("s", testNode, 1, t4Device("gpu-0"))
	claim := allocatedExtendedClaim(podTestUID, "gpu-0")
	claim.Status.Allocation = nil

	inventories, err := newPodTestParser(nil, claim, &slice).GetPodGpuInventories(context.Background(), extendedResourcePod())

	require.NoError(t, err)
	require.Empty(t, inventories)
}
