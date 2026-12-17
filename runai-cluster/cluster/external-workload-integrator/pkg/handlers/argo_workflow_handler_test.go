/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package handlers

import (
	"context"
	"errors"

	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/constants"
	workflow "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/thirdpartyapi/argo/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	monorepocommonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

var _ = Describe("ArgoWorkflowTopOwnerHandler.setRunaiWorkflowStatus", func() {
	var (
		scheme *runtime.Scheme
		ew     *v1alpha1.ExternalWorkload
	)

	// Argo runs the Workflow but no task has started, so the computed phase is Creating while Argo's is Running.
	runningWorkflow := func(labels map[string]string) *workflow.Workflow {
		return &workflow.Workflow{
			ObjectMeta: metav1.ObjectMeta{Name: "wf", Namespace: "team-a", Labels: labels},
			Status:     workflow.WorkflowStatus{Phase: workflow.WorkflowRunning},
		}
	}
	nativeLabels := map[string]string{monorepocommonconstants.ConvertedFromNativeLabel: "true"}

	BeforeEach(func() {
		scheme = runtime.NewScheme()
		Expect(dromosv1alpha1.AddToScheme(scheme)).To(Succeed())

		// A stale flag from a previous reconcile, which must be cleared whenever the phase isn't computed.
		ew = &v1alpha1.ExternalWorkload{ObjectMeta: metav1.ObjectMeta{
			Name:        "ew-1",
			Namespace:   "team-a",
			Labels:      map[string]string{monorepocommonconstants.WorkloadRunnerNameLabel: "wlr-1"},
			Annotations: map[string]string{monorepocommonconstants.EwiStatusAnnotation: "true"},
		}}
		ew.Status.ObservedStatus.Phase = v1alpha1.ExWRunningPhase
	})

	It("computes the phase of a Run:ai workflow and sets ewi-status", func() {
		wlr := &dromosv1alpha1.WorkloadRunner{ObjectMeta: metav1.ObjectMeta{Name: "wlr-1", Namespace: "team-a"}}
		c := fakeclient.NewClientBuilder().WithScheme(scheme).WithObjects(wlr).Build()

		handler := &ArgoWorkflowTopOwnerHandler{cachedClient: c}
		handler.setRunaiWorkflowStatus(context.Background(), runningWorkflow(nativeLabels), nil, ew)

		Expect(ew.Annotations).To(HaveKeyWithValue(monorepocommonconstants.EwiStatusAnnotation, "true"))
		Expect(ew.Status.ObservedStatus.Phase).To(Equal(v1alpha1.ExWCreatingPhase))
	})

	It("keeps Argo's phase of a Workflow submitted as YAML and clears ewi-status", func() {
		c := fakeclient.NewClientBuilder().WithScheme(scheme).Build()

		handler := &ArgoWorkflowTopOwnerHandler{cachedClient: c}
		handler.setRunaiWorkflowStatus(context.Background(), runningWorkflow(nil), nil, ew)

		Expect(ew.Annotations).NotTo(HaveKey(monorepocommonconstants.EwiStatusAnnotation))
		Expect(ew.Status.ObservedStatus.Phase).To(Equal(v1alpha1.ExWRunningPhase))
	})

	It("keeps Argo's phase and clears ewi-status on a WorkloadRunner fetch error", func() {
		c := fakeclient.NewClientBuilder().WithScheme(scheme).WithInterceptorFuncs(interceptor.Funcs{
			Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
				return apierrors.NewServiceUnavailable("workloadrunner get unavailable")
			},
		}).Build()

		handler := &ArgoWorkflowTopOwnerHandler{cachedClient: c}
		handler.setRunaiWorkflowStatus(context.Background(), runningWorkflow(nativeLabels), nil, ew)

		Expect(ew.Annotations).NotTo(HaveKey(monorepocommonconstants.EwiStatusAnnotation))
		Expect(ew.Status.ObservedStatus.Phase).To(Equal(v1alpha1.ExWRunningPhase))
	})
})

var _ = Describe("ArgoWorkflowTopOwnerHandler.recordEvictions", func() {
	const preemptedMessage = "Pod team-a/wf-a was preempted by higher priority workload team-a/serve"
	ctx := context.Background()
	nativeLabels := map[string]string{monorepocommonconstants.ConvertedFromNativeLabel: "true"}
	evicted := corev1.PodCondition{
		Type:    corev1.DisruptionTarget,
		Status:  corev1.ConditionTrue,
		Reason:  corev1.PodReasonPreemptionByScheduler,
		Message: preemptedMessage,
	}
	// the kubelet marks a pod that it evicts, as on node pressure, with the same condition but another reason
	evictedByKubelet := corev1.PodCondition{
		Type:   corev1.DisruptionTarget,
		Status: corev1.ConditionTrue,
		Reason: corev1.PodReasonTerminationByKubelet,
	}

	pod := func(nodeId string, conditions ...corev1.PodCondition) corev1.Pod {
		return corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{constants.ArgoNodeIdAnnotationKey: nodeId}},
			Status:     corev1.PodStatus{Conditions: conditions},
		}
	}

	// storedWorkflow stores a Workflow and returns it as the cache gives it to the handler.
	storedWorkflow := func(labels map[string]string, evictions string) (client.WithWatch, *unstructured.Unstructured) {
		object := &unstructured.Unstructured{}
		object.SetGroupVersionKind(workflow.GroupVersion.WithKind("Workflow"))
		object.SetName("wf")
		object.SetNamespace("team-a")
		object.SetLabels(labels)
		if evictions != "" {
			object.SetAnnotations(map[string]string{monorepocommonconstants.WorkflowEvictionsAnnotation: evictions})
		}
		c := fakeclient.NewClientBuilder().WithObjects(object).Build()
		Expect(c.Get(ctx, client.ObjectKeyFromObject(object), object)).To(Succeed())
		return c, object
	}

	storedEvictions := func(c client.Client, object *unstructured.Unstructured) string {
		stored := object.DeepCopy()
		Expect(c.Get(ctx, client.ObjectKeyFromObject(object), stored)).To(Succeed())
		return stored.GetAnnotations()[monorepocommonconstants.WorkflowEvictionsAnnotation]
	}

	It("records the scheduler's message of each pod that it evicted by the pod's node, and keeps the recorded ones", func() {
		c, object := storedWorkflow(nativeLabels, `{"a-0":"earlier"}`)

		handler := &ArgoWorkflowTopOwnerHandler{cachedClient: c}
		annotations, err := handler.recordEvictions(ctx, object,
			[]corev1.Pod{pod("a-0", evicted), pod("a-1", evicted), pod("b-0", evictedByKubelet), pod("c-0")})

		Expect(err).NotTo(HaveOccurred())
		expected := `{"a-0":"earlier","a-1":"` + preemptedMessage + `"}`
		Expect(storedEvictions(c, object)).To(MatchJSON(expected))
		// the status of this reconcile is computed with the new eviction
		Expect(annotations[monorepocommonconstants.WorkflowEvictionsAnnotation]).To(MatchJSON(expected))
	})

	It("leaves a Workflow submitted as YAML as it is", func() {
		c, object := storedWorkflow(nil, "")

		handler := &ArgoWorkflowTopOwnerHandler{cachedClient: c}
		annotations, err := handler.recordEvictions(ctx, object, []corev1.Pod{pod("a-0", evicted)})

		Expect(err).NotTo(HaveOccurred())
		Expect(annotations).To(BeNil())
		Expect(storedEvictions(c, object)).To(BeEmpty())
	})

	It("merges the evictions into a Workflow that changed since the cache read it, without dropping its evictions", func() {
		c, object := storedWorkflow(nativeLabels, "")
		recorded := object.DeepCopy()
		recorded.SetAnnotations(map[string]string{monorepocommonconstants.WorkflowEvictionsAnnotation: `{"a-0":"earlier"}`})
		Expect(c.Update(ctx, recorded)).To(Succeed())

		handler := &ArgoWorkflowTopOwnerHandler{cachedClient: c}
		annotations, err := handler.recordEvictions(ctx, object, []corev1.Pod{pod("a-1", evicted)})

		Expect(err).NotTo(HaveOccurred())
		expected := `{"a-0":"earlier","a-1":"` + preemptedMessage + `"}`
		Expect(storedEvictions(c, object)).To(MatchJSON(expected))
		Expect(annotations[monorepocommonconstants.WorkflowEvictionsAnnotation]).To(MatchJSON(expected))
	})

	It("returns the evictions of a Workflow in which another writer recorded the same eviction since the cache read it", func() {
		c, object := storedWorkflow(nativeLabels, "")
		recorded := object.DeepCopy()
		recorded.SetAnnotations(map[string]string{
			monorepocommonconstants.WorkflowEvictionsAnnotation: `{"a-1":"` + preemptedMessage + `"}`,
		})
		Expect(c.Update(ctx, recorded)).To(Succeed())

		handler := &ArgoWorkflowTopOwnerHandler{cachedClient: c}
		annotations, err := handler.recordEvictions(ctx, object, []corev1.Pod{pod("a-1", evicted)})

		Expect(err).NotTo(HaveOccurred())
		expected := `{"a-1":"` + preemptedMessage + `"}`
		Expect(storedEvictions(c, object)).To(MatchJSON(expected))
		// the status of this reconcile is computed with the eviction, though this reconcile's Workflow misses it
		Expect(annotations[monorepocommonconstants.WorkflowEvictionsAnnotation]).To(MatchJSON(expected))
	})

	It("records an eviction into evictions that are JSON's null", func() {
		c, object := storedWorkflow(nativeLabels, "null")

		handler := &ArgoWorkflowTopOwnerHandler{cachedClient: c}
		_, err := handler.recordEvictions(ctx, object, []corev1.Pod{pod("a-0", evicted)})

		Expect(err).NotTo(HaveOccurred())
		Expect(storedEvictions(c, object)).To(MatchJSON(`{"a-0":"` + preemptedMessage + `"}`))
	})

	It("records the eviction of a deleted pod from the pod's last state", func() {
		c, object := storedWorkflow(nativeLabels, "")
		deleted := pod("a-0", evicted)

		handler := &ArgoWorkflowTopOwnerHandler{cachedClient: c}

		Expect(handler.HandleDeletedOwnedObject(ctx, object, &deleted)).To(Succeed())
		Expect(storedEvictions(c, object)).To(MatchJSON(`{"a-0":"` + preemptedMessage + `"}`))
	})

	It("returns the failure to record the eviction of a deleted pod, so that the delete event is retried", func() {
		c, object := storedWorkflow(nativeLabels, "")
		// a Workflow that keeps changing between the cache's reads and the patches
		conflicting := interceptor.NewClient(c, interceptor.Funcs{
			Patch: func(_ context.Context, _ client.WithWatch, _ client.Object, _ client.Patch,
				_ ...client.PatchOption) error {
				return apierrors.NewConflict(workflow.GroupVersion.WithResource("workflows").GroupResource(), "wf",
					errors.New("the object has been modified"))
			},
		})
		deleted := pod("a-0", evicted)

		handler := &ArgoWorkflowTopOwnerHandler{cachedClient: conflicting}

		Expect(apierrors.IsConflict(handler.HandleDeletedOwnedObject(ctx, object, &deleted))).To(BeTrue())
		Expect(storedEvictions(c, object)).To(BeEmpty())
	})
})
