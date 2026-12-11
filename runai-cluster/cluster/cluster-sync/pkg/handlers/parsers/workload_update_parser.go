/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package parsers

import (
	"strconv"
	"strings"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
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

// ParseWorkloadUpdateReport reads the count and its result from the same runner.
func ParseWorkloadUpdateReport(wlr *dromosv1alpha1.WorkloadRunner) (string, *openapi.WorkloadUpdateReport) {
	workloadID := wlr.Annotations[commonconstants.ControlPlaneWorkloadIdAnnotationForWorkload]
	count, err := strconv.ParseInt(wlr.Annotations[clusterconstants.AnnotationsBackendWorkloadCounter], 10, 64)
	if wlr.Labels[commonconstants.ControlPlaneManagedLabel] != "true" || workloadID == "" || wlr.UID == "" || err != nil || count <= 0 {
		return "", nil
	}

	report := classifyWorkloadUpdate(wlr)
	report.RunnerUid = string(wlr.UID)
	report.UpdateCount = count
	return workloadID, &report
}

// A condition must belong to a generation after delivery. The upper bound excludes
// a status write from an older runner that was replaced under the same name.
func classifyWorkloadUpdate(wlr *dromosv1alpha1.WorkloadRunner) openapi.WorkloadUpdateReport {
	base := baseGenerationOf(wlr)
	if base == nil {
		return openapi.WorkloadUpdateReport{
			State:  openapi.WORKLOADUPDATEREPORTSTATE_DELIVERED,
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
		return workloadUpdateFromCondition(openapi.WORKLOADUPDATEREPORTSTATE_ACCEPTED, reconcile)
	case observedAfterDelivery(prerequisites, metav1.ConditionFalse):
		return workloadUpdateFromCondition(openapi.WORKLOADUPDATEREPORTSTATE_ATTEMPT_FAILED, prerequisites)
	case observedAfterDelivery(reconcile, metav1.ConditionFalse):
		report := workloadUpdateFromCondition(openapi.WORKLOADUPDATEREPORTSTATE_ATTEMPT_FAILED, reconcile)
		report.Message = strPointerIfNotEmpty(failedReconcileMessage(wlr, reconcile))
		return report
	case wlr.Generation == *base:
		return openapi.WorkloadUpdateReport{
			State:  openapi.WORKLOADUPDATEREPORTSTATE_DELIVERED,
			Reason: ptr.To(reasonSpecUnchanged),
		}
	default:
		return openapi.WorkloadUpdateReport{State: openapi.WORKLOADUPDATEREPORTSTATE_PENDING}
	}
}

func workloadUpdateFromCondition(state openapi.WorkloadUpdateReportState, condition *metav1.Condition) openapi.WorkloadUpdateReport {
	result := openapi.WorkloadUpdateReport{
		State:   state,
		Reason:  strPointerIfNotEmpty(condition.Reason),
		Message: strPointerIfNotEmpty(condition.Message),
	}
	result.SetObservedGeneration(condition.ObservedGeneration)
	return result
}

// When Dromos cannot read the resource state, the failed condition describes the read.
// The runner's critical issues can still describe an earlier step of that reconcile.
func failedReconcileMessage(wlr *dromosv1alpha1.WorkloadRunner, condition *metav1.Condition) string {
	message := condition.Message
	if condition.ObservedGeneration != wlr.Generation || wlr.Status.Phase != dromosv1alpha1.WorkloadRunnerPhaseFailed ||
		wlr.Status.ResourcePhase != dromosv1alpha1.WorkloadRunnerPhaseUnknown {
		return message
	}
	for _, issue := range wlr.Status.Issues {
		detail := strings.TrimSpace(issue.Description)
		if !issue.IsCritical || detail == "" || strings.Contains(message, detail) {
			continue
		}
		if message == "" {
			return "Runner issue: " + detail
		}
		if !strings.Contains(detail, message) {
			return message + "\nRunner issue: " + detail
		}
	}
	return message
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
