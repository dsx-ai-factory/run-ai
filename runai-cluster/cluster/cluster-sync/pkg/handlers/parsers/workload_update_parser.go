/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package parsers

import (
	"slices"
	"strconv"

	workloadsmanager "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
	clusterconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

type workloadUpdateState string

const (
	workloadUpdatePending       workloadUpdateState = "Pending"
	workloadUpdateDelivered     workloadUpdateState = "Delivered"
	workloadUpdateAccepted      workloadUpdateState = "Accepted"
	workloadUpdateAttemptFailed workloadUpdateState = "AttemptFailed"
)

const (
	reasonSpecUnchanged   = "SpecUnchanged"
	reasonMissingBaseline = "MissingBaseline"
)

// workloadUpdateReport is what a control-plane-managed WorkloadRunner shows for its current update count, together
// with the state that this observation supports.
type workloadUpdateReport struct {
	WorkloadID     string
	RunnerUID      types.UID
	UpdateCount    int64
	BaseGeneration *int64
	Generation     int64
	LastReconcile  *metav1.Condition
	Prerequisites  *metav1.Condition
	Issues         []dromosv1alpha1.Issue
	State          workloadUpdateState
	Reason         string
	Message        string
}

// workloadUpdateReportOf returns nil for a runner that the control plane did not deliver.
func workloadUpdateReportOf(wlr *dromosv1alpha1.WorkloadRunner) *workloadUpdateReport {
	workloadID := wlr.Annotations[commonconstants.ControlPlaneWorkloadIdAnnotationForWorkload]
	count, err := strconv.ParseInt(wlr.Annotations[clusterconstants.AnnotationsBackendWorkloadCounter], 10, 64)
	if wlr.Labels[commonconstants.ControlPlaneManagedLabel] != "true" || workloadID == "" || err != nil || count <= 0 {
		return nil
	}

	report := &workloadUpdateReport{
		WorkloadID:     workloadID,
		RunnerUID:      wlr.UID,
		UpdateCount:    count,
		BaseGeneration: baseGenerationOf(wlr),
		Generation:     wlr.Generation,
		LastReconcile:  meta.FindStatusCondition(wlr.Status.Conditions, dromosv1alpha1.LastReconcileSucceeded).DeepCopy(),
		Prerequisites:  meta.FindStatusCondition(wlr.Status.Conditions, dromosv1alpha1.ConditionTypePrerequisitesPassed).DeepCopy(),
		Issues:         slices.Clone(wlr.Status.Issues),
	}
	report.State, report.Reason, report.Message = classifyWorkloadUpdate(report)
	return report
}

// ParseWorkloadUpdateReport captures the count and its evidence from the same informer observation.
func ParseWorkloadUpdateReport(wlr *dromosv1alpha1.WorkloadRunner) (string, *workloadsmanager.WorkloadUpdateReport) {
	report := workloadUpdateReportOf(wlr)
	if report == nil {
		return "", nil
	}
	body := &workloadsmanager.WorkloadUpdateReport{
		RunnerUid:   string(report.RunnerUID),
		UpdateCount: report.UpdateCount,
		Generation:  report.Generation,
		State:       workloadsmanager.WorkloadUpdateReportState(report.State),
		Reason:      strPointerIfNotEmpty(report.Reason),
		Message:     strPointerIfNotEmpty(report.Message),
	}
	if report.BaseGeneration != nil {
		body.SetBaseGeneration(*report.BaseGeneration)
	}
	if report.LastReconcile != nil {
		body.SetLastReconcile(updateCondition(report.LastReconcile))
	}
	if report.Prerequisites != nil {
		body.SetPrerequisites(updateCondition(report.Prerequisites))
	}
	for _, issue := range report.Issues {
		body.Issues = append(body.Issues, workloadsmanager.WorkloadUpdateIssue{
			Group:       issue.Group,
			Kind:        issue.Kind,
			Name:        issue.Name,
			Description: issue.Description,
			IsCritical:  issue.IsCritical,
		})
	}
	return report.WorkloadID, body
}

func updateCondition(condition *metav1.Condition) workloadsmanager.WorkloadUpdateCondition {
	return workloadsmanager.WorkloadUpdateCondition{
		Type:               condition.Type,
		Status:             string(condition.Status),
		ObservedGeneration: condition.ObservedGeneration,
		Reason:             condition.Reason,
		Message:            condition.Message,
		LastTransitionTime: condition.LastTransitionTime.Time,
	}
}

// classifyWorkloadUpdate credits the update only with a condition observed above its base generation, since only a
// reconcile of a later generation can have run after the agent delivered the update. The condition must also be no
// later than the runner's own generation: dromos writes status by name, so a status computed for a deleted runner
// can land on one recreated under the same name. An accepted write stays accepted when a later prerequisite check
// fails, and a failing prerequisite outranks an older failed reconcile because dromos stops at that check without
// attempting the write.
func classifyWorkloadUpdate(report *workloadUpdateReport) (workloadUpdateState, string, string) {
	if report.BaseGeneration == nil {
		return workloadUpdateDelivered, reasonMissingBaseline, ""
	}
	base := *report.BaseGeneration
	observedAfterDelivery := func(condition *metav1.Condition, status metav1.ConditionStatus) bool {
		return condition != nil && condition.Status == status &&
			condition.ObservedGeneration > base && condition.ObservedGeneration <= report.Generation
	}

	switch {
	case observedAfterDelivery(report.LastReconcile, metav1.ConditionTrue):
		return workloadUpdateAccepted, report.LastReconcile.Reason, report.LastReconcile.Message
	case observedAfterDelivery(report.Prerequisites, metav1.ConditionFalse):
		return workloadUpdateAttemptFailed, report.Prerequisites.Reason, report.Prerequisites.Message
	case observedAfterDelivery(report.LastReconcile, metav1.ConditionFalse):
		return workloadUpdateAttemptFailed, report.LastReconcile.Reason, report.LastReconcile.Message
	case report.Generation == base:
		return workloadUpdateDelivered, reasonSpecUnchanged, ""
	default:
		return workloadUpdatePending, "", ""
	}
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
