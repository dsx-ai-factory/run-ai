/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controllers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	workloadsmanager "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
	backendclient "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/backend-client"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/cachedclient"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/config"
	clusterconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	rcpconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllertest"
)

func TestWorkloadUpdateReportsPreserveObservationsAcrossRetries(t *testing.T) {
	received := make(chan workloadsmanager.WorkloadUpdateReport, 3)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Equal(t, "/api/v2/workloads/workload-1/update-result", r.URL.Path)
		assert.Equal(t, "cluster-1", r.URL.Query().Get("clusterId"))
		var body workloadsmanager.WorkloadUpdateReport
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode update report: %v", err)
			http.Error(w, "invalid report", http.StatusBadRequest)
			return
		}
		received <- body
		if len(received) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	backend := &backendclient.BackendClient{WorkloadsMgrClient: workloadsmanager.NewAPIClient(&workloadsmanager.Configuration{
		Servers: workloadsmanager.ServerConfigurations{{URL: server.URL}}, HTTPClient: server.Client(),
	})}
	controller := newWorkloadUpdateController(backend, "cluster-1")
	defer controller.queue.ShutDown()

	accepted := &dromosv1alpha1.WorkloadRunner{ObjectMeta: metav1.ObjectMeta{
		UID: "runner-1", Generation: 12, Labels: map[string]string{commonconstants.ControlPlaneManagedLabel: "true"},
		Annotations: map[string]string{
			commonconstants.ControlPlaneWorkloadIdAnnotationForWorkload: "workload-1",
			clusterconstants.AnnotationsBackendWorkloadCounter:          "120",
			clusterconstants.AnnotationsBackendWorkloadBaseGeneration:   "11",
		},
	}}
	accepted.Status.Conditions = []metav1.Condition{{Type: dromosv1alpha1.LastReconcileSucceeded, Status: metav1.ConditionTrue,
		Reason: dromosv1alpha1.ReasonSucceeded, ObservedGeneration: 12, LastTransitionTime: metav1.Now()}}
	controller.observe(nil, accepted) // includes objects already present on startup
	failed := accepted.DeepCopy()
	failed.Generation = 13
	failed.Annotations[clusterconstants.AnnotationsBackendWorkloadCounter] = "130"
	failed.Annotations[clusterconstants.AnnotationsBackendWorkloadBaseGeneration] = "12"
	failed.Status.Conditions[0] = metav1.Condition{Type: dromosv1alpha1.LastReconcileSucceeded, Status: metav1.ConditionFalse,
		Reason: dromosv1alpha1.ReasonReconcileFailed, Message: "immutable selector", ObservedGeneration: 13, LastTransitionTime: metav1.Now()}
	failed.Status.Issues = []dromosv1alpha1.Issue{{Group: "apps", Kind: "Deployment", Name: "example", Description: "immutable selector", IsCritical: true}}
	controller.observe(accepted, failed)
	unrelated := failed.DeepCopy()
	unrelated.Status.Phase = dromosv1alpha1.WorkloadRunnerPhaseDegraded
	controller.observe(failed, unrelated)
	require.Equal(t, 2, controller.queue.Len())

	for range 3 {
		require.Eventually(t, func() bool { return controller.queue.Len() > 0 }, time.Second, time.Millisecond)
		controller.processNext(t.Context())
	}
	require.Len(t, received, 3)
	first, second, retry := <-received, <-received, <-received
	assert.Equal(t, int64(120), first.UpdateCount)
	assert.Equal(t, "Accepted", string(first.State))
	assert.Equal(t, int64(130), second.UpdateCount)
	assert.Equal(t, "AttemptFailed", string(second.State))
	require.NotNil(t, second.LastReconcile.Get())
	assert.Equal(t, int64(13), second.GetLastReconcile().ObservedGeneration)
	assert.Equal(t, "immutable selector", second.GetMessage())
	require.Len(t, second.Issues, 1)
	assert.Equal(t, "Deployment", second.Issues[0].Kind)
	assert.Equal(t, first, retry)
}

type runnerEventTestCache struct {
	cachedclient.CachedClient
	informer      *controllertest.FakeInformer
	externalLists int
}

func (c *runnerEventTestCache) GetInformer(cachedclient.SupportedType) cachedclient.CachedInformer {
	return c.informer
}

func (c *runnerEventTestCache) List(context.Context, client.ObjectList, ...client.ListOption) error {
	c.externalLists++
	return nil
}

func TestWorkloadRunnerInformerWithOlderControlPlane(t *testing.T) {
	require.NoError(t, rcpconfig.Register[*config.ClusterSyncConfig]())
	requests := make(chan struct{}, 10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- struct{}{}
		w.WriteHeader(http.StatusNotFound) // older workloads-manager has no update-result route
	}))
	defer server.Close()
	backend := &backendclient.BackendClient{WorkloadsMgrClient: workloadsmanager.NewAPIClient(&workloadsmanager.Configuration{
		Servers: workloadsmanager.ServerConfigurations{{URL: server.URL}}, HTTPClient: server.Client(),
	})}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cache := &runnerEventTestCache{informer: &controllertest.FakeInformer{}}
	AddWorkloadRunnerHandlerToCache(ctx, cache, nil, backend)
	runner := &dromosv1alpha1.WorkloadRunner{ObjectMeta: metav1.ObjectMeta{
		UID: "runner-1", Generation: 1, Labels: map[string]string{commonconstants.ControlPlaneManagedLabel: "true"},
		Annotations: map[string]string{
			commonconstants.ControlPlaneWorkloadIdAnnotationForWorkload: "workload-1",
			clusterconstants.AnnotationsBackendWorkloadCounter:          "120",
		},
	}}
	cache.informer.Add(runner)
	require.Eventually(t, func() bool { return len(requests) > 0 }, time.Second, time.Millisecond)
	require.Never(t, func() bool { return len(requests) > 1 }, 100*time.Millisecond, time.Millisecond)

	cancel()
	changed := runner.DeepCopy()
	changed.Status.Phase = dromosv1alpha1.WorkloadRunnerPhaseDegraded
	cache.informer.Update(runner, changed)
	require.Equal(t, 1, cache.externalLists, "runtime synchronization still processes the phase change")
}
