/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	backendclient "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/backend-client"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/cachedclient"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/controllers"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/handlers"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/test/fakecachedclient"
	"github.com/onsi/gomega/ghttp"
	"github.com/stretchr/testify/require"
	resourcev1 "k8s.io/api/resource/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clientgocache "k8s.io/client-go/tools/cache"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakerunaiclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
)

const (
	nvidiaDraDriver = "gpu.nvidia.com"

	resourceSliceTestGpuNode      = "gpu-node-1"
	resourceSliceTestOtherGpuNode = "gpu-node-2"
	resourceSliceTestExcludedNode = "excluded-node"
)

var (
	server *ghttp.Server
	puts   sync.Map
)

func TestResourceSliceControllerResyncsNodeWhenGpuSliceIsCreated(t *testing.T) {
	ctx, fakeCachedClient := setupResourceSliceTestEnv(t)
	before := nodePuts(resourceSliceTestGpuNode)

	require.NoError(t, fakeCachedClient.Create(ctx, buildResourceSlice("slice-1", nvidiaDraDriver, resourceSliceTestGpuNode)))

	require.Eventually(t, func() bool {
		return nodePuts(resourceSliceTestGpuNode) > before
	}, 5*time.Second, 50*time.Millisecond)
}

func TestResourceSliceControllerResyncsNodeWhenGpuSliceIsUpdated(t *testing.T) {
	ctx, fakeCachedClient := setupResourceSliceTestEnv(t)
	slice := buildResourceSlice("slice-1", nvidiaDraDriver, resourceSliceTestGpuNode)
	require.NoError(t, fakeCachedClient.Create(ctx, slice))
	require.Eventually(t, func() bool {
		return nodePuts(resourceSliceTestGpuNode) > 0
	}, 5*time.Second, 50*time.Millisecond)
	time.Sleep(time.Second)
	before := nodePuts(resourceSliceTestGpuNode)

	slice.Spec.Devices = append(slice.Spec.Devices, resourcev1.Device{Name: "gpu-1"})
	require.NoError(t, fakeCachedClient.Update(ctx, slice))

	require.Eventually(t, func() bool {
		return nodePuts(resourceSliceTestGpuNode) > before
	}, 5*time.Second, 50*time.Millisecond)
}

func TestResourceSliceControllerResyncsNodeWhenGpuSliceIsDeleted(t *testing.T) {
	ctx, fakeCachedClient := setupResourceSliceTestEnv(t)
	slice := buildResourceSlice("slice-1", nvidiaDraDriver, resourceSliceTestGpuNode)
	require.NoError(t, fakeCachedClient.Create(ctx, slice))
	require.Eventually(t, func() bool {
		return nodePuts(resourceSliceTestGpuNode) > 0
	}, 5*time.Second, 50*time.Millisecond)
	time.Sleep(time.Second)
	before := nodePuts(resourceSliceTestGpuNode)

	require.NoError(t, fakeCachedClient.Delete(ctx, slice))

	require.Eventually(t, func() bool {
		return nodePuts(resourceSliceTestGpuNode) > before
	}, 5*time.Second, 50*time.Millisecond)
}

func TestResourceSliceControllerResyncsEveryNodeOfPerDeviceNodeSelectionSlice(t *testing.T) {
	ctx, fakeCachedClient := setupResourceSliceTestEnv(t)
	slice := buildResourceSlice("shared", nvidiaDraDriver, resourceSliceTestGpuNode)
	slice.Spec.NodeName = nil
	slice.Spec.PerDeviceNodeSelection = ptr.To(true)
	slice.Spec.Devices = []resourcev1.Device{
		{Name: "gpu-0", NodeName: ptr.To(resourceSliceTestGpuNode)},
		{Name: "gpu-1", NodeName: ptr.To(resourceSliceTestOtherGpuNode)},
	}
	beforeFirst, beforeSecond := nodePuts(resourceSliceTestGpuNode), nodePuts(resourceSliceTestOtherGpuNode)

	require.NoError(t, fakeCachedClient.Create(ctx, slice))

	require.Eventually(t, func() bool {
		return nodePuts(resourceSliceTestGpuNode) > beforeFirst
	}, 5*time.Second, 50*time.Millisecond)
	require.Eventually(t, func() bool {
		return nodePuts(resourceSliceTestOtherGpuNode) > beforeSecond
	}, 5*time.Second, 50*time.Millisecond)
}

func TestResourceSliceControllerIgnoresSlicesOfOtherDraDrivers(t *testing.T) {
	ctx, fakeCachedClient := setupResourceSliceTestEnv(t)
	before := nodePuts(resourceSliceTestGpuNode)

	require.NoError(t, fakeCachedClient.Create(ctx, buildResourceSlice("other", "example.com", resourceSliceTestGpuNode)))

	require.Never(t, func() bool {
		return nodePuts(resourceSliceTestGpuNode) != before
	}, 2*time.Second, 50*time.Millisecond)
}

func TestResourceSliceControllerIgnoresSlicesOfExcludedNodes(t *testing.T) {
	ctx, fakeCachedClient := setupResourceSliceTestEnv(t)
	before := nodePuts(resourceSliceTestExcludedNode)

	require.NoError(t, fakeCachedClient.Create(ctx, buildResourceSlice("excluded", nvidiaDraDriver, resourceSliceTestExcludedNode)))

	require.Never(t, func() bool {
		return nodePuts(resourceSliceTestExcludedNode) != before
	}, 2*time.Second, 50*time.Millisecond)
}

func TestResourceSliceControllerIgnoresSlicesOfNodesThatNoLongerExist(t *testing.T) {
	ctx, fakeCachedClient := setupResourceSliceTestEnv(t)

	require.NoError(t, fakeCachedClient.Create(ctx, buildResourceSlice("gone", nvidiaDraDriver, "deleted-node")))

	time.Sleep(2 * time.Second)
	for _, request := range server.ReceivedRequests() {
		require.False(t, strings.Contains(request.URL.Path, "deleted-node"))
	}
}

func TestResourceSliceControllerStartsWithoutResourceSliceInformer(t *testing.T) {
	cachedClient := &noResourceSliceCachedClient{
		CachedClient: fakecachedclient.NewFakeCachedClient(fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme())),
	}

	require.NotPanics(t, func() {
		controllers.AddResourceSliceHandlerToCache(cachedClient, nil)
	})
}

func TestResourceSliceControllerListsResourceSliceAsOptionalInformerType(t *testing.T) {
	require.Contains(t, cachedclient.AllSupportedTypes, cachedclient.ResourceSliceType)
}

func TestResourceSliceControllerEventsResyncsBothOldAndNewNodeOnMove(t *testing.T) {
	informer, recorder := setupResourceSliceEventsTestEnv(t)

	informer.handler.OnUpdate(buildResourceSlice("slice", nvidiaDraDriver, "gpu-node-1"), buildResourceSlice("slice", nvidiaDraDriver, "gpu-node-2"))

	require.Eventually(t, func() bool {
		return recorder.resynced("gpu-node-1") && recorder.resynced("gpu-node-2")
	}, 5*time.Second, 50*time.Millisecond)
	require.False(t, recorder.resynced("gpu-node-3"))
}

func TestResourceSliceControllerEventsResyncsNodeOnTombstoneDelete(t *testing.T) {
	informer, recorder := setupResourceSliceEventsTestEnv(t)

	informer.handler.OnDelete(clientgocache.DeletedFinalStateUnknown{Key: "slice", Obj: buildResourceSlice("slice", nvidiaDraDriver, "gpu-node-3")})

	require.Eventually(t, func() bool {
		return recorder.resynced("gpu-node-3")
	}, 5*time.Second, 50*time.Millisecond)
}

func TestResourceSliceControllerEventsIgnoresTombstoneOfOtherDraDriver(t *testing.T) {
	informer, recorder := setupResourceSliceEventsTestEnv(t)

	informer.handler.OnDelete(clientgocache.DeletedFinalStateUnknown{Key: "slice", Obj: buildResourceSlice("slice", "example.com", "gpu-node-3")})

	require.Never(t, func() bool {
		return recorder.resynced("gpu-node-3")
	}, time.Second, 50*time.Millisecond)
}

func TestResourceSliceControllerEventsIgnoresTombstoneWithNoSlice(t *testing.T) {
	informer, recorder := setupResourceSliceEventsTestEnv(t)

	informer.handler.OnDelete(clientgocache.DeletedFinalStateUnknown{Key: "slice", Obj: BuildNode("gpu-node-3")})

	require.Never(t, func() bool {
		return recorder.resynced("gpu-node-3")
	}, time.Second, 50*time.Millisecond)
}

func setupResourceSliceTestEnv(t *testing.T) (context.Context, cachedclient.CachedClient) {
	MockEnv(t)

	puts = sync.Map{}
	server = CreateBasicRunaiBackend()
	t.Cleanup(server.Close)
	server.AllowUnhandledRequests = true

	server.RouteToHandler(http.MethodPost, fmt.Sprintf("/api/v1/clusters/%s/nodes/sync", ClusterIdForTests), ghttp.RespondWith(http.StatusNoContent, "ok"))
	server.RouteToHandler(http.MethodPut, fmt.Sprintf("/api/v1/clusters/%s/nodes/gpu-node-1", ClusterIdForTests), nodePutRecorder(&puts, resourceSliceTestGpuNode))
	server.RouteToHandler(http.MethodPut, fmt.Sprintf("/api/v1/clusters/%s/nodes/gpu-node-2", ClusterIdForTests), nodePutRecorder(&puts, resourceSliceTestOtherGpuNode))
	server.RouteToHandler(http.MethodPut, fmt.Sprintf("/api/v1/clusters/%s/nodes/excluded-node", ClusterIdForTests), nodePutRecorder(&puts, resourceSliceTestExcludedNode))

	builder := fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()).
		WithObjects(BuildNode(resourceSliceTestGpuNode), BuildNode(resourceSliceTestOtherGpuNode), BuildExcludedNode(resourceSliceTestExcludedNode))
	fakeCachedClient := fakecachedclient.NewFakeCachedClient(builder)

	backendClient := backendclient.NewBackendClient(server.URL(), nil)
	nodeHandler := handlers.NewNodeHandler(backendClient, fakeCachedClient)
	nodeController := controllers.AddNodeHandlerToCache(backendClient, fakeCachedClient, nodeHandler)
	controllers.AddResourceSliceHandlerToCache(fakeCachedClient, nodeController)

	ctx, cancel := context.WithCancel(context.TODO())
	stopper := make(chan struct{})
	go backendClient.StartSendingLivenessPeriodically(stopper)
	fakeCachedClient.Start(ctx, stopper)
	t.Cleanup(func() {
		close(stopper)
		cancel()
	})
	// Let the startup sync and the informers' first events settle, so a PUT seen later is ours.
	time.Sleep(2 * time.Second)

	return ctx, fakeCachedClient
}

func setupResourceSliceEventsTestEnv(t *testing.T) (*handlerCapturingInformer, *resyncRecorder) {
	MockEnv(t)

	builder := fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()).
		WithObjects(BuildNode("gpu-node-1"), BuildNode("gpu-node-2"), BuildNode("gpu-node-3"))
	informer := &handlerCapturingInformer{}
	cachedClient := &sliceEventsCachedClient{CachedClient: fakecachedclient.NewFakeCachedClient(builder), informer: informer}

	recorder := &resyncRecorder{}
	nodeController := cachedclient.NewRateLimitedController(cachedclient.NodeRL, recorder)
	nodeController.Run()
	t.Cleanup(nodeController.ShutDown)

	controllers.AddResourceSliceHandlerToCache(cachedClient, nodeController)

	return informer, recorder
}

// A cached client of a cluster that does not serve resource.k8s.io/v1: it has no ResourceSlice informer.
type noResourceSliceCachedClient struct {
	cachedclient.CachedClient
}

func (c *noResourceSliceCachedClient) GetInformer(objectType cachedclient.SupportedType) cachedclient.CachedInformer {
	if objectType == cachedclient.ResourceSliceType {
		return nil
	}
	return c.CachedClient.GetInformer(objectType)
}

func buildResourceSlice(name, driver, nodeName string) *resourcev1.ResourceSlice {
	return &resourcev1.ResourceSlice{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: resourcev1.ResourceSliceSpec{
			Driver:   driver,
			NodeName: ptr.To(nodeName),
			Pool:     resourcev1.ResourcePool{Name: nodeName, Generation: 1, ResourceSliceCount: 1},
			Devices: []resourcev1.Device{{
				Name: "gpu-0",
				Attributes: map[resourcev1.QualifiedName]resourcev1.DeviceAttribute{
					"type": {StringValue: ptr.To("gpu")},
				},
			}},
		},
	}
}

func nodePuts(nodeName string) int {
	if count, ok := puts.Load(nodeName); ok {
		return int(count.(*atomic.Int64).Load())
	}
	return 0
}

func nodePutRecorder(puts *sync.Map, nodeName string) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		ghttp.RespondWith(http.StatusNoContent, "ok")(writer, request)
		count, _ := puts.LoadOrStore(nodeName, &atomic.Int64{})
		count.(*atomic.Int64).Add(1)
	}
}

// handlerCapturingInformer keeps the event handler the controller registers, so the test can send it
// events directly: an update whose old and new slice differ, and a delete that is a tombstone.
type handlerCapturingInformer struct {
	handler clientgocache.ResourceEventHandler
}

func (informer *handlerCapturingInformer) AddEventHandler(handler clientgocache.ResourceEventHandler) (clientgocache.ResourceEventHandlerRegistration, error) {
	informer.handler = handler
	return nil, nil
}

func (informer *handlerCapturingInformer) HasSynced() bool { return true }

// sliceEventsCachedClient gives the ResourceSlice controller the capturing informer.
type sliceEventsCachedClient struct {
	cachedclient.CachedClient
	informer *handlerCapturingInformer
}

func (c *sliceEventsCachedClient) GetInformer(objectType cachedclient.SupportedType) cachedclient.CachedInformer {
	if objectType == cachedclient.ResourceSliceType {
		return c.informer
	}
	return c.CachedClient.GetInformer(objectType)
}

// resyncRecorder stands for the node handler: it records the nodes the controller asked to resync.
type resyncRecorder struct {
	nodes sync.Map
}

func (recorder *resyncRecorder) HandleUpdateItem(key client.ObjectKey) error {
	recorder.nodes.Store(key.Name, true)
	return nil
}

func (recorder *resyncRecorder) resynced(nodeName string) bool {
	_, ok := recorder.nodes.Load(nodeName)
	return ok
}
