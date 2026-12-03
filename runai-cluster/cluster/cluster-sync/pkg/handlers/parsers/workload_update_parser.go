/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package parsers

import (
	"strconv"

	clusterconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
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
	UpdateCount        int64
	State              workloadUpdateState
	Reason             string
	Message            string
	AppliedUpdateCount *int64
}

// workloadUpdateResultOf reports the outcome of the update count the runner carries. The agent puts
// that count in the template, so each delivery bumps the runner's generation and a condition speaks
// for the count only when its observedGeneration matches. The workload resource, mirrored on the
// ExternalWorkload, carries the count of the last configuration kube-apiserver accepted.
func workloadUpdateResultOf(wlr *dromosv1alpha1.WorkloadRunner, externalWorkload *v1alpha1.ExternalWorkload) *workloadUpdateResult {
	requested, tracked := updateCountOf(wlr.GetAnnotations())
	if !tracked {
		return nil
	}
	result := &workloadUpdateResult{UpdateCount: requested, State: workloadUpdatePending}
	if externalWorkload != nil {
		if applied, found := updateCountOf(externalWorkload.GetAnnotations()); found {
			result.AppliedUpdateCount = &applied
		}
	}

	reconciled := currentCondition(wlr, dromosv1alpha1.LastReconcileSucceeded)
	switch {
	case result.AppliedUpdateCount != nil && *result.AppliedUpdateCount == requested,
		reconciled != nil && reconciled.Status == metav1.ConditionTrue:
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
