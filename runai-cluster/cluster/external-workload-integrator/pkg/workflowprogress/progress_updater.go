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
	defaultRetryDelay            = time.Minute
)

// ProgressUpdater writes the progress of workflows to the status of their ExternalWorkloads. A Workflow changes on
// every change of a task, so a progress is written a few seconds after it changes, with its latest entries, and
// cluster-sync sends fewer updates to the control plane.
type ProgressUpdater struct {
	cachedClient client.Client
	tasksQueue   workqueue.TypedRateLimitingInterface[types.NamespacedName]
	writeDelay   time.Duration
	// retryDelay is the delay between the retries of a progress that failed to be written in all the retry attempts.
	// The progress is kept rather than dropped, since a workflow can run long after it last changed.
	retryDelay time.Duration

	mutex sync.Mutex
	// pending are the progresses that weren't written yet, by the keys of their ExternalWorkloads.
	pending map[types.NamespacedName]pendingProgress
}

// pendingProgress is a progress that wasn't written yet, with the UID of its Workflow, since an ExternalWorkload with
// the same key can be of another Workflow by the time the progress is written: one that replaced the Workflow, or that
// the ExternalWorkload was bound to again.
type pendingProgress struct {
	workflowUID types.UID
	entries     []v1alpha1.WorkflowProgressEntry
	// created is whether the ExternalWorkload was created. A new Workflow is parsed before its ExternalWorkload is
	// created, so its progress is written only once Created reports the creation, however long the creation takes.
	created bool
}

func NewProgressUpdater(cachedClient client.Client) *ProgressUpdater {
	return &ProgressUpdater{
		cachedClient: cachedClient,
		writeDelay:   defaultWriteDelay,
		retryDelay:   defaultRetryDelay,
		pending:      map[types.NamespacedName]pendingProgress{},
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

// Update has the progress of a Workflow written to its ExternalWorkload, in place of a previous progress that wasn't
// written yet. The queue keeps the time of the first change, so that a workflow whose tasks keep changing is still
// written. An ExternalWorkload without a UID isn't created yet, so its progress waits for Created.
func (u *ProgressUpdater) Update(externalWorkload *v1alpha1.ExternalWorkload, workflowUID types.UID,
	entries []v1alpha1.WorkflowProgressEntry) {
	key := client.ObjectKeyFromObject(externalWorkload)
	created := externalWorkload.UID != ""
	u.mutex.Lock()
	u.pending[key] = pendingProgress{
		workflowUID: workflowUID,
		entries:     entries,
		created:     created,
	}
	u.mutex.Unlock()
	if created {
		u.tasksQueue.AddAfter(key, u.writeDelay)
	}
}

// Created has the progress of a new Workflow written once its ExternalWorkload was created. It is written a while
// after the creation, as any progress is, so that the cache has the ExternalWorkload by then.
func (u *ProgressUpdater) Created(key types.NamespacedName) {
	u.mutex.Lock()
	progress, found := u.pending[key]
	if found {
		progress.created = true
		u.pending[key] = progress
	}
	u.mutex.Unlock()
	if found {
		u.tasksQueue.AddAfter(key, u.writeDelay)
	}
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
	progress, found := u.pending[key]
	u.mutex.Unlock()
	if !found || !progress.created {
		u.tasksQueue.Forget(key)
		return true
	}

	err := u.patchProgress(ctx, key, progress)
	if err == nil {
		u.tasksQueue.Forget(key)
		u.mutex.Lock()
		// a progress that changed while this one was written is written next
		if pending, found := u.pending[key]; found && pending.created && pending.workflowUID == progress.workflowUID &&
			equality.Semantic.DeepEqual(pending.entries, progress.entries) {
			delete(u.pending, key)
		}
		u.mutex.Unlock()
		return true
	}
	if u.tasksQueue.NumRequeues(key) > taskHandlingMaxRetryAttempts {
		// the requeues aren't forgotten, so that the progress is retried once per delay until it is written
		log.Error().Msgf("ProgressUpdater: failed to write the progress of EW <%s> after %d retries, retrying in %s, "+
			"error: %s", key, u.tasksQueue.NumRequeues(key), u.retryDelay, err.Error())
		u.tasksQueue.AddAfter(key, u.retryDelay)
		return true
	}
	log.Warn().Msgf("ProgressUpdater: retrying to write the progress of EW <%s> (attempt %d), error: %s",
		key, u.tasksQueue.NumRequeues(key)+1, err.Error())
	u.tasksQueue.AddRateLimited(key)
	return true
}

// patchProgress writes the progress to the ExternalWorkload if it is still of the progress' Workflow. The resource
// version that the ExternalWorkload is checked at is a precondition of the patch, so that a replacement or a rebind
// of the ExternalWorkload during the patch fails it with a conflict, and the retry drops the progress. A UID in the
// patch wouldn't do, since in a patch of a custom resource's status, the API server checks only the resource version
// and keeps the rest of the stored metadata.
func (u *ProgressUpdater) patchProgress(ctx context.Context, key types.NamespacedName, progress pendingProgress) error {
	ew := &v1alpha1.ExternalWorkload{}
	err := u.cachedClient.Get(ctx, key, ew)
	// the ExternalWorkload was deleted, since the cache had it when the progress was updated, or had a while to get it
	// after its creation
	if errors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("get EW <%s>: %w", key, err)
	}
	if ew.Spec.OriginalWorkloadUID != progress.workflowUID {
		log.Info().Msgf("ProgressUpdater: dropping the progress of workflow <%s>, since EW <%s> is of workflow <%s>",
			progress.workflowUID, key, ew.Spec.OriginalWorkloadUID)
		return nil
	}

	patchBytes, err := json.Marshal(map[string]any{
		"metadata": map[string]any{
			"resourceVersion": ew.ResourceVersion,
		},
		"status": map[string]any{
			"workflowProgress": v1alpha1.WorkflowProgress{Entries: progress.entries},
		},
	})
	if err != nil {
		return fmt.Errorf("marshal the progress patch of EW <%s>: %w", key, err)
	}

	err = u.cachedClient.Status().Patch(ctx, ew, client.RawPatch(types.MergePatchType, patchBytes))
	if errors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("patch the progress of EW <%s>: %w", key, err)
	}
	return nil
}
