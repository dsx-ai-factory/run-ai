/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package externalworkloads

import (
	"context"
	"errors"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/handlers"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/supportedhandlers"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/utils"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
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

var _ = Describe("ExternalWorkloadHandler.deleteExternalWorkloadOfRecreatedObject", func() {
	const namespace = "team-a"
	workflowOwner := metav1.OwnerReference{
		APIVersion: "argoproj.io/v1alpha1",
		Kind:       "Workflow",
		Name:       "wf",
		UID:        "wf-uid",
	}
	previousPodOwner := metav1.OwnerReference{APIVersion: "v1", Kind: "Pod", Name: "wf-hold", UID: "previous-pod-uid"}
	taskLabels := map[string]string{constants.WorkflowLabelKey: "wf"}

	DescribeTable("replaces only the ExternalWorkload that a recreated separate workload left under its name",
		func(previousUID types.UID, previousOwner metav1.OwnerReference, podLabels map[string]string, deleted bool) {
			scheme := runtime.NewScheme()
			Expect(corev1.AddToScheme(scheme)).To(Succeed())
			Expect(v1alpha1.AddToScheme(scheme)).To(Succeed())

			workflow := &unstructured.Unstructured{}
			workflow.SetAPIVersion(workflowOwner.APIVersion)
			workflow.SetKind(workflowOwner.Kind)
			workflow.SetName(workflowOwner.Name)
			workflow.SetNamespace(namespace)
			workflow.SetUID(workflowOwner.UID)
			previous := &v1alpha1.ExternalWorkload{
				ObjectMeta: metav1.ObjectMeta{
					Name:            "ew-pod-wf-hold",
					Namespace:       namespace,
					OwnerReferences: []metav1.OwnerReference{previousOwner},
				},
				Spec: v1alpha1.ExternalWorkloadSpec{OriginalWorkloadUID: previousUID},
			}
			c := fakeclient.NewClientBuilder().WithScheme(scheme).WithObjects(workflow, previous).Build()
			handler := &ExternalWorkloadHandler{
				cachedClient: c,
				supportedGVKsHandlers: map[schema.GroupVersionKind]supportedhandlers.TopOwnerHandler{
					corev1.SchemeGroupVersion.WithKind("Pod"): handlers.NewPodTopOwnerHandler(c, nil),
				},
			}
			pod := &corev1.Pod{
				TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Pod"},
				ObjectMeta: metav1.ObjectMeta{
					Name:            "wf-hold",
					Namespace:       namespace,
					UID:             "pod-uid",
					Labels:          podLabels,
					OwnerReferences: []metav1.OwnerReference{workflowOwner},
				},
			}
			toCreate := &v1alpha1.ExternalWorkload{
				ObjectMeta: metav1.ObjectMeta{
					Name:            "ew-pod-wf-hold",
					Namespace:       namespace,
					OwnerReferences: []metav1.OwnerReference{workflowOwner},
				},
				Spec: v1alpha1.ExternalWorkloadSpec{OriginalWorkloadUID: "pod-uid"},
			}

			Expect(handler.deleteExternalWorkloadOfRecreatedObject(context.Background(), pod, toCreate)).To(Succeed())

			err := c.Get(context.Background(), client.ObjectKeyFromObject(previous), &v1alpha1.ExternalWorkload{})
			if deleted {
				Expect(apierrors.IsNotFound(err)).To(BeTrue())
			} else {
				Expect(err).NotTo(HaveOccurred())
			}
		},
		Entry("a workflow task's pod that Argo recreated under the same name",
			types.UID("previous-pod-uid"), workflowOwner, taskLabels, true),
		Entry("the same pod",
			types.UID("pod-uid"), workflowOwner, taskLabels, false),
		Entry("an ExternalWorkload that the previous pod owns, which goes away with it",
			types.UID("previous-pod-uid"), previousPodOwner, taskLabels, false),
		Entry("a pod that isn't a separate workload",
			types.UID("previous-pod-uid"), workflowOwner, map[string]string{}, false),
	)
})
