/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controller

import (
	"errors"

	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var _ = Describe("Runner conditions record the generation they describe", func() {
	var (
		runner        *dromosv1alpha1.WorkloadRunner
		controller    *WorkloadRunnerController
		findCondition = func(conditionType string) *metav1.Condition {
			GinkgoHelper()
			condition := meta.FindStatusCondition(runner.Status.Conditions, conditionType)
			Expect(condition).NotTo(BeNil())
			return condition
		}
	)

	BeforeEach(func() {
		runner = &dromosv1alpha1.WorkloadRunner{ObjectMeta: metav1.ObjectMeta{Generation: 7}}
		controller = &WorkloadRunnerController{}
	})

	DescribeTable("LastReconcileSucceeded", func(err error, status metav1.ConditionStatus) {
		setLastReconcileCondition(runner, err)

		condition := findCondition(dromosv1alpha1.LastReconcileSucceeded)
		Expect(condition.Status).To(Equal(status))
		Expect(condition.ObservedGeneration).To(Equal(int64(7)))
	},
		Entry("after a successful reconcile", nil, metav1.ConditionTrue),
		Entry("after a failed reconcile", errors.New("apply rejected"), metav1.ConditionFalse),
	)

	It("moves LastReconcileSucceeded to a new generation even when its status is unchanged", func() {
		setLastReconcileCondition(runner, nil)
		runner.Generation = 8

		setLastReconcileCondition(runner, nil)

		Expect(findCondition(dromosv1alpha1.LastReconcileSucceeded).ObservedGeneration).To(Equal(int64(8)))
	})

	It("records the generation when the Karta is ready", func() {
		controller.setKartaReadyCondition(runner)

		condition := findCondition(dromosv1alpha1.ConditionTypePrerequisitesPassed)
		Expect(condition.Status).To(Equal(metav1.ConditionTrue))
		Expect(condition.ObservedGeneration).To(Equal(int64(7)))
	})

	It("records the generation when a prerequisite fails", func() {
		controller.setPrerequisitesPassedCondition(runner, dromosv1alpha1.ReasonKartaNotFound, "Karta for GVK apps/v1, Kind=Deployment does not exist")

		condition := findCondition(dromosv1alpha1.ConditionTypePrerequisitesPassed)
		Expect(condition.Status).To(Equal(metav1.ConditionFalse))
		Expect(condition.ObservedGeneration).To(Equal(int64(7)))
	})
})
