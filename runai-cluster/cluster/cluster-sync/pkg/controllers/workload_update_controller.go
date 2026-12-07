/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controllers

import (
	"context"
	"net/http"
	"reflect"

	workloadsmanager "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
	backendclient "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/backend-client"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/config"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/handlers/parsers"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/metrics"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"go.uber.org/zap"
	"k8s.io/client-go/util/workqueue"
)

type workloadUpdate struct {
	workloadID string
	report     *workloadsmanager.WorkloadUpdateReport
}

type workloadUpdateController struct {
	backend   *backendclient.BackendClient
	clusterID string
	queue     workqueue.TypedRateLimitingInterface[workloadUpdate]
}

func newWorkloadUpdateController(backend *backendclient.BackendClient, clusterID string) *workloadUpdateController {
	return &workloadUpdateController{
		backend:   backend,
		clusterID: clusterID,
		queue: workqueue.NewTypedRateLimitingQueueWithConfig(workqueue.DefaultTypedControllerRateLimiter[workloadUpdate](),
			workqueue.TypedRateLimitingQueueConfig[workloadUpdate]{Name: "WorkloadUpdate", MetricsProvider: metrics.PrometheusMetricsProviderInstance}),
	}
}

func (c *workloadUpdateController) observe(old, current *dromosv1alpha1.WorkloadRunner) {
	id, report := parsers.ParseWorkloadUpdateReport(current)
	if report == nil {
		return
	}
	if old != nil {
		oldID, oldReport := parsers.ParseWorkloadUpdateReport(old)
		if id == oldID && reflect.DeepEqual(report, oldReport) {
			return
		}
	}
	// Capture this observation: re-reading the runner by name may already return the next update count.
	c.queue.Add(workloadUpdate{workloadID: id, report: report})
}

func (c *workloadUpdateController) start(ctx context.Context) {
	context.AfterFunc(ctx, c.queue.ShutDown)
	for range config.Config().RateLimiterWorkloadsNumOfWorkers {
		go func() {
			for c.processNext(ctx) {
			}
		}()
	}
}

func (c *workloadUpdateController) processNext(ctx context.Context) bool {
	update, shutdown := c.queue.Get()
	if shutdown {
		return false
	}
	defer c.queue.Done(update)
	resp, err := c.backend.ReportWorkloadUpdate(ctx, c.clusterID, update.workloadID, update.report)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if err != nil && ctx.Err() == nil {
		if retryWorkloadUpdateReport(resp) {
			c.queue.AddRateLimited(update)
			zap.S().Warnf("Retrying update report for workload %s count %d: %v", update.workloadID, update.report.UpdateCount, err)
			return true
		}
		zap.S().Warnf("Workloads-manager rejected update report for workload %s count %d: %v", update.workloadID, update.report.UpdateCount, err)
	}
	c.queue.Forget(update)
	return ctx.Err() == nil
}

func retryWorkloadUpdateReport(resp *http.Response) bool {
	if resp == nil {
		return true
	}
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusRequestTimeout, http.StatusTooManyRequests:
		return true
	default:
		return resp.StatusCode >= http.StatusInternalServerError
	}
}
