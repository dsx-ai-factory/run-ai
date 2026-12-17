/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package handlers

import (
	"context"

	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	workflow "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/thirdpartyapi/argo/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	monorepocommonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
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
