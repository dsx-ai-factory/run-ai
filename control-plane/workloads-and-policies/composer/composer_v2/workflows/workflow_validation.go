/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflows

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"

	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/datastructs"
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

	var profiles profileNames
	var profilesErr *workloadsApi.Error
	if profiles.compute, profilesErr = validateProfiles("compute", spec.Compute, (*workloadsApi.WorkflowComputeProfile).GetName); profilesErr != nil {
		return profilesErr
	}
	if profiles.placement, profilesErr = validateProfiles("placement", spec.Placement, (*workloadsApi.WorkflowPlacementProfile).GetName); profilesErr != nil {
		return profilesErr
	}

	groupNames := datastructs.NewSet[string]()
	mainDAGTaskNames := datastructs.NewSet[string]()
	for groupIndex := range spec.Groups {
		group := &spec.Groups[groupIndex]
		if err := validateGroup(groupIndex, group, profiles); err != nil {
			return err
		}
		name := groupName(group)
		if groupNames.Has(name) {
			return badRequest(fmt.Sprintf("group '%s' is defined more than once", name))
		}
		groupNames.Add(name)

		dagTaskName := mainDAGTaskName(group)
		if mainDAGTaskNames.Has(dagTaskName) {
			return badRequest(fmt.Sprintf("main DAG task '%s' is defined more than once by groups or single-task task names", dagTaskName))
		}
		mainDAGTaskNames.Add(dagTaskName)
	}

	if err := validateNoArgoTags("", spec, "groups"); err != nil {
		return err
	}
	return validateGroupDependencies(spec.Groups, groupNames)
}

// profileNames are the names of the workflow's profiles, which its tasks reference.
type profileNames struct {
	compute   datastructs.Set[string]
	placement datastructs.Set[string]
}

func validateProfiles[T any](kind string, profiles []T, name func(*T) string) (datastructs.Set[string], *workloadsApi.Error) {
	names := datastructs.NewSet[string]()
	for index := range profiles {
		profileName := name(&profiles[index])
		if profileName == "" {
			return nil, badRequest(fmt.Sprintf("%s[%d]: value for 'name' must be provided", kind, index))
		}
		if names.Has(profileName) {
			return nil, badRequest(fmt.Sprintf("%s '%s' is defined more than once", kind, profileName))
		}
		names.Add(profileName)
	}
	return names, nil
}

func validateGroup(groupIndex int, group *workloadsApi.WorkflowGroupsInner, profiles profileNames) *workloadsApi.Error {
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

	taskNames := datastructs.NewSet[string]()
	for taskIndex := range group.Tasks {
		task := &group.Tasks[taskIndex]
		if err := validateTask(group, taskIndex, task, profiles); err != nil {
			return err
		}
		name := taskName(group, task)
		if taskNames.Has(name) {
			return badRequest(fmt.Sprintf("%s: task '%s' is defined more than once", location, name))
		}
		taskNames.Add(name)
	}

	if leader := convutils.Deref(group.Leader.Get(), ""); leader != "" && !taskNames.Has(leader) {
		return badRequest(fmt.Sprintf("%s: leader '%s' is not a task of the group", location, leader))
	}
	return validateNoArgoTags(location, group, "tasks")
}

func validateTask(group *workloadsApi.WorkflowGroupsInner, taskIndex int, task *workloadsApi.WorkflowTask,
	profiles profileNames,
) *workloadsApi.Error {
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
	if computeRef := convutils.Deref(task.ComputeRef.Get(), ""); computeRef != "" && !profiles.compute.Has(computeRef) {
		return badRequest(fmt.Sprintf("%s: computeRef: compute '%s' doesn't exist", location, computeRef))
	}
	if placementRef := convutils.Deref(task.PlacementRef.Get(), ""); placementRef != "" && !profiles.placement.Has(placementRef) {
		return badRequest(fmt.Sprintf("%s: placementRef: placement '%s' doesn't exist", location, placementRef))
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

// validateNoArgoTags checks every string of the value, rather than a list of its fields, so that the fields added to
// the API are checked too. The excluded fields are checked separately, with their own location.
func validateNoArgoTags(location string, value any, excludedFields ...string) *workloadsApi.Error {
	data, err := json.Marshal(value)
	if err != nil {
		return workloadsApi.NewError(http.StatusInternalServerError, fmt.Sprintf("%s: failed to check for Argo template tags: %v", location, err))
	}
	var fields map[string]any
	if err = json.Unmarshal(data, &fields); err != nil {
		return workloadsApi.NewError(http.StatusInternalServerError, fmt.Sprintf("%s: failed to check for Argo template tags: %v", location, err))
	}
	for _, field := range excludedFields {
		delete(fields, field)
	}

	path, found := findArgoTag("", fields)
	if !found {
		return nil
	}
	if location != "" {
		path = location + ": " + path
	}
	return badRequest(fmt.Sprintf("%s can't contain '%s'", path, argoTagPrefix))
}

// findArgoTag returns the path of the first string, a key or a value, that contains an Argo template tag. The keys are
// visited in sorted order, so that the same spec always gets the same error.
func findArgoTag(path string, value any) (string, bool) {
	switch typedValue := value.(type) {
	case string:
		return path, strings.Contains(typedValue, argoTagPrefix)
	case []any:
		for index, item := range typedValue {
			if itemPath, found := findArgoTag(fmt.Sprintf("%s[%d]", path, index), item); found {
				return itemPath, true
			}
		}
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(typedValue)) {
			keyPath := key
			if path != "" {
				keyPath = path + "." + key
			}
			if strings.Contains(key, argoTagPrefix) {
				return keyPath, true
			}
			if itemPath, found := findArgoTag(keyPath, typedValue[key]); found {
				return itemPath, true
			}
		}
	}
	return "", false
}

// validateGroupDependencies verifies that each group depends on existing groups, and that the dependencies have no
// cycle, which Argo would only detect after the workflow was submitted.
func validateGroupDependencies(groups []workloadsApi.WorkflowGroupsInner, groupNames datastructs.Set[string]) *workloadsApi.Error {
	dependencies := make(map[string][]string, len(groups))
	for groupIndex := range groups {
		name := groupName(&groups[groupIndex])
		for _, dependency := range groups[groupIndex].DependsOn {
			dependencyName := convutils.Deref(dependency, "")
			if !groupNames.Has(dependencyName) {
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
