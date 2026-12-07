/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package handlers

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/constants"
	workflow "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/thirdpartyapi/argo/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/workflowprogress"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	monorepocommonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation/field"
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

var _ = Describe("ArgoWorkflowTopOwnerHandler.setWorkflowProgress", func() {
	var (
		c       client.Client
		handler *ArgoWorkflowTopOwnerHandler
		ew      *v1alpha1.ExternalWorkload
		cancel  context.CancelFunc
	)

	// a workflow of a single group, a, whose task, a, runs
	workflowWithMessage := func(labels map[string]string, message string) *workflow.Workflow {
		return &workflow.Workflow{
			ObjectMeta: metav1.ObjectMeta{Name: "wf", Namespace: "team-a", UID: "wf-uid", Labels: labels},
			Spec: workflow.WorkflowSpec{
				Entrypoint: "main",
				Templates: []workflow.Template{
					{Name: "main", DAG: &workflow.DAGTemplate{Tasks: []workflow.DAGTask{{Name: "a", Template: "task-0-a"}}}},
					{Name: "task-0-a", Metadata: workflow.Metadata{Labels: map[string]string{
						constants.WorkflowGroupLabelKey: "a",
						constants.WorkflowTaskLabelKey:  "a",
					}}},
				},
			},
			Status: workflow.WorkflowStatus{
				Phase: workflow.WorkflowRunning,
				Nodes: workflow.Nodes{
					"wf-a": {Name: "wf.a", Type: workflow.NodeTypePod, Phase: workflow.NodeRunning, Message: message},
				},
			},
		}
	}
	nativeLabels := map[string]string{monorepocommonconstants.ConvertedFromNativeLabel: "true"}

	writtenProgress := func() *v1alpha1.WorkflowProgress {
		written := &v1alpha1.ExternalWorkload{}
		Expect(c.Get(context.Background(), client.ObjectKeyFromObject(ew), written)).To(Succeed())
		return written.Status.WorkflowProgress
	}

	failingPatches := func() {
		handler.cachedClient = interceptor.NewClient(c.(client.WithWatch), interceptor.Funcs{
			Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
				return apierrors.NewServiceUnavailable("workflow patch unavailable")
			},
		})
	}

	// the API server rejects a patch of another UID, since the UID is immutable, but the fake client doesn't
	uidCheckingPatches := func() {
		handler.cachedClient = interceptor.NewClient(c.(client.WithWatch), interceptor.Funcs{
			Patch: func(ctx context.Context, cl client.WithWatch, obj client.Object, patch client.Patch,
				opts ...client.PatchOption) error {
				data, err := patch.Data(obj)
				Expect(err).NotTo(HaveOccurred())
				patched := &workflow.Workflow{}
				Expect(json.Unmarshal(data, patched)).To(Succeed())
				stored := &workflow.Workflow{}
				Expect(cl.Get(ctx, client.ObjectKeyFromObject(obj), stored)).To(Succeed())
				if patched.UID != "" && patched.UID != stored.UID {
					return apierrors.NewInvalid(workflow.GroupVersion.WithKind("Workflow").GroupKind(), obj.GetName(),
						field.ErrorList{field.Invalid(field.NewPath("metadata", "uid"), patched.UID, "field is immutable")})
				}
				return cl.Patch(ctx, obj, patch, opts...)
			},
		})
	}

	BeforeEach(func() {
		scheme := runtime.NewScheme()
		Expect(corev1.AddToScheme(scheme)).To(Succeed())
		Expect(v1alpha1.AddToScheme(scheme)).To(Succeed())
		Expect(workflow.AddToScheme(scheme)).To(Succeed())
		ew = &v1alpha1.ExternalWorkload{
			ObjectMeta: metav1.ObjectMeta{Name: "ew-1", Namespace: "team-a", UID: "ew-uid"},
			Spec:       v1alpha1.ExternalWorkloadSpec{OriginalWorkloadUID: "wf-uid"},
		}
		c = fakeclient.NewClientBuilder().WithScheme(scheme).
			WithObjects(ew.DeepCopy(), workflowWithMessage(nativeLabels, "")).
			WithStatusSubresource(&v1alpha1.ExternalWorkload{}).Build()

		progressUpdater := workflowprogress.NewProgressUpdater(c)
		progressUpdater.SetWriteDelay(0)
		var ctx context.Context
		ctx, cancel = context.WithCancel(context.Background())
		go progressUpdater.ExecuteTasks(ctx)
		handler = NewArgoWorkflowTopOwnerHandler(c, progressUpdater)
	})

	AfterEach(func() {
		cancel()
	})

	It("writes the progress of a Run:ai workflow", func() {
		Expect(handler.setWorkflowProgress(context.Background(), workflowWithMessage(nativeLabels, ""), nil, ew)).
			To(Succeed())

		Eventually(writtenProgress).ShouldNot(BeNil())
		Expect(writtenProgress().Entries).To(HaveEach(HaveField("Status", "Running")))
		Expect(writtenProgress().Entries).To(HaveExactElements(
			HaveField("Path", "a"), HaveField("Path", "a(0)"), HaveField("Path", "a(0).a")))
	})

	It("writes no progress for a Workflow submitted as YAML", func() {
		Expect(handler.setWorkflowProgress(context.Background(), workflowWithMessage(nil, ""), nil, ew)).To(Succeed())

		Consistently(writtenProgress, 200*time.Millisecond).Should(BeNil())
	})

	It("terminates a workflow whose progress is over the limit, so that it fails with the reason", func() {
		wf := workflowWithMessage(nativeLabels, strings.Repeat("x", maxWorkflowProgressSize))

		Expect(handler.setWorkflowProgress(context.Background(), wf, nil, ew)).To(Succeed())

		terminated := &workflow.Workflow{}
		Expect(c.Get(context.Background(), client.ObjectKeyFromObject(wf), terminated)).To(Succeed())
		for _, got := range []*workflow.Workflow{terminated, wf} {
			Expect(got.Spec.Shutdown).To(Equal(workflow.ShutdownTerminate))
			Expect(got.Annotations).To(HaveKeyWithValue(constants.WorkflowFailureAnnotationKey, msgWorkflowProgressTooLarge))
		}
		Consistently(writtenProgress, 200*time.Millisecond).Should(BeNil())
	})

	It("doesn't terminate a same-name Workflow that replaced a workflow whose progress is over the limit", func() {
		uidCheckingPatches()
		replacement := workflowWithMessage(nativeLabels, "")
		Expect(c.Delete(context.Background(), replacement)).To(Succeed())
		replacement.UID = "replacement-uid"
		Expect(c.Create(context.Background(), replacement)).To(Succeed())
		wf := workflowWithMessage(nativeLabels, strings.Repeat("x", maxWorkflowProgressSize))

		Expect(handler.setWorkflowProgress(context.Background(), wf, nil, ew)).To(Succeed())

		stored := &workflow.Workflow{}
		Expect(c.Get(context.Background(), client.ObjectKeyFromObject(replacement), stored)).To(Succeed())
		Expect(stored.UID).To(Equal(replacement.UID))
		Expect(stored.Spec.Shutdown).To(BeEmpty())
		Expect(stored.Annotations).NotTo(HaveKey(constants.WorkflowFailureAnnotationKey))
		Consistently(writtenProgress, 200*time.Millisecond).Should(BeNil())
	})

	It("returns the failure to terminate a workflow whose progress is over the limit", func() {
		failingPatches()
		wf := workflowWithMessage(nativeLabels, strings.Repeat("x", maxWorkflowProgressSize))

		err := handler.setWorkflowProgress(context.Background(), wf, nil, ew)

		Expect(apierrors.IsServiceUnavailable(err)).To(BeTrue())
		Expect(wf.Spec.Shutdown).To(BeEmpty())
		Expect(wf.Annotations).NotTo(HaveKey(constants.WorkflowFailureAnnotationKey))
		Consistently(writtenProgress, 200*time.Millisecond).Should(BeNil())
	})

	It("fails the parse before computing the status when it fails to terminate the workflow", func() {
		failingPatches()
		// a flag of a previous reconcile, which computing the status would clear
		ew.Annotations = map[string]string{monorepocommonconstants.EwiStatusAnnotation: "true"}

		err := handler.Parse(context.Background(),
			workflowWithMessage(nativeLabels, strings.Repeat("x", maxWorkflowProgressSize)), ew)

		Expect(apierrors.IsServiceUnavailable(err)).To(BeTrue())
		Expect(ew.Annotations).To(HaveKeyWithValue(monorepocommonconstants.EwiStatusAnnotation, "true"))
	})
})
