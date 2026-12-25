/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package kubernetes

import (
	"context"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	karta "github.com/run-ai/karta/pkg/api/runai/v1alpha1"
	"github.com/run-ai/karta/pkg/resource"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
)

func TestDeploymentKarta(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Deployment Karta status")
}

var _ = Describe("Deployment Karta status", func() {
	var deployment *appsv1.Deployment

	BeforeEach(func() {
		deployment = &appsv1.Deployment{
			TypeMeta:   metav1.TypeMeta{APIVersion: "apps/v1", Kind: "Deployment"},
			ObjectMeta: metav1.ObjectMeta{Name: "deployment", Namespace: "test"},
			Spec:       appsv1.DeploymentSpec{Replicas: ptr.To(int32(1))},
			Status: appsv1.DeploymentStatus{Conditions: []appsv1.DeploymentCondition{
				{Type: appsv1.DeploymentProgressing, Status: corev1.ConditionTrue, Reason: "NewReplicaSetAvailable"},
			}},
		}
	})

	DescribeTable("requires current minimum availability for Running",
		func(replicas, availableReplicas int32, available corev1.ConditionStatus, expected karta.ResourceStatus) {
			deployment.Spec.Replicas = ptr.To(replicas)
			deployment.Status.AvailableReplicas = availableReplicas
			deployment.Status.Conditions = append(deployment.Status.Conditions,
				appsv1.DeploymentCondition{Type: appsv1.DeploymentAvailable, Status: available})
			Expect(deploymentMatchedStatuses(deployment)).To(ConsistOf(expected))
		},
		Entry("running single replica", int32(1), int32(1), corev1.ConditionTrue, karta.RunningStatus),
		Entry("preempted single replica", int32(1), int32(0), corev1.ConditionFalse, karta.InitializingStatus),
		Entry("multiple replicas below minimum availability", int32(4), int32(2), corev1.ConditionFalse, karta.InitializingStatus),
		Entry("multiple replicas meeting minimum availability", int32(4), int32(3), corev1.ConditionTrue, karta.RunningStatus),
		Entry("unknown availability", int32(1), int32(0), corev1.ConditionUnknown, karta.UndefinedStatus),
		Entry("scaled to zero", int32(0), int32(0), corev1.ConditionTrue, karta.RunningStatus),
	)

	It("handles preemption and recovery without changing the retained rollout condition", func() {
		deployment.Status.Conditions = append(deployment.Status.Conditions,
			appsv1.DeploymentCondition{Type: appsv1.DeploymentAvailable, Status: corev1.ConditionTrue})
		Expect(deploymentMatchedStatuses(deployment)).To(ConsistOf(karta.RunningStatus))

		deployment.Status.Conditions[1].Status = corev1.ConditionFalse
		Expect(deploymentMatchedStatuses(deployment)).To(ConsistOf(karta.InitializingStatus))

		deployment.Status.Conditions[1].Status = corev1.ConditionTrue
		Expect(deploymentMatchedStatuses(deployment)).To(ConsistOf(karta.RunningStatus))
	})

	It("does not report Running before availability is known", func() {
		Expect(deploymentMatchedStatuses(deployment)).To(ConsistOf(karta.UndefinedStatus))
		deployment.Status.Conditions = nil
		Expect(deploymentMatchedStatuses(deployment)).To(ConsistOf(karta.UndefinedStatus))
	})

	It("reports an incomplete rollout as Initializing", func() {
		deployment.Status.Conditions[0].Reason = "NewReplicaSetCreated"
		deployment.Status.Conditions = append(deployment.Status.Conditions,
			appsv1.DeploymentCondition{Type: appsv1.DeploymentAvailable, Status: corev1.ConditionFalse})
		Expect(deploymentMatchedStatuses(deployment)).To(ConsistOf(karta.InitializingStatus))
	})

	It("preserves progress deadline failures", func() {
		deployment.Status.Conditions = []appsv1.DeploymentCondition{
			{Type: appsv1.DeploymentProgressing, Status: corev1.ConditionFalse, Reason: "ProgressDeadlineExceeded"},
			{Type: appsv1.DeploymentAvailable, Status: corev1.ConditionFalse},
		}
		Expect(deploymentMatchedStatuses(deployment)).To(ConsistOf(karta.FailedStatus))
	})
})

func deploymentMatchedStatuses(deployment *appsv1.Deployment) []karta.ResourceStatus {
	GinkgoHelper()
	object, err := runtime.DefaultUnstructuredConverter.ToUnstructured(deployment)
	Expect(err).NotTo(HaveOccurred())
	definition := karta.Karta(BuildK8sDeploymentV1())
	root, err := resource.NewComponentFactoryFromObject(&definition, &unstructured.Unstructured{Object: object}).GetRootComponent()
	Expect(err).NotTo(HaveOccurred())
	status, err := root.GetStatus(context.Background())
	Expect(err).NotTo(HaveOccurred())
	Expect(status).NotTo(BeNil())
	return status.MatchedStatuses
}
