/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workloadupdates

import (
	"context"
	"fmt"
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/reconcile"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/reconcile/issue"
	updates "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/workload-common/status/workloadupdates"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/event"
)

func TestWorkloadUpdates(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Workload updates")
}

var _ = Describe("Count-only runner watch", func() {
	DescribeTable("enqueues only updates missed by the generation watch", func(key string, generation int64, enqueue bool) {
		before := &dromosv1alpha1.WorkloadRunner{ObjectMeta: metav1.ObjectMeta{
			Generation: 1, Annotations: map[string]string{constants.AnnotationsBackendWorkloadCounter: "120"},
		}}
		after := before.DeepCopy()
		after.Generation = generation
		after.Annotations[key] = "130"
		Expect(countOnlyUpdates().Update(event.UpdateEvent{ObjectOld: before, ObjectNew: after})).To(Equal(enqueue))
	},
		Entry("a new count on an unchanged spec", constants.AnnotationsBackendWorkloadCounter, int64(1), true),
		Entry("the new count coincides with a spec change", constants.AnnotationsBackendWorkloadCounter, int64(2), false),
		Entry("a different annotation changed", "example.com/other", int64(1), false),
	)
})

var _ = Describe("Workload update results", func() {
	rejected := apierrors.NewBadRequest("spec.selector: field is immutable")

	var runner *dromosv1alpha1.WorkloadRunner
	BeforeEach(func() {
		runner = &dromosv1alpha1.WorkloadRunner{ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{}}}
	})
	// ownStatus is the plugin's status on the runner, created as the framework does before calling Status.
	ownStatus := func() *dromosv1alpha1.PluginStatus {
		if runner.Status.Plugins == nil {
			runner.Status.Plugins = map[string]*dromosv1alpha1.PluginStatus{}
		}
		if runner.Status.Plugins[updates.PluginName] == nil {
			runner.Status.Plugins[updates.PluginName] = &dromosv1alpha1.PluginStatus{Phase: dromosv1alpha1.PluginPhaseUnknown}
		}
		return runner.Status.Plugins[updates.PluginName]
	}
	runStatus := func(count string, state *reconcile.State) {
		GinkgoHelper()
		runner.Annotations[constants.AnnotationsBackendWorkloadCounter] = count
		Expect((&Plugin{}).Status(context.Background(), runner, nil, ownStatus(), state)).To(Succeed())
	}
	report := func(count string, applyErr error) {
		GinkgoHelper()
		state := reconcile.New()
		state.SetAttachedResourceApply(applyErr)
		runStatus(count, state)
	}
	result := func() *updates.Result {
		GinkgoHelper()
		result, err := updates.FromAdditionalInfo(ownStatus().AdditionalInfo)
		Expect(err).NotTo(HaveOccurred())
		Expect(result).NotTo(BeNil())
		return result
	}

	DescribeTable("is disabled for a runner without a positive count", func(count string) {
		if count != "" {
			runner.Annotations[constants.AnnotationsBackendWorkloadCounter] = count
		}
		state := reconcile.New()
		state.SetAttachedResourceApply(nil)

		Expect((&Plugin{}).Status(context.Background(), runner, nil, ownStatus(), state)).To(Succeed())
		Expect(ownStatus().Phase).To(Equal(dromosv1alpha1.PluginPhaseDisabled))
		Expect(ownStatus().AdditionalInfo).To(BeNil())
	}, Entry("missing", ""), Entry("invalid", "abc"), Entry("zero", "0"), Entry("negative", "-1"))

	It("keeps the previous payload when its confirmed count cannot be read", func() {
		raw := &runtime.RawExtension{Raw: []byte(`{"updateCount":120,"state":"Accepted","successfulResourceWriteUpdateCount":"invalid"}`)}
		ownStatus().AdditionalInfo = raw

		report("130", rejected)

		Expect(ownStatus().AdditionalInfo).To(Equal(raw))
	})

	It("records a failure while the plugin stays Ready", func() {
		report("130", rejected)

		Expect(result().State).To(Equal(updates.StateFailed))
		Expect(ownStatus().Phase).To(Equal(dromosv1alpha1.PluginPhaseReady))
	})

	It("reports the rejection returned by the API server", func() {
		report("130", rejected)

		Expect(result()).To(HaveValue(Equal(updates.Result{
			UpdateCount: 130, State: updates.StateFailed, Stage: updates.StageResourceWrite,
			Reason: "BadRequest", Message: "spec.selector: field is immutable",
		})))
	})

	DescribeTable("reports a write whose outcome is unknown as pending", func(err error, message string) {
		report("130", err)

		Expect(result()).To(HaveValue(Equal(updates.Result{
			UpdateCount: 130, State: updates.StatePending, Stage: updates.StageResourceWrite,
			Reason: "WriteOutcomeUnconfirmed", Message: message,
		})))
	},
		Entry("transport timeout", context.DeadlineExceeded, "context deadline exceeded"),
		Entry("API server timeout", apierrors.NewTimeoutError("timed out", 1), "Timeout: timed out"),
		Entry("API server internal error", apierrors.NewInternalError(context.DeadlineExceeded), "Internal error occurred: context deadline exceeded"),
	)

	It("reports the error that stopped the reconcile before the apply", func() {
		state := reconcile.New()
		err := fmt.Errorf("could not create the Service: %w", context.DeadlineExceeded)
		state.AddControllerIssue(runner, err, true, "failed to build resources for WorkloadRunner", issue.Internal)

		runStatus("130", state)

		Expect(result()).To(HaveValue(Equal(updates.Result{
			UpdateCount: 130, State: updates.StateFailed, Stage: updates.StageBeforeResourceWrite,
			Message: "could not create the Service: context deadline exceeded",
		})))
	})

	It("keeps the recorded result when the reconcile stopped before the apply without an issue", func() {
		report("120", nil)
		accepted := result()

		runStatus("130", reconcile.New())

		Expect(result()).To(Equal(accepted))
	})

	DescribeTable("preserves a definitive result when the same count is retried", func(first, retry error) {
		report("130", first)
		original := result()
		report("130", retry)
		Expect(result()).To(Equal(original))
	},
		Entry("accepted then rejected", nil, rejected),
		Entry("failed then unconfirmed", rejected, context.DeadlineExceeded),
	)

	It("advances the successful count if a rejected write succeeds on retry", func() {
		report("120", nil)
		report("130", rejected)
		Expect(result().SuccessfulResourceWriteUpdateCount).To(HaveValue(Equal(int64(120))))
		report("130", nil)
		Expect(result()).To(HaveValue(Equal(updates.Result{
			UpdateCount: 130, State: updates.StateAccepted, Stage: updates.StageResourceWrite,
			SuccessfulResourceWriteUpdateCount: ptr.To(int64(130)),
		})))
	})

	It("keeps the newer failure when an earlier write is confirmed", func() {
		report("130", rejected)
		failure := result()
		failure.SuccessfulResourceWriteUpdateCount = ptr.To(int64(120))
		for _, count := range []string{"120", "110"} {
			report(count, nil)
			Expect(result()).To(Equal(failure))
		}
	})
})
