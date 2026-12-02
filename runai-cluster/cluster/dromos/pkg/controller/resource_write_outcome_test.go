/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controller

import (
	"context"
	"fmt"

	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/plugin/framework"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var _ = Describe("Attached resource write outcome", func() {
	It("reports a preparation failure when a required plugin step times out before the workload write", func() {
		err := fmt.Errorf("could not create the Service: %w", context.DeadlineExceeded)
		result := resourceWriteOutcome(framework.ResourceWriteNotAttempted, err, nil)
		Expect(result.State).To(Equal(framework.ResourceWriteNotAttempted))
		Expect(result.Message).To(ContainSubstring("could not create the Service"))
	})

	It("keeps the prerequisite diagnostic when reconciliation waits for a Karta", func() {
		condition := metav1.Condition{Type: dromosv1alpha1.ConditionTypePrerequisitesPassed, Status: metav1.ConditionFalse,
			Reason: dromosv1alpha1.ReasonKartaNotFound, Message: "Karta for this GVK does not exist"}
		result := resourceWriteOutcome(framework.ResourceWriteNotAttempted, nil, []metav1.Condition{condition})
		Expect(result.State).To(Equal(framework.ResourceWriteNotAttempted))
		Expect(result.Reason).To(Equal(condition.Reason))
		Expect(result.Message).To(Equal(condition.Message))
	})

	DescribeTable("reports an unconfirmed write when the outcome is unknown", func(err error) {
		Expect(failedResourceWriteState(err)).To(Equal(framework.ResourceWriteUnconfirmed))
	},
		Entry("transport timeout", context.DeadlineExceeded),
		Entry("API server timeout", apierrors.NewTimeoutError("timed out", 1)),
		Entry("API server internal error", apierrors.NewInternalError(context.DeadlineExceeded)),
	)
})
