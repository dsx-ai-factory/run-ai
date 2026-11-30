/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflows

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
)

// namePattern is the pattern of group and task names. They become the names of Argo's DAG tasks, which can't begin
// with a digit.
var namePattern = regexp.MustCompile(`^[a-z][-a-z0-9]{0,62}$`)

// argoTagPrefix begins an Argo template tag. Argo replaces the tags in every string of a template, and has no escape.
const argoTagPrefix = "{{"

func validateWorkflowSpec(spec *workloadsApi.WorkflowSpecSpec) *workloadsApi.Error {
	if len(spec.Groups) == 0 {
		return badRequest("groups: at least one group must be provided")
	}

	groupNames := make(map[string]bool, len(spec.Groups))
	for groupIndex := range spec.Groups {
		group := &spec.Groups[groupIndex]
		if err := validateGroup(groupIndex, group); err != nil {
			return err
		}
		name := groupName(group)
		if groupNames[name] {
			return badRequest(fmt.Sprintf("group '%s' is defined more than once", name))
		}
		groupNames[name] = true
	}

	return validateGroupDependencies(spec.Groups, groupNames)
}

func validateGroup(groupIndex int, group *workloadsApi.WorkflowGroupsInner) *workloadsApi.Error {
	name := groupName(group)
	if name == "" {
		return badRequest(fmt.Sprintf("groups[%d]: value for 'name' must be provided", groupIndex))
	}
	location := fmt.Sprintf("group '%s'", name)
	if err := validateName(location, name); err != nil {
		return err
	}
	if len(group.Tasks) == 0 {
		return badRequest(location + ": at least one task must be provided")
	}

	taskNames := make(map[string]bool, len(group.Tasks))
	for taskIndex := range group.Tasks {
		task := &group.Tasks[taskIndex]
		if err := validateTask(group, taskIndex, task); err != nil {
			return err
		}
		name := taskName(group, task)
		if taskNames[name] {
			return badRequest(fmt.Sprintf("%s: task '%s' is defined more than once", location, name))
		}
		taskNames[name] = true
	}

	if leader := convutils.Deref(group.Leader.Get(), ""); leader != "" && !taskNames[leader] {
		return badRequest(fmt.Sprintf("%s: leader '%s' is not a task of the group", location, leader))
	}
	return nil
}

func validateTask(group *workloadsApi.WorkflowGroupsInner, taskIndex int, task *workloadsApi.WorkflowTask) *workloadsApi.Error {
	location := taskLocation(group, taskIndex, task)
	if name := convutils.Deref(task.Name.Get(), ""); name != "" {
		if err := validateName(location, name); err != nil {
			return err
		}
	} else if len(group.Tasks) > 1 {
		return badRequest(location + ": value for 'name' must be provided when the group has more than one task")
	}

	if isBlank(task.Image.Get()) {
		return badRequest(location + ": value for 'image' must be provided")
	}
	// the wrapper that will run each task will get the command as its arguments, so it won't have access to the
	// default command of the image
	if isBlank(task.Command.Get()) {
		return badRequest(location + ": value for 'command' must be provided")
	}

	return validateNoArgoTags(location, task)
}

func validateName(location, name string) *workloadsApi.Error {
	if !namePattern.MatchString(name) {
		return badRequest(location + ": the name must begin with a lowercase letter, contain only lowercase letters, " +
			"digits and '-', and be at most 63 characters long")
	}
	return nil
}

func validateNoArgoTags(location string, task *workloadsApi.WorkflowTask) *workloadsApi.Error {
	type userString struct {
		field string
		value *string
	}
	userStrings := []userString{
		{field: "image", value: task.Image.Get()},
		{field: "command", value: task.Command.Get()},
		{field: "args", value: task.Args.Get()},
		{field: "workingDir", value: task.WorkingDir.Get()},
	}
	for _, envVar := range task.EnvironmentVariables {
		userStrings = append(userStrings,
			userString{field: "environmentVariables: name", value: envVar.Name.Get()},
			userString{
				field: fmt.Sprintf("environmentVariables '%s'", convutils.Deref(envVar.Name.Get(), "")),
				value: envVar.Value.Get(),
			},
		)
	}
	for _, annotation := range task.Annotations {
		userStrings = append(userStrings, userString{
			field: fmt.Sprintf("annotations '%s'", convutils.Deref(annotation.Name.Get(), "")),
			value: annotation.Value.Get(),
		})
	}

	for _, userString := range userStrings {
		if strings.Contains(convutils.Deref(userString.value, ""), argoTagPrefix) {
			return badRequest(fmt.Sprintf("%s: %s can't contain '%s'", location, userString.field, argoTagPrefix))
		}
	}
	return nil
}

// validateGroupDependencies verifies that each group depends on existing groups, and that the dependencies have no
// cycle, which Argo would only detect after the workflow was submitted.
func validateGroupDependencies(groups []workloadsApi.WorkflowGroupsInner, groupNames map[string]bool) *workloadsApi.Error {
	dependencies := make(map[string][]string, len(groups))
	for groupIndex := range groups {
		name := groupName(&groups[groupIndex])
		for _, dependency := range groups[groupIndex].DependsOn {
			dependencyName := convutils.Deref(dependency, "")
			if !groupNames[dependencyName] {
				return badRequest(fmt.Sprintf("group '%s': dependsOn: group '%s' doesn't exist", name, dependencyName))
			}
			dependencies[name] = append(dependencies[name], dependencyName)
		}
	}

	const (
		visiting = iota + 1
		visited
	)
	states := make(map[string]int, len(groups))
	var visit func(name string, path []string) *workloadsApi.Error
	visit = func(name string, path []string) *workloadsApi.Error {
		switch states[name] {
		case visited:
			return nil
		case visiting:
			cycle := append(slices.Clone(path[slices.Index(path, name):]), name)
			return badRequest("dependsOn: the groups depend on each other in a cycle: " + strings.Join(cycle, " -> "))
		}
		states[name] = visiting
		for _, dependency := range dependencies[name] {
			if err := visit(dependency, append(path, name)); err != nil {
				return err
			}
		}
		states[name] = visited
		return nil
	}

	for groupIndex := range groups {
		if err := visit(groupName(&groups[groupIndex]), nil); err != nil {
			return err
		}
	}
	return nil
}

func taskLocation(group *workloadsApi.WorkflowGroupsInner, taskIndex int, task *workloadsApi.WorkflowTask) string {
	if convutils.Deref(task.Name.Get(), "") != "" || len(group.Tasks) == 1 {
		return fmt.Sprintf("group '%s', task '%s'", groupName(group), taskName(group, task))
	}
	return fmt.Sprintf("group '%s', tasks[%d]", groupName(group), taskIndex)
}

func groupName(group *workloadsApi.WorkflowGroupsInner) string {
	return convutils.Deref(group.Name.Get(), "")
}

// taskName is the name of the task, or the name of its group for the single task of a group, which can omit it.
func taskName(group *workloadsApi.WorkflowGroupsInner, task *workloadsApi.WorkflowTask) string {
	if name := convutils.Deref(task.Name.Get(), ""); name != "" {
		return name
	}
	return groupName(group)
}

func isBlank(value *string) bool {
	return strings.TrimSpace(convutils.Deref(value, "")) == ""
}

func badRequest(message string) *workloadsApi.Error {
	return workloadsApi.NewError(http.StatusBadRequest, message)
}
