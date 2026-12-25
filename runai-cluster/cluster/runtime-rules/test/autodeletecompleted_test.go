/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/runtime-rules/pkg/controllers"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/runtime-rules/pkg/kubeConfig"
	repoconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	apiruntime "k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakerunaiclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

func sleepToLetControllerHandleEvent() {
	time.Sleep(200 * time.Millisecond)
}

var _ = Describe("runtime-rules AutoDeleteCompleted controller — WorkloadRunner", Ordered, func() {
	var (
		ctx, cancel = context.WithCancel(context.TODO())
		stopper     chan struct{}
		k8sClient   client.WithWatch
	)

	// buildRunnerWithChild builds a WorkloadRunner whose Spec.Template embeds a
	// uniquely-named wrapped Job manifest stamped with the given labels and
	// annotations — where the runtime-rules reads cast/workloadKind and auto-delete/GPU
	// metadata from. It also returns the materialized child Job (same name) so the
	// test can seed it for owner-ref cascade realism. completionTime (when non-nil)
	// is written as the run.ai/completion-time annotation the converter reads off
	// the runner.
	buildRunnerWithChild := func(name string, phase dromosv1alpha1.WorkloadRunnerPhase, completionTime *time.Time,
		templateLabels, templateAnnotations map[string]string) (*dromosv1alpha1.WorkloadRunner, *unstructured.Unstructured) {
		childName := name + "-job"
		runner := BuildWorkloadRunner(testNamespaceName, name, phase)
		runner.Spec.Template = apiruntime.RawExtension{Raw: buildJobTemplateRaw(childName, templateLabels, templateAnnotations)}
		if completionTime != nil {
			runner.Annotations = map[string]string{constants.CompletionTimeAnnotation: completionTime.UTC().Format(time.RFC3339)}
		}

		child := &unstructured.Unstructured{}
		child.SetAPIVersion("batch/v1")
		child.SetKind("Job")
		child.SetName(childName)
		child.SetNamespace(testNamespaceName)
		if templateAnnotations != nil {
			child.SetAnnotations(templateAnnotations)
		}
		return runner, child
	}

	// buildCastRunnerWithChild is the in-scope (v1-cast, Training) shorthand.
	buildCastRunnerWithChild := func(name string, phase dromosv1alpha1.WorkloadRunnerPhase, completionTime *time.Time, templateAnnotations map[string]string) (*dromosv1alpha1.WorkloadRunner, *unstructured.Unstructured) {
		return buildRunnerWithChild(name, phase, completionTime, labelsForCastRunner("Training"), templateAnnotations)
	}

	runnerExists := func(name string) bool {
		_, err := kubeConfig.GetWLR(ctx, k8sClient, testNamespaceName, name)
		return err == nil
	}

	BeforeAll(func() {
		ns := BuildNamespace(testNamespaceName, map[string]string{RunaiQueueLabel: testProjectName})
		projects := BuildProjectFixtures(testProjectName, testNamespaceName, 5, 5)

		scheme := initSchemaWithRunner()
		k8sClient = fakerunaiclient.NewClientBuilder().WithScheme(scheme).WithObjects(append(projects, ns)...).Build()

		stopper = make(chan struct{})
		// KindWorkloadRunner present in supportedJobKinds so the controller watches WorkloadRunners.
		autoDeleteCompletedController := controllers.NewAutoDeleteCompletedController(ctx, k8sClient, record.NewFakeRecorder(10),
			map[string]client.Object{constants.KindWorkloadRunner: &dromosv1alpha1.WorkloadRunner{}})
		go autoDeleteCompletedController.Start(ctx, stopper)

		time.Sleep(1 * time.Second)
	})

	AfterAll(func() {
		cancel()
		close(stopper)
	})

	It("auto-delete = 0, Completed: runner is deleted promptly (child cascades via owner-ref)", func() {
		now := time.Now()
		runner, child := buildCastRunnerWithChild("ad-completed", dromosv1alpha1.WorkloadRunnerPhaseCompleted, &now,
			map[string]string{constants.AutoDeletionTimeAfterCompletionAnnotation: "0"})
		Expect(k8sClient.Create(ctx, child)).To(Succeed())
		Expect(k8sClient.Create(ctx, runner)).To(Succeed())

		sleepToLetControllerHandleEvent()
		Expect(runnerExists("ad-completed")).To(BeFalse())
	})

	It("Failed is treated like Completed (delay 0 → immediate delete)", func() {
		now := time.Now()
		runner, child := buildCastRunnerWithChild("ad-failed", dromosv1alpha1.WorkloadRunnerPhaseFailed, &now,
			map[string]string{constants.AutoDeletionTimeAfterCompletionAnnotation: "0"})
		Expect(k8sClient.Create(ctx, child)).To(Succeed())
		Expect(k8sClient.Create(ctx, runner)).To(Succeed())

		sleepToLetControllerHandleEvent()
		Expect(runnerExists("ad-failed")).To(BeFalse())
	})

	It("auto-delete > 0: survives until the delay elapses, then is deleted", func() {
		now := time.Now()
		runner, child := buildCastRunnerWithChild("ad-delayed", dromosv1alpha1.WorkloadRunnerPhaseCompleted, &now,
			map[string]string{constants.AutoDeletionTimeAfterCompletionAnnotation: "2"})
		Expect(k8sClient.Create(ctx, child)).To(Succeed())
		Expect(k8sClient.Create(ctx, runner)).To(Succeed())

		time.Sleep(1 * time.Second)
		Expect(runnerExists("ad-delayed")).To(BeTrue())

		time.Sleep(1 * time.Second)
		sleepToLetControllerHandleEvent()
		Expect(runnerExists("ad-delayed")).To(BeFalse())
	})

	It("unset auto-delete annotation: runner is never deleted (legacy unset parity)", func() {
		now := time.Now()
		runner, child := buildCastRunnerWithChild("ad-unset", dromosv1alpha1.WorkloadRunnerPhaseCompleted, &now, nil)
		Expect(k8sClient.Create(ctx, child)).To(Succeed())
		Expect(k8sClient.Create(ctx, runner)).To(Succeed())

		time.Sleep(1 * time.Second)
		sleepToLetControllerHandleEvent()
		Expect(runnerExists("ad-unset")).To(BeTrue())
	})

	It("Suspended runner is never auto-deleted, even with a stale completion-time annotation", func() {
		now := time.Now()
		runner, child := buildCastRunnerWithChild("ad-suspended", dromosv1alpha1.WorkloadRunnerPhaseSuspended, &now,
			map[string]string{constants.AutoDeletionTimeAfterCompletionAnnotation: "0"})
		Expect(k8sClient.Create(ctx, child)).To(Succeed())
		Expect(k8sClient.Create(ctx, runner)).To(Succeed())

		time.Sleep(1 * time.Second)
		sleepToLetControllerHandleEvent()
		Expect(runnerExists("ad-suspended")).To(BeTrue())
	})

	It("non-cast runner is never auto-deleted (scope gate consistent with the time-limit path)", func() {
		now := time.Now()
		// Template labels without the v1-cast marker — this runner is out of scope.
		nonCastLabels := labelsForCastRunner("Training")
		delete(nonCastLabels, repoconstants.ConvertedFromNativeLabel)
		runner, child := buildRunnerWithChild("ad-noncast", dromosv1alpha1.WorkloadRunnerPhaseCompleted, &now,
			nonCastLabels, map[string]string{constants.AutoDeletionTimeAfterCompletionAnnotation: "0"})
		Expect(k8sClient.Create(ctx, child)).To(Succeed())
		Expect(k8sClient.Create(ctx, runner)).To(Succeed())

		time.Sleep(1 * time.Second)
		sleepToLetControllerHandleEvent()
		Expect(runnerExists("ad-noncast")).To(BeTrue())
	})
})

var _ = Describe("runtime-rules AutoDeleteCompleted controller — delete failures", func() {
	startControllerWithDeleteErr := func(deleteErr func(obj client.Object) error) (
		context.Context,
		client.WithWatch,
		*record.FakeRecorder,
		*atomic.Int32,
		func(),
	) {
		ctx, cancel := context.WithCancel(context.Background())
		stopper := make(chan struct{})
		stopped := make(chan struct{})
		cleanup := func() {
			close(stopper)
			<-stopped
			cancel()
		}

		ns := BuildNamespace(testNamespaceName, map[string]string{RunaiQueueLabel: testProjectName})
		projects := BuildProjectFixtures(testProjectName, testNamespaceName, 5, 5)
		scheme := initSchemaWithRunner()

		watchStarted := make(chan struct{})
		var markWatchStarted sync.Once
		var deleteCalls atomic.Int32
		c := fakerunaiclient.NewClientBuilder().
			WithScheme(scheme).
			WithObjects(append(projects, ns)...).
			WithInterceptorFuncs(interceptor.Funcs{
				Watch: func(ctx context.Context, cl client.WithWatch, list client.ObjectList, opts ...client.ListOption) (watch.Interface, error) {
					w, err := cl.Watch(ctx, list, opts...)
					if _, ok := list.(*dromosv1alpha1.WorkloadRunnerList); err == nil && ok {
						markWatchStarted.Do(func() { close(watchStarted) })
					}
					return w, err
				},
				Delete: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
					if _, ok := obj.(*dromosv1alpha1.WorkloadRunner); !ok {
						return cl.Delete(ctx, obj, opts...)
					}
					deleteCalls.Add(1)
					return deleteErr(obj)
				},
			}).
			Build()

		recorder := record.NewFakeRecorder(10)
		controller := controllers.NewAutoDeleteCompletedController(ctx, c, recorder,
			map[string]client.Object{constants.KindWorkloadRunner: &dromosv1alpha1.WorkloadRunner{}})
		go func() {
			defer close(stopped)
			controller.Start(ctx, stopper)
		}()
		Eventually(watchStarted, 3*time.Second).Should(BeClosed())

		return ctx, c, recorder, &deleteCalls, cleanup
	}

	buildCompletedCastRunner := func(name string) *dromosv1alpha1.WorkloadRunner {
		now := time.Now()
		runner := BuildWorkloadRunner(testNamespaceName, name, dromosv1alpha1.WorkloadRunnerPhaseCompleted)
		runner.Spec.Template = apiruntime.RawExtension{
			Raw: buildJobTemplateRaw(name+"-job", labelsForCastRunner("Training"),
				map[string]string{constants.AutoDeletionTimeAfterCompletionAnnotation: "0"}),
		}
		runner.Annotations = map[string]string{constants.CompletionTimeAnnotation: now.UTC().Format(time.RFC3339)}
		return runner
	}

	It("records a Warning AutoDeleteFailed event with the error text when Delete fails", func() {
		deleteErr := apierrors.NewForbidden(
			schema.GroupResource{Group: "run.ai", Resource: "workloadrunners"},
			"ad-delete-err",
			errors.New("webhook denied deletion"),
		)
		ctx, c, recorder, deleteCalls, cleanup := startControllerWithDeleteErr(func(obj client.Object) error {
			return deleteErr
		})
		defer cleanup()

		runner := buildCompletedCastRunner("ad-delete-err")
		Expect(c.Create(ctx, runner)).To(Succeed())

		var event string
		Eventually(recorder.Events, 3*time.Second).Should(Receive(&event))
		Expect(event).To(HavePrefix(corev1.EventTypeWarning + " AutoDeleteFailed auto-delete failed: "))
		Expect(event).To(ContainSubstring(deleteErr.Error()))
		Expect(deleteCalls.Load()).To(BeNumerically(">=", 1))

		_, err := kubeConfig.GetWLR(ctx, c, testNamespaceName, "ad-delete-err")
		Expect(err).NotTo(HaveOccurred())
	})

	It("does not record a failure event when Delete returns NotFound", func() {
		ctx, c, recorder, deleteCalls, cleanup := startControllerWithDeleteErr(func(obj client.Object) error {
			return apierrors.NewNotFound(
				schema.GroupResource{Group: "run.ai", Resource: "workloadrunners"},
				obj.GetName(),
			)
		})
		defer cleanup()

		runner := buildCompletedCastRunner("ad-delete-notfound")
		Expect(c.Create(ctx, runner)).To(Succeed())

		Eventually(func() int32 { return deleteCalls.Load() }, 3*time.Second).Should(BeNumerically(">=", 1))
		Consistently(recorder.Events, 300*time.Millisecond).ShouldNot(Receive())
	})
})
