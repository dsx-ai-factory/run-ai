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
	const writeDelay = 100 * time.Millisecond
	key := types.NamespacedName{Name: "ew-1", Namespace: "team-a"}

	var (
		c       client.Client
		updater *ProgressUpdater
		patches atomic.Int32
		cancel  context.CancelFunc
	)

	writtenProgress := func() *v1alpha1.WorkflowProgress {
		ew := &v1alpha1.ExternalWorkload{}
		Expect(c.Get(context.Background(), key, ew)).To(Succeed())
		return ew.Status.WorkflowProgress
	}

	start := func(objects ...client.Object) {
		scheme := runtime.NewScheme()
		Expect(v1alpha1.AddToScheme(scheme)).To(Succeed())
		patches.Store(0)
		c = fakeclient.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).
			WithStatusSubresource(&v1alpha1.ExternalWorkload{}).
			WithInterceptorFuncs(interceptor.Funcs{
				SubResourcePatch: func(ctx context.Context, c client.Client, subResourceName string, obj client.Object,
					patch client.Patch, opts ...client.SubResourcePatchOption) error {
					patches.Add(1)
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
		start(&v1alpha1.ExternalWorkload{ObjectMeta: metav1.ObjectMeta{Name: key.Name, Namespace: key.Namespace}})

		updater.Update(key, progress("Pending"))
		updater.Update(key, progress("Running"))

		Eventually(writtenProgress).Should(Equal(&v1alpha1.WorkflowProgress{Entries: progress("Running")}))
		Consistently(patches.Load, 3*writeDelay).Should(Equal(int32(1)))
	})

	It("drops a progress that was canceled before it was written", func() {
		start(&v1alpha1.ExternalWorkload{ObjectMeta: metav1.ObjectMeta{Name: key.Name, Namespace: key.Namespace}})

		updater.Update(key, progress("Running"))
		updater.Cancel(key)

		Consistently(patches.Load, 3*writeDelay).Should(BeZero())
		Expect(writtenProgress()).To(BeNil())
	})

	It("drops the progress of an ExternalWorkload that was deleted", func() {
		start()

		updater.Update(key, progress("Running"))

		Eventually(func() int {
			updater.mutex.Lock()
			defer updater.mutex.Unlock()
			return len(updater.pending)
		}).Should(BeZero())
		Expect(patches.Load()).To(Equal(int32(1)))
	})
})
