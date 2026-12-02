/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controller

import (
	"context"
	"fmt"

	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/event"
)

var _ = Describe("WorkloadRunner update predicate", func() {
	DescribeTable("filters runner updates using the configured annotation", func(key string, generation int64, wantReconcile bool, wantCount string) {
		const annotation = "example.com/update-count"
		before := &dromosv1alpha1.WorkloadRunner{ObjectMeta: metav1.ObjectMeta{
			Generation: 1, Annotations: map[string]string{annotation: "120"},
		}}
		after := before.DeepCopy()
		after.Generation = generation
		after.Annotations[annotation] = "130"

		c := NewWorkloadRunnerController(nil, nil, nil)
		if key != "" {
			c.WithUpdateCountAnnotation(key)
		}
		Expect(c.runnerUpdated(event.UpdateEvent{ObjectOld: before, ObjectNew: after})).To(Equal(wantReconcile))
		Expect(c.updateCountValue(after)).To(Equal(wantCount))
	},
		Entry("ignores annotation-only updates by default", "", int64(1), false, ""),
		Entry("reconciles spec changes by default", "", int64(2), true, ""),
		Entry("reconciles changes to the selected annotation", "example.com/update-count", int64(1), true, "130"),
		Entry("ignores changes to other annotations", "example.com/another-count", int64(1), false, ""),
	)
})

var _ = Describe("Workload update outcome", func() {
	It("reports a preparation failure when a required plugin step times out before the workload write", func() {
		err := fmt.Errorf("could not create the Service: %w", context.DeadlineExceeded)
		result := workloadUpdateResult(130, dromosv1alpha1.UpdateStageBeforeResourceWrite, err, nil)
		Expect(result.State).To(Equal(dromosv1alpha1.UpdateStateFailed))
		Expect(result.Message).To(ContainSubstring("could not create the Service"))
	})

	It("keeps the prerequisite diagnostic when reconciliation waits for a Karta", func() {
		condition := metav1.Condition{Type: dromosv1alpha1.ConditionTypePrerequisitesPassed, Status: metav1.ConditionFalse,
			Reason: dromosv1alpha1.ReasonKartaNotFound, Message: "Karta for this GVK does not exist"}
		result := workloadUpdateResult(130, dromosv1alpha1.UpdateStageBeforeResourceWrite, nil, []metav1.Condition{condition})
		Expect(result.State).To(Equal(dromosv1alpha1.UpdateStateFailed))
		Expect(result.Reason).To(Equal(condition.Reason))
		Expect(result.Message).To(Equal(condition.Message))
	})

	DescribeTable("keeps the workload write pending when acceptance is unknown", func(err error) {
		result := workloadUpdateResult(130, dromosv1alpha1.UpdateStageResourceWrite, err, nil)
		Expect(result.State).To(Equal(dromosv1alpha1.UpdateStatePending))
		Expect(result.Reason).To(Equal("WriteOutcomeUnconfirmed"))
	},
		Entry("transport timeout", context.DeadlineExceeded),
		Entry("API server timeout", apierrors.NewTimeoutError("timed out", 1)),
		Entry("API server internal error", apierrors.NewInternalError(context.DeadlineExceeded)),
	)

	DescribeTable("retains a definitive result when the same count is retried", func(previous, retryState dromosv1alpha1.WorkloadRunnerUpdateState, successfulCount *int64) {
		status := dromosv1alpha1.WorkloadRunnerStatus{}
		first := dromosv1alpha1.WorkloadRunnerUpdateResult{
			UpdateCount: 130, State: previous, Stage: dromosv1alpha1.UpdateStageResourceWrite,
		}
		recordWorkloadUpdateResult(&status, first)
		recordWorkloadUpdateResult(&status, dromosv1alpha1.WorkloadRunnerUpdateResult{UpdateCount: 130, State: retryState})

		first.SuccessfulResourceWriteUpdateCount = successfulCount
		Expect(status.UpdateResult).To(HaveValue(Equal(first)))
	},
		Entry("accepted then rejected", dromosv1alpha1.UpdateStateAccepted, dromosv1alpha1.UpdateStateFailed, ptr.To(int64(130))),
		Entry("failed then unconfirmed", dromosv1alpha1.UpdateStateFailed, dromosv1alpha1.UpdateStatePending, nil),
	)

	It("advances the successful write count when a rejected write succeeds on retry", func() {
		status := dromosv1alpha1.WorkloadRunnerStatus{}
		recordWorkloadUpdateResult(&status, dromosv1alpha1.WorkloadRunnerUpdateResult{
			UpdateCount: 120, State: dromosv1alpha1.UpdateStateAccepted, Stage: dromosv1alpha1.UpdateStageResourceWrite,
		})
		rejected := dromosv1alpha1.WorkloadRunnerUpdateResult{
			UpdateCount: 130, State: dromosv1alpha1.UpdateStateFailed, Stage: dromosv1alpha1.UpdateStageResourceWrite, Reason: "Invalid",
		}
		recordWorkloadUpdateResult(&status, rejected)
		rejected.SuccessfulResourceWriteUpdateCount = ptr.To(int64(120))
		Expect(status.UpdateResult).To(HaveValue(Equal(rejected)))

		accepted := dromosv1alpha1.WorkloadRunnerUpdateResult{
			UpdateCount: 130, State: dromosv1alpha1.UpdateStateAccepted, Stage: dromosv1alpha1.UpdateStageResourceWrite,
		}
		recordWorkloadUpdateResult(&status, accepted)
		accepted.SuccessfulResourceWriteUpdateCount = ptr.To(int64(130))
		Expect(status.UpdateResult).To(HaveValue(Equal(accepted)))
	})

	It("retains the newer failure when an earlier write is confirmed", func() {
		status := dromosv1alpha1.WorkloadRunnerStatus{}
		failure := dromosv1alpha1.WorkloadRunnerUpdateResult{
			UpdateCount: 130, State: dromosv1alpha1.UpdateStateFailed, Stage: dromosv1alpha1.UpdateStageResourceWrite, Reason: "Invalid",
		}
		recordWorkloadUpdateResult(&status, failure)
		Expect(status.UpdateResult).To(HaveValue(Equal(failure)))

		failure.SuccessfulResourceWriteUpdateCount = ptr.To(int64(120))
		for _, count := range []int64{120, 110} {
			recordWorkloadUpdateResult(&status, dromosv1alpha1.WorkloadRunnerUpdateResult{
				UpdateCount: count, State: dromosv1alpha1.UpdateStateAccepted, Stage: dromosv1alpha1.UpdateStageResourceWrite,
			})
			Expect(status.UpdateResult).To(HaveValue(Equal(failure)))
		}
	})
})
