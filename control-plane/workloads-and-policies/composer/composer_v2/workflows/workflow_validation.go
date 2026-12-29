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
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/datastructs"
	wrapperconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"k8s.io/apimachinery/pkg/util/validation"
)

// namePattern is the pattern of group and task names. They become the names of Argo's DAG tasks, which can't begin
// with a digit, and the values of the labels of the tasks' pods, which can't end with a '-'.
var namePattern = regexp.MustCompile(`^[a-z]([-a-z0-9]{0,61}[a-z0-9])?$`)

var (
	reservedLabels = datastructs.NewSet(
		wrapperconstants.WorkflowTaskWrapperLabel,
		workflowPodLabel,
		workflowGroupLabel,
		workflowTaskLabel,
		composer.WorkloadCategoryLabel,
		composer.SubmittedByLabel,
	)
	reservedAnnotations = datastructs.NewSet(composer.SubmittedByAnnotation, wrapperconstants.WorkflowWrapperInjectedAnnotation)
)

const (
	// argoTagPrefix begins an Argo template tag. Argo replaces the tags in every string of a template, and has no escape.
	argoTagPrefix = "{{"

	// argoMetadataPrefix begins the keys of the labels and annotations by which Argo identifies a pod's workflow and node.
	argoMetadataPrefix = "workflows.argoproj.io/"
)

func validateWorkflowSpec(workflowName string, spec *workloadsApi.WorkflowSpecSpec) *workloadsApi.Error {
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

	s3Storage := spec.GetStorage().S3
	if profiles.s3, profilesErr = validateProfiles("storage.s3", s3Storage, (*workloadsApi.WorkflowS3Instance).GetName); profilesErr != nil {
		return profilesErr
	}
	profiles.s3Buckets = make(map[string]string, len(s3Storage))
	for index := range s3Storage {
		storage := &s3Storage[index]
		if convutils.BoolIsTrue(storage.Exclude.Get()) {
			profiles.s3.Delete(storage.GetName())
			continue
		}
		if endpoint, insecure, err := s3Endpoint(storage.Url.Get()); err == nil && !isBlank(storage.Bucket.Get()) {
			profiles.s3Buckets[storage.GetName()] = s3EndpointIdentity(endpoint, insecure) + "/" + *storage.Bucket.Get()
		}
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
		// A Service's name is a DNS label.
		if len(group.Tasks) > 1 && len(groupObjectName(workflowName, group)) > validation.DNS1035LabelMaxLength {
			return badRequest(fmt.Sprintf("group '%s': the workflow's name and the group's name, joined by '-', must be at most "+
				"%d characters long, since they name the PodGroup and the Service of a group of several tasks",
				name, validation.DNS1035LabelMaxLength))
		}

		dagTaskName := mainDAGTaskName(group)
		if mainDAGTaskNames.Has(dagTaskName) {
			return badRequest(fmt.Sprintf("main DAG task '%s' is defined more than once by groups or single-task task names", dagTaskName))
		}
		mainDAGTaskNames.Add(dagTaskName)
	}

	if err := validateNoArgoTags("", spec, "groups"); err != nil {
		return err
	}
	if err := validateGroupDependencies(spec.Groups, groupNames); err != nil {
		return err
	}
	return validateStorageInputs(spec.Groups)
}

// profileNames are the names of the workflow's profiles, which its tasks reference. An excluded storage has no name
// here, because the composer drops it.
type profileNames struct {
	compute   datastructs.Set[string]
	placement datastructs.Set[string]
	s3        datastructs.Set[string]
	// s3Buckets are the endpoints, each in one spelling, and buckets of the storages by their names. A storage with an
	// invalid url or without a bucket has none, because the composer rejects it with its own error.
	s3Buckets map[string]string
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

	if leader := group.Leader.Get(); leader != nil {
		if len(group.Tasks) == 1 {
			return badRequest(location + ": a group of a single task can't have a leader")
		}
		if !taskNames.Has(*leader) {
			return badRequest(fmt.Sprintf("%s: leader '%s' is not a task of the group", location, *leader))
		}
	}
	// With the host network, the group's port is the node's port, so two tasks of the group that the scheduler places on
	// one node would collide on it. The user doesn't turn the group stop on, so the failure would depend only on the
	// placement.
	if stopsGroup(group) {
		for taskIndex := range group.Tasks {
			task := &group.Tasks[taskIndex]
			if security := task.Security.Get(); security != nil && convutils.Deref(security.HostNetwork.Get(), false) {
				return badRequest(taskLocation(group, taskIndex, task) +
					": hostNetwork is not supported yet in a group of several tasks without a leader whose tasks have a retry")
			}
		}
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
	for _, env := range task.EnvironmentVariables {
		if convutils.Deref(env.Name.Get(), "") == wrapperconstants.WorkflowWrapperOptionsEnv {
			return badRequest(location + ": environment variable '" + wrapperconstants.WorkflowWrapperOptionsEnv + "' is reserved")
		}
	}
	if computeRef := convutils.Deref(task.ComputeRef.Get(), ""); computeRef != "" && !profiles.compute.Has(computeRef) {
		return badRequest(fmt.Sprintf("%s: computeRef: compute '%s' doesn't exist", location, computeRef))
	}
	if placementRef := convutils.Deref(task.PlacementRef.Get(), ""); placementRef != "" && !profiles.placement.Has(placementRef) {
		return badRequest(fmt.Sprintf("%s: placementRef: placement '%s' doesn't exist", location, placementRef))
	}
	if err := validateStorageRefs(location, task, profiles); err != nil {
		return err
	}
	if err := validateReservedMetadata(location, task); err != nil {
		return err
	}
	// Argo stops the leader's other tasks, and ends the group, only once these tasks are ready, so a readiness probe that
	// never passes would keep the group running after the leader ended.
	if probes := task.Probes.Get(); probes != nil && probes.Readiness.Get() != nil && followsLeader(group, task) {
		return badRequest(location + ": probes.readiness is not supported yet for a task other than the leader of the group")
	}
	if err := validateExitCodes(location, task); err != nil {
		return err
	}

	return validateNoArgoTags(location, task)
}

// validateExitCodes verifies the ranges of the task's exit codes. Each exit code maps to a single action, so the codes
// that end the task as succeeded and those that retry it can't overlap, and 0, which always succeeds, can't retry it.
func validateExitCodes(location string, task *workloadsApi.WorkflowTask) *workloadsApi.Error {
	retry := task.GetRetry()
	if err := validateExitCodeRanges(location+": successExitCodes", task.SuccessExitCodes); err != nil {
		return err
	}
	if err := validateExitCodeRanges(location+": retry.onExitCodes", retry.OnExitCodes); err != nil {
		return err
	}
	for _, onExitCode := range retry.OnExitCodes {
		if onExitCode.GetFrom() == 0 {
			return badRequest(location + ": retry.onExitCodes can't include 0, which always ends the task as succeeded")
		}
		for _, successExitCode := range task.SuccessExitCodes {
			if onExitCode.GetFrom() <= successExitCode.GetTo() && successExitCode.GetFrom() <= onExitCode.GetTo() {
				return badRequest(fmt.Sprintf("%s: the exit codes %d-%d of retry.onExitCodes and %d-%d of successExitCodes overlap",
					location, onExitCode.GetFrom(), onExitCode.GetTo(), successExitCode.GetFrom(), successExitCode.GetTo()))
			}
		}
	}
	return nil
}

func validateExitCodeRanges(location string, ranges []workloadsApi.TaskExitCodeRange) *workloadsApi.Error {
	for index := range ranges {
		exitCodes := &ranges[index]
		if exitCodes.From.Get() == nil || exitCodes.To.Get() == nil {
			return badRequest(fmt.Sprintf("%s[%d]: values for 'from' and 'to' must be provided", location, index))
		}
		if exitCodes.GetFrom() > exitCodes.GetTo() {
			return badRequest(fmt.Sprintf("%s[%d]: 'from' %d can't be greater than 'to' %d", location, index,
				exitCodes.GetFrom(), exitCodes.GetTo()))
		}
	}
	return nil
}

// validateReservedMetadata verifies that the task's labels and annotations don't replace those that identify the pod's
// workflow, group, task and node, or those that give the task's row the workflow's category and submitter, because
// Argo copies a template's labels and annotations over the pod's. The submitter's key is reserved as a label as well, so
// that no task can appear to have a submitter of its own.
func validateReservedMetadata(location string, task *workloadsApi.WorkflowTask) *workloadsApi.Error {
	for index := range task.Labels {
		name := convutils.Deref(task.Labels[index].Name.Get(), "")
		if reservedLabels.Has(name) || strings.HasPrefix(name, argoMetadataPrefix) {
			return badRequest(fmt.Sprintf("%s: labels: '%s' is reserved", location, name))
		}
	}
	for index := range task.Annotations {
		name := convutils.Deref(task.Annotations[index].Name.Get(), "")
		if reservedAnnotations.Has(name) || strings.HasPrefix(name, argoMetadataPrefix) {
			return badRequest(fmt.Sprintf("%s: annotations: '%s' is reserved", location, name))
		}
	}
	return nil
}

// validateStorageRefs verifies that the task references existing storage, each once, and that the folders of its
// inputs and outputs are apart: each output folder gets a volume of its own, and the inputs' folders get a volume
// on the folder that contains them. It also verifies that the task's outputs, each in another storage, are in different
// buckets, because all the outputs of a task get the same key, and in one bucket they would be written to the same
// folder.
func validateStorageRefs(location string, task *workloadsApi.WorkflowTask, profiles profileNames) *workloadsApi.Error {
	referenced := datastructs.NewSet[string]()
	var outputFolders, inputFolders []string
	outputStorageByBucket := make(map[string]string)
	for refIndex := range task.StorageRef {
		ref := &task.StorageRef[refIndex]
		name := ref.GetName()
		if name == "" {
			return badRequest(fmt.Sprintf("%s: storageRef[%d]: value for 'name' must be provided", location, refIndex))
		}
		refLocation := fmt.Sprintf("%s: storageRef '%s'", location, name)
		if ref.Type.Get() == nil {
			return badRequest(refLocation + ": value for 'type' must be provided")
		}
		if !profiles.s3.Has(name) {
			return badRequest(fmt.Sprintf("%s: storageRef: %s storage '%s' doesn't exist", location, *ref.Type.Get(), name))
		}
		if referenced.Has(name) {
			return badRequest(fmt.Sprintf("%s: storageRef: storage '%s' is referenced more than once", location, name))
		}
		referenced.Add(name)

		if output := ref.Output.Get(); output != nil {
			mountPath, err := validateMountPath(refLocation+": output", output.MountPath.Get())
			if err != nil {
				return err
			}
			outputFolders = append(outputFolders, mountPath)

			if bucket, exists := profiles.s3Buckets[name]; exists {
				if other, written := outputStorageByBucket[bucket]; written {
					return badRequest(fmt.Sprintf("%s: storageRef: the task can't have an output in both storage '%s' and storage '%s', "+
						"because they are the same bucket", location, other, name))
				}
				outputStorageByBucket[bucket] = name
			}
		}
		for inputIndex := range ref.Inputs {
			input := &ref.Inputs[inputIndex]
			inputLocation := fmt.Sprintf("%s: inputs[%d]", refLocation, inputIndex)
			if err := validateInputSource(inputLocation, input); err != nil {
				return err
			}
			mountPath, err := validateMountPath(inputLocation, input.MountPath.Get())
			if err != nil {
				return err
			}
			if path.Dir(mountPath) == "/" {
				return badRequest(fmt.Sprintf("%s: mountPath '%s' can't be directly under '/', because its folder gets a volume, "+
					"such as '/mnt/in' for '/mnt/in/prepare'", inputLocation, mountPath))
			}
			inputFolders = append(inputFolders, mountPath)
		}
	}

	for index, output := range outputFolders {
		for _, other := range outputFolders[index+1:] {
			if foldersOverlap(output, other) {
				return badRequest(fmt.Sprintf("%s: storageRef: the output folders '%s' and '%s' overlap", location, output, other))
			}
		}
		for _, input := range inputFolders {
			if foldersOverlap(output, path.Dir(input)) {
				return badRequest(fmt.Sprintf("%s: storageRef: the output folder '%s' and the folder of input '%s' overlap", location, output, input))
			}
		}
	}
	for index, input := range inputFolders {
		for _, other := range inputFolders[index+1:] {
			if foldersOverlap(input, other) {
				return badRequest(fmt.Sprintf("%s: storageRef: the input folders '%s' and '%s' overlap", location, input, other))
			}
		}
	}
	return nil
}

// validateInputSource verifies that the input reads either the output of a task, by its group, or a directory in the
// bucket.
func validateInputSource(location string, input *workloadsApi.WorkflowStorageRefInput) *workloadsApi.Error {
	group := convutils.Deref(input.Group.Get(), "")
	directory := convutils.Deref(input.Directory.Get(), "")
	switch {
	case group == "" && directory == "":
		return badRequest(location + ": value for 'group' or 'directory' must be provided")
	case directory == "":
		return nil
	case group != "":
		return badRequest(location + ": 'group' and 'directory' are mutually exclusive")
	case convutils.Deref(input.Task.Get(), "") != "":
		return badRequest(location + ": 'task' and 'directory' are mutually exclusive")
	case s3Directory(directory) == "":
		return badRequest(fmt.Sprintf("%s: directory '%s' can't be the root of the bucket", location, directory))
	}
	return nil
}

func validateMountPath(location string, mountPath *string) (string, *workloadsApi.Error) {
	if isBlank(mountPath) {
		return "", badRequest(location + ": value for 'mountPath' must be provided")
	}
	if !strings.HasPrefix(*mountPath, "/") {
		return "", badRequest(fmt.Sprintf("%s: mountPath '%s' must be an absolute path", location, *mountPath))
	}
	cleanPath := path.Clean(*mountPath)
	if cleanPath == "/" {
		return "", badRequest(location + ": mountPath can't be '/'")
	}
	return cleanPath, nil
}

// foldersOverlap is whether the folders are the same, or one is in the other.
func foldersOverlap(folder, other string) bool {
	return folder == other || strings.HasPrefix(folder, other+"/") || strings.HasPrefix(other, folder+"/")
}

// validateStorageInputs verifies that each input of a task that reads the outputs of another task reads a task that ends
// before the task starts, which is a task of a group that the task's group depends on, directly or through other groups.
// An input of a directory in the bucket waits for no task. It runs after the groups' dependencies are verified, so they
// exist and have no cycle.
func validateStorageInputs(groups []workloadsApi.WorkflowGroupsInner) *workloadsApi.Error {
	groupsByName := profilesByName(groups, groupName)
	for groupIndex := range groups {
		group := &groups[groupIndex]
		upstream := upstreamGroups(group, groupsByName)
		for taskIndex := range group.Tasks {
			task := &group.Tasks[taskIndex]
			for refIndex := range task.StorageRef {
				ref := &task.StorageRef[refIndex]
				for inputIndex := range ref.Inputs {
					input := &ref.Inputs[inputIndex]
					if convutils.Deref(input.Directory.Get(), "") != "" {
						continue
					}
					location := fmt.Sprintf("%s: storageRef '%s': inputs[%d]", taskLocation(group, taskIndex, task), ref.GetName(), inputIndex)
					if err := validateStorageInput(location, ref.GetName(), input, groupName(group), upstream, groupsByName); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func validateStorageInput(location, storage string, input *workloadsApi.WorkflowStorageRefInput, readingGroup string,
	upstream datastructs.Set[string], groupsByName map[string]*workloadsApi.WorkflowGroupsInner,
) *workloadsApi.Error {
	inputGroupName := convutils.Deref(input.Group.Get(), "")
	inputGroup, exists := groupsByName[inputGroupName]
	if !exists {
		return badRequest(fmt.Sprintf("%s: group '%s' doesn't exist", location, inputGroupName))
	}
	if !upstream.Has(inputGroupName) {
		return badRequest(fmt.Sprintf("%s: group '%s' must be a group that group '%s' depends on, directly or through other groups",
			location, inputGroupName, readingGroup))
	}

	inputTask := inputTaskName(inputGroup, input)
	if inputTask == "" {
		return badRequest(fmt.Sprintf("%s: value for 'task' must be provided when group '%s' has more than one task", location, inputGroupName))
	}
	for taskIndex := range inputGroup.Tasks {
		task := &inputGroup.Tasks[taskIndex]
		if taskName(inputGroup, task) != inputTask {
			continue
		}
		for refIndex := range task.StorageRef {
			if task.StorageRef[refIndex].GetName() == storage && task.StorageRef[refIndex].Output.Get() != nil {
				// Argo ends a group with a leader once the leader ends, and only then stops the group's other tasks and
				// uploads their outputs, so the groups that depend on it could start before these outputs exist.
				if followsLeader(inputGroup, task) {
					return badRequest(fmt.Sprintf("%s: reading the output of task '%s' is not supported yet, since it isn't the leader "+
						"of group '%s'", location, inputTask, inputGroupName))
				}
				return nil
			}
		}
		return badRequest(fmt.Sprintf("%s: task '%s' of group '%s' has no output in storage '%s'", location, inputTask, inputGroupName, storage))
	}
	return badRequest(fmt.Sprintf("%s: task '%s' is not a task of group '%s'", location, inputTask, inputGroupName))
}

// upstreamGroups are the groups that the group depends on, directly or through other groups.
func upstreamGroups(group *workloadsApi.WorkflowGroupsInner, groupsByName map[string]*workloadsApi.WorkflowGroupsInner) datastructs.Set[string] {
	upstream := datastructs.NewSet[string]()
	pending := []*workloadsApi.WorkflowGroupsInner{group}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, dependency := range current.DependsOn {
			name := convutils.Deref(dependency, "")
			if !upstream.Has(name) {
				upstream.Add(name)
				pending = append(pending, groupsByName[name])
			}
		}
	}
	return upstream
}

func validateName(location, name string) *workloadsApi.Error {
	if !namePattern.MatchString(name) {
		return badRequest(location + ": the name must begin with a lowercase letter, end with a lowercase letter or a digit, " +
			"contain only lowercase letters, digits and '-', and be at most 63 characters long")
	}
	if strings.HasPrefix(name, runaiTaskPrefix) {
		return badRequest(fmt.Sprintf("%s: the name can't begin with '%s', which is reserved for the tasks that Run:ai adds "+
			"to the workflow", location, runaiTaskPrefix))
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
