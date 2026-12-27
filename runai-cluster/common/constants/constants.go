/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package constants

const (
	ArgoWorkflowGroup = "argoproj.io"
	ArgoWorkflowKind  = "Workflow"

	NodePoolNameLabel        = "runai/node-pool"
	DefaultNodePoolName      = "default"
	PodGroupAnnotationForPod = "pod-group-name"
	AppLabelName             = "app"
	ScalingPodAppLabelValue  = "scaling-pod"
	AnnotationNodepools      = "runai-nodepools"

	ControlPlaneWorkloadIdAnnotationForWorkload = "workloadId"
	ControlPlaneWorkloadNameLabelForWorkload    = "workloadName"
	ControlPlaneWorkloadKindLabelForWorkload    = "workloadKind"

	// Deprecated: use TopOwnerWorkloadIdLabel instead
	TopOwnerUidLabel = "run.ai/top-owner-uid"
	// TopOwnerWorkloadIdLabel - The control-plane workload ID of the top owner of the resource
	// if the workload was created in the CP - would be the control-plane workload ID
	// if created in the cluster - would be the k8s UID of the top owner workload object, and will be equal to ClusterTopOwnerUidLabel value
	TopOwnerWorkloadIdLabel = "run.ai/workload-id"
	// ClusterTopOwnerUidLabel - The k8s UID of the top owner workload object of the resource
	ClusterTopOwnerUidLabel = "run.ai/cluster-top-owner-uid"

	RunaiSchedulerName = "runai-scheduler"

	EnforceSchedulerAnnotationName = "runai/enforce-scheduler-name"

	// ControlPlaneManagedLabel indicates that the resource is managed by the control plane
	ControlPlaneManagedLabel = "run.ai/control-plane-managed"

	WorkloadCategoryLabel = "run.ai/category"

	// SubmittedByAnnotation holds the submitter on the pods of a Run:ai workflow's tasks. The control plane sets the
	// submitter of the workflow's row when the workflow is submitted, while the row of each task is created by the
	// sync, so the integrator copies the annotation to the task's ExternalWorkload and cluster-sync sends it.
	SubmittedByAnnotation = "run.ai/submitted-by"

	ExternalWorkloadName = "run.ai/external-workload-name"

	KnativeRevisionLabel = "serving.knative.dev/revision"

	WorkloadRunnerNameLabel = "run.ai/workload-runner-name"

	WorkloadRunnerUidLabel = "run.ai/workload-runner-uid"

	// EwiStatusAnnotation: set "true" by EWI so cluster-sync skips the wlr phase override.
	EwiStatusAnnotation = "run.ai/ewi-status"

	// WorkflowEvictionsAnnotation holds, on the Argo Workflow of a Run:ai workflow, a JSON object of the scheduler's
	// message for each pod that the scheduler evicted, by the pod's Argo node ID. The scheduler marks a pod that it
	// evicts with a DisruptionTarget condition and then deletes it, and Argo keeps nothing of the condition, so EWI
	// records the message while the pod exists, and cluster-sync shows the pod's attempt as Preempted.
	WorkflowEvictionsAnnotation = "run.ai/workflow-evictions"

	// WorkloadIssueConditionType marks an ObservedCondition EWI adds to carry a runtime issue
	// (Reason = issue group, Message = detail); cluster-sync maps it to the workload's issues.
	WorkloadIssueConditionType = "WorkloadIssue"
	// WorkloadCliCommandAnnotation holds the original CLI submit command. Set by the
	// run:ai CLI on the workload, it is surfaced as additionalFields.cliCommand in the
	// workloads-service read model (both the native and the redirected ANY_WORKLOAD paths).
	WorkloadCliCommandAnnotation = "runai-submit-command"

	// ConvertedFromNativeLabel marks a WorkloadRunner that was produced by the
	// control-plane's v1->v2 cast (see iw_tw_to_job in composer_v2). The
	// runtime-rules uses presence of this label as the scope gate for
	// enforcement: runners without it are out of scope and never reach the
	// time-limit / idle queue.
	ConvertedFromNativeLabel = "run.ai/converted-from-native"
)
