/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workloadupdates

import (
	"context"
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/plugin/framework"
	updates "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/workload-common/status/workloadupdates"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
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
	var runner *dromosv1alpha1.WorkloadRunner
	BeforeEach(func() {
		runner = &dromosv1alpha1.WorkloadRunner{ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{}}}
	})
	report := func(count string, state framework.ResourceWriteState) {
		GinkgoHelper()
		runner.Annotations[constants.AnnotationsBackendWorkloadCounter] = count
		outcome := framework.ResourceWriteOutcome{State: state}
		Expect((&Plugin{}).ObserveResourceWrite(context.Background(), runner, outcome)).To(BeTrue())
	}
	result := func() *updates.Result {
		GinkgoHelper()
		status := runner.Status.Plugins[updates.PluginName]
		Expect(status).NotTo(BeNil())
		result, err := updates.FromAdditionalInfo(status.AdditionalInfo)
		Expect(err).NotTo(HaveOccurred())
		Expect(result).NotTo(BeNil())
		return result
	}

	DescribeTable("ignores a runner without a positive count", func(count string) {
		if count != "" {
			runner.Annotations[constants.AnnotationsBackendWorkloadCounter] = count
		}
		outcome := framework.ResourceWriteOutcome{State: framework.ResourceWriteAccepted}
		Expect((&Plugin{}).ObserveResourceWrite(context.Background(), runner, outcome)).To(BeFalse())
		Expect(runner.Status.Plugins).NotTo(HaveKey(updates.PluginName))
	}, Entry("missing", ""), Entry("invalid", "abc"), Entry("zero", "0"), Entry("negative", "-1"))

	It("keeps the previous payload when its confirmed count cannot be read", func() {
		runner.Annotations[constants.AnnotationsBackendWorkloadCounter] = "130"
		raw := &runtime.RawExtension{Raw: []byte(`{"updateCount":120,"state":"Accepted","successfulResourceWriteUpdateCount":"invalid"}`)}
		status := &dromosv1alpha1.PluginStatus{AdditionalInfo: raw}
		runner.Status.Plugins = map[string]*dromosv1alpha1.PluginStatus{updates.PluginName: status}
		outcome := framework.ResourceWriteOutcome{State: framework.ResourceWriteRejected}

		Expect((&Plugin{}).ObserveResourceWrite(context.Background(), runner, outcome)).To(BeFalse())
		Expect(status.AdditionalInfo).To(Equal(raw))
	})

	It("records a failure without assigning a plugin phase", func() {
		report("130", framework.ResourceWriteRejected)
		Expect(result().State).To(Equal(updates.StateFailed))
		Expect(runner.Status.Plugins[updates.PluginName].Phase).To(BeEmpty())
	})

	DescribeTable("preserves a definitive result when the same count is retried", func(first, retry framework.ResourceWriteState) {
		report("130", first)
		original := result()
		report("130", retry)
		Expect(result()).To(Equal(original))
	},
		Entry("accepted then rejected", framework.ResourceWriteAccepted, framework.ResourceWriteRejected),
		Entry("failed then unconfirmed", framework.ResourceWriteRejected, framework.ResourceWriteUnconfirmed),
	)

	It("reports an unconfirmed write as pending", func() {
		runner.Annotations[constants.AnnotationsBackendWorkloadCounter] = "130"
		outcome := framework.ResourceWriteOutcome{State: framework.ResourceWriteUnconfirmed, Message: "deadline exceeded"}
		Expect((&Plugin{}).ObserveResourceWrite(context.Background(), runner, outcome)).To(BeTrue())
		Expect(result()).To(HaveValue(Equal(updates.Result{
			UpdateCount: 130, State: updates.StatePending, Stage: updates.StageResourceWrite,
			Reason: "WriteOutcomeUnconfirmed", Message: "deadline exceeded",
		})))
	})

	It("advances the successful count if a rejected write succeeds on retry", func() {
		report("120", framework.ResourceWriteAccepted)
		report("130", framework.ResourceWriteRejected)
		Expect(result().SuccessfulResourceWriteUpdateCount).To(HaveValue(Equal(int64(120))))
		report("130", framework.ResourceWriteAccepted)
		Expect(result()).To(HaveValue(Equal(updates.Result{
			UpdateCount: 130, State: updates.StateAccepted, Stage: updates.StageResourceWrite,
			SuccessfulResourceWriteUpdateCount: ptr.To(int64(130)),
		})))
	})

	It("keeps the newer failure when an earlier write is confirmed", func() {
		report("130", framework.ResourceWriteRejected)
		failure := result()
		failure.SuccessfulResourceWriteUpdateCount = ptr.To(int64(120))
		for _, count := range []string{"120", "110"} {
			report(count, framework.ResourceWriteAccepted)
			Expect(result()).To(Equal(failure))
		}
	})
})
