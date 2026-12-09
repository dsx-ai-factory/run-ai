/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package parsers

import (
	"reflect"
	"sync"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	dromos "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// WorkloadUpdateObservations retains one result and one accepted count per tracked runner.
// The ExternalWorkload queue contains only keys, so an accepted count could otherwise be
// replaced on the runner before its ExternalWorkload is read for sync.
type WorkloadUpdateObservations struct {
	mu      sync.RWMutex
	runners map[client.ObjectKey]runnerUpdate
}

type runnerUpdate struct {
	workloadID string
	result     *openapi.WorkloadUpdateReport
	accepted   int64
}

func (o *WorkloadUpdateObservations) Observe(runner *dromos.WorkloadRunner) bool {
	id, incoming := ParseWorkloadUpdateReport(runner)
	key := client.ObjectKeyFromObject(runner)
	o.mu.Lock()
	defer o.mu.Unlock()
	current, found := o.runners[key]
	if incoming == nil || runner.UID == "" {
		delete(o.runners, key)
		return found
	}
	next := current.withReport(id, incoming)
	if found && reflect.DeepEqual(current, next) {
		return false
	}
	if o.runners == nil {
		o.runners = make(map[client.ObjectKey]runnerUpdate)
	}
	o.runners[key] = next
	return true
}

func (o *WorkloadUpdateObservations) Forget(runner *dromos.WorkloadRunner) {
	key := client.ObjectKeyFromObject(runner)
	o.mu.Lock()
	defer o.mu.Unlock()
	if entry, ok := o.runners[key]; ok && entry.result.RunnerUid == string(runner.UID) {
		delete(o.runners, key)
	}
}

// resultFor also classifies the runner read by the parser. The startup full sync can
// reach an ExternalWorkload before the runner informer has delivered its initial add.
func (o *WorkloadUpdateObservations) resultFor(runner *dromos.WorkloadRunner, workloadID string) *openapi.WorkloadUpdateReport {
	id, incoming := ParseWorkloadUpdateReport(runner)
	if incoming == nil || id != workloadID {
		return nil
	}
	o.mu.RLock()
	current := o.runners[client.ObjectKeyFromObject(runner)]
	o.mu.RUnlock()
	next := current.withReport(id, incoming)
	result := *next.result
	if next.accepted > 0 {
		result.SetLastAcceptedUpdateCount(next.accepted)
	}
	return &result
}

func (r runnerUpdate) withReport(id string, incoming *openapi.WorkloadUpdateReport) runnerUpdate {
	if r.workloadID != id || r.result == nil || r.result.RunnerUid != incoming.RunnerUid {
		r = runnerUpdate{workloadID: id}
	}
	if incoming.State == openapi.WORKLOADUPDATEREPORTSTATE_ACCEPTED {
		r.accepted = max(r.accepted, incoming.UpdateCount)
	}
	if r.result == nil || incoming.UpdateCount > r.result.UpdateCount ||
		(incoming.UpdateCount == r.result.UpdateCount && replacesUpdateResult(r.result, incoming)) {
		r.result = incoming
	}
	return r
}

func replacesUpdateResult(previous, incoming *openapi.WorkloadUpdateReport) bool {
	if previous.State == openapi.WORKLOADUPDATEREPORTSTATE_ACCEPTED {
		return false
	}
	if incoming.State == openapi.WORKLOADUPDATEREPORTSTATE_ACCEPTED {
		return true
	}
	if incoming.GetObservedGeneration() < previous.GetObservedGeneration() {
		return false
	}
	// A delivered or pending observation cannot reopen an attempt that finished.
	switch incoming.State {
	case openapi.WORKLOADUPDATEREPORTSTATE_PENDING:
		return previous.State == openapi.WORKLOADUPDATEREPORTSTATE_PENDING
	case openapi.WORKLOADUPDATEREPORTSTATE_DELIVERED:
		return previous.State != openapi.WORKLOADUPDATEREPORTSTATE_ATTEMPT_FAILED
	default:
		return true
	}
}
