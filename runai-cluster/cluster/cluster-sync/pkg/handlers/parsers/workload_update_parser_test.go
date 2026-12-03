/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package parsers

import (
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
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
	workloadAt := func(count string) *v1alpha1.ExternalWorkload {
		return &v1alpha1.ExternalWorkload{ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{"run.ai/workload-update-counter": count}}}
	}

	DescribeTable("matches the runner's conditions to the count it carries",
		func(wlr *dromosv1alpha1.WorkloadRunner, externalWorkload *v1alpha1.ExternalWorkload, expected *workloadUpdateResult) {
			Expect(workloadUpdateResultOf(wlr, externalWorkload)).To(Equal(expected))
		},
		Entry("pending while the status still describes the previous count",
			runner("140", 6, rejected(5)), workloadAt("120"),
			&workloadUpdateResult{UpdateCount: 140, State: "Pending", AppliedUpdateCount: ptr.To(int64(120))}),
		Entry("accepted once the workload carries the count",
			runner("140", 6, rejected(5)), workloadAt("140"),
			&workloadUpdateResult{UpdateCount: 140, State: "Accepted", AppliedUpdateCount: ptr.To(int64(140))}),
		Entry("accepted when dromos applied the current generation before the count reached the external workload",
			runner("140", 6, reconciled(6)), workloadAt("120"),
			&workloadUpdateResult{UpdateCount: 140, State: "Accepted", AppliedUpdateCount: ptr.To(int64(120))}),
		Entry("failed with dromos's reason when the current generation was rejected",
			runner("140", 6, rejected(6)), workloadAt("120"),
			&workloadUpdateResult{UpdateCount: 140, State: "Failed", Reason: "ReconcileFailed",
				Message: "spec.selector: field is immutable", AppliedUpdateCount: ptr.To(int64(120))}),
		Entry("accepted when a step after the write fails",
			runner("140", 6, rejected(6)), workloadAt("140"),
			&workloadUpdateResult{UpdateCount: 140, State: "Accepted", AppliedUpdateCount: ptr.To(int64(140))}),
		Entry("pending with the prerequisite's reason while the Karta is missing",
			runner("140", 6, reconciled(5), metav1.Condition{Type: "PrerequisitesPassed", Status: metav1.ConditionFalse,
				Reason: "KartaNotFound", Message: "Karta for GVK apps/v1, Kind=Deployment does not exist", ObservedGeneration: 6}),
			workloadAt("120"),
			&workloadUpdateResult{UpdateCount: 140, State: "Pending", Reason: "KartaNotFound",
				Message: "Karta for GVK apps/v1, Kind=Deployment does not exist", AppliedUpdateCount: ptr.To(int64(120))}),
		Entry("failed for a rejected creation that left no workload resource",
			runner("100", 1, rejected(1)), nil,
			&workloadUpdateResult{UpdateCount: 100, State: "Failed", Reason: "ReconcileFailed", Message: "spec.selector: field is immutable"}),
	)

	It("ignores a runner that carries no update count", func() {
		wlr := &dromosv1alpha1.WorkloadRunner{ObjectMeta: metav1.ObjectMeta{Generation: 3}}

		Expect(workloadUpdateResultOf(wlr, workloadAt("120"))).To(BeNil())
	})
})
