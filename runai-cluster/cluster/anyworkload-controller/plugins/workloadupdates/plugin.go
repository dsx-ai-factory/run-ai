/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workloadupdates

import (
	"context"
	"strconv"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/plugin/framework"
	dromospredicates "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/predicates"
	updates "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/workload-common/status/workloadupdates"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
)

type Plugin struct{}

var (
	_ framework.ResourceWriteObserverPlugin = &Plugin{}
	_ framework.WatcherPlugin               = &Plugin{}
)

func New(context.Context, framework.PluginDeps) (framework.Plugin, error) { return &Plugin{}, nil }

func (*Plugin) Name() string { return updates.PluginName }

func (*Plugin) Watchers(b *builder.Builder) (*builder.Builder, error) {
	return b.Watches(&dromosv1alpha1.WorkloadRunner{}, &handler.EnqueueRequestForObject{},
		builder.WithPredicates(countOnlyUpdates(), dromospredicates.ManagedByPredicate(""))), nil
}

func countOnlyUpdates() predicate.Predicate {
	// The primary runner watch already handles creations and spec changes.
	return predicate.Funcs{
		CreateFunc:  func(event.CreateEvent) bool { return false },
		DeleteFunc:  func(event.DeleteEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
		UpdateFunc: func(e event.UpdateEvent) bool {
			old, current := e.ObjectOld, e.ObjectNew
			if old == nil || current == nil || old.GetGeneration() != current.GetGeneration() {
				return false
			}
			const key = constants.AnnotationsBackendWorkloadCounter
			return old.GetAnnotations()[key] != current.GetAnnotations()[key]
		},
	}
}

func (*Plugin) ObserveResourceWrite(ctx context.Context, runner *dromosv1alpha1.WorkloadRunner, outcome framework.ResourceWriteOutcome) bool {
	count, err := strconv.ParseInt(runner.Annotations[constants.AnnotationsBackendWorkloadCounter], 10, 64)
	if err != nil || count <= 0 {
		return false
	}
	result := updates.Result{
		UpdateCount: count,
		Stage:       updates.StageResourceWrite,
		Reason:      outcome.Reason,
		Message:     outcome.Message,
	}
	switch outcome.State {
	case framework.ResourceWriteAccepted:
		result.State = updates.StateAccepted
	case framework.ResourceWriteRejected:
		result.State = updates.StateFailed
	case framework.ResourceWriteUnconfirmed:
		result.State = updates.StatePending
		result.Reason = "WriteOutcomeUnconfirmed"
	case framework.ResourceWriteNotAttempted:
		result.Stage = updates.StageBeforeResourceWrite
		result.State = updates.StateFailed
	default:
		return false
	}

	pluginStatus := runner.Status.Plugins[updates.PluginName]
	if pluginStatus == nil {
		pluginStatus = &dromosv1alpha1.PluginStatus{}
	}
	previous, err := updates.FromAdditionalInfo(pluginStatus.AdditionalInfo)
	if err != nil {
		log.FromContext(ctx).Error(err, "Could not read the previous workload update result", "updateCount", count)
		return false
	}
	latest := mergeResult(previous, result)
	info, err := latest.ToAdditionalInfo()
	if err != nil {
		log.FromContext(ctx).Error(err, "Could not encode the workload update result", "updateCount", count)
		return false
	}
	if runner.Status.Plugins == nil {
		runner.Status.Plugins = make(map[string]*dromosv1alpha1.PluginStatus)
	}
	pluginStatus.SetAdditionalInfo(info)
	runner.Status.Plugins[updates.PluginName] = pluginStatus
	return true
}

func mergeResult(previous *updates.Result, attempt updates.Result) updates.Result {
	latest := attempt
	if previous != nil {
		if shouldReplaceUpdateResult(previous, &attempt) {
			latest.SuccessfulResourceWriteUpdateCount = previous.SuccessfulResourceWriteUpdateCount
		} else {
			latest = *previous
		}
	}
	// A delayed success can advance the last confirmed write while preserving a newer failure.
	if attempt.State == updates.StateAccepted &&
		(latest.SuccessfulResourceWriteUpdateCount == nil || attempt.UpdateCount > *latest.SuccessfulResourceWriteUpdateCount) {
		latest.SuccessfulResourceWriteUpdateCount = ptr.To(attempt.UpdateCount)
	}
	return latest
}

func shouldReplaceUpdateResult(previous, result *updates.Result) bool {
	if previous.UpdateCount != result.UpdateCount {
		return result.UpdateCount > previous.UpdateCount
	}
	if previous.State == updates.StateAccepted {
		return false
	}
	return previous.State != updates.StateFailed || result.State != updates.StatePending
}
