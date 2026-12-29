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
	"k8s.io/utils/ptr"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/constants"
	workflow "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/thirdpartyapi/argo/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
)

var _ = Describe("setWorkflowTaskFields", func() {
	DescribeTable("sets the task of a Run:ai workflow's pod",
		func(labels map[string]string, nodeName string, expectedTask string) {
			podLabels := map[string]string{constants.WorkflowLabelKey: "wf", constants.ArgoWorkflowLabelKey: "wf"}
			maps.Copy(podLabels, labels)
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
				Labels:      podLabels,
				Annotations: map[string]string{constants.ArgoNodeNameAnnotationKey: nodeName},
			}}
			externalWorkload := &v1alpha1.ExternalWorkload{}

			setWorkflowTaskFields(pod, externalWorkload)

			Expect(externalWorkload.Spec.Type).To(Equal(v1alpha1.WorkflowTaskType))
			Expect(externalWorkload.Spec.OriginalWorkloadName).To(Equal(nodeName))
			Expect(externalWorkload.Spec.AdditionalFields).NotTo(BeNil())
			Expect(*externalWorkload.Spec.AdditionalFields).To(MatchJSON(`{"workflowTask": ` + expectedTask + `}`))
			Expect(externalWorkload.Annotations).NotTo(HaveKey(commonconstants.SubmittedByAnnotation))
		},
		Entry("a task of a group of several tasks",
			map[string]string{constants.WorkflowGroupLabelKey: "train", constants.WorkflowTaskLabelKey: "worker"},
			"wf.train(0).worker(1)",
			`{"workflow": "wf", "group": "train", "task": "worker", "attempt": 1, "taskAttempt": 2}`,
		),
		Entry("a single task, whose node name has only the task",
			map[string]string{constants.WorkflowGroupLabelKey: "prepare", constants.WorkflowTaskLabelKey: "fetch"},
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
			Labels: map[string]string{constants.WorkflowLabelKey: "wf", constants.ArgoWorkflowLabelKey: "wf"},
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

var _ = Describe("PodTopOwnerHandler.GetOwnerReferences", func() {
	workflowOwner := metav1.OwnerReference{
		APIVersion:         "argoproj.io/v1alpha1",
		Kind:               "Workflow",
		Name:               "wf",
		UID:                "wf-uid",
		Controller:         ptr.To(true),
		BlockOwnerDeletion: ptr.To(true),
	}

	It("makes the workflow the owner of a task's attempt, so that the attempt stays listed after its pod is deleted", func() {
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
			Labels:          map[string]string{constants.WorkflowLabelKey: "wf"},
			OwnerReferences: []metav1.OwnerReference{workflowOwner},
		}}

		Expect((&PodTopOwnerHandler{}).GetOwnerReferences(pod)).To(Equal([]metav1.OwnerReference{{
			APIVersion: "argoproj.io/v1alpha1",
			Kind:       "Workflow",
			Name:       "wf",
			UID:        "wf-uid",
		}}))
	})

	It("leaves the owner of a pod outside a workflow to the default", func() {
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{OwnerReferences: []metav1.OwnerReference{workflowOwner}}}

		Expect((&PodTopOwnerHandler{}).GetOwnerReferences(pod)).To(BeNil())
	})
})

var _ = Describe("the status of a task's attempt", func() {
	const preemptedMessage = "Pod team-a/wf-train was preempted by higher priority workload team-a/serve"
	evicted := corev1.PodCondition{
		Type:    corev1.DisruptionTarget,
		Status:  corev1.ConditionTrue,
		Reason:  corev1.PodReasonPreemptionByScheduler,
		Message: preemptedMessage,
	}

	DescribeTable("sets the status of a task's attempt from its pod",
		func(podPhase corev1.PodPhase, evictedPod bool, deleted bool,
			expectedPhase v1alpha1.ExternalWorkloadPhase, expectedMessage string) {
			pod := &corev1.Pod{Status: corev1.PodStatus{Phase: podPhase}}
			if evictedPod {
				pod.Status.Conditions = []corev1.PodCondition{evicted}
			}
			observedStatus := &v1alpha1.ExternalWorkloadObservedStatus{}

			setPodObservedStatus(&pod.Status, observedStatus)
			setWorkflowTaskStatus(pod, deleted, observedStatus)

			Expect(observedStatus.Phase).To(Equal(expectedPhase))
			Expect(observedStatus.Message).To(Equal(expectedMessage))
		},
		Entry("an evicted pod that is still stopping has the scheduler's message",
			corev1.PodRunning, true, false, v1alpha1.ExWRunningPhase, preemptedMessage),
		Entry("a deleted evicted pod is Failed, with the scheduler's message",
			corev1.PodRunning, true, true, v1alpha1.ExWFailedPhase, preemptedMessage),
		Entry("a pod deleted while it ran is Failed",
			corev1.PodRunning, false, true, v1alpha1.ExWFailedPhase, msgTaskPodDeleted),
		Entry("a deleted pod that completed stays Completed",
			corev1.PodSucceeded, false, true, v1alpha1.ExWCompletedPhase, ""),
		Entry("an evicted pod that succeeded, as the pod of a task other than its group's leader does, is Failed with the "+
			"scheduler's message",
			corev1.PodSucceeded, true, false, v1alpha1.ExWFailedPhase, preemptedMessage),
	)

	DescribeTable("shows a failed attempt that ended when its workflow was canceled as Stopped",
		func(shutdown, nodeId string, mainExitCode int32, evictedPod, compressedNodes bool,
			expectedPhase v1alpha1.ExternalWorkloadPhase, expectedMessage string) {
			// task a ran twice, since Argo retried its first attempt, a-0
			wf := &workflow.Workflow{
				Spec: workflow.WorkflowSpec{Shutdown: shutdown},
				Status: workflow.WorkflowStatus{Nodes: workflow.Nodes{
					"a":   {Type: workflow.NodeTypeRetry, Children: []string{"a-0", "a-1"}},
					"a-0": {Type: workflow.NodeTypePod},
					"a-1": {Type: workflow.NodeTypePod},
				}},
			}
			if compressedNodes {
				wf.Status = workflow.WorkflowStatus{CompressedNodes: "H4sIAAAAAAAA"}
			}
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{constants.ArgoNodeIdAnnotationKey: nodeId}},
				Status: corev1.PodStatus{
					Phase: corev1.PodFailed,
					ContainerStatuses: []corev1.ContainerStatus{{
						Name:  argoMainContainerName,
						State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: mainExitCode}},
					}},
				},
			}
			if evictedPod {
				pod.Status.Conditions = []corev1.PodCondition{evicted}
			}
			observedStatus := &v1alpha1.ExternalWorkloadObservedStatus{}
			setPodObservedStatus(&pod.Status, observedStatus)
			setWorkflowTaskStatus(pod, false, observedStatus)

			setCanceledTaskStatus(wf, pod, observedStatus)

			Expect(observedStatus.Phase).To(Equal(expectedPhase))
			Expect(observedStatus.Message).To(Equal(expectedMessage))
		},
		Entry("is Stopped when the wrapper rescheduled the command that the cancel stopped, and exited with 0",
			"Terminate", "a-1", int32(0), false, false, v1alpha1.ExWStoppedPhase, msgTaskCanceled),
		Entry("stays Failed when its command failed on its own",
			"Terminate", "a-1", int32(3), false, false, v1alpha1.ExWFailedPhase, ""),
		Entry("keeps the scheduler's message when the scheduler evicted its pod",
			"Terminate", "a-1", int32(0), true, false, v1alpha1.ExWFailedPhase, preemptedMessage),
		Entry("stays Failed when Argo retried it before the cancel",
			"Terminate", "a-0", int32(0), false, false, v1alpha1.ExWFailedPhase, ""),
		Entry("stays Failed when Argo compressed the Workflow's nodes, so whether Argo retried it is unknown",
			"Terminate", "a-0", int32(0), false, true, v1alpha1.ExWFailedPhase, ""),
		Entry("stays Failed when its workflow wasn't canceled",
			"", "a-1", int32(0), false, false, v1alpha1.ExWFailedPhase, ""),
	)
})
