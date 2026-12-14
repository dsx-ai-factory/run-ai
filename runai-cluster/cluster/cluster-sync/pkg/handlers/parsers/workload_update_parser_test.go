/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package parsers

import (
	clusterconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var _ = Describe("workloadUpdateReportOf", func() {
	runner := func(baseGeneration string, generation int64, conditions ...metav1.Condition) *dromosv1alpha1.WorkloadRunner {
		annotations := map[string]string{
			commonconstants.ControlPlaneWorkloadIdAnnotationForWorkload: "workload-1",
			clusterconstants.AnnotationsBackendWorkloadCounter:          "130",
		}
		if baseGeneration != "" {
			annotations[clusterconstants.AnnotationsBackendWorkloadBaseGeneration] = baseGeneration
		}
		return &dromosv1alpha1.WorkloadRunner{
			ObjectMeta: metav1.ObjectMeta{
				UID:         "runner-uid",
				Generation:  generation,
				Annotations: annotations,
				Labels:      map[string]string{commonconstants.ControlPlaneManagedLabel: "true"},
			},
			Status: dromosv1alpha1.WorkloadRunnerStatus{Conditions: conditions},
		}
	}
	reconciled := func(observedGeneration int64) metav1.Condition {
		return metav1.Condition{Type: dromosv1alpha1.LastReconcileSucceeded, Status: metav1.ConditionTrue,
			Reason: dromosv1alpha1.ReasonSucceeded, ObservedGeneration: observedGeneration}
	}
	failed := func(observedGeneration int64, message string) metav1.Condition {
		return metav1.Condition{Type: dromosv1alpha1.LastReconcileSucceeded, Status: metav1.ConditionFalse,
			Reason: dromosv1alpha1.ReasonReconcileFailed, Message: message, ObservedGeneration: observedGeneration}
	}
	kartaNotFound := func(observedGeneration int64) metav1.Condition {
		return metav1.Condition{Type: dromosv1alpha1.ConditionTypePrerequisitesPassed, Status: metav1.ConditionFalse,
			Reason: dromosv1alpha1.ReasonKartaNotFound, Message: "Karta for GVK apps/v1, Kind=Deployment does not exist",
			ObservedGeneration: observedGeneration}
	}

	DescribeTable("credits the update only with a reconcile that ran after delivery",
		func(wlr *dromosv1alpha1.WorkloadRunner, state workloadUpdateState, reason string) {
			report := workloadUpdateReportOf(wlr)

			Expect(report).NotTo(BeNil())
			Expect(report.State).To(Equal(state))
			Expect(report.Reason).To(Equal(reason))
		},
		Entry("accepted once dromos reconciled a generation above the base",
			runner("6", 7, reconciled(7)), workloadUpdateAccepted, dromosv1alpha1.ReasonSucceeded),
		Entry("attempt failed with dromos's error for a reconcile after delivery",
			runner("6", 7, failed(7, "spec.selector: field is immutable")), workloadUpdateAttemptFailed, dromosv1alpha1.ReasonReconcileFailed),
		Entry("pending while the only result is from before delivery",
			runner("6", 7, reconciled(6)), workloadUpdatePending, ""),
		Entry("delivered and not credited with the success confirmed after a restart, when a credentials-only update left the generation at its baseline",
			runner("9", 9, reconciled(9)), workloadUpdateDelivered, reasonSpecUnchanged),
		Entry("accepted when a restart made dromos reconcile the runner after delivery",
			runner("9", 11, reconciled(11)), workloadUpdateAccepted, dromosv1alpha1.ReasonSucceeded),
		Entry("still attempt failed while a later restart holds the runner",
			runner("9", 11, failed(10, "spec.selector: field is immutable")), workloadUpdateAttemptFailed, dromosv1alpha1.ReasonReconcileFailed),
		Entry("attempt failed when the Karta is missing after delivery",
			runner("9", 10, reconciled(9), kartaNotFound(10)), workloadUpdateAttemptFailed, dromosv1alpha1.ReasonKartaNotFound),
		Entry("still accepted when a prerequisite fails after the write was accepted",
			runner("9", 11, reconciled(10), kartaNotFound(11)), workloadUpdateAccepted, dromosv1alpha1.ReasonSucceeded),
		Entry("delivered without a base generation",
			runner("", 9, reconciled(9)), workloadUpdateDelivered, reasonMissingBaseline),
		Entry("delivered when the base generation is above the runner's",
			runner("12", 9, reconciled(9)), workloadUpdateDelivered, reasonMissingBaseline),
		Entry("pending when a recreated runner carries a success written for the runner it replaced",
			runner("0", 1, reconciled(7)), workloadUpdatePending, ""),
		Entry("pending when a recreated runner carries a failure written for the runner it replaced",
			runner("0", 1, failed(7, "spec.selector: field is immutable")), workloadUpdatePending, ""),
		Entry("pending when a recreated runner carries a failing Karta check written for the runner it replaced",
			runner("0", 1, kartaNotFound(7)), workloadUpdatePending, ""),
	)

	It("reports a failed status read after an accepted write as an attempt error until the next reconcile succeeds", func() {
		readFailure := workloadUpdateReportOf(runner("9", 10, failed(10, "failed to get attached resource: the server was unable to return a response")))
		Expect(readFailure.State).To(Equal(workloadUpdateAttemptFailed))
		Expect(readFailure.Message).To(Equal("failed to get attached resource: the server was unable to return a response"))

		Expect(workloadUpdateReportOf(runner("9", 10, reconciled(10))).State).To(Equal(workloadUpdateAccepted))
	})

	It("reports what the runner shows alongside the state", func() {
		wlr := runner("9", 10, failed(10, "spec.selector: field is immutable"), kartaNotFound(9))
		wlr.Status.Issues = []dromosv1alpha1.Issue{{Kind: "Deployment", Name: "workload-1", Description: "spec.selector: field is immutable"}}

		report := workloadUpdateReportOf(wlr)

		base := int64(9)
		Expect(report).To(Equal(&workloadUpdateReport{
			WorkloadID:     "workload-1",
			RunnerUID:      "runner-uid",
			UpdateCount:    130,
			BaseGeneration: &base,
			Generation:     10,
			LastReconcile:  &wlr.Status.Conditions[0],
			Prerequisites:  &wlr.Status.Conditions[1],
			Issues:         wlr.Status.Issues,
			State:          workloadUpdateAttemptFailed,
			Reason:         dromosv1alpha1.ReasonReconcileFailed,
			Message:        "spec.selector: field is immutable",
		}))
	})

	It("ignores a runner that the control plane did not deliver", func() {
		withoutLabel := runner("9", 9)
		withoutLabel.Labels = nil
		withoutCount := runner("9", 9)
		delete(withoutCount.Annotations, clusterconstants.AnnotationsBackendWorkloadCounter)
		withoutWorkloadID := runner("9", 9)
		delete(withoutWorkloadID.Annotations, commonconstants.ControlPlaneWorkloadIdAnnotationForWorkload)

		Expect(workloadUpdateReportOf(withoutLabel)).To(BeNil())
		Expect(workloadUpdateReportOf(withoutCount)).To(BeNil())
		Expect(workloadUpdateReportOf(withoutWorkloadID)).To(BeNil())
	})
})
