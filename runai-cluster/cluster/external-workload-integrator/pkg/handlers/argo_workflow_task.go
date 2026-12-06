/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package handlers

import (
	"cmp"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	clusterconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	"github.com/rs/zerolog/log"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

const (
	workflowTaskType            = "Task"
	workflowTaskAdditionalField = "workflowTask"
)

var argoNodeRetryPattern = regexp.MustCompile(`^(.+)\((\d+)\)$`)

type workflowTask struct {
	Workflow    string `json:"workflow"`
	Group       string `json:"group"`
	Task        string `json:"task"`
	Attempt     int    `json:"attempt"`
	TaskAttempt *int   `json:"taskAttempt,omitempty"`
}

func setWorkflowTaskFields(pod *corev1.Pod, externalWorkload *v1alpha1.ExternalWorkload) {
	if pod.Labels[constants.WorkflowLabelKey] == "" {
		return
	}
	externalWorkload.Spec.Type = workflowTaskType
	if submittedBy := pod.Annotations[commonconstants.SubmittedByAnnotation]; submittedBy != "" {
		metav1.SetMetaDataAnnotation(&externalWorkload.ObjectMeta, commonconstants.SubmittedByAnnotation, submittedBy)
	}
	// Argo calls each attempt of a task a node, and the node's name holds the task and its retry, e.g.
	// <workflow>.<task>(<retry>), while the pod name holds a hash
	if nodeName := pod.Annotations[constants.ArgoNodeNameAnnotationKey]; nodeName != "" {
		externalWorkload.Spec.OriginalWorkloadName = nodeName
		setWorkflowTaskAdditionalFields(pod.Labels, nodeName, externalWorkload)
	}
}

// setWorkflowTaskAdditionalFields parses Argo's node name, <workflow>.<group>(<retry>).<task>(<retry>), where a single
// task is its own group and a node without a retry strategy has no (<retry>). Argo's task names can't contain dots or
// parentheses, so the path after the workflow's name splits unambiguously. Attempts count from 1, while Argo's retries
// count from 0. The group and the task come from the pod's labels when it has them, because a single task's node name
// has only the task.
func setWorkflowTaskAdditionalFields(labels map[string]string, nodeName string, externalWorkload *v1alpha1.ExternalWorkload) {
	workflowName := labels[clusterconstants.ArgoWorkflowLabel]
	path, found := strings.CutPrefix(nodeName, workflowName+".")
	if workflowName == "" || !found || path == "" {
		return
	}
	elements := strings.Split(path, ".")
	group, groupRetry := parseArgoNodeElement(elements[0])
	task, taskRetry := parseArgoNodeElement(elements[len(elements)-1])

	details := workflowTask{
		Workflow: workflowName,
		Group:    cmp.Or(labels[clusterconstants.RunaiWorkflowGroupLabel], group),
		Task:     cmp.Or(labels[constants.WorkflowTaskLabelKey], task),
		Attempt:  ptr.Deref(groupRetry, 0) + 1,
	}
	if len(elements) > 1 && taskRetry != nil {
		details.TaskAttempt = ptr.To(*taskRetry + 1)
	}

	raw, err := json.Marshal(map[string]workflowTask{workflowTaskAdditionalField: details})
	if err != nil {
		log.Error().Msgf("Failed to marshal workflow task details of node <%s>, error: %s", nodeName, err.Error())
		return
	}
	externalWorkload.Spec.AdditionalFields = ptr.To(string(raw))
}

func parseArgoNodeElement(element string) (string, *int) {
	match := argoNodeRetryPattern.FindStringSubmatch(element)
	if match == nil {
		return element, nil
	}
	retry, err := strconv.Atoi(match[2])
	if err != nil {
		return element, nil
	}
	return match[1], &retry
}
