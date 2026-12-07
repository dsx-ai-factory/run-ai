/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package parsers

import (
	"strconv"

	workloadsmanager "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
	clusterconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

const (
	reasonSpecUnchanged   = "SpecUnchanged"
	reasonMissingBaseline = "MissingBaseline"
)

// ParseWorkloadUpdateReport captures the count and result from the same informer observation.
func ParseWorkloadUpdateReport(wlr *dromosv1alpha1.WorkloadRunner) (string, *workloadsmanager.WorkloadUpdateReport) {
	workloadID := wlr.Annotations[commonconstants.ControlPlaneWorkloadIdAnnotationForWorkload]
	count, err := strconv.ParseInt(wlr.Annotations[clusterconstants.AnnotationsBackendWorkloadCounter], 10, 64)
	if wlr.Labels[commonconstants.ControlPlaneManagedLabel] != "true" || workloadID == "" || err != nil || count <= 0 {
		return "", nil
	}

	report := classifyWorkloadUpdate(wlr)
	report.RunnerUid = string(wlr.UID)
	report.UpdateCount = count
	for _, issue := range wlr.Status.Issues {
		report.Issues = append(report.Issues, workloadsmanager.WorkloadUpdateIssue{
			Group:       issue.Group,
			Kind:        issue.Kind,
			Name:        issue.Name,
			Description: issue.Description,
			IsCritical:  issue.IsCritical,
		})
	}
	return workloadID, &report
}

// A condition must belong to a generation after delivery. The upper bound excludes
// a status write from an older runner that was replaced under the same name.
func classifyWorkloadUpdate(wlr *dromosv1alpha1.WorkloadRunner) workloadsmanager.WorkloadUpdateReport {
	base := baseGenerationOf(wlr)
	if base == nil {
		return workloadsmanager.WorkloadUpdateReport{
			State:  workloadsmanager.WORKLOADUPDATEREPORTSTATE_DELIVERED,
			Reason: ptr.To(reasonMissingBaseline),
		}
	}
	observedAfterDelivery := func(condition *metav1.Condition, status metav1.ConditionStatus) bool {
		return condition != nil && condition.Status == status &&
			condition.ObservedGeneration > *base && condition.ObservedGeneration <= wlr.Generation
	}

	reconcile := meta.FindStatusCondition(wlr.Status.Conditions, dromosv1alpha1.LastReconcileSucceeded)
	prerequisites := meta.FindStatusCondition(wlr.Status.Conditions, dromosv1alpha1.ConditionTypePrerequisitesPassed)
	// A later prerequisite failure preserves an accepted write. A failed prerequisite
	// takes precedence over an older reconcile failure because it stops the next attempt.
	switch {
	case observedAfterDelivery(reconcile, metav1.ConditionTrue):
		return workloadUpdateFromCondition(workloadsmanager.WORKLOADUPDATEREPORTSTATE_ACCEPTED, reconcile)
	case observedAfterDelivery(prerequisites, metav1.ConditionFalse):
		return workloadUpdateFromCondition(workloadsmanager.WORKLOADUPDATEREPORTSTATE_ATTEMPT_FAILED, prerequisites)
	case observedAfterDelivery(reconcile, metav1.ConditionFalse):
		return workloadUpdateFromCondition(workloadsmanager.WORKLOADUPDATEREPORTSTATE_ATTEMPT_FAILED, reconcile)
	case wlr.Generation == *base:
		return workloadsmanager.WorkloadUpdateReport{
			State:  workloadsmanager.WORKLOADUPDATEREPORTSTATE_DELIVERED,
			Reason: ptr.To(reasonSpecUnchanged),
		}
	default:
		return workloadsmanager.WorkloadUpdateReport{State: workloadsmanager.WORKLOADUPDATEREPORTSTATE_PENDING}
	}
}

func workloadUpdateFromCondition(state workloadsmanager.WorkloadUpdateReportState, condition *metav1.Condition) workloadsmanager.WorkloadUpdateReport {
	result := workloadsmanager.WorkloadUpdateReport{
		State:   state,
		Reason:  strPointerIfNotEmpty(condition.Reason),
		Message: strPointerIfNotEmpty(condition.Message),
	}
	result.SetObservedGeneration(condition.ObservedGeneration)
	return result
}

// baseGenerationOf treats a base generation above the runner's generation as missing, since the agent records the
// generation that its own write replaced.
func baseGenerationOf(wlr *dromosv1alpha1.WorkloadRunner) *int64 {
	base, err := strconv.ParseInt(wlr.Annotations[clusterconstants.AnnotationsBackendWorkloadBaseGeneration], 10, 64)
	if err != nil || base < 0 || base > wlr.Generation {
		return nil
	}
	return &base
}
