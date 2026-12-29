/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package describe

import (
	"cmp"
	"slices"
	"time"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/datastructs"
)

type Details struct {
	Name          string          `json:"name" yaml:"name"`
	ID            string          `json:"id" yaml:"id"`
	Phase         string          `json:"phase" yaml:"phase"`
	Project       string          `json:"project" yaml:"project"`
	CreatedAt     *time.Time      `json:"createdAt,omitempty" yaml:"createdAt,omitempty"`
	SubmittedBy   string          `json:"submittedBy,omitempty" yaml:"submittedBy,omitempty"`
	PriorityClass string          `json:"priorityClass,omitempty" yaml:"priorityClass,omitempty"`
	Groups        []groupProgress `json:"groups" yaml:"groups"`
}

type groupProgress struct {
	Name             string   `json:"name" yaml:"name"`
	DependsOn        []string `json:"dependsOn" yaml:"dependsOn"`
	Leader           string   `json:"leader,omitempty" yaml:"leader,omitempty"`
	progressFields   `yaml:",inline"`
	Attempts         []attemptProgress `json:"attempts" yaml:"attempts"`
	Tasks            []taskProgress    `json:"tasks,omitempty" yaml:"tasks,omitempty"`
	hasMultipleTasks bool
}

type attemptProgress struct {
	Attempt        int32 `json:"attempt" yaml:"attempt"`
	progressFields `yaml:",inline"`
	Tasks          []taskProgress `json:"tasks" yaml:"tasks"`
}

type taskProgress struct {
	Name           string `json:"name" yaml:"name"`
	progressFields `yaml:",inline"`
}

type progressFields struct {
	Status          string `json:"status" yaml:"status"`
	DurationSeconds *int64 `json:"durationSeconds,omitempty" yaml:"durationSeconds,omitempty"`
	Message         string `json:"message,omitempty" yaml:"message,omitempty"`
	startedAt       *time.Time
	finishedAt      *time.Time
}

func newDetails(workflow *openapi.Workflow, projectName string, entries []openapi.WorkflowProgressEntry, now time.Time) *Details {
	groups := make(map[string]*openapi.WorkflowProgressEntry)
	children := make(map[string][]*openapi.WorkflowProgressEntry)
	seen := make(datastructs.Set[string], len(entries))
	for i := range entries {
		entry := &entries[i]
		if seen.Has(entry.Path) {
			continue
		}
		seen.Add(entry.Path)
		if entry.Type == openapi.WORKFLOWPROGRESSENTRYTYPE_GROUP {
			groups[entry.Path] = entry
		} else {
			parent := entry.GetParentPath()
			children[parent] = append(children[parent], entry)
		}
	}

	spec := workflow.GetSpec()
	createdAt, _ := workflow.GetCreatedAtOk()
	details := &Details{
		Name:          workflow.GetName(),
		ID:            workflow.GetWorkloadId(),
		Phase:         cmp.Or(string(workflow.GetActualPhase()), string(openapi.WORKFLOWPROGRESSENTRYSTATUS_NOT_STARTED)),
		Project:       projectName,
		CreatedAt:     nonZeroTimestamp(createdAt),
		SubmittedBy:   workflow.GetCreatedBy(),
		PriorityClass: spec.GetPriorityClass(),
		Groups:        make([]groupProgress, 0, len(groups)),
	}
	for _, groupSpec := range spec.Groups {
		name := groupSpec.GetName()
		if name == "" {
			continue
		}
		entry := groups[name]
		group := newGroupProgress(name, entry, children, now)
		group.Leader = groupSpec.GetLeader()
		group.hasMultipleTasks = len(groupSpec.Tasks) > 1
		if len(group.DependsOn) == 0 {
			for _, dependency := range groupSpec.DependsOn {
				if dependency != nil {
					group.DependsOn = append(group.DependsOn, *dependency)
				}
			}
		}
		details.Groups = append(details.Groups, group)
		delete(groups, name)
	}

	// Progress can contain groups even when the workflow has no saved spec.
	for _, entry := range entries {
		if group, exists := groups[entry.Path]; exists {
			details.Groups = append(details.Groups, newGroupProgress(group.Name, group, children, now))
			delete(groups, entry.Path)
		}
	}
	return details
}

func newGroupProgress(name string, entry *openapi.WorkflowProgressEntry, children map[string][]*openapi.WorkflowProgressEntry, now time.Time) groupProgress {
	group := groupProgress{
		Name:           name,
		DependsOn:      []string{},
		Attempts:       []attemptProgress{},
		progressFields: progressFields{Status: string(openapi.WORKFLOWPROGRESSENTRYSTATUS_NOT_STARTED)},
	}
	if entry != nil {
		group.DependsOn = append(group.DependsOn, entry.DependsOn...)
		group.progressFields = newProgressFields(entry, now)
	}

	for _, child := range children[name] {
		if child.Type == openapi.WORKFLOWPROGRESSENTRYTYPE_TASK {
			group.Tasks = append(group.Tasks, newTaskProgress(child, now))
			continue
		}
		if child.Type != openapi.WORKFLOWPROGRESSENTRYTYPE_ATTEMPT {
			continue
		}
		attempt := attemptProgress{
			Attempt:        child.GetAttempt(),
			progressFields: newProgressFields(child, now),
			Tasks:          []taskProgress{},
		}
		for _, task := range children[child.Path] {
			if task.Type == openapi.WORKFLOWPROGRESSENTRYTYPE_TASK {
				attempt.Tasks = append(attempt.Tasks, newTaskProgress(task, now))
			}
		}
		group.Attempts = append(group.Attempts, attempt)
	}

	slices.SortStableFunc(group.Attempts, func(a, b attemptProgress) int {
		return cmp.Compare(a.Attempt, b.Attempt)
	})
	return group
}

func newTaskProgress(entry *openapi.WorkflowProgressEntry, now time.Time) taskProgress {
	return taskProgress{
		Name:           entry.Name,
		progressFields: newProgressFields(entry, now),
	}
}

func newProgressFields(entry *openapi.WorkflowProgressEntry, now time.Time) progressFields {
	fields := progressFields{
		Status:     string(entry.Status),
		Message:    entry.GetMessage(),
		startedAt:  nonZeroTimestamp(entry.StartedAt.Get()),
		finishedAt: nonZeroTimestamp(entry.FinishedAt.Get()),
	}
	end := fields.finishedAt
	if end == nil && entry.Status == openapi.WORKFLOWPROGRESSENTRYSTATUS_RUNNING {
		end = nonZeroTimestamp(&now)
	}
	if fields.startedAt != nil && end != nil && !end.Before(*fields.startedAt) {
		seconds := int64(end.Sub(*fields.startedAt) / time.Second)
		fields.DurationSeconds = &seconds
	}
	return fields
}

func nonZeroTimestamp(timestamp *time.Time) *time.Time {
	if timestamp == nil || timestamp.IsZero() {
		return nil
	}
	return timestamp
}
