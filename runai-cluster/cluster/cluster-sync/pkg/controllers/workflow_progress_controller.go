/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controllers

import (
	runaiclient "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/backend-client"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/cachedclient"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/handlers"
	workflow "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/thirdpartyapi/argo/v1alpha1"
	"go.uber.org/zap"
	"k8s.io/client-go/tools/cache"
)

// AddWorkflowProgressHandlerToCache sends the progress of the Run:ai workflows when their Workflows change. The changes
// of a Workflow are rate limited, so that its frequent changes while its tasks run are sent together.
func AddWorkflowProgressHandlerToCache(backendClient *runaiclient.BackendClient, cachedClient cachedclient.CachedClient,
	workloadHandler *handlers.WorkloadHandler) {
	workflowInformer := cachedClient.GetInformer(cachedclient.WorkflowType)
	if workflowInformer == nil {
		zap.S().Warn("Workflow informer not available, skipping the progress of workflows")
		return
	}

	progressHandler := handlers.NewWorkflowProgressHandler(backendClient, cachedClient)
	rateLimitedController := cachedClient.NewRateLimitedController(cachedclient.WorkflowProgressRL, progressHandler)
	workloadHandler.SetWorkflowProgressHandler(progressHandler, rateLimitedController)

	_, err := workflowInformer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc: func(obj any) {
			rateLimitedController.AddRateLimited(objectKeyFromObject(obj.(*workflow.Workflow)))
		},
		UpdateFunc: func(_ any, newObj any) {
			rateLimitedController.AddRateLimited(objectKeyFromObject(newObj.(*workflow.Workflow)))
		},
		DeleteFunc: func(obj any) {
			argoWorkflow, ok := deletedObject[*workflow.Workflow](obj)
			if !ok {
				return
			}
			rateLimitedController.MarkItemDeleted(objectKeyFromObject(argoWorkflow))
			progressHandler.HandleDelete(argoWorkflow)
		},
	})
	if err != nil {
		zap.S().Fatalf("Failed to add event handler to workflow informer, error: %s", err.Error())
	}

	zap.S().Debug("Workflow progress handling has started")
}
