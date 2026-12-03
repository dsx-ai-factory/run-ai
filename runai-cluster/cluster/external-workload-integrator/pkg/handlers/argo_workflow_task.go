/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package handlers

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	"github.com/rs/zerolog/log"
	corev1 "k8s.io/api/core/v1"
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
	// Argo's node name holds the task and its retry, e.g. <workflow>.<task>(<retry>), while the pod name holds a hash
	if nodeName := pod.Annotations[constants.ArgoNodeNameAnnotationKey]; nodeName != "" {
		externalWorkload.Spec.OriginalWorkloadName = nodeName
		setWorkflowTaskAdditionalFields(pod.Labels[constants.ArgoWorkflowLabelKey], nodeName, externalWorkload)
	}
}

// setWorkflowTaskAdditionalFields parses Argo's node name, <workflow>.<group>(<retry>).<task>(<retry>), where a single
// task is its own group and a node without a retry strategy has no (<retry>). Argo's task names can't contain dots or
// parentheses, so the path after the workflow's name splits unambiguously. Attempts count from 1, while Argo's retries
// count from 0.
func setWorkflowTaskAdditionalFields(workflowName, nodeName string, externalWorkload *v1alpha1.ExternalWorkload) {
	path, found := strings.CutPrefix(nodeName, workflowName+".")
	if workflowName == "" || !found || path == "" {
		return
	}
	elements := strings.Split(path, ".")
	group, groupRetry := parseArgoNodeElement(elements[0])
	task, taskRetry := parseArgoNodeElement(elements[len(elements)-1])

	details := workflowTask{
		Workflow: workflowName,
		Group:    group,
		Task:     task,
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
