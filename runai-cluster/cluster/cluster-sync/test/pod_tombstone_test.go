/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package test

import (
	"fmt"
	"net/http"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/onsi/gomega/ghttp"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	clientgocache "k8s.io/client-go/tools/cache"
	fakerunaiclient "sigs.k8s.io/controller-runtime/pkg/client/fake"

	backendclient "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/backend-client"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/cachedclient"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/controllers"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/handlers"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/test/fakecachedclient"
)

// podEventsCachedClient gives the pod controller the handler the test calls directly.
type podEventsCachedClient struct {
	cachedclient.CachedClient
	informer *handlerCapturingInformer
}

func (c *podEventsCachedClient) GetInformer(objectType cachedclient.SupportedType) cachedclient.CachedInformer {
	if objectType == cachedclient.PodType {
		return c.informer
	}
	return c.CachedClient.GetInformer(objectType)
}

func TestPodControllerSendsDeleteForMissedWatch(t *testing.T) {
	MockEnv(t)

	server := ghttp.NewServer()
	t.Cleanup(server.Close)
	server.AllowUnhandledRequests = true
	server.RouteToHandler(http.MethodPost,
		fmt.Sprintf("/api/v1/clusters/%s/liveness", ClusterIdForTests),
		ghttp.RespondWith(http.StatusOK, "ok"))

	podDeletePath := regexp.MustCompile(`/api/v1/workloads/pods/(.+)`)
	var deletedMu sync.Mutex
	deleted := map[string]int{}
	server.RouteToHandler(http.MethodDelete, podDeletePath, func(writer http.ResponseWriter, request *http.Request) {
		matches := podDeletePath.FindStringSubmatch(request.URL.Path)
		require.Len(t, matches, 2)
		deletedMu.Lock()
		deleted[matches[1]]++
		deletedMu.Unlock()
		ghttp.RespondWith(http.StatusOK, "ok")(writer, request)
	})

	informer := &handlerCapturingInformer{}
	cachedClient := &podEventsCachedClient{
		CachedClient: fakecachedclient.NewFakeCachedClient(
			fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme())),
		informer: informer,
	}
	backend := backendclient.NewBackendClient(server.URL(), nil)
	nodeHandler := handlers.NewNodeHandler(backend, cachedClient, nil)
	podHandler := handlers.NewPodHandler(backend, cachedClient)
	controllers.AddPodHandlerToCache(backend, cachedClient, podHandler, nodeHandler)
	require.NotNil(t, informer.handler)

	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	go backend.StartSendingLivenessPeriodically(stop)
	require.Eventually(t, backend.IsRunaiBackendAvailable, 5*time.Second, 50*time.Millisecond)

	seen := BuildPod(namespaceForTest, "seen", "image", "node1", corev1.PodRunning,
		BuildResourceList("1000m", "1G"), nil, nil)
	missed := BuildPod(namespaceForTest, "missed", "image", "node1", corev1.PodRunning,
		BuildResourceList("1000m", "1G"), nil, nil)
	otherScheduler := BuildPod(namespaceForTest, "other", "image", "node1", corev1.PodRunning,
		BuildResourceList("1000m", "1G"), nil, nil)
	otherScheduler.Spec.SchedulerName = "default-scheduler"

	informer.handler.OnDelete(seen)
	require.Eventually(t, func() bool {
		deletedMu.Lock()
		defer deletedMu.Unlock()
		return deleted[string(seen.UID)] == 1
	}, 3*time.Second, 20*time.Millisecond)

	informer.handler.OnDelete(clientgocache.DeletedFinalStateUnknown{Key: string(missed.UID), Obj: missed})
	informer.handler.OnDelete(clientgocache.DeletedFinalStateUnknown{Key: string(otherScheduler.UID), Obj: otherScheduler})

	require.Eventually(t, func() bool {
		deletedMu.Lock()
		defer deletedMu.Unlock()
		return deleted[string(missed.UID)] == 1
	}, 3*time.Second, 20*time.Millisecond)
	require.Never(t, func() bool {
		deletedMu.Lock()
		defer deletedMu.Unlock()
		_, found := deleted[string(otherScheduler.UID)]
		return found
	}, time.Second, 50*time.Millisecond)
}
