/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workloadupdates

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/plugin/framework"
	dromospredicates "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/predicates"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/reconcile"
	updates "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/workload-common/status/workloadupdates"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
)

const reasonWriteOutcomeUnconfirmed = "WriteOutcomeUnconfirmed"

type Plugin struct{}

var (
	_ framework.StatusPlugin  = &Plugin{}
	_ framework.WatcherPlugin = &Plugin{}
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

// Status pairs this reconcile's apply outcome with the runner's update count, which the agent
// writes together with the template dromos applied. The phase stays Ready whatever the outcome:
// dromos already reports a failed apply as a critical issue.
func (*Plugin) Status(
	ctx context.Context,
	runner *dromosv1alpha1.WorkloadRunner,
	_ client.Client,
	status framework.PluginStatusSetter,
	state *reconcile.State,
) error {
	count, tracked := updateCount(runner)
	if !tracked {
		status.SetPhase(dromosv1alpha1.PluginPhaseDisabled)
		return nil
	}
	status.SetPhase(dromosv1alpha1.PluginPhaseReady)

	attempt, attempted := attemptResult(count, state)
	if !attempted {
		return nil
	}
	previous, err := recordedResult(runner)
	if err != nil {
		log.FromContext(ctx).Error(err, "Could not read the previous workload update result", "updateCount", count)
		return nil
	}
	latest := mergeResult(previous, attempt)
	info, err := latest.ToAdditionalInfo()
	if err != nil {
		log.FromContext(ctx).Error(err, "Could not encode the workload update result", "updateCount", count)
		return nil
	}
	status.SetAdditionalInfo(info)
	return nil
}

func updateCount(runner *dromosv1alpha1.WorkloadRunner) (int64, bool) {
	count, err := strconv.ParseInt(runner.Annotations[constants.AnnotationsBackendWorkloadCounter], 10, 64)
	return count, err == nil && count > 0
}

// attemptResult returns false when the reconcile stopped before the apply without recording why.
func attemptResult(count int64, state *reconcile.State) (updates.Result, bool) {
	result := updates.Result{UpdateCount: count, Stage: updates.StageResourceWrite}
	apply := state.AttachedResourceApply()
	switch {
	case apply == nil:
		failure := preparationFailure(state)
		if failure == nil {
			return updates.Result{}, false
		}
		result.Stage = updates.StageBeforeResourceWrite
		result.State = updates.StateFailed
		result.Reason = string(apierrors.ReasonForError(failure))
		result.Message = failure.Error()
	case apply.Err == nil:
		result.State = updates.StateAccepted
	case isRejected(apply.Err):
		result.State = updates.StateFailed
		result.Reason = string(apierrors.ReasonForError(apply.Err))
		result.Message = apply.Err.Error()
	default:
		result.State = updates.StatePending
		result.Reason = reasonWriteOutcomeUnconfirmed
		result.Message = apply.Err.Error()
	}
	return result, true
}

// preparationFailure is the error behind the issue dromos recorded when it stopped before the apply.
func preparationFailure(state *reconcile.State) error {
	issues := state.Controller()
	if len(issues) == 0 {
		return nil
	}
	return issues[len(issues)-1].Unwrap()
}

// isRejected tells a definite rejection from an error that may follow a committed write.
func isRejected(err error) bool {
	var status apierrors.APIStatus
	if !errors.As(err, &status) || apierrors.IsUnexpectedServerError(err) {
		return false
	}
	code := status.Status().Code
	return code >= http.StatusBadRequest && code < http.StatusInternalServerError && code != http.StatusRequestTimeout
}

// recordedResult reads the result saved by earlier reconciles; the framework hands the plugin its own status back.
func recordedResult(runner *dromosv1alpha1.WorkloadRunner) (*updates.Result, error) {
	pluginStatus := runner.Status.Plugins[updates.PluginName]
	if pluginStatus == nil {
		return nil, nil
	}
	return updates.FromAdditionalInfo(pluginStatus.AdditionalInfo)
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
