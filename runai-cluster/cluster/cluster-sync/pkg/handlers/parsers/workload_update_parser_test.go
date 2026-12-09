/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package parsers

import (
	"encoding/json"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	clusterconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

var _ = Describe("ParseWorkloadUpdateReport", func() {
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

	It("retains an observed acceptance alongside the latest result, including a retry at the same count", func() {
		var observations WorkloadUpdateObservations
		first := runner("11", 12, reconciled(12))
		first.Annotations[clusterconstants.AnnotationsBackendWorkloadCounter] = "120"
		Expect(observations.Observe(first)).To(BeTrue())
		Expect(observations.Observe(first)).To(BeFalse())

		oldRetry := first.DeepCopy()
		oldRetry.Status.Conditions = []metav1.Condition{failed(12, "temporary status read failure")}
		Expect(observations.Observe(oldRetry)).To(BeFalse())
		accepted := observations.resultFor(oldRetry, "workload-1")
		Expect(string(accepted.State)).To(Equal("Accepted"))
		Expect(accepted.GetObservedGeneration()).To(Equal(int64(12)))
		Expect(accepted.GetLastAcceptedUpdateCount()).To(Equal(int64(120)))

		latest := runner("12", 13, failed(13, "immutable selector"))
		Expect(observations.Observe(latest)).To(BeTrue())
		report := observations.resultFor(latest, "workload-1")
		Expect(string(report.State)).To(Equal("AttemptFailed"))
		Expect(report.UpdateCount).To(Equal(int64(130)))
		Expect(report.GetLastAcceptedUpdateCount()).To(Equal(int64(120)))
		Expect(report.GetMessage()).To(Equal("immutable selector"))

		// A cached read can already be newer than the event the informer last delivered.
		next := runner("13", 14, reconciled(14))
		next.Annotations[clusterconstants.AnnotationsBackendWorkloadCounter] = "140"
		report = observations.resultFor(next, "workload-1")
		Expect(report.GetLastAcceptedUpdateCount()).To(Equal(int64(140)))
		Expect(report.UpdateCount).To(Equal(int64(140)))
	})

	It("forgets previous identities when a runner is replaced, loses tracking, or changes CP workload ID", func() {
		var observations WorkloadUpdateObservations
		first := runner("11", 12, reconciled(12))
		first.Annotations[clusterconstants.AnnotationsBackendWorkloadCounter] = "120"
		Expect(observations.Observe(first)).To(BeTrue())

		replacement := runner("12", 13, failed(13, "new runner"))
		replacement.UID = "new-uid"
		Expect(observations.resultFor(replacement, "workload-1").HasLastAcceptedUpdateCount()).To(BeFalse())
		Expect(observations.Observe(replacement)).To(BeTrue())
		replacement.Status.Conditions = []metav1.Condition{reconciled(13)}
		Expect(observations.Observe(replacement)).To(BeTrue())
		observations.Forget(first)
		replacement.Status.Conditions = []metav1.Condition{failed(13, "later attempt")}
		Expect(observations.resultFor(replacement, "workload-1").GetLastAcceptedUpdateCount()).To(Equal(int64(130)))

		reassigned := replacement.DeepCopy()
		reassigned.Annotations[commonconstants.ControlPlaneWorkloadIdAnnotationForWorkload] = "workload-2"
		Expect(observations.resultFor(reassigned, "workload-1")).To(BeNil())
		Expect(observations.Observe(reassigned)).To(BeTrue())
		Expect(observations.resultFor(reassigned, "workload-2").HasLastAcceptedUpdateCount()).To(BeFalse())

		untracked := reassigned.DeepCopy()
		untracked.Labels = nil
		Expect(observations.Observe(untracked)).To(BeTrue())
		Expect(observations.Observe(untracked)).To(BeFalse())
		Expect(observations.Observe(reassigned)).To(BeTrue())
		observations.Forget(reassigned)
		Expect(observations.Observe(reassigned)).To(BeTrue())
	})

	DescribeTable("attaches the result only to the ExternalWorkload for this CP workload and runner",
		func(workloadID, runnerUID string, managed, want bool) {
			wlr := runner("11", 12, reconciled(12))
			wlr.Name, wlr.Namespace = "runner", "project"
			if !managed {
				delete(wlr.Labels, commonconstants.ControlPlaneManagedLabel)
			}
			scheme := runtime.NewScheme()
			Expect(dromosv1alpha1.AddToScheme(scheme)).To(Succeed())
			parser := NewWorkloadParser(fake.NewClientBuilder().WithScheme(scheme).WithObjects(wlr).Build())
			fields := openapi.WorkloadSyncFields{Id: workloadID}
			ew := &v1alpha1.ExternalWorkload{ObjectMeta: metav1.ObjectMeta{
				Namespace: wlr.Namespace, Labels: map[string]string{
					commonconstants.WorkloadRunnerNameLabel: wlr.Name, commonconstants.WorkloadRunnerUidLabel: runnerUID,
				},
			}}
			parser.overrideFromWorkloadRunner(ew, &fields)
			if want {
				report, present := fields.GetUpdateResultOk()
				Expect(present).To(BeTrue())
				Expect(report).NotTo(BeNil())
				Expect(string(report.State)).To(Equal("Accepted"))
			} else {
				wire, err := fields.ToMap()
				Expect(err).NotTo(HaveOccurred())
				Expect(wire).NotTo(HaveKey("updateResult"))
			}
		},
		Entry("matching identities", "workload-1", "runner-uid", true, true),
		Entry("different workload", "another-id", "runner-uid", true, false),
		Entry("same-name replacement", "workload-1", "another-uid", true, false),
		Entry("no runner UID", "workload-1", "", true, false),
		Entry("untracked runner", "workload-1", "runner-uid", false, false),
	)

	DescribeTable("credits the update only with a reconcile that ran after delivery",
		func(wlr *dromosv1alpha1.WorkloadRunner, state, reason string, observed int64) {
			_, report := ParseWorkloadUpdateReport(wlr)

			Expect(report).NotTo(BeNil())
			Expect(string(report.State)).To(Equal(state))
			Expect(report.GetReason()).To(Equal(reason))
			if observed == 0 {
				body, err := json.Marshal(report)
				Expect(err).NotTo(HaveOccurred())
				Expect(string(body)).NotTo(ContainSubstring(`"observedGeneration"`))
			} else {
				Expect(report.GetObservedGeneration()).To(Equal(observed))
			}
		},
		Entry("accepted once dromos reconciled a generation above the base",
			runner("6", 7, reconciled(7)), "Accepted", dromosv1alpha1.ReasonSucceeded, int64(7)),
		Entry("attempt failed with dromos's error for a reconcile after delivery",
			runner("6", 7, failed(7, "spec.selector: field is immutable")), "AttemptFailed", dromosv1alpha1.ReasonReconcileFailed, int64(7)),
		Entry("pending while the only result is from before delivery",
			runner("6", 7, reconciled(6)), "Pending", "", int64(0)),
		Entry("delivered and not credited with the success confirmed after a restart, when a credentials-only update left the generation at its baseline",
			runner("9", 9, reconciled(9)), "Delivered", reasonSpecUnchanged, int64(0)),
		Entry("accepted when a restart made dromos reconcile the runner after delivery",
			runner("9", 11, reconciled(11)), "Accepted", dromosv1alpha1.ReasonSucceeded, int64(11)),
		Entry("still attempt failed while a later restart holds the runner",
			runner("9", 11, failed(10, "spec.selector: field is immutable")), "AttemptFailed", dromosv1alpha1.ReasonReconcileFailed, int64(10)),
		Entry("attempt failed when the Karta is missing after delivery",
			runner("9", 10, reconciled(9), kartaNotFound(10)), "AttemptFailed", dromosv1alpha1.ReasonKartaNotFound, int64(10)),
		Entry("reports the prerequisite generation when it prevents a later attempt",
			runner("9", 12, failed(10, "immutable selector"), kartaNotFound(11)), "AttemptFailed", dromosv1alpha1.ReasonKartaNotFound, int64(11)),
		Entry("still accepted when a prerequisite fails after the write was accepted",
			runner("9", 11, reconciled(10), kartaNotFound(11)), "Accepted", dromosv1alpha1.ReasonSucceeded, int64(10)),
		Entry("delivered without a base generation",
			runner("", 9, reconciled(9)), "Delivered", reasonMissingBaseline, int64(0)),
		Entry("delivered when the base generation is above the runner's",
			runner("12", 9, reconciled(9)), "Delivered", reasonMissingBaseline, int64(0)),
		Entry("pending when a recreated runner carries a success written for the runner it replaced",
			runner("0", 1, reconciled(7)), "Pending", "", int64(0)),
		Entry("pending when a recreated runner carries a failure written for the runner it replaced",
			runner("0", 1, failed(7, "spec.selector: field is immutable")), "Pending", "", int64(0)),
		Entry("pending when a recreated runner carries a failing Karta check written for the runner it replaced",
			runner("0", 1, kartaNotFound(7)), "Pending", "", int64(0)),
	)

	It("reports a failed status read after an accepted write as an attempt error until the next reconcile succeeds", func() {
		_, readFailure := ParseWorkloadUpdateReport(runner("9", 10, failed(10, "failed to get attached resource: the server was unable to return a response")))
		Expect(string(readFailure.State)).To(Equal("AttemptFailed"))
		Expect(readFailure.GetMessage()).To(Equal("failed to get attached resource: the server was unable to return a response"))

		_, success := ParseWorkloadUpdateReport(runner("9", 10, reconciled(10)))
		Expect(string(success.State)).To(Equal("Accepted"))
	})

	It("keeps the ordinary write error without repeating issue details", func() {
		wlr := runner("9", 10, failed(10, "spec.selector: field is immutable"), kartaNotFound(9))
		wlr.Status.Phase = dromosv1alpha1.WorkloadRunnerPhaseDegraded
		wlr.Status.ResourcePhase = dromosv1alpha1.WorkloadRunnerPhaseRunning
		wlr.Status.Issues = []dromosv1alpha1.Issue{{IsCritical: true, Description: "[Deployment:example] failed to apply attached resource: spec.selector: field is immutable"}}

		id, report := ParseWorkloadUpdateReport(wlr)

		Expect(id).To(Equal("workload-1"))
		Expect(report.RunnerUid).To(Equal("runner-uid"))
		Expect(report.UpdateCount).To(Equal(int64(130)))
		Expect(report.GetMessage()).To(Equal("spec.selector: field is immutable"))
	})

	It("keeps the rejected create detail alongside the subsequent resource read failure", func() {
		const missing = `failed to get attached resource: deployments.apps "example" not found`
		const rejection = `[Deployment:example] failed to apply attached resource: admission webhook denied the request`
		wlr := runner("0", 1, failed(1, missing))
		wlr.Status.Phase = dromosv1alpha1.WorkloadRunnerPhaseFailed
		wlr.Status.ResourcePhase = dromosv1alpha1.WorkloadRunnerPhaseUnknown
		wlr.Status.Issues = []dromosv1alpha1.Issue{
			{Description: "noncritical warning"},
			{IsCritical: true, Description: " "},
			{IsCritical: true, Description: "[WorkloadRunner:example] " + missing},
			{IsCritical: true, Description: rejection},
			{IsCritical: true, Description: "subsequent issue"},
		}

		_, report := ParseWorkloadUpdateReport(wlr)
		Expect(string(report.State)).To(Equal("AttemptFailed"))
		Expect(report.GetReason()).To(Equal(dromosv1alpha1.ReasonReconcileFailed))
		Expect(report.GetObservedGeneration()).To(Equal(int64(1)))
		Expect(report.GetMessage()).To(Equal(missing + "\nRunner issue: " + rejection))
	})

	DescribeTable("keeps unrelated runner issues out of the update message", func(wlr *dromosv1alpha1.WorkloadRunner, expected string) {
		wlr.Status.Phase = dromosv1alpha1.WorkloadRunnerPhaseFailed
		wlr.Status.ResourcePhase = dromosv1alpha1.WorkloadRunnerPhaseUnknown
		wlr.Status.Issues = []dromosv1alpha1.Issue{{IsCritical: true, Description: "another critical runner issue"}}
		_, report := ParseWorkloadUpdateReport(wlr)
		Expect(report.GetMessage()).To(Equal(expected))
	},
		Entry("pending", runner("9", 10, failed(9, "old reconcile failure")), ""),
		Entry("delivered", runner("9", 9, failed(9, "old reconcile failure")), ""),
		Entry("accepted", runner("9", 10, reconciled(10)), ""),
		Entry("failed prerequisite", runner("9", 10, kartaNotFound(10)), kartaNotFound(10).Message),
		Entry("a failure observed before the current generation", runner("9", 11, failed(10, "old reconcile failure")), "old reconcile failure"),
	)

	It("ignores a runner that the control plane did not deliver", func() {
		withoutLabel := runner("9", 9)
		withoutLabel.Labels = nil
		withoutCount := runner("9", 9)
		delete(withoutCount.Annotations, clusterconstants.AnnotationsBackendWorkloadCounter)
		withoutWorkloadID := runner("9", 9)
		delete(withoutWorkloadID.Annotations, commonconstants.ControlPlaneWorkloadIdAnnotationForWorkload)

		for _, wlr := range []*dromosv1alpha1.WorkloadRunner{withoutLabel, withoutCount, withoutWorkloadID} {
			id, report := ParseWorkloadUpdateReport(wlr)
			Expect(id).To(BeEmpty())
			Expect(report).To(BeNil())
		}
	})
})
