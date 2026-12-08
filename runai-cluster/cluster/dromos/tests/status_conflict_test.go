/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controller

import (
	"context"
	"sync/atomic"

	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/controller"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/plugin/framework"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/test"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
)

var _ = DescribeTable("WorkloadRunner status conflicts", Serial, func(name string, replace bool) {
	managerCtx, cancelManager := context.WithCancel(ctx)
	mgr, err := ctrl.NewManager(cfg, ctrl.Options{
		Scheme:        scheme.Scheme,
		Metrics:       metricsserver.Options{BindAddress: "0"},
		WebhookServer: webhook.NewServer(webhook.Options{CertDir: webhookCertDir, Port: webhookPort}),
	})
	Expect(err).NotTo(HaveOccurred())
	apiClient, err := client.NewWithWatch(cfg, client.Options{Scheme: scheme.Scheme})
	Expect(err).NotTo(HaveOccurred())

	// Pause only the first status patch. The test sends the real patch to the API
	// server and inspects the stored status before letting the controller retry.
	type pendingWrite struct {
		apply     func() error
		result    chan error
		condition *metav1.Condition
	}
	writes := make(chan pendingWrite, 1)
	var intercepted atomic.Bool
	controllerClient := interceptor.NewClient(apiClient, interceptor.Funcs{
		SubResourcePatch: func(ctx context.Context, c client.Client, subresource string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
			apply := func() error { return c.SubResource(subresource).Patch(ctx, obj, patch, opts...) }
			runner, ok := obj.(*dromosv1alpha1.WorkloadRunner)
			if !ok || subresource != "status" || runner.Name != name || !intercepted.CompareAndSwap(false, true) {
				return apply()
			}
			result := make(chan error, 1)
			writes <- pendingWrite{apply: apply, result: result, condition: meta.FindStatusCondition(runner.Status.Conditions, dromosv1alpha1.LastReconcileSucceeded)}
			select {
			case err := <-result:
				return err
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	})
	fw := framework.NewFramework(framework.NewRegistry(), nil)
	reconciler := controller.NewWorkloadRunnerController(controllerClient, fw, mgr.GetEventRecorderFor(name)).WithName(name)
	Expect(reconciler.SetupWithManager(managerCtx, mgr)).To(Succeed())
	setupWebhooks(fw, apiClient, managerCtx, mgr)
	done := make(chan error, 1)
	go func() { done <- mgr.Start(managerCtx) }()
	DeferCleanup(func() {
		cancelManager()
		Eventually(done, timeout).Should(Receive(BeNil()))
		deleteAllTestResources(ctx, apiClient)
	})
	waitForSetupToComplete(mgr.GetClient(), managerCtx, webhookPort)
	createKartaWithStatus(ctx, apiClient, newKartaWithValidStatus(test.NewValidJobSetKarta()))

	newRunner := func(childName string) *dromosv1alpha1.WorkloadRunner {
		return &dromosv1alpha1.WorkloadRunner{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec: dromosv1alpha1.WorkloadRunnerSpec{
				Template: marshalRawExtension(test.NewJobSetBuilder(childName, "default").WithDefault().Build()),
			},
		}
	}
	original := newRunner(name)
	Expect(apiClient.Create(ctx, original)).To(Succeed())
	var write pendingWrite
	Eventually(writes, timeout).Should(Receive(&write))
	Expect(write.condition).NotTo(BeNil())
	Expect(write.condition.Status).To(Equal(metav1.ConditionTrue))
	Expect(write.condition.ObservedGeneration).To(Equal(original.Generation))

	current := original.DeepCopy()
	if replace {
		Expect(apiClient.Delete(ctx, original)).To(Succeed())
		current = newRunner(name + "-replacement")
		Expect(apiClient.Create(ctx, current)).To(Succeed())
		Expect(current.UID).NotTo(Equal(original.UID))
	} else {
		current.Annotations = map[string]string{"another-writer": "preserved"}
		Expect(apiClient.Update(ctx, current)).To(Succeed())
		Expect(current.UID).To(Equal(original.UID))
	}
	Expect(current.Generation).To(Equal(original.Generation))
	writeErr := write.apply()
	key := client.ObjectKeyFromObject(current)
	stored := &dromosv1alpha1.WorkloadRunner{}
	Expect(apiClient.Get(ctx, key, stored)).To(Succeed())
	Expect(apierrors.IsConflict(writeErr)).To(BeTrue(), "stale patch returned %v, stored conditions: %v", writeErr, stored.Status.Conditions)
	Expect(stored.Status.Conditions).To(BeEmpty())
	write.result <- writeErr

	Eventually(func(g Gomega) {
		g.Expect(apiClient.Get(ctx, key, stored)).To(Succeed())
		g.Expect(stored.UID).To(Equal(current.UID))
		g.Expect(stored.Annotations).To(Equal(current.Annotations))
		condition := meta.FindStatusCondition(stored.Status.Conditions, dromosv1alpha1.LastReconcileSucceeded)
		g.Expect(condition).NotTo(BeNil())
		g.Expect(condition.Status).To(Equal(metav1.ConditionTrue))
		g.Expect(condition.ObservedGeneration).To(Equal(current.Generation))
	}, timeout, interval).Should(Succeed())
},
	Entry("rejects an old success after deletion and recreation under the same name", "status-replacement", true),
	Entry("reconciles again after a concurrent annotation write to the same runner", "status-concurrent-write", false),
)
