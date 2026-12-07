/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflowprogress

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/config"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/metrics"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	"github.com/rs/zerolog/log"
	"golang.org/x/time/rate"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/workqueue"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	taskHandlingMaxRetryAttempts = 10
	rateLimiterBaseDelay         = time.Millisecond
	rateLimiterMaxDelay          = time.Second * 10
	rateLimit                    = 30
	rateBursts                   = 90
	defaultWriteDelay            = 5 * time.Second
)

// ProgressUpdater writes the progress of workflows to the status of their ExternalWorkloads. A Workflow changes on
// every change of a task, so a progress is written a few seconds after it changes, with its latest entries, and
// cluster-sync sends fewer updates to the control plane.
type ProgressUpdater struct {
	cachedClient client.Client
	tasksQueue   workqueue.TypedRateLimitingInterface[types.NamespacedName]
	writeDelay   time.Duration

	mutex sync.Mutex
	// pending are the progresses that weren't written yet, by the keys of their ExternalWorkloads.
	pending map[types.NamespacedName][]v1alpha1.WorkflowProgressEntry
}

func NewProgressUpdater(cachedClient client.Client) *ProgressUpdater {
	return &ProgressUpdater{
		cachedClient: cachedClient,
		writeDelay:   defaultWriteDelay,
		pending:      map[types.NamespacedName][]v1alpha1.WorkflowProgressEntry{},
		tasksQueue: workqueue.NewTypedRateLimitingQueueWithConfig(
			workqueue.NewTypedMaxOfRateLimiter(
				workqueue.NewTypedItemExponentialFailureRateLimiter[types.NamespacedName](rateLimiterBaseDelay, rateLimiterMaxDelay),
				&workqueue.TypedBucketRateLimiter[types.NamespacedName]{Limiter: rate.NewLimiter(rate.Limit(rateLimit), rateBursts)},
			), workqueue.TypedRateLimitingQueueConfig[types.NamespacedName]{
				Name:            fmt.Sprintf("%s-workflow-progress", config.Config().ServiceName),
				MetricsProvider: metrics.PrometheusMetricsProviderInstance,
			}),
	}
}

// SetWriteDelay overrides the delay before a progress is written. Useful in tests to avoid waiting.
func (u *ProgressUpdater) SetWriteDelay(d time.Duration) {
	u.writeDelay = d
}

// Update has the progress written to the ExternalWorkload, in place of a previous progress that wasn't written yet.
// The queue keeps the time of the first change, so that a workflow whose tasks keep changing is still written.
func (u *ProgressUpdater) Update(key types.NamespacedName, entries []v1alpha1.WorkflowProgressEntry) {
	u.mutex.Lock()
	u.pending[key] = entries
	u.mutex.Unlock()
	u.tasksQueue.AddAfter(key, u.writeDelay)
}

// Cancel drops a progress that wasn't written yet, once the ExternalWorkload has the latest progress.
func (u *ProgressUpdater) Cancel(key types.NamespacedName) {
	u.mutex.Lock()
	delete(u.pending, key)
	u.mutex.Unlock()
}

// ExecuteTasks loops processing items from the task queue until the context is done.
func (u *ProgressUpdater) ExecuteTasks(ctx context.Context) {
	go func() {
		<-ctx.Done()
		u.tasksQueue.ShutDown()
	}()
	for u.processNextItem(ctx) {
	}
}

func (u *ProgressUpdater) processNextItem(ctx context.Context) bool {
	key, quit := u.tasksQueue.Get()
	if quit {
		log.Info().Msgf("ProgressUpdater: task queue shut down, stopping")
		return false
	}
	defer u.tasksQueue.Done(key)

	u.mutex.Lock()
	entries, found := u.pending[key]
	u.mutex.Unlock()
	if !found {
		u.tasksQueue.Forget(key)
		return true
	}

	err := u.patchProgress(ctx, key, entries)
	if err == nil || u.tasksQueue.NumRequeues(key) > taskHandlingMaxRetryAttempts {
		if err != nil {
			log.Error().Msgf("ProgressUpdater: failed to write the progress of EW <%s> after %d retries, error: %s",
				key, u.tasksQueue.NumRequeues(key), err.Error())
		}
		u.tasksQueue.Forget(key)
		u.mutex.Lock()
		// a progress that changed while this one was written is written next
		if pending, found := u.pending[key]; found && equality.Semantic.DeepEqual(pending, entries) {
			delete(u.pending, key)
		}
		u.mutex.Unlock()
		return true
	}
	log.Warn().Msgf("ProgressUpdater: retrying to write the progress of EW <%s> (attempt %d), error: %s",
		key, u.tasksQueue.NumRequeues(key)+1, err.Error())
	u.tasksQueue.AddRateLimited(key)
	return true
}

func (u *ProgressUpdater) patchProgress(ctx context.Context, key types.NamespacedName,
	entries []v1alpha1.WorkflowProgressEntry) error {
	patchBytes, err := json.Marshal(map[string]any{
		"status": map[string]any{
			"workflowProgress": v1alpha1.WorkflowProgress{Entries: entries},
		},
	})
	if err != nil {
		return fmt.Errorf("marshal the progress patch of EW <%s>: %w", key, err)
	}

	ew := &v1alpha1.ExternalWorkload{ObjectMeta: metav1.ObjectMeta{Name: key.Name, Namespace: key.Namespace}}
	err = u.cachedClient.Status().Patch(ctx, ew, client.RawPatch(types.MergePatchType, patchBytes))
	if errors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("patch the progress of EW <%s>: %w", key, err)
	}
	return nil
}
