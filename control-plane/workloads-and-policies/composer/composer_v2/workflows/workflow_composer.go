/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflows

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/argoproj/argo-workflows/v4/pkg/apis/workflow"
	wfv1 "github.com/argoproj/argo-workflows/v4/pkg/apis/workflow/v1alpha1"
	clusterApi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer/composer_v2"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/itemized"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	openapi "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	corev1 "k8s.io/api/core/v1"
)

const (
	mainTemplate  = "main"
	mainContainer = "main"

	// Argo's templates share one namespace, and their names allow only letters, digits and '-', so the user's names
	// alone could give a group and a task, or the tasks of two groups, the same template name: group 'a' with task
	// 'b-c', and group 'a-b' with task 'c'. The prefixes keep groups apart from tasks, and the group's index keeps
	// apart the tasks of different groups.
	groupTemplatePrefix = "group-"
	taskTemplatePrefix  = "task-"

	// The cluster's integrator identifies the pods of a Run:ai workflow by this label.
	workflowPodLabel = "run.ai/workflow"
	// A task's pods, and the PodGroups that the pod-grouper creates from their labels, carry the names of the task and
	// its group. Argo's node name of a single task has only the task, so the integrator reads the group from here.
	workflowGroupLabel = "run.ai/workflow-group"
	workflowTaskLabel  = "run.ai/workflow-task"

	// The priority class and preemptibility are labels on the Workflow, where the cluster's integrator reads them, and
	// on its pods, where KAI's pod-grouper reads them. The pod-grouper gives a pod without them the Workflow kind's
	// defaults, and prefers the label over the pod's spec.priorityClassName.
	priorityClassLabel = "priorityClassName"

	workflowIdEnvVar = "RUNAI_WORKFLOW_ID"
)

// WorkflowTarget is the composed Argo Workflow, with the configuration for the WorkloadRunner's plugins, such as the
// user credentials that the personal-credentials plugin copies to the workflow's namespace.
type WorkflowTarget struct {
	Workflow wfv1.Workflow
	Config   openapi.WorkloadV2Configuration
}

type WorkflowComposer struct {
	fc              *composer.FieldsComposer
	assetsMapping   []workloadsApi.AssetsMapping
	actualNodePools []clusterApi.Nodepool

	WorkloadRequirements composer.WorkloadRequirements
}

// workflowProfiles are the workflow's profiles by their names, which its tasks reference.
type workflowProfiles struct {
	compute   map[string]*workloadsApi.WorkflowComputeProfile
	placement map[string]*workloadsApi.WorkflowPlacementProfile
	s3        map[string]*workloadsApi.WorkflowS3Instance
	// groups aren't really profiles, but they behave like a reference in some cases to it is helpful to keep
	// them here as well. one example: a storage input can leave out its task when the group it names has a single task, and
	// the input's S3 key then needs the name of that task, which only its group has, so we can load it from her
	groups map[string]*workloadsApi.WorkflowGroupsInner
}

func NewWorkflowComposer(workloadType string, workloadName string, projectName string, namespace string, requester string,
	assetsMapping []workloadsApi.AssetsMapping, options composer.FieldsComposerOptions, actualNodePools []clusterApi.Nodepool,
) *WorkflowComposer {
	return &WorkflowComposer{
		fc: &composer.FieldsComposer{
			WorkloadType:      workloadType,
			WorkloadName:      workloadName,
			Namespace:         namespace,
			SubmittedBy:       requester,
			ProjectName:       projectName,
			Options:           options,
			ItemizedNumbering: make(itemized.ItemizedNumbering),
		},
		assetsMapping:   assetsMapping,
		actualNodePools: actualNodePools,
	}
}

func (wc *WorkflowComposer) WithClusterStorageConfig(config composer.ClusterStorageConfig) *WorkflowComposer {
	wc.fc.WithClusterStorageConfig(config)
	return wc
}

// Compose translates the workflow spec into an Argo Workflow. Each task becomes a container template, a group of several
// tasks also becomes a DAG template of its tasks, and the workflow's main DAG runs the groups by their dependencies,
// after the resource tasks that create the PodGroup and the Service of each group of several tasks.
func (wc *WorkflowComposer) Compose(src *workloadsApi.WorkflowSpecSpec, target *WorkflowTarget) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if validationErr := validateWorkflowSpec(wc.fc.WorkloadName, src); validationErr != nil {
			return validationErr
		}

		wf := &target.Workflow
		meta := &wf.ObjectMeta
		wf.Spec.PodMetadata = &wfv1.Metadata{}

		runner := &composer.StepRunner{}
		runner.Batch(
			wc.fc.ComposeFullySaasInd(&meta.Labels, composer.BoolToMapString, composer.ControlPlaneManagedLabel),
			wc.fc.CopyBoolean(convutils.Ref(true), &meta.Labels, composer.BoolToMapString, composer.ConvertedFromNativeLabel),
			wc.fc.CopyString(convutils.Ref(wc.fc.SubmittedBy), &meta.Annotations, composer.StringToMapString, composer.SubmittedByAnnotation),

			wc.fc.CopyString(convutils.Ref(workflow.WorkflowKind), &wf.Kind, composer.StringToString, nil),
			wc.fc.CopyString(convutils.Ref(workflow.APIVersion), &wf.APIVersion, composer.StringToString, nil),

			wc.fc.CopyString(&wc.fc.Namespace, &meta.Namespace, composer.StringToString, nil),
			wc.fc.CopyString(&wc.fc.WorkloadName, &meta.Name, composer.StringToString, nil),
			wc.fc.ComposeNameAndTypeLabels(wc.fc.WorkloadName, wc.fc.WorkloadType, workflow.WorkflowKind, wc.fc.ProjectName, &meta.Labels, composer.MapToMapString, nil),
			wc.fc.CopyString(src.Category.Get(), &meta.Labels, composer.StringToMapString, composer.WorkloadCategoryLabel),
			wc.fc.CopyString(src.PriorityClass.Get(), &meta.Labels, composer.StringToMapString, priorityClassLabel),
			wc.fc.ComposePreemptibility(context.TODO(), src.Preemptibility.Get(), &meta.Labels, composer.PreemptibilityToK8sLabel, nil),

			wc.fc.CopyString(convutils.Ref(mainTemplate), &wf.Spec.Entrypoint, composer.StringToString, nil),
			wc.fc.CopyString(convutils.Ref(composer.RunaiScheduler), &wf.Spec.SchedulerName, composer.StringToString, nil),
			wc.fc.CopyString(&wc.fc.WorkloadName, &wf.Spec.PodMetadata.Labels, composer.StringToMapString, workflowPodLabel),
			wc.fc.CopyString(src.PriorityClass.Get(), &wf.Spec.PodMetadata.Labels, composer.StringToMapString, priorityClassLabel),
			wc.fc.ComposePreemptibility(context.TODO(), src.Preemptibility.Get(), &wf.Spec.PodMetadata.Labels,
				composer.PreemptibilityToK8sLabel, nil),
			// The row of each task comes from its pod rather than from the control plane, so the pod carries the
			// workflow's category and submitter as well. Without a category, both the workflow and its tasks get the
			// default category of their kinds.
			wc.fc.CopyString(src.Category.Get(), &wf.Spec.PodMetadata.Labels, composer.StringToMapString, composer.WorkloadCategoryLabel),
			wc.fc.CopyString(convutils.Ref(wc.fc.SubmittedBy), &wf.Spec.PodMetadata.Annotations, composer.StringToMapString,
				composer.SubmittedByAnnotation),
		)
		runner.Run(wc.composeTemplates(src, target))

		return runner.Error()
	}
}

func (wc *WorkflowComposer) composeTemplates(src *workloadsApi.WorkflowSpecSpec, target *WorkflowTarget) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		main := wfv1.Template{Name: mainTemplate, DAG: &wfv1.DAGTemplate{}}
		var groupsTemplates []wfv1.Template
		mainDAGTaskNames := mainDAGTaskNames(src.Groups)
		profiles := &workflowProfiles{
			compute:   profilesByName(src.Compute, (*workloadsApi.WorkflowComputeProfile).GetName),
			placement: profilesByName(src.Placement, (*workloadsApi.WorkflowPlacementProfile).GetName),
			s3:        profilesByName(src.GetStorage().S3, (*workloadsApi.WorkflowS3Instance).GetName),
			groups:    profilesByName(src.Groups, groupName),
		}

		runner := &composer.StepRunner{}
		for groupIndex := range src.Groups {
			group := &src.Groups[groupIndex]
			nodePools := groupNodePools(src, group)
			tasksTemplates := make([]wfv1.Template, len(group.Tasks))
			for taskIndex := range group.Tasks {
				runner.Run(wc.composeTaskTemplate(groupIndex, group, &group.Tasks[taskIndex], nodePools, profiles, target,
					&tasksTemplates[taskIndex]))
			}
			if err := runner.Error(); err != nil {
				return err
			}

			groupTask := wfv1.DAGTask{Name: mainDAGTaskNames[groupName(group)], Dependencies: groupDependencies(group, mainDAGTaskNames)}
			// The integrator parses the group and the task from Argo's node name, which is the path of DAG tasks to the
			// task: a single task is its own group, <workflow>.<task>(<retry>), and only a group of several tasks gets a
			// DAG template, whose tasks are <workflow>.<group>(<retry>).<task>.
			if len(tasksTemplates) == 1 {
				groupTask.Template = tasksTemplates[0].Name
			} else {
				resourcesTemplates := make([]wfv1.Template, 2)
				runner.Batch(
					wc.composeGroupPodGroup(src, group, &target.Workflow, &resourcesTemplates[0]),
					wc.composeGroupService(group, &target.Workflow, &resourcesTemplates[1]),
				)
				if err := runner.Error(); err != nil {
					return err
				}
				// The resource tasks are in the main DAG rather than in the group's DAG, since a retry of the group runs
				// its DAG again, and creating an object that exists fails. They wait for the group's dependencies, so that
				// the PodGroup is created right before its pods: KRM's pod-group-assigner retries a PodGroup without pods
				// as an error. The group keeps its own dependencies, which its progress lists.
				dependencies := groupTask.Dependencies
				groupTask.Dependencies = slices.Clone(dependencies)
				for _, resourceTemplate := range resourcesTemplates {
					main.DAG.Tasks = append(main.DAG.Tasks, wfv1.DAGTask{
						Name:         resourceTemplate.Name,
						Template:     resourceTemplate.Name,
						Dependencies: dependencies,
					})
					groupTask.Dependencies = append(groupTask.Dependencies, resourceTemplate.Name)
				}
				groupsTemplates = append(groupsTemplates, resourcesTemplates...)

				groupTemplate := wfv1.Template{Name: groupTemplatePrefix + groupName(group), DAG: &wfv1.DAGTemplate{}}
				for taskIndex := range group.Tasks {
					task := &group.Tasks[taskIndex]
					dagTask := wfv1.DAGTask{
						Name:     taskName(group, task),
						Template: tasksTemplates[taskIndex].Name,
					}
					// The group ends with its leader's result, whatever the results of its other tasks.
					if followsLeader(group, task) {
						dagTask.ContinueOn = &wfv1.ContinueOn{Failed: true, Error: true}
					}
					groupTemplate.DAG.Tasks = append(groupTemplate.DAG.Tasks, dagTask)
				}
				// Argo restarts the group as a whole, once all its tasks end.
				runner.Run(wc.composeTaskRetry(wholeGroupRetry(group), &groupTemplate, taskRetryToTemplate, nil))
				if err := runner.Error(); err != nil {
					return err
				}
				groupTask.Template = groupTemplate.Name
				groupsTemplates = append(groupsTemplates, groupTemplate)
			}
			main.DAG.Tasks = append(main.DAG.Tasks, groupTask)
			groupsTemplates = append(groupsTemplates, tasksTemplates...)
		}

		target.Workflow.Spec.Templates = append([]wfv1.Template{main}, groupsTemplates...)
		return nil
	}
}

func (wc *WorkflowComposer) composeTaskTemplate(groupIndex int, group *workloadsApi.WorkflowGroupsInner,
	task *workloadsApi.WorkflowTask, nodePools []string, profiles *workflowProfiles, target *WorkflowTarget, template *wfv1.Template,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		name := taskName(group, task)
		template.Container = &corev1.Container{}
		container := template.Container
		credsCookie := &composer_v2.PersonalCredsCookie{WorkloadName: wc.fc.WorkloadName}
		var envVarsUsingCreds []composer.EnvVarInfo
		var patch podSpecPatch

		runner := &composer.StepRunner{}
		runner.Batch(
			wc.fc.CopyString(convutils.Ref(fmt.Sprintf("%s%d-%s", taskTemplatePrefix, groupIndex, name)), &template.Name, composer.StringToString, nil),
			wc.fc.CopyString(convutils.Ref(mainContainer), &container.Name, composer.StringToString, nil),
			wc.fc.ComposeLabels(task.Labels, &template.Metadata.Labels, composer.MapToMapString, nil),
			wc.fc.CopyString(convutils.Ref(groupName(group)), &template.Metadata.Labels, composer.StringToMapString, workflowGroupLabel),
			wc.fc.CopyString(&name, &template.Metadata.Labels, composer.StringToMapString, workflowTaskLabel),
			wc.fc.ComposeAnnotations(task.Annotations, &template.Metadata.Annotations, composer.MapToMapString, nil),
			// After the task's annotations, so that the task can't leave its group's PodGroup.
			wc.composeJoinPodGroup(group, &template.Metadata.Annotations),

			wc.fc.CopyString(task.Image.Get(), &container.Image, composer.StringToString, nil),
			wc.fc.CopyString(composer.EnumToString(task.ImagePullPolicy.Get()), &container.ImagePullPolicy, composer.StringToString, nil),
			wc.fc.CopyString(task.Command.Get(), &container.Command, composer.UnixStrToStringArray, nil),
			wc.fc.CopyString(task.Args.Get(), &container.Args, composer.UnixStrToStringArray, nil),
			wc.fc.ComposeEnvironmentVariables(wc.assetsMapping, task.EnvironmentVariables, &container.Env, composer.EnvVarsToK8sEnv, nil, &envVarsUsingCreds),
			// After the task's environment variables, so that a variable that the task sets itself is kept.
			wc.fc.ComposeHomeDirEnvVar(task.CreateHomeDir.Get(), &container.Env, composer.EnvVarsToK8sEnv, nil),
			wc.composeWorkflowIdEnvVar(&container.Env, composer.EnvVarsToK8sEnv, nil),
			wc.composeGroupHostsEnvVars(group, name, &container.Env, composer.EnvVarsToK8sEnv, nil),
			wc.composeArgoNodeNameEnvVar(group, &container.Env, composer.EnvVarsToK8sEnv, nil),
			wc.composeGroupHostname(group, name, &patch),
			wc.fc.CopyString(task.WorkingDir.Get(), &container.WorkingDir, composer.StringToString, nil),
			wc.fc.CopyBoolean(task.Stdin.Get(), &container.Stdin, composer.BoolToBool, nil),
			wc.fc.CopyBoolean(task.Tty.Get(), &container.TTY, composer.BoolToBool, nil),
			wc.fc.ComposeTerminationGracePeriod(context.TODO(), task.TerminationGracePeriodSeconds.Get(), &patch.TerminationGracePeriodSeconds,
				composer.NonZeroIntToInt, nil),

			wc.fc.ComposeImagePullSecrets(wc.assetsMapping, task.ImagePullSecrets,
				&imagePullSecretsTarget{spec: &target.Workflow.Spec, config: &target.Config}, imagePullSecretsToWorkflow, credsCookie),
		)
		runner.Run(wc.fc.ComposeEnvVarsUsingCreds(envVarsUsingCreds,
			&composer_v2.EnvVarUsingCredTarget{Config: &target.Config, EnvVars: &container.Env}, composer_v2.EnvVarsUsingCredSetter, credsCookie))
		if probes := task.Probes.Get(); probes != nil {
			runner.Run(wc.fc.ComposeReadinessProbe(probes.Readiness.Get(), &container.ReadinessProbe, composer.ProbeToK8s, nil))
		}
		runner.Run(wc.composeSecurity(task.Security.Get(), template, &patch))
		if computeRef := convutils.Deref(task.ComputeRef.Get(), ""); computeRef != "" {
			runner.Run(wc.composeCompute(computeRef, profiles.compute[computeRef], template))
		}
		placementRef := convutils.Deref(task.PlacementRef.Get(), "")
		runner.Run(wc.composePlacement(nodePools, placementRef, profiles.placement[placementRef], template))
		runner.Batch(
			wc.composeTaskStorage(task.Storage.Get(), task.CreateHomeDir.Get(), template),
			wc.composeStorageRefs(group, task, profiles, template),
			wc.fc.ComposeWorkflowWrapper(append(wrapperExitCodeOptions(group, task), wc.wrapperGroupOptions(group, name)...),
				template, workflowWrapperToTemplate, nil),
			wc.composePodSpecPatch(&patch, &template.PodSpecPatch, podSpecPatchToString, nil),
		)
		// A group of several tasks restarts as a whole, by its retry, so only the task of a single-task group retries on
		// its own. The wrapper retries the leader's other tasks, in their containers.
		if len(group.Tasks) == 1 {
			runner.Run(wc.composeTaskRetry(task.Retry.Get(), template, taskRetryToTemplate, nil))
		}
		// Argo stops a daemon once the tasks of its DAG that aren't daemons end, which in a group with a leader is the
		// leader.
		if followsLeader(group, task) {
			runner.Run(wc.fc.CopyBoolean(convutils.Ref(true), &template.Daemon, composer.BoolToBool, nil))
		}
		if err := runner.Error(); err != nil {
			return workloadsApi.NewError(err.Code, fmt.Sprintf("group '%s', task '%s': %s", groupName(group), name, err.Message))
		}
		return nil
	}
}

// composeWorkflowIdEnvVar composes the workflow's ID in Run:ai into the task's environment variables. Workloads-manager
// assigns the ID only after the composer, and labels each template with it, so the task reads it from its pod's label,
// which Argo copies from the template.
func (wc *WorkflowComposer) composeWorkflowIdEnvVar(target any, setter composer.FnEnvVarSetter, cookie any) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		return setter([]composer.EnvVarInfo{{
			Name:      workflowIdEnvVar,
			ValueType: composer.EnvValuePodFieldRef,
			ValueFrom: fmt.Sprintf("metadata.labels['%s']", commonconstants.TopOwnerWorkloadIdLabel),
		}}, target, cookie)
	}
}

// composeTaskRetry composes the task's retry. A task without a retry, or with a limit of 0, isn't retried.
func (wc *WorkflowComposer) composeTaskRetry(src *workloadsApi.TaskRetry, target any, setter fnTaskRetrySetter, cookie any,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if src == nil || src.GetLimit() == 0 {
			return nil
		}
		return setter(src, target, cookie)
	}
}

// wholeGroupRetry is the retry with which Argo restarts a group of several tasks as a whole. A group with a leader
// restarts by its leader's limit. A group without a leader restarts up to the sum of its tasks' limits, the closest to
// OSMO, which counts each task's restarts against its own limit.
func wholeGroupRetry(group *workloadsApi.WorkflowGroupsInner) *workloadsApi.TaskRetry {
	leader := convutils.Deref(group.Leader.Get(), "")
	var limit int64
	for index := range group.Tasks {
		task := &group.Tasks[index]
		if leader == "" || leader == taskName(group, task) {
			retry := task.GetRetry()
			limit += int64(retry.GetLimit())
		}
	}
	if limit > math.MaxInt32 {
		limit = math.MaxInt32
	}
	retry := &workloadsApi.TaskRetry{}
	retry.SetLimit(int32(limit))
	return retry
}

// composePodSpecPatch composes the fields of the task's pod that the template has no field for, which Argo merges into
// the pod.
func (wc *WorkflowComposer) composePodSpecPatch(src *podSpecPatch, target any, setter fnPodSpecPatchSetter, cookie any,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if composer.IsEmpty(*src) {
			return nil
		}
		return setter(src, target, cookie)
	}
}

func profilesByName[T any](profiles []T, name func(*T) string) map[string]*T {
	byName := make(map[string]*T, len(profiles))
	for index := range profiles {
		byName[name(&profiles[index])] = &profiles[index]
	}
	return byName
}

func mainDAGTaskNames(groups []workloadsApi.WorkflowGroupsInner) map[string]string {
	names := make(map[string]string, len(groups))
	for index := range groups {
		group := &groups[index]
		names[groupName(group)] = mainDAGTaskName(group)
	}
	return names
}

func mainDAGTaskName(group *workloadsApi.WorkflowGroupsInner) string {
	if len(group.Tasks) == 1 {
		return taskName(group, &group.Tasks[0])
	}
	return groupName(group)
}

func groupDependencies(group *workloadsApi.WorkflowGroupsInner, mainDAGTaskNames map[string]string) []string {
	var dependencies []string
	for _, dependency := range group.DependsOn {
		groupName := convutils.Deref(dependency, "")
		name := mainDAGTaskNames[groupName]
		if !slices.Contains(dependencies, name) {
			dependencies = append(dependencies, name)
		}
	}
	return dependencies
}

// wrapperExitCodeOptions are the wrapper's options for the task's exit codes: those that end the task as succeeded, and
// those that retry it. The wrapper retries the leader's other tasks itself, in their containers, since Argo doesn't
// retry a daemon, so they also get their number of retries, 0 without a retry.
func wrapperExitCodeOptions(group *workloadsApi.WorkflowGroupsInner, task *workloadsApi.WorkflowTask) []string {
	var options []string
	retry := task.GetRetry()
	if len(task.SuccessExitCodes) > 0 {
		options = append(options, "--complete", exitCodeRanges(task.SuccessExitCodes))
	}
	if len(retry.OnExitCodes) > 0 {
		options = append(options, "--reschedule", exitCodeRanges(retry.OnExitCodes))
	}
	if followsLeader(group, task) {
		options = append(options, "--retries", strconv.Itoa(int(retry.GetLimit())))
	}
	return options
}

// followsLeader is whether the task is one of the other tasks of a group with a leader, which end once the leader ends:
// Argo's daemons, whose results don't change the group's.
func followsLeader(group *workloadsApi.WorkflowGroupsInner, task *workloadsApi.WorkflowTask) bool {
	leader := convutils.Deref(group.Leader.Get(), "")
	return leader != "" && leader != taskName(group, task)
}

// exitCodeRanges are the ranges as the wrapper takes them, separated by commas, such as "0-2,5-5".
func exitCodeRanges(ranges []workloadsApi.TaskExitCodeRange) string {
	items := make([]string, len(ranges))
	for index := range ranges {
		items[index] = fmt.Sprintf("%d-%d", ranges[index].GetFrom(), ranges[index].GetTo())
	}
	return strings.Join(items, ",")
}
