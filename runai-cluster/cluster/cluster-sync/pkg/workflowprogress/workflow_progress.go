/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflowprogress

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/dsx-ai-factory/run-ai/runai-application-packages/datastructs"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/constants"
	workflow "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/thirdpartyapi/argo/v1alpha1"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
)

type EntryType string

const (
	EntryGroup   EntryType = "group"
	EntryAttempt EntryType = "attempt"
	EntryTask    EntryType = "task"
)

// ProgressEntry is the progress of a group of a workflow, of an attempt of a group, or of a task of an attempt.
type ProgressEntry struct {
	Path       string
	Type       EntryType
	Name       string
	ParentPath string
	DependsOn  []string
	// Attempt is the number of an attempt, starting at 1.
	Attempt    int32
	Status     string
	Message    string
	StartedAt  *metav1.Time
	FinishedAt *metav1.Time
	PodUID     types.UID
	NodeName   string
	ExitCode   *int32
	Action     string
}

// The statuses of the progress' entries, which are Argo's phases of their nodes until the status model sets the
// statuses of a workflow's groups, attempts and tasks.
const (
	progressPending   = "Pending"
	progressRunning   = "Running"
	progressCompleted = "Completed"
	progressFailed    = "Failed"
	progressOmitted   = "Omitted"
	// progressPreempted replaces Failed for an entry whose pod the scheduler evicted.
	progressPreempted = "Preempted"
	// progressStopped replaces Failed for an entry that ended when its workflow was canceled, as the workflow is
	// Stopped.
	progressStopped = "Stopped"
)

// An exit action is the action that is determined for a task when it exits, by its exit code. The wrapper reports it,
// and for a task without the wrapper's report it is derived from Argo's phases.
const (
	exitActionComplete   = "COMPLETE"
	exitActionFail       = "FAIL"
	exitActionReschedule = "RESCHEDULE"
)

// exitCodeParameter is the task's output in which the wrapper reports the exit code of the task's command and its
// action, such as "6:RESCHEDULE".
const exitCodeParameter = "runai-exit-code"

// The indexes of the fields of the wrapper's report, <code>:<action>[:<tasks>[:<cause>]].
const (
	exitFieldCode = iota
	exitFieldAction
	exitFieldTasks
	exitFieldCause
	// exitFields is the number of fields of the wrapper's report, so it stays last.
	exitFields
)

// The causes that follow the group's tasks in the wrapper's report of a task that it rescheduled for its group.
const (
	causeStopped = "stopped"
	causeTimeout = "timeout"
)

// msgRescheduled replaces Argo's message of an attempt that the wrapper rescheduled, which is the failure of Argo's
// wait container on the missing dont-reschedule. The wrapper reschedules a command that a stop signal ended as well,
// so the exit code is all that tells why.
const msgRescheduled = "Rescheduled: the command exited with code %d."

// The messages of an attempt that the wrapper rescheduled for its group, or before its command started.
const (
	msgStoppedForRestart              = "Stopped for the group's restart, when %s asked to be rescheduled."
	msgStoppedForRestartOfStoppedTask = "Stopped for the group's restart, when %s was stopped."
	msgSyncStartTimeout               = "Rescheduled: the group's other tasks did not answer within the synchronized start's timeout: %s."
	msgRescheduledBeforeCommand       = "Rescheduled before the command started."
)

// The messages of a task of a group with a leader other than the leader, which ended without its command ending on its
// own.
const (
	msgStoppedByLeader = "Stopped when the leader ended."
	msgPodDeleted      = "The pod was deleted before it ended."
)

// msgCanceled replaces the message of an entry that ended when its workflow was canceled, which is Argo's, or the
// wrapper's rescheduling of a command that the cancel stopped.
const msgCanceled = "Stopped when the workflow was canceled."

// argoMainContainerPrefix starts Argo's message when the task's own container fails, while the failures of Argo's
// containers, such as wait, start with their names.
const argoMainContainerPrefix = "main: "

// argoRetrySuffix is the index of an attempt at the end of its node's name, <workflow>.<group>(<index>).
var argoRetrySuffix = regexp.MustCompile(`\((\d+)\)$`)

// Compute derives the progress of a Run:ai workflow from its Workflow and its pods: an entry for each group that Argo
// started, for each attempt of the group and for each task of the attempt. A group that hasn't started has no entries,
// since the control plane adds the groups and the tasks that haven't started from the workflow's spec. The entries are
// sorted by their paths, so that the same Workflow always has the same progress.
func Compute(wf *workflow.Workflow, pods []corev1.Pod) ([]ProgressEntry, error) {
	nodes, err := workflowNodes(wf)
	if err != nil {
		return nil, err
	}
	b := &progressBuilder{
		nodes:        nodes,
		nodeIdByName: make(map[string]string, len(nodes)),
		templates:    make(map[string]*workflow.Template, len(wf.Spec.Templates)),
		podUIDs:      make(map[string]types.UID, len(pods)),
		podsEndedAt:  make(map[string]metav1.Time, len(pods)),
		evictions:    workflowEvictions(wf),
		canceled:     canceledNodes(wf, nodes),
	}
	for id, node := range nodes {
		b.nodeIdByName[node.Name] = id
	}
	for i := range wf.Spec.Templates {
		b.templates[wf.Spec.Templates[i].Name] = &wf.Spec.Templates[i]
	}
	for i := range pods {
		if id := pods[i].Annotations[constants.ArgoNodeIdAnnotationKey]; id != "" {
			b.podUIDs[id] = pods[i].UID
			if endedAt := podEndedAt(&pods[i]); !endedAt.IsZero() {
				b.podsEndedAt[id] = endedAt
			}
		}
	}

	main := b.templates[wf.Spec.Entrypoint]
	if main == nil || main.DAG == nil {
		return nil, nil
	}
	// The main DAG has a task for each group, which is named after the group's task when the group has a single task,
	// and the resource tasks that create the PodGroup and the Service of each group of several tasks. A resource task
	// has no group, so it's left out of the progress and of the dependencies of its group.
	groupOfMainTask := make(map[string]string, len(main.DAG.Tasks))
	for _, task := range main.DAG.Tasks {
		groupOfMainTask[task.Name] = b.templateGroup(task.Template)
	}
	for _, task := range main.DAG.Tasks {
		group := groupOfMainTask[task.Name]
		groupNodeId, started := b.nodeIdByName[wf.Name+"."+task.Name]
		if group == "" || !started {
			continue
		}
		var dependsOn []string
		for _, dependency := range task.Dependencies {
			if dependencyGroup := groupOfMainTask[dependency]; dependencyGroup != "" {
				dependsOn = append(dependsOn, dependencyGroup)
			}
		}
		b.addGroup(group, dependsOn, groupNodeId, task.Template)
	}

	slices.SortFunc(b.entries, func(a, b ProgressEntry) int {
		return strings.Compare(a.Path, b.Path)
	})
	return b.entries, nil
}

// workflowNodes returns the Workflow's nodes, which Argo compresses into compressedNodes, the base64 of their gzipped
// JSON, once the Workflow's status is over 1 MB.
func workflowNodes(wf *workflow.Workflow) (workflow.Nodes, error) {
	if wf.Status.CompressedNodes == "" {
		return wf.Status.Nodes, nil
	}
	compressed, err := base64.StdEncoding.DecodeString(wf.Status.CompressedNodes)
	if err != nil {
		return nil, fmt.Errorf("decode the compressed nodes of workflow %s: %w", wf.Name, err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("decompress the nodes of workflow %s: %w", wf.Name, err)
	}
	nodes := workflow.Nodes{}
	decodeErr := json.NewDecoder(reader).Decode(&nodes)
	if err := errors.Join(decodeErr, reader.Close()); err != nil {
		return nil, fmt.Errorf("decode the nodes of workflow %s: %w", wf.Name, err)
	}
	return nodes, nil
}

// workflowEvictions returns the scheduler's messages of the Workflow's pods that the scheduler evicted, by their Argo
// node IDs, as the integrator records them. An annotation that isn't a JSON object, which only a manual edit can make,
// is logged and taken as empty, so that it won't hide the rest of the progress.
func workflowEvictions(wf *workflow.Workflow) map[string]string {
	evictions := map[string]string{}
	recorded := wf.Annotations[commonconstants.WorkflowEvictionsAnnotation]
	if recorded == "" {
		return evictions
	}
	if err := json.Unmarshal([]byte(recorded), &evictions); err != nil {
		zap.S().Warnf("Ignoring the evictions of Workflow <%s/%s>, which aren't a JSON object: %s",
			wf.Namespace, wf.Name, err.Error())
		return map[string]string{}
	}
	return evictions
}

// canceledNodes returns the IDs of the nodes that ended when the workflow was canceled, rather than on their own. Cancel
// terminates the Workflow: Argo stops the pods that run, whose wrapper reschedules a command that a stop signal ended,
// fails the attempts that haven't started, without an exit code, and retries none of them. So an attempt of a task
// ended by the cancel when it failed without its command failing, unless Argo had already retried it. An attempt of a
// group of several tasks ended by the cancel when it failed and none of its tasks failed on its own, and so did a group
// whose last attempt did.
func canceledNodes(wf *workflow.Workflow, nodes workflow.Nodes) datastructs.Set[string] {
	canceled := datastructs.NewSet[string]()
	if wf.Spec.Shutdown == "" {
		return canceled
	}
	retried := datastructs.NewSet[string]()
	for _, node := range nodes {
		if node.Type == workflow.NodeTypeRetry && len(node.Children) > 0 {
			retried.Add(node.Children[:len(node.Children)-1]...)
		}
	}

	// the attempts of groups of several tasks, which are the boundaries of their tasks, that have a task whose command
	// failed
	commandFailed := datastructs.NewSet[string]()
	for id, node := range nodes {
		if node.Type != workflow.NodeTypePod || !nodeFailed(node) || retried.Has(id) || retried.Has(node.BoundaryID) {
			continue
		}
		if exit := taskExit(node); exit.action == exitActionFail && exit.exitCode != nil {
			commandFailed.Add(node.BoundaryID)
			continue
		}
		canceled.Add(id)
	}
	for id, node := range nodes {
		if node.Type == workflow.NodeTypeDAG && nodeFailed(node) && !retried.Has(id) && !commandFailed.Has(id) {
			canceled.Add(id)
		}
	}
	for id, node := range nodes {
		if node.Type == workflow.NodeTypeRetry && len(node.Children) > 0 &&
			canceled.Has(node.Children[len(node.Children)-1]) {
			canceled.Add(id)
		}
	}
	return canceled
}

func nodeFailed(node workflow.NodeStatus) bool {
	return node.Phase == workflow.NodeFailed || node.Phase == workflow.NodeError
}

// progressPath is the path of a progress entry, which is unique in the workflow. A group's path is its name, such as
// "train", an attempt's path adds the attempt's number, starting at 1, to its group's path, such as "train(1)", and a
// task's path adds the task's name to its attempt's path, such as "train(1).worker".
type progressPath string

func groupPath(group string) progressPath {
	return progressPath(group)
}

func (p progressPath) attempt(attempt int32) progressPath {
	return progressPath(fmt.Sprintf("%s(%d)", p, attempt))
}

func (p progressPath) task(task string) progressPath {
	return p + "." + progressPath(task)
}

type progressBuilder struct {
	nodes workflow.Nodes
	// nodeIdByName are the IDs of the nodes by their names, which Argo builds from the names of the workflow and of the
	// DAG tasks, such as "<workflow>.<task>(<index>).<task>", so they aren't the paths of the progress' entries.
	nodeIdByName map[string]string
	templates    map[string]*workflow.Template
	// podUIDs are the UIDs of the tasks' pods, by the IDs of their nodes.
	podUIDs map[string]types.UID
	// podsEndedAt are the times that the tasks' pods ended, by the IDs of their nodes.
	podsEndedAt map[string]metav1.Time
	// evictions are the scheduler's messages of the pods that it evicted, by the IDs of their nodes.
	evictions map[string]string
	// canceled are the IDs of the nodes that ended when the workflow was canceled.
	canceled datastructs.Set[string]
	entries  []ProgressEntry
}

// templateGroup returns the group of a main DAG task's template. The template of a task has the group's label, and
// the DAG template of a group of several tasks has the templates of its tasks.
func (b *progressBuilder) templateGroup(name string) string {
	template := b.templates[name]
	if template == nil {
		return ""
	}
	if template.DAG == nil {
		return template.Metadata.Labels[constants.WorkflowGroupLabelKey]
	}
	for _, task := range template.DAG.Tasks {
		if taskTemplate := b.templates[task.Template]; taskTemplate != nil {
			if group := taskTemplate.Metadata.Labels[constants.WorkflowGroupLabelKey]; group != "" {
				return group
			}
		}
	}
	return ""
}

// addGroup adds a group and its attempts. A group that has a retry strategy is a Retry node, whose children are its
// attempts, while a group without one runs once, and its node is also its single attempt.
func (b *progressBuilder) addGroup(group string, dependsOn []string, groupNodeId, template string) {
	groupNode := b.nodes[groupNodeId]
	b.add(groupNodeId, ProgressEntry{
		Path:      string(groupPath(group)),
		Type:      EntryGroup,
		Name:      group,
		DependsOn: dependsOn,
	})

	switch groupNode.Type {
	case workflow.NodeTypeSkipped:
		// Argo won't run the group, so it has no attempts.
	case workflow.NodeTypeRetry:
		// Argo's index of an attempt starts at 0, while its number starts at 1.
		for _, attemptNodeId := range groupNode.Children {
			if index, found := attemptIndex(b.nodes[attemptNodeId].Name); found {
				b.addAttempt(group, index+1, attemptNodeId, template)
			}
		}
	default:
		b.addAttempt(group, 1, groupNodeId, template)
	}
}

// addAttempt adds an attempt and its tasks. The attempt of a group of a single task is the task's pod, while the
// attempt of a group of several tasks is a DAG, whose tasks have it as their boundary.
func (b *progressBuilder) addAttempt(group string, attempt int32, attemptNodeId, template string) {
	attemptNode := b.nodes[attemptNodeId]
	path := groupPath(group).attempt(attempt)
	b.add(attemptNodeId, ProgressEntry{
		Path:       string(path),
		Type:       EntryAttempt,
		Name:       group,
		ParentPath: string(groupPath(group)),
		Attempt:    attempt,
	})

	if attemptNode.Type == workflow.NodeTypePod {
		b.addTask(path, attemptNodeId, template)
		return
	}
	for taskNodeId, taskNode := range b.nodes {
		if taskNode.BoundaryID == attemptNodeId && taskNode.Type == workflow.NodeTypePod {
			b.addTask(path, taskNodeId, taskNode.TemplateName)
		}
	}
}

// addTask adds a task, unless its template isn't a task's.
func (b *progressBuilder) addTask(attemptPath progressPath, taskNodeId, template string) {
	task := ""
	if taskTemplate := b.templates[template]; taskTemplate != nil {
		task = taskTemplate.Metadata.Labels[constants.WorkflowTaskLabelKey]
	}
	if task == "" {
		return
	}
	taskNode := b.nodes[taskNodeId]
	exit := taskExit(taskNode)
	entry := ProgressEntry{
		Path:       string(attemptPath.task(task)),
		Type:       EntryTask,
		Name:       task,
		ParentPath: string(attemptPath),
		PodUID:     b.podUIDs[taskNodeId],
		NodeName:   taskNode.HostNodeName,
		ExitCode:   exit.exitCode,
		Action:     exit.action,
	}
	b.add(taskNodeId, entry)
}

// taskExitReport is how a task exited: the exit code of its command, which is nil when the command didn't run, and its
// action. A task that the wrapper rescheduled for its group also has the group's tasks that caused it, and the cause:
// the task whose STOP stopped it, with causeStopped when that task got a stop signal, or the tasks that didn't answer at
// the synchronized start's barrier, with causeTimeout.
type taskExitReport struct {
	exitCode *int32
	action   string
	tasks    []string
	cause    string
	// reported is whether the wrapper reported it.
	reported bool
}

// taskExit returns how the task exited, as the wrapper reports it. A task without the wrapper's report, such as one
// whose wrapper was killed, gets its container's exit code and an action derived from Argo's phase.
func taskExit(node workflow.NodeStatus) taskExitReport {
	if node.Outputs != nil {
		for _, parameter := range node.Outputs.Parameters {
			if parameter.Name != exitCodeParameter {
				continue
			}
			if exit, parsed := parseTaskExit(parameter.Value); parsed {
				return exit
			}
		}
	}
	return taskExitReport{
		exitCode: exitCode(node),
		action:   taskExitAction(node.Phase),
	}
}

// parseTaskExit parses the wrapper's report, <code>:<action>[:<tasks>[:<cause>]], whose code is empty when the command
// didn't run, and whose tasks are separated by commas. A pod created before an upgrade reports only the first two.
func parseTaskExit(value string) (taskExitReport, bool) {
	fields := strings.SplitN(value, ":", exitFields)
	if len(fields) <= exitFieldAction || fields[exitFieldAction] == "" {
		return taskExitReport{}, false
	}
	exit := taskExitReport{
		action:   fields[exitFieldAction],
		reported: true,
	}
	if fields[exitFieldCode] != "" {
		code, err := strconv.ParseInt(fields[exitFieldCode], 10, 32)
		if err != nil {
			return taskExitReport{}, false
		}
		exit.exitCode = ptr.To(int32(code))
	}
	if len(fields) > exitFieldTasks && fields[exitFieldTasks] != "" {
		exit.tasks = strings.Split(fields[exitFieldTasks], ",")
	}
	if len(fields) > exitFieldCause {
		exit.cause = fields[exitFieldCause]
	}
	return exit, true
}

// add adds an entry with the status, the message and the times of its node. An entry whose pod the scheduler evicted is
// Preempted, with the scheduler's message, once Argo ends its node as failed, also when it's a task other than the
// leader whose command completed as the scheduler evicted it. A failed entry that the workflow's cancel ended is
// Stopped.
func (b *progressBuilder) add(nodeId string, entry ProgressEntry) {
	node := b.nodes[nodeId]
	template := b.templates[node.TemplateName]
	leaderFollower := template != nil && ptr.Deref(template.Daemon, false)
	entry.Status = progressStatus(node.Phase)
	entry.Message = nodeMessage(node)
	if leaderFollower {
		setLeaderFollowerStatus(&entry, node)
	}
	if eviction, evicted := b.evictions[nodeId]; evicted && (node.Phase == workflow.NodeFailed || node.Phase == workflow.NodeError) {
		entry.Status, entry.Message = progressPreempted, eviction
	}
	if entry.Status == progressFailed && b.canceled.Has(nodeId) {
		entry.Status, entry.Message = progressStopped, msgCanceled
	}
	entry.StartedAt = timeOrNil(node.StartedAt)
	entry.FinishedAt = timeOrNil(node.FinishedAt)
	if leaderFollower {
		entry.FinishedAt = b.leaderFollowerFinishedAt(nodeId, node)
	}
	b.entries = append(b.entries, entry)
}

// leaderFollowerFinishedAt returns when a task of a group with a leader, other than the leader, ended. Argo records the
// time that such a task got ready as its end, so the end comes from the task's pod. Once the pod is gone, a task that
// Argo stopped ends with its group's attempt, which ends when the leader ends.
func (b *progressBuilder) leaderFollowerFinishedAt(nodeId string, node workflow.NodeStatus) *metav1.Time {
	if node.Phase != workflow.NodeSucceeded && node.Phase != workflow.NodeFailed && node.Phase != workflow.NodeError {
		return nil
	}
	if endedAt, ended := b.podsEndedAt[nodeId]; ended {
		return &endedAt
	}
	if node.Phase == workflow.NodeSucceeded {
		return timeOrNil(b.nodes[node.BoundaryID].FinishedAt)
	}
	return timeOrNil(node.FinishedAt)
}

// podEndedAt returns the time that the pod's last container ended, once the pod ended.
func podEndedAt(pod *corev1.Pod) metav1.Time {
	var endedAt metav1.Time
	if pod.Status.Phase != corev1.PodSucceeded && pod.Status.Phase != corev1.PodFailed {
		return endedAt
	}
	for _, status := range pod.Status.ContainerStatuses {
		if terminated := status.State.Terminated; terminated != nil && terminated.FinishedAt.After(endedAt.Time) {
			endedAt = terminated.FinishedAt
		}
	}
	return endedAt
}

// setLeaderFollowerStatus sets the status of a task of a group with a leader other than the leader, which Argo runs as a
// daemon. Argo ends a daemon as Succeeded only when it stops it, once the leader ended, and as Failed or Error when it
// ends on its own, even when its command succeeded, or when its pod is deleted. Its status then comes from the action
// that the wrapper reported. The wrapper retries the task itself, so its RESCHEDULE is only a stopped container, unless
// the group's other tasks didn't answer at the synchronized start's barrier, which keeps its message. Without the
// wrapper's report, Argo's message tells why the task ended.
func setLeaderFollowerStatus(entry *ProgressEntry, node workflow.NodeStatus) {
	exit := taskExit(node)
	switch {
	case node.Phase == workflow.NodeSucceeded:
		// The command didn't end on its own, and Argo records no exit code of a daemon that it stopped.
		entry.Message, entry.ExitCode, entry.Action = msgStoppedByLeader, nil, ""
	case node.Phase != workflow.NodeFailed && node.Phase != workflow.NodeError:
	case entry.Action == exitActionComplete:
		entry.Status, entry.Message = progressCompleted, ""
	case entry.Action == exitActionReschedule && exit.reported && len(exit.tasks) == 0:
		entry.Message = msgPodDeleted
	}
}

// nodeMessage is the message of a node's entries. Every entry of a task's pod gets the message of its rescheduling, since
// the attempt and the group of a single task are the pod's node too.
func nodeMessage(node workflow.NodeStatus) string {
	if node.Type == workflow.NodeTypePod {
		if exit := taskExit(node); exit.reported && exit.action == exitActionReschedule {
			return rescheduledMessage(exit)
		}
	}
	return strings.TrimPrefix(node.Message, argoMainContainerPrefix)
}

// rescheduledMessage tells why the wrapper rescheduled the task: for its group, by its command's exit code, or by a stop
// signal before its command started.
func rescheduledMessage(exit taskExitReport) string {
	switch {
	case len(exit.tasks) > 0 && exit.cause == causeTimeout:
		return fmt.Sprintf(msgSyncStartTimeout, strings.Join(exit.tasks, ", "))
	case len(exit.tasks) > 0 && exit.cause == causeStopped:
		return fmt.Sprintf(msgStoppedForRestartOfStoppedTask, exit.tasks[0])
	case len(exit.tasks) > 0 && exit.cause == "":
		return fmt.Sprintf(msgStoppedForRestart, exit.tasks[0])
	case exit.exitCode != nil:
		return fmt.Sprintf(msgRescheduled, *exit.exitCode)
	default:
		return msgRescheduledBeforeCommand
	}
}

func progressStatus(phase workflow.NodePhase) string {
	switch phase {
	case workflow.NodeRunning:
		return progressRunning
	case workflow.NodeSucceeded:
		return progressCompleted
	case workflow.NodeFailed, workflow.NodeError:
		return progressFailed
	case workflow.NodeSkipped, workflow.NodeOmitted:
		return progressOmitted
	default:
		// Argo creates a node as Pending, and sets no phase on a node that it has just created
		return progressPending
	}
}

// taskExitAction derives the action of a task without the wrapper's report from what Argo does with its attempt: Argo
// retries an attempt that ended as Error, such as one whose pod was deleted, and not one that ended as Failed.
func taskExitAction(phase workflow.NodePhase) string {
	switch phase {
	case workflow.NodeSucceeded:
		return exitActionComplete
	case workflow.NodeFailed:
		return exitActionFail
	case workflow.NodeError:
		return exitActionReschedule
	default:
		return ""
	}
}

func exitCode(node workflow.NodeStatus) *int32 {
	if node.Outputs == nil || node.Outputs.ExitCode == nil {
		return nil
	}
	code, err := strconv.ParseInt(*node.Outputs.ExitCode, 10, 32)
	if err != nil {
		return nil
	}
	return ptr.To(int32(code))
}

// attemptIndex parses the index of an attempt from its node's name, <workflow>.<group>(<index>).
func attemptIndex(nodeName string) (int32, bool) {
	match := argoRetrySuffix.FindStringSubmatch(nodeName)
	if match == nil {
		return 0, false
	}
	index, err := strconv.ParseInt(match[1], 10, 32)
	return int32(index), err == nil
}

func timeOrNil(t metav1.Time) *metav1.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
