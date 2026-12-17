/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package externalworkloads

import (
	"context"
	"errors"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/supportedhandlers"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/utils"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakeclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// deletedObjectsHandler is the handler of a top owner that needs the last state of its deleted owned objects.
type deletedObjectsHandler struct {
	topOwner client.Object
	err      error

	handledTopOwners []string
	handledDeleted   []client.Object
}

func (h *deletedObjectsHandler) Parse(context.Context, client.Object, *v1alpha1.ExternalWorkload) error {
	return nil
}

func (h *deletedObjectsHandler) GetObject(context.Context, string, string) (client.Object, error) {
	return h.topOwner, nil
}

func (h *deletedObjectsHandler) HandleDeletedOwnedObject(_ context.Context, topOwner client.Object,
	deletedObject client.Object) error {
	h.handledTopOwners = append(h.handledTopOwners, topOwner.GetName())
	h.handledDeleted = append(h.handledDeleted, deletedObject)
	return h.err
}

var _ = Describe("ExternalWorkloadHandler.HandleDeleteEvent", func() {
	const namespace = "team-a"
	workflowGVK := schema.GroupVersionKind{Group: "argoproj.io", Version: "v1alpha1", Kind: "Workflow"}

	newHandler := func(topOwnerHandler *deletedObjectsHandler) (*ExternalWorkloadHandler, *corev1.Pod) {
		scheme := runtime.NewScheme()
		Expect(corev1.AddToScheme(scheme)).To(Succeed())
		Expect(v1alpha1.AddToScheme(scheme)).To(Succeed())

		owner := &unstructured.Unstructured{}
		owner.SetGroupVersionKind(workflowGVK)
		owner.SetName("wf")
		owner.SetNamespace(namespace)
		owner.SetUID("wf-uid")
		topOwnerHandler.topOwner = owner
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
			Name:      "wf-pod",
			Namespace: namespace,
			UID:       "pod-uid",
			// its ExternalWorkload is gone, so that only the top owner's handler has anything to do with the pod
			Annotations: map[string]string{commonconstants.ExternalWorkloadName: "wf"},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: workflowGVK.GroupVersion().String(),
				Kind:       workflowGVK.Kind,
				Name:       "wf",
				UID:        "wf-uid",
			}},
		}}

		return &ExternalWorkloadHandler{
			cachedClient:          fakeclient.NewClientBuilder().WithScheme(scheme).WithObjects(owner).Build(),
			supportedGVKsHandlers: map[schema.GroupVersionKind]supportedhandlers.TopOwnerHandler{workflowGVK: topOwnerHandler},
		}, pod
	}

	It("passes the deleted pod's last state to the handler of its top owner", func() {
		topOwnerHandler := &deletedObjectsHandler{}
		handler, pod := newHandler(topOwnerHandler)

		err := handler.HandleDeleteEvent(context.Background(), pod, corev1.SchemeGroupVersion.WithKind("Pod"),
			utils.DeleteOperation)

		Expect(err).NotTo(HaveOccurred())
		Expect(topOwnerHandler.handledTopOwners).To(Equal([]string{"wf"}))
		Expect(topOwnerHandler.handledDeleted).To(Equal([]client.Object{pod}))
	})

	It("returns the failure of the top owner's handler, so that the delete event is retried", func() {
		topOwnerHandler := &deletedObjectsHandler{err: errors.New("the Workflow keeps changing")}
		handler, pod := newHandler(topOwnerHandler)

		err := handler.HandleDeleteEvent(context.Background(), pod, corev1.SchemeGroupVersion.WithKind("Pod"),
			utils.DeleteOperation)

		Expect(err).To(MatchError(ContainSubstring("the Workflow keeps changing")))
	})
})
