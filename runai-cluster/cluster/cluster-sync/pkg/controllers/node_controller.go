/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controllers

import (
	"context"
	"sort"

	backendclient "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/backend-client"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/cachedclient"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/handlers"
	constants2 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	resourcev1 "k8s.io/api/resource/v1"
	clientgocache "k8s.io/client-go/tools/cache"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// nvidiaGpuDraDriver is the DRA driver that publishes NVIDIA GPUs. 
// Slices of other drivers do not describe the GPUs of a node.
const nvidiaGpuDraDriver = "gpu.nvidia.com"

func AddNodeHandlerToCache(backendClient *backendclient.BackendClient, cachedClient cachedclient.CachedClient,
	nodeHandler *handlers.NodeHandler) {
	backendClient.RegisterSyncHandler(nodeHandler)

	rateLimitedController := cachedClient.NewRateLimitedController(cachedclient.NodeRL, nodeHandler)

	addGpuFractioningVerdictWatch(cachedClient, nodeHandler)
	addResourceSliceWatch(cachedClient, rateLimitedController)

	nodeInformer := cachedClient.GetInformer(cachedclient.NodeType)
	_, err := nodeInformer.AddEventHandler(clientgocache.ResourceEventHandlerFuncs{
		AddFunc: func(obj any) {
			node := obj.(*corev1.Node)
			if node.Labels != nil && node.Labels[v1alpha1.NodePoolNameLabel] == constants2.ExcludedNodepoolName {
				zap.S().Debugf("Node %s is excluded from the cluster", node.Name)
				return
			}
			genericControllerErrorHandler(nodeHandler.HandleAdd(node), constants.AddOperation, constants.NodeResourceName, node)
		},
		UpdateFunc: func(oldObj any, newObj any) {
			newNode := newObj.(*corev1.Node)
			if newNode.Labels != nil && newNode.Labels[v1alpha1.NodePoolNameLabel] == constants2.ExcludedNodepoolName {
				oldNode := oldObj.(*corev1.Node)
				if oldNode.Labels[v1alpha1.NodePoolNameLabel] != constants2.ExcludedNodepoolName {
					rateLimitedController.MarkItemDeleted(objectKeyFromObject(oldNode))
					genericControllerErrorHandler(nodeHandler.HandleDelete(newNode), constants.DeleteOperation, constants.NodeResourceName, newNode)
				}
				zap.S().Debugf("Node %s is excluded from the cluster", newNode.Name)
				return

			}
			oldNode := oldObj.(*corev1.Node)
			if nodeHandler.NodeChanged(oldNode, newNode) {
				rateLimitedController.AddRateLimited(objectKeyFromObject(newObj.(*corev1.Node)))
			} else {
				zap.S().Debug("Node %s update skipped, node relevant fields were not changed", newNode.Name)
			}
		},
		DeleteFunc: func(obj any) {
			node, ok := deletedObject[*corev1.Node](obj)
			if !ok {
				return
			}
			rateLimitedController.MarkItemDeleted(objectKeyFromObject(node))
			genericControllerErrorHandler(nodeHandler.HandleDelete(node), constants.DeleteOperation, constants.NodeResourceName, node)
		},
	})

	if err != nil {
		zap.S().Fatalf("Failed to add event handler to node informer, error: %s", err.Error())
	}

	zap.S().Debug("Node handling has started")
}

// The fractioning verdict lives in the cluster-info ConfigMap, not on the Node objects whose
// conditions are derived from it, so nothing in the Node informer fires when it flips.
func addGpuFractioningVerdictWatch(cachedClient cachedclient.CachedClient, nodeHandler *handlers.NodeHandler) {
	configMapInformer := cachedClient.GetInformer(cachedclient.ConfigMapType)
	_, err := configMapInformer.AddEventHandler(clientgocache.FilteringResourceEventHandler{
		FilterFunc: func(obj any) bool {
			configMap, ok := filteredObject(obj).(*corev1.ConfigMap)
			return ok && configMap.Name == constants.ClusterInfoConfigMapName &&
				configMap.Namespace == runaiv1.DefaultNamespace
		},
		Handler: clientgocache.ResourceEventHandlerDetailedFuncs{
			AddFunc: func(obj any, isInInitialList bool) {
				nodeHandler.UpdateGpuFractioningSupport(obj.(*corev1.ConfigMap), isInInitialList)
			},
			UpdateFunc: func(_, newObj any) {
				nodeHandler.UpdateGpuFractioningSupport(newObj.(*corev1.ConfigMap), false)
			},
			DeleteFunc: func(obj any) {
				if _, ok := deletedObject[*corev1.ConfigMap](obj); !ok {
					return
				}
				nodeHandler.UpdateGpuFractioningSupport(nil, false)
			},
		},
	})
	if err != nil {
		zap.S().Fatalf("Failed to watch %s for GPU fractioning changes, error: %s",
			constants.ClusterInfoConfigMapName, err.Error())
	}
}

// addResourceSliceWatch resyncs a node when a ResourceSlice that describes it changes.
// A DRA-only GPU node (NVIDIA GPU Operator in GPUCluster mode) publishes its GPU inventory in
// ResourceSlices, which appear after the Node is first synced and change without touching the
// Node, so nothing else would notice that the inventory is stale.
func addResourceSliceWatch(cachedClient cachedclient.CachedClient, nodeController *cachedclient.RateLimitedController) {
	sliceInformer := cachedClient.GetInformer(cachedclient.ResourceSliceType)
	if sliceInformer == nil {
		// resource.k8s.io/v1 is not served on this cluster; there is nothing to watch.
		zap.S().Warn("ResourceSlice API is not served (DRA not installed); skipping ResourceSlice watch")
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

func shouldResyncNode(reader client.Reader, nodeName string) bool {
	node := &corev1.Node{}
	if err := reader.Get(context.Background(), client.ObjectKey{Name: nodeName}, node); err != nil {
		zap.S().Debugf("Not resyncing node <%s> for its ResourceSlice change: %v", nodeName, err)
		return false
	}
	return node.Labels[v1alpha1.NodePoolNameLabel] != constants2.ExcludedNodepoolName
}
