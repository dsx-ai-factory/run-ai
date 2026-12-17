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
	"time"

	backendclient "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/backend-client"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/cachedclient"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/controllers"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/handlers"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/test/fakecachedclient"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/ghttp"
	resourcev1 "k8s.io/api/resource/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clientgocache "k8s.io/client-go/tools/cache"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakerunaiclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
)

const nvidiaDraDriver = "gpu.nvidia.com"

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

var _ = Describe("ResourceSlice controller", Serial, func() {
	const (
		gpuNode      = "gpu-node-1"
		otherGpuNode = "gpu-node-2"
		excluded     = "excluded-node"
	)

	var (
		server           *ghttp.Server
		fakeCachedClient cachedclient.CachedClient
		ctx              context.Context
		cancel           context.CancelFunc
		stopper          chan struct{}

		putsMutex sync.Mutex
		puts      map[string]int
	)

	nodePuts := func(nodeName string) int {
		putsMutex.Lock()
		defer putsMutex.Unlock()
		return puts[nodeName]
	}

	BeforeEach(func() {
		puts = map[string]int{}
		server = CreateBasicRunaiBackend()
		DeferCleanup(server.Close)
		server.AllowUnhandledRequests = true

		server.RouteToHandler(http.MethodPost, fmt.Sprintf("/api/v1/clusters/%s/nodes/sync", ClusterIdForTests),
			ghttp.RespondWith(http.StatusNoContent, "ok"))
		server.RouteToHandler(http.MethodPut, fmt.Sprintf("/api/v1/clusters/%s/nodes/gpu-node-1", ClusterIdForTests), nodePutRecorder(&putsMutex, puts, gpuNode))
		server.RouteToHandler(http.MethodPut, fmt.Sprintf("/api/v1/clusters/%s/nodes/gpu-node-2", ClusterIdForTests), nodePutRecorder(&putsMutex, puts, otherGpuNode))
		server.RouteToHandler(http.MethodPut, fmt.Sprintf("/api/v1/clusters/%s/nodes/excluded-node", ClusterIdForTests), nodePutRecorder(&putsMutex, puts, excluded))

		builder := fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()).
			WithObjects(BuildNode(gpuNode), BuildNode(otherGpuNode), BuildExcludedNode(excluded))
		fakeCachedClient = fakecachedclient.NewFakeCachedClient(builder)

		backendClient := backendclient.NewBackendClient(server.URL(), nil)
		nodeHandler := handlers.NewNodeHandler(backendClient, fakeCachedClient)
		nodeController := controllers.AddNodeHandlerToCache(backendClient, fakeCachedClient, nodeHandler)
		controllers.AddResourceSliceHandlerToCache(fakeCachedClient, nodeController)

		ctx, cancel = context.WithCancel(context.TODO())
		stopper = make(chan struct{})
		go backendClient.StartSendingLivenessPeriodically(stopper)
		fakeCachedClient.Start(ctx, stopper)
		DeferCleanup(func() {
			close(stopper)
			cancel()
		})
		// Let the startup sync and the informers' first events settle, so a PUT seen later is ours.
		time.Sleep(2 * time.Second)
	})

	It("resyncs the node when a GPU slice is created", func() {
		before := nodePuts(gpuNode)

		Expect(fakeCachedClient.Create(ctx, buildResourceSlice("slice-1", nvidiaDraDriver, gpuNode))).To(Succeed())

		Eventually(func() int { return nodePuts(gpuNode) }).WithTimeout(5 * time.Second).Should(BeNumerically(">", before))
	})

	It("resyncs the node when a GPU slice is updated", func() {
		slice := buildResourceSlice("slice-1", nvidiaDraDriver, gpuNode)
		Expect(fakeCachedClient.Create(ctx, slice)).To(Succeed())
		Eventually(func() int { return nodePuts(gpuNode) }).WithTimeout(5 * time.Second).Should(BeNumerically(">", 0))
		time.Sleep(time.Second)
		before := nodePuts(gpuNode)

		slice.Spec.Devices = append(slice.Spec.Devices, resourcev1.Device{Name: "gpu-1"})
		Expect(fakeCachedClient.Update(ctx, slice)).To(Succeed())

		Eventually(func() int { return nodePuts(gpuNode) }).WithTimeout(5 * time.Second).Should(BeNumerically(">", before))
	})

	It("resyncs the node when a GPU slice is deleted", func() {
		slice := buildResourceSlice("slice-1", nvidiaDraDriver, gpuNode)
		Expect(fakeCachedClient.Create(ctx, slice)).To(Succeed())
		Eventually(func() int { return nodePuts(gpuNode) }).WithTimeout(5 * time.Second).Should(BeNumerically(">", 0))
		time.Sleep(time.Second)
		before := nodePuts(gpuNode)

		Expect(fakeCachedClient.Delete(ctx, slice)).To(Succeed())

		Eventually(func() int { return nodePuts(gpuNode) }).WithTimeout(5 * time.Second).Should(BeNumerically(">", before))
	})

	It("resyncs every node of a slice that selects nodes per device", func() {
		slice := buildResourceSlice("shared", nvidiaDraDriver, gpuNode)
		slice.Spec.NodeName = nil
		slice.Spec.PerDeviceNodeSelection = ptr.To(true)
		slice.Spec.Devices = []resourcev1.Device{
			{Name: "gpu-0", NodeName: ptr.To(gpuNode)},
			{Name: "gpu-1", NodeName: ptr.To(otherGpuNode)},
		}
		beforeFirst, beforeSecond := nodePuts(gpuNode), nodePuts(otherGpuNode)

		Expect(fakeCachedClient.Create(ctx, slice)).To(Succeed())

		Eventually(func() int { return nodePuts(gpuNode) }).WithTimeout(5 * time.Second).Should(BeNumerically(">", beforeFirst))
		Eventually(func() int { return nodePuts(otherGpuNode) }).WithTimeout(5 * time.Second).Should(BeNumerically(">", beforeSecond))
	})

	It("ignores slices of other DRA drivers", func() {
		before := nodePuts(gpuNode)

		Expect(fakeCachedClient.Create(ctx, buildResourceSlice("other", "example.com", gpuNode))).To(Succeed())

		Consistently(func() int { return nodePuts(gpuNode) }).WithTimeout(2 * time.Second).Should(Equal(before))
	})

	It("ignores slices of nodes excluded from the cluster", func() {
		before := nodePuts(excluded)

		Expect(fakeCachedClient.Create(ctx, buildResourceSlice("excluded", nvidiaDraDriver, excluded))).To(Succeed())

		Consistently(func() int { return nodePuts(excluded) }).WithTimeout(2 * time.Second).Should(Equal(before))
	})

	It("ignores slices of nodes that no longer exist", func() {
		Expect(fakeCachedClient.Create(ctx, buildResourceSlice("gone", nvidiaDraDriver, "deleted-node"))).To(Succeed())

		time.Sleep(2 * time.Second)
		for _, request := range server.ReceivedRequests() {
			Expect(strings.Contains(request.URL.Path, "deleted-node")).To(BeFalse())
		}
	})
})

var _ = Describe("ResourceSlice controller on a cluster without the DRA API", func() {
	It("starts without a ResourceSlice informer", func() {
		cachedClient := &noResourceSliceCachedClient{
			CachedClient: fakecachedclient.NewFakeCachedClient(fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme())),
		}

		Expect(func() { controllers.AddResourceSliceHandlerToCache(cachedClient, nil) }).ToNot(Panic())
	})

	It("lists ResourceSlice as an optional informer type", func() {
		Expect(cachedclient.AllSupportedTypes).To(ContainElement(cachedclient.ResourceSliceType))
	})
})

func nodePutRecorder(mutex *sync.Mutex, puts map[string]int, nodeName string) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		ghttp.RespondWith(http.StatusNoContent, "ok")(writer, request)
		mutex.Lock()
		defer mutex.Unlock()
		puts[nodeName]++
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
	mutex sync.Mutex
	nodes map[string]bool
}

func (recorder *resyncRecorder) HandleUpdateItem(key client.ObjectKey) error {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recorder.nodes[key.Name] = true
	return nil
}

func (recorder *resyncRecorder) resynced(nodeName string) bool {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	return recorder.nodes[nodeName]
}

var _ = Describe("ResourceSlice controller events", Serial, func() {
	var (
		informer *handlerCapturingInformer
		recorder *resyncRecorder
	)

	BeforeEach(func() {
		builder := fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()).
			WithObjects(BuildNode("gpu-node-1"), BuildNode("gpu-node-2"), BuildNode("gpu-node-3"))
		informer = &handlerCapturingInformer{}
		cachedClient := &sliceEventsCachedClient{CachedClient: fakecachedclient.NewFakeCachedClient(builder), informer: informer}

		recorder = &resyncRecorder{nodes: map[string]bool{}}
		nodeController := cachedclient.NewRateLimitedController(cachedclient.NodeRL, recorder)
		nodeController.Run()
		DeferCleanup(nodeController.ShutDown)

		controllers.AddResourceSliceHandlerToCache(cachedClient, nodeController)
	})

	It("resyncs both the old and the new node when a slice moves from one to the other", func() {
		informer.handler.OnUpdate(buildResourceSlice("slice", nvidiaDraDriver, "gpu-node-1"), buildResourceSlice("slice", nvidiaDraDriver, "gpu-node-2"))

		Eventually(func() bool { return recorder.resynced("gpu-node-1") && recorder.resynced("gpu-node-2") }).
			WithTimeout(5 * time.Second).Should(BeTrue())
		Expect(recorder.resynced("gpu-node-3")).To(BeFalse())
	})

	It("resyncs the node of a slice whose deletion the informer missed, which arrives as a tombstone", func() {
		informer.handler.OnDelete(clientgocache.DeletedFinalStateUnknown{Key: "slice", Obj: buildResourceSlice("slice", nvidiaDraDriver, "gpu-node-3")})

		Eventually(func() bool { return recorder.resynced("gpu-node-3") }).WithTimeout(5 * time.Second).Should(BeTrue())
	})

	It("ignores a tombstone of a slice of another DRA driver", func() {
		informer.handler.OnDelete(clientgocache.DeletedFinalStateUnknown{Key: "slice", Obj: buildResourceSlice("slice", "example.com", "gpu-node-3")})

		Consistently(func() bool { return recorder.resynced("gpu-node-3") }).WithTimeout(time.Second).Should(BeFalse())
	})

	It("ignores a tombstone that holds no slice", func() {
		informer.handler.OnDelete(clientgocache.DeletedFinalStateUnknown{Key: "slice", Obj: BuildNode("gpu-node-3")})

		Consistently(func() bool { return recorder.resynced("gpu-node-3") }).WithTimeout(time.Second).Should(BeFalse())
	})
})
