/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package parsers

import (
	"strconv"

	clusterconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type workloadUpdateState string

const (
	workloadUpdatePending  workloadUpdateState = "Pending"
	workloadUpdateAccepted workloadUpdateState = "Accepted"
	workloadUpdateFailed   workloadUpdateState = "Failed"
)

type workloadUpdateResult struct {
	UpdateCount int64
	Generation  int64
	State       workloadUpdateState
	Reason      string
	Message     string
}

// workloadUpdateResultOf reports dromos's result for the runner's current spec together with the
// update count and generation it was read with. A condition describes the spec only when its
// observedGeneration matches. The generation is reported because an update that changes only
// annotations leaves it unchanged, so the control plane can tell such counts apart and skip tracking them.
func workloadUpdateResultOf(wlr *dromosv1alpha1.WorkloadRunner) *workloadUpdateResult {
	count, tracked := updateCountOf(wlr.GetAnnotations())
	if !tracked {
		return nil
	}
	result := &workloadUpdateResult{UpdateCount: count, Generation: wlr.Generation, State: workloadUpdatePending}

	reconciled := currentCondition(wlr, dromosv1alpha1.LastReconcileSucceeded)
	switch {
	case reconciled != nil && reconciled.Status == metav1.ConditionTrue:
		result.State = workloadUpdateAccepted
	case reconciled != nil && reconciled.Status == metav1.ConditionFalse:
		result.State = workloadUpdateFailed
		result.Reason, result.Message = reconciled.Reason, reconciled.Message
	default:
		if prerequisites := currentCondition(wlr, dromosv1alpha1.ConditionTypePrerequisitesPassed); prerequisites != nil &&
			prerequisites.Status == metav1.ConditionFalse {
			result.Reason, result.Message = prerequisites.Reason, prerequisites.Message
		}
	}
	return result
}

func currentCondition(wlr *dromosv1alpha1.WorkloadRunner, conditionType string) *metav1.Condition {
	condition := meta.FindStatusCondition(wlr.Status.Conditions, conditionType)
	if condition == nil || condition.ObservedGeneration != wlr.Generation {
		return nil
	}
	return condition
}

func updateCountOf(annotations map[string]string) (int64, bool) {
	count, err := strconv.ParseInt(annotations[clusterconstants.AnnotationsBackendWorkloadCounter], 10, 64)
	return count, err == nil && count > 0
}
