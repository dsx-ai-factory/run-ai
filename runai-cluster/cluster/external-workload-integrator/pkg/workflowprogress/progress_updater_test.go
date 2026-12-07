/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflowprogress

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

func TestWorkflowProgress(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Workflow Progress Suite")
}

func progress(status string) []v1alpha1.WorkflowProgressEntry {
	return []v1alpha1.WorkflowProgressEntry{{Path: "a", Type: v1alpha1.WorkflowProgressEntryGroup, Name: "a", Status: status}}
}

var _ = Describe("ProgressUpdater", func() {
	const (
		writeDelay                 = 100 * time.Millisecond
		workflowUID      types.UID = "workflow-1"
		otherWorkflowUID types.UID = "workflow-2"
	)
	key := types.NamespacedName{Name: "ew-1", Namespace: "team-a"}

	var (
		c              client.Client
		updater        *ProgressUpdater
		patches        atomic.Int32
		failing        atomic.Bool
		replaceOnPatch atomic.Bool
		cancel         context.CancelFunc
	)

	externalWorkloadOf := func(workflowUID types.UID) *v1alpha1.ExternalWorkload {
		return &v1alpha1.ExternalWorkload{
			ObjectMeta: metav1.ObjectMeta{Name: key.Name, Namespace: key.Namespace, UID: "ew-of-" + workflowUID},
			Spec:       v1alpha1.ExternalWorkloadSpec{OriginalWorkloadUID: workflowUID},
		}
	}

	writtenProgress := func() *v1alpha1.WorkflowProgress {
		ew := &v1alpha1.ExternalWorkload{}
		Expect(c.Get(context.Background(), key, ew)).To(Succeed())
		return ew.Status.WorkflowProgress
	}

	pendingProgresses := func() int {
		updater.mutex.Lock()
		defer updater.mutex.Unlock()
		return len(updater.pending)
	}

	start := func(objects ...client.Object) {
		scheme := runtime.NewScheme()
		Expect(v1alpha1.AddToScheme(scheme)).To(Succeed())
		patches.Store(0)
		failing.Store(false)
		replaceOnPatch.Store(false)
		c = fakeclient.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).
			WithStatusSubresource(&v1alpha1.ExternalWorkload{}).
			WithInterceptorFuncs(interceptor.Funcs{
				SubResourcePatch: func(ctx context.Context, c client.Client, subResourceName string, obj client.Object,
					patch client.Patch, opts ...client.SubResourcePatchOption) error {
					patches.Add(1)
					if failing.Load() {
						return apierrors.NewServiceUnavailable("status patch unavailable")
					}
					if replaceOnPatch.CompareAndSwap(true, false) {
						if err := c.Delete(ctx, externalWorkloadOf(workflowUID)); err != nil {
							return err
						}
						if err := c.Create(ctx, externalWorkloadOf(otherWorkflowUID)); err != nil {
							return err
						}
					}
					return c.SubResource(subResourceName).Patch(ctx, obj, patch, opts...)
				},
			}).Build()
		updater = NewProgressUpdater(c)
		updater.SetWriteDelay(writeDelay)
		var ctx context.Context
		ctx, cancel = context.WithCancel(context.Background())
		go updater.ExecuteTasks(ctx)
	}

	AfterEach(func() {
		cancel()
	})

	It("writes the latest progress once, a while after the first change", func() {
		start(externalWorkloadOf(workflowUID))

		updater.Update(externalWorkloadOf(workflowUID), workflowUID, progress("Pending"))
		updater.Update(externalWorkloadOf(workflowUID), workflowUID, progress("Running"))

		Eventually(writtenProgress).Should(Equal(&v1alpha1.WorkflowProgress{Entries: progress("Running")}))
		Consistently(patches.Load, 3*writeDelay).Should(Equal(int32(1)))
	})

	It("drops a progress that was canceled before it was written", func() {
		start(externalWorkloadOf(workflowUID))

		updater.Update(externalWorkloadOf(workflowUID), workflowUID, progress("Running"))
		updater.Cancel(key)

		Consistently(patches.Load, 3*writeDelay).Should(BeZero())
		Expect(writtenProgress()).To(BeNil())
	})

	It("drops the progress of an ExternalWorkload that was deleted", func() {
		start()

		updater.Update(externalWorkloadOf(workflowUID), workflowUID, progress("Running"))

		Eventually(pendingProgresses).Should(BeZero())
		Expect(patches.Load()).To(BeZero())
	})

	It("writes the progress of a new workflow once its ExternalWorkload is created, however long the creation takes",
		func() {
			start()
			notCreated := externalWorkloadOf(workflowUID)
			notCreated.UID = ""

			updater.Update(notCreated, workflowUID, progress("Running"))

			Consistently(patches.Load, 3*writeDelay).Should(BeZero())
			Expect(pendingProgresses()).To(Equal(1))
			Expect(c.Create(context.Background(), externalWorkloadOf(workflowUID))).To(Succeed())
			updater.Created(key)
			Eventually(writtenProgress).Should(Equal(&v1alpha1.WorkflowProgress{Entries: progress("Running")}))
		})

	It("drops the progress of a workflow whose ExternalWorkload is of another workflow", func() {
		start(externalWorkloadOf(otherWorkflowUID))

		updater.Update(externalWorkloadOf(workflowUID), workflowUID, progress("Running"))

		Eventually(pendingProgresses).Should(BeZero())
		Expect(patches.Load()).To(BeZero())
		Expect(writtenProgress()).To(BeNil())
	})

	It("doesn't write the progress to an ExternalWorkload that replaced the workflow's during the write", func() {
		start(externalWorkloadOf(workflowUID))
		// the fake client gives each created object the same resource version, which the API server never reuses
		original := &v1alpha1.ExternalWorkload{}
		Expect(c.Get(context.Background(), key, original)).To(Succeed())
		original.Labels = map[string]string{"changed": "true"}
		Expect(c.Update(context.Background(), original)).To(Succeed())
		replaceOnPatch.Store(true)

		updater.Update(externalWorkloadOf(workflowUID), workflowUID, progress("Running"))

		Eventually(pendingProgresses).Should(BeZero())
		Expect(patches.Load()).To(Equal(int32(1)))
		replacement := &v1alpha1.ExternalWorkload{}
		Expect(c.Get(context.Background(), key, replacement)).To(Succeed())
		Expect(replacement.Spec.OriginalWorkloadUID).To(Equal(otherWorkflowUID))
		Expect(replacement.Status.WorkflowProgress).To(BeNil())
	})

	It("keeps retrying a progress that failed to be written in all the retry attempts", func() {
		start(externalWorkloadOf(workflowUID))
		updater.retryDelay = writeDelay
		failing.Store(true)

		updater.Update(externalWorkloadOf(workflowUID), workflowUID, progress("Running"))

		// the first write, its retries until the attempts run out, and the first retry after the delay
		Eventually(patches.Load, 5*time.Second).Should(BeNumerically(">=", taskHandlingMaxRetryAttempts+3))
		failing.Store(false)
		Eventually(writtenProgress).Should(Equal(&v1alpha1.WorkflowProgress{Entries: progress("Running")}))
	})
})
