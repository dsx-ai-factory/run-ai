/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package handlers

import (
	"maps"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	clusterconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
)

var _ = Describe("setWorkflowTaskFields", func() {
	DescribeTable("sets the task of a Run:ai workflow's pod",
		func(labels map[string]string, nodeName string, expectedTask string) {
			podLabels := map[string]string{constants.WorkflowLabelKey: "wf", clusterconstants.ArgoWorkflowLabel: "wf"}
			maps.Copy(podLabels, labels)
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
				Labels:      podLabels,
				Annotations: map[string]string{constants.ArgoNodeNameAnnotationKey: nodeName},
			}}
			externalWorkload := &v1alpha1.ExternalWorkload{}

			setWorkflowTaskFields(pod, externalWorkload)

			Expect(externalWorkload.Spec.Type).To(Equal(workflowTaskType))
			Expect(externalWorkload.Spec.OriginalWorkloadName).To(Equal(nodeName))
			Expect(externalWorkload.Spec.AdditionalFields).NotTo(BeNil())
			Expect(*externalWorkload.Spec.AdditionalFields).To(MatchJSON(`{"workflowTask": ` + expectedTask + `}`))
			Expect(externalWorkload.Annotations).NotTo(HaveKey(commonconstants.SubmittedByAnnotation))
		},
		Entry("a task of a group of several tasks",
			map[string]string{clusterconstants.RunaiWorkflowGroupLabel: "train", constants.WorkflowTaskLabelKey: "worker"},
			"wf.train(0).worker(1)",
			`{"workflow": "wf", "group": "train", "task": "worker", "attempt": 1, "taskAttempt": 2}`,
		),
		Entry("a single task, whose node name has only the task",
			map[string]string{clusterconstants.RunaiWorkflowGroupLabel: "prepare", constants.WorkflowTaskLabelKey: "fetch"},
			"wf.fetch(2)",
			`{"workflow": "wf", "group": "prepare", "task": "fetch", "attempt": 3}`,
		),
		Entry("a pod without the group and task labels, by its node name",
			nil,
			"wf.train.worker",
			`{"workflow": "wf", "group": "train", "task": "worker", "attempt": 1}`,
		),
	)

	It("copies the workflow's submitter from the pod, since the control plane doesn't set it on the task's row", func() {
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
			Labels: map[string]string{constants.WorkflowLabelKey: "wf", clusterconstants.ArgoWorkflowLabel: "wf"},
			Annotations: map[string]string{
				constants.ArgoNodeNameAnnotationKey:   "wf.train",
				commonconstants.SubmittedByAnnotation: "user@example.com",
			},
		}}
		externalWorkload := &v1alpha1.ExternalWorkload{}

		setWorkflowTaskFields(pod, externalWorkload)

		Expect(externalWorkload.Annotations).To(HaveKeyWithValue(commonconstants.SubmittedByAnnotation, "user@example.com"))
	})
})
