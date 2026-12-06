/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package parsers

import (
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var _ = Describe("workloadUpdateResultOf", func() {
	runner := func(count string, generation int64, conditions ...metav1.Condition) *dromosv1alpha1.WorkloadRunner {
		return &dromosv1alpha1.WorkloadRunner{
			ObjectMeta: metav1.ObjectMeta{Generation: generation, Annotations: map[string]string{"run.ai/workload-update-counter": count}},
			Status:     dromosv1alpha1.WorkloadRunnerStatus{Conditions: conditions},
		}
	}
	reconciled := func(observedGeneration int64) metav1.Condition {
		return metav1.Condition{Type: "LastReconcileSucceeded", Status: metav1.ConditionTrue, Reason: "Succeeded", ObservedGeneration: observedGeneration}
	}
	rejected := func(observedGeneration int64) metav1.Condition {
		return metav1.Condition{Type: "LastReconcileSucceeded", Status: metav1.ConditionFalse, Reason: "ReconcileFailed",
			Message: "spec.selector: field is immutable", ObservedGeneration: observedGeneration}
	}

	DescribeTable("reports dromos's result for the spec the runner carries",
		func(wlr *dromosv1alpha1.WorkloadRunner, expected *workloadUpdateResult) {
			Expect(workloadUpdateResultOf(wlr)).To(Equal(expected))
		},
		Entry("pending while the status still describes an earlier generation",
			runner("140", 6, rejected(5)),
			&workloadUpdateResult{UpdateCount: 140, Generation: 6, State: "Pending"}),
		Entry("accepted once dromos applied the current generation",
			runner("140", 6, reconciled(6)),
			&workloadUpdateResult{UpdateCount: 140, Generation: 6, State: "Accepted"}),
		Entry("failed with dromos's reason when the current generation was rejected",
			runner("140", 6, rejected(6)),
			&workloadUpdateResult{UpdateCount: 140, Generation: 6, State: "Failed", Reason: "ReconcileFailed",
				Message: "spec.selector: field is immutable"}),
		Entry("pending with the prerequisite's reason while the Karta is missing",
			runner("140", 6, reconciled(5), metav1.Condition{Type: "PrerequisitesPassed", Status: metav1.ConditionFalse,
				Reason: "KartaNotFound", Message: "Karta for GVK apps/v1, Kind=Deployment does not exist", ObservedGeneration: 6}),
			&workloadUpdateResult{UpdateCount: 140, Generation: 6, State: "Pending", Reason: "KartaNotFound",
				Message: "Karta for GVK apps/v1, Kind=Deployment does not exist"}),
		Entry("the generation of the previous count when an update changed only annotations",
			runner("150", 6, reconciled(6)),
			&workloadUpdateResult{UpdateCount: 150, Generation: 6, State: "Accepted"}),
	)

	It("ignores a runner that carries no update count", func() {
		wlr := &dromosv1alpha1.WorkloadRunner{ObjectMeta: metav1.ObjectMeta{Generation: 3}}

		Expect(workloadUpdateResultOf(wlr)).To(BeNil())
	})
})
