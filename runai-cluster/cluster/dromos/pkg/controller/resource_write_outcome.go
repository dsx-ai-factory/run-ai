/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controller

import (
	"errors"
	"net/http"

	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/plugin/framework"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func resourceWriteOutcome(state framework.ResourceWriteState, err error, conditions []metav1.Condition) framework.ResourceWriteOutcome {
	outcome := framework.ResourceWriteOutcome{State: state}
	if err != nil {
		outcome.Reason = string(apierrors.ReasonForError(err))
		outcome.Message = err.Error()
	} else if state == framework.ResourceWriteNotAttempted {
		// A missing or unready Karta waits for a watch event without returning an error.
		if prereq := meta.FindStatusCondition(conditions, dromosv1alpha1.ConditionTypePrerequisitesPassed); prereq != nil {
			outcome.Reason, outcome.Message = prereq.Reason, prereq.Message
		}
	}
	return outcome
}

func failedResourceWriteState(err error) framework.ResourceWriteState {
	var status apierrors.APIStatus
	if errors.As(err, &status) && !apierrors.IsUnexpectedServerError(err) {
		code := status.Status().Code
		if code >= http.StatusBadRequest && code < http.StatusInternalServerError && code != http.StatusRequestTimeout {
			return framework.ResourceWriteRejected
		}
	}
	return framework.ResourceWriteUnconfirmed
}
