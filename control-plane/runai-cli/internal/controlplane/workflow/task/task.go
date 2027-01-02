/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

// Package task resolves the workload records of a workflow's tasks. Each
// attempt of a task is a workload of type Task whose additionalFields carry
// the workflow, group, task and attempt it belongs to, so commands that act
// on a named task (logs, exec) select their attempt from these records.
package task

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/filter"
	apilist "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/api/list"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/project"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workload/client"
	workloadlist "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workload/list"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
)

const (
	taskWorkloadType = "Task"
	// additionalField is the additionalFields key holding the task identity.
	additionalField = "workflowTask"
	pageSize        = 500
)

// Attempt is one attempt of a workflow task, with the workload record that
// reports it.
type Attempt struct {
	Workload openapi.Workload
	Workflow string
	Group    string
	Task     string
	// Attempt is the attempt number of the task's group, counting from 1.
	Attempt int
	// TaskAttempt is the task's own attempt number when it differs from the
	// group's, and 0 when the record does not report one.
	TaskAttempt int
}

// ExternalWorkloadName returns the name the cluster API addresses this
// attempt by, or an empty string when the record does not carry one.
func (a *Attempt) ExternalWorkloadName() string {
	if a == nil || a.Workload.ExternalWorkloadName == nil {
		return ""
	}
	return *a.Workload.ExternalWorkloadName
}

type taskIdentity struct {
	Workflow    string `json:"workflow"`
	Group       string `json:"group"`
	Task        string `json:"task"`
	Attempt     int    `json:"attempt"`
	TaskAttempt *int   `json:"taskAttempt,omitempty"`
}

// ParseAttempt reads the task identity of a workload record. It reports
// false for records that are not workflow task attempts.
func ParseAttempt(workload openapi.Workload) (Attempt, bool) {
	raw, found := workload.AdditionalFields[additionalField]
	if !found {
		return Attempt{}, false
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return Attempt{}, false
	}
	var identity taskIdentity
	if err := json.Unmarshal(encoded, &identity); err != nil {
		return Attempt{}, false
	}
	if identity.Workflow == "" || identity.Task == "" {
		return Attempt{}, false
	}
	attempt := Attempt{
		Workload: workload,
		Workflow: identity.Workflow,
		Group:    identity.Group,
		Task:     identity.Task,
		Attempt:  identity.Attempt,
	}
	if identity.TaskAttempt != nil {
		attempt.TaskAttempt = *identity.TaskAttempt
	}
	return attempt, true
}

// Attempts parses the task attempts out of workload records, in the order
// given.
func Attempts(workloads []openapi.Workload) []Attempt {
	attempts := make([]Attempt, 0, len(workloads))
	for _, workload := range workloads {
		if attempt, ok := ParseAttempt(workload); ok {
			attempts = append(attempts, attempt)
		}
	}
	return attempts
}

// SelectLatestRunning picks the latest running attempt of the named task of
// a workflow. When the task name appears in more than one group, group must
// name the group to use.
func SelectLatestRunning(attempts []Attempt, workflowName, taskName, group string) (*Attempt, error) {
	matches := make([]Attempt, 0, len(attempts))
	groups := map[string]bool{}
	for _, attempt := range attempts {
		if attempt.Workflow != workflowName || attempt.Task != taskName {
			continue
		}
		groups[attempt.Group] = true
		if group == "" || attempt.Group == group {
			matches = append(matches, attempt)
		}
	}
	if group == "" && len(groups) > 1 {
		names := make([]string, 0, len(groups))
		for name := range groups {
			names = append(names, name)
		}
		sort.Strings(names)
		return nil, fmt.Errorf("task %q in workflow %q appears in more than one group (%s); specify the group with --group GROUP_NAME",
			taskName, workflowName, joinQuoted(names))
	}

	var latest *Attempt
	for i := range matches {
		if matches[i].Workload.Phase != openapi.PHASE_RUNNING {
			continue
		}
		if latest == nil || laterAttempt(&matches[i], latest) {
			latest = &matches[i]
		}
	}
	if latest == nil {
		return nil, fmt.Errorf("task %q in workflow %q has no running attempt.", taskName, workflowName)
	}
	return latest, nil
}

func joinQuoted(names []string) string {
	joined := ""
	for i, name := range names {
		if i > 0 {
			joined += ", "
		}
		joined += fmt.Sprintf("%q", name)
	}
	return joined
}

// laterAttempt reports whether a is a later attempt than b.
func laterAttempt(a, b *Attempt) bool {
	if a.Attempt != b.Attempt {
		return a.Attempt > b.Attempt
	}
	if a.TaskAttempt != b.TaskAttempt {
		return a.TaskAttempt > b.TaskAttempt
	}
	return a.Workload.CreatedAt.After(b.Workload.CreatedAt)
}

// FetchAttempts lists the task attempts of a workflow in a project, scoped
// to the configured cluster. The name prefix narrows the query to the
// workflow's records; callers match the exact workflow from the parsed
// identity, since another workflow's name can share the prefix.
func FetchAttempts(instance *config.Instance, projectName, workflowName string) ([]Attempt, error) {
	clusterID := instance.GetConfigValue(config.ClusterUUID)
	if clusterID == "" {
		return nil, errors.New("cluster ID is missing. Set the cluster with 'runai cluster set <CLUSTER_NAME>'")
	}
	controlPlaneURL := instance.GetConfigValue(config.ControlPlaneUrl)
	token := instance.GetToken()
	txn := instance.GetTxn()

	if _, err := project.GetProjectId(txn, controlPlaneURL, token, clusterID, projectName); err != nil {
		return nil, err
	}

	filters := filter.NewBuilder().
		WithClusterID(clusterID).
		WithProject(projectName).
		WithWorkloadType(taskWorkloadType).
		WithNamePrefix(workflowName + ".")

	workloads, err := client.NewWorkloadServiceClient(controlPlaneURL, token)
	if err != nil {
		return nil, err
	}
	pageOptions := &apilist.PageOptions{PageSize: pageSize}
	records, _, err := workloadlist.NewPager(workloads).GetWorkloads(txn, pageOptions, filters, false)
	if err != nil {
		return nil, err
	}
	return Attempts(records), nil
}

// ResolveLatestRunning fetches a workflow's task attempts and selects the
// latest running attempt of the named task.
func ResolveLatestRunning(instance *config.Instance, projectName, workflowName, taskName, group string) (*Attempt, error) {
	attempts, err := FetchAttempts(instance, projectName, workflowName)
	if err != nil {
		return nil, err
	}
	return SelectLatestRunning(attempts, workflowName, taskName, group)
}
