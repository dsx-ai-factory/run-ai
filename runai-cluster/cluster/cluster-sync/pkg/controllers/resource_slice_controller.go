/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controllers

import (
	"context"
	"sort"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	resourcev1 "k8s.io/api/resource/v1"
	clientgocache "k8s.io/client-go/tools/cache"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/cachedclient"
	constants2 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
)

// nvidiaGpuDraDriver is the DRA driver that publishes NVIDIA GPUs. Slices of other drivers do not
// describe the GPUs of a node.
const nvidiaGpuDraDriver = "gpu.nvidia.com"

// AddResourceSliceHandlerToCache resyncs a node when a ResourceSlice that describes it changes.
// A DRA-only GPU node (NVIDIA GPU Operator in GPUCluster mode) publishes its GPU inventory in
// ResourceSlices, which appear after the Node is first synced and change without touching the
// Node, so nothing else would notice that the inventory is stale.
func AddResourceSliceHandlerToCache(cachedClient cachedclient.CachedClient, nodeController *cachedclient.RateLimitedController) {
	sliceInformer := cachedClient.GetInformer(cachedclient.ResourceSliceType)
	if sliceInformer == nil {
		// resource.k8s.io/v1 is not served on this cluster; there is nothing to watch.
		zap.S().Warn("ResourceSlice API is not served (DRA not installed); skipping its controller")
		return
	}

	enqueueNodes := func(nodeNames ...string) {
		for _, nodeName := range nodeNames {
			if shouldResyncNode(cachedClient, nodeName) {
				nodeController.AddRateLimited(client.ObjectKey{Name: nodeName})
			}
		}
	}

	_, err := sliceInformer.AddEventHandler(clientgocache.FilteringResourceEventHandler{
		FilterFunc: func(obj any) bool {
			slice, ok := filteredObject(obj).(*resourcev1.ResourceSlice)
			return ok && slice.Spec.Driver == nvidiaGpuDraDriver
		},
		Handler: clientgocache.ResourceEventHandlerDetailedFuncs{
			AddFunc: func(obj any, isInInitialList bool) {
				// The initial list is covered by the node full sync, which reads the same slices.
				if !isInInitialList {
					enqueueNodes(sliceNodeNames(obj.(*resourcev1.ResourceSlice))...)
				}
			},
			UpdateFunc: func(oldObj, newObj any) {
				// A slice can move to another node, and both inventories change.
				enqueueNodes(sliceNodeNames(oldObj.(*resourcev1.ResourceSlice), newObj.(*resourcev1.ResourceSlice))...)
			},
			DeleteFunc: func(obj any) {
				if slice, ok := deletedObject[*resourcev1.ResourceSlice](obj); ok {
					enqueueNodes(sliceNodeNames(slice)...)
				}
			},
		},
	})
	if err != nil {
		zap.S().Fatalf("Failed to add event handler to ResourceSlice informer, error: %s", err.Error())
	}

	zap.S().Debug("ResourceSlice handling has started")
}

// sliceNodeNames lists the nodes the slices describe: the slice's own node, and, for a slice that
// selects nodes per device, the node of each device. The result has no duplicates.
func sliceNodeNames(slices ...*resourcev1.ResourceSlice) []string {
	names := map[string]struct{}{}
	for _, slice := range slices {
		if nodeName := ptr.Deref(slice.Spec.NodeName, ""); nodeName != "" {
			names[nodeName] = struct{}{}
		}
		if ptr.Deref(slice.Spec.PerDeviceNodeSelection, false) {
			for _, device := range slice.Spec.Devices {
				if nodeName := ptr.Deref(device.NodeName, ""); nodeName != "" {
					names[nodeName] = struct{}{}
				}
			}
		}
	}

	result := make([]string, 0, len(names))
	for name := range names {
		result = append(result, name)
	}
	sort.Strings(result)
	return result
}

// shouldResyncNode skips nodes the cluster excludes from Run:ai, and nodes that are gone: their
// slices may outlive them briefly, and the node delete path already removed them.
func shouldResyncNode(reader client.Reader, nodeName string) bool {
	node := &corev1.Node{}
	if err := reader.Get(context.Background(), client.ObjectKey{Name: nodeName}, node); err != nil {
		zap.S().Debugf("Not resyncing node <%s> for its ResourceSlice change: %v", nodeName, err)
		return false
	}
	return node.Labels[v1alpha1.NodePoolNameLabel] != constants2.ExcludedNodepoolName
}
