/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controller

import (
	"errors"
	"net/http"

	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

func workloadUpdateResult(count int64, stage dromosv1alpha1.WorkloadRunnerUpdateStage, err error, conditions []metav1.Condition) dromosv1alpha1.WorkloadRunnerUpdateResult {
	result := dromosv1alpha1.WorkloadRunnerUpdateResult{UpdateCount: count, Stage: stage, State: dromosv1alpha1.UpdateStateFailed}
	if err == nil {
		if stage == dromosv1alpha1.UpdateStageResourceWrite {
			result.State = dromosv1alpha1.UpdateStateAccepted
		} else if prereq := meta.FindStatusCondition(conditions, dromosv1alpha1.ConditionTypePrerequisitesPassed); prereq != nil {
			// Missing or unready Kartas wait for a watch event without returning an error.
			result.Reason, result.Message = prereq.Reason, prereq.Message
		}
		return result
	}

	result.Reason = string(apierrors.ReasonForError(err))
	result.Message = err.Error()
	if stage == dromosv1alpha1.UpdateStageResourceWrite && !resourceWriteRejected(err) {
		// A lost response can follow a committed write.
		result.State = dromosv1alpha1.UpdateStatePending
		result.Reason = "WriteOutcomeUnconfirmed"
	}
	return result
}

func resourceWriteRejected(err error) bool {
	var status apierrors.APIStatus
	if !errors.As(err, &status) || apierrors.IsUnexpectedServerError(err) {
		return false
	}
	code := status.Status().Code
	return code >= http.StatusBadRequest && code < http.StatusInternalServerError && code != http.StatusRequestTimeout
}

func recordWorkloadUpdateResult(status *dromosv1alpha1.WorkloadRunnerStatus, result dromosv1alpha1.WorkloadRunnerUpdateResult) {
	previous := status.UpdateResult
	if previous != nil {
		result.SuccessfulResourceWriteUpdateCount = previous.SuccessfulResourceWriteUpdateCount
	}
	if previous == nil || shouldReplaceUpdateResult(previous, &result) {
		status.UpdateResult = &result
	}

	// An older successful write can advance the confirmed count alongside a newer failure.
	latest := status.UpdateResult
	if result.State == dromosv1alpha1.UpdateStateAccepted &&
		(latest.SuccessfulResourceWriteUpdateCount == nil || result.UpdateCount > *latest.SuccessfulResourceWriteUpdateCount) {
		latest.SuccessfulResourceWriteUpdateCount = ptr.To(result.UpdateCount)
	}
}

func shouldReplaceUpdateResult(previous, result *dromosv1alpha1.WorkloadRunnerUpdateResult) bool {
	if previous.UpdateCount != result.UpdateCount {
		return result.UpdateCount > previous.UpdateCount
	}
	if previous.State == dromosv1alpha1.UpdateStateAccepted {
		return false
	}
	return previous.State != dromosv1alpha1.UpdateStateFailed || result.State != dromosv1alpha1.UpdateStatePending
}
