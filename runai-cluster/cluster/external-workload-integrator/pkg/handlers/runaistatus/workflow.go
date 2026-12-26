/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package runaistatus

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/dsx-ai-factory/run-ai/runai-application-packages/datastructs"
	podphase "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/utils/pod"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/constants"
	workflow "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/thirdpartyapi/argo/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	statuscontract "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/workload-common/status/contract"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	"github.com/rs/zerolog/log"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

// ComputeWorkflowStatus derives the Run:ai (phase, phaseMessage) of a Run:ai workflow from its Workflow, its pods and
// its WorkloadRunner. Argo's phase alone doesn't fit: Argo's Workflow is Running from its start, so a workflow whose
// first pods wait for resources would show Running, a Workflow that Argo holds back as Pending has no phase that the
// WorkloadRunner maps, and a canceled Workflow ends as Failed. As in ComputeStatus, the workflow's end states come
// first, then the WorkloadRunner's failures, then the pods, and the first rule that matches wins.
func ComputeWorkflowStatus(wf *workflow.Workflow, pods []corev1.Pod,
	wlr *dromosv1alpha1.WorkloadRunner) (v1alpha1.ExternalWorkloadPhase, string) {
	canceled := wf.Spec.Shutdown != ""

	// 1. Argo ended the Workflow.
	if wf.Status.Phase.Completed() {
		switch {
		// cancel sets spec.shutdown, and Argo ends a Workflow that it stops as Failed
		case canceled:
			return v1alpha1.ExWStoppedPhase, ""
		case wf.Status.Phase == workflow.WorkflowSucceeded:
			return v1alpha1.ExWCompletedPhase, ""
		default:
			return v1alpha1.ExWFailedPhase, workflowFailureMessage(wf)
		}
	}

	// 2. The WorkloadRunner failed.
	switch wlrPhase(wlr) {
	case dromosv1alpha1.WorkloadRunnerPhaseFailed:
		return v1alpha1.ExWFailedPhase, workloadRunnerFailedMessage(wlr)
	case dromosv1alpha1.WorkloadRunnerPhaseDegraded:
		return v1alpha1.ExWDegradedPhase, degradedMessage(wlr)
	}

	// 3. The workflow is being canceled.
	if canceled {
		return v1alpha1.ExWStoppingPhase, ""
	}

	// 4. Argo hasn't started the Workflow, or holds it back, for a concurrency limit or while it waits for a PVC, and
	// says why in its message.
	switch wf.Status.Phase {
	case workflow.WorkflowUnknown:
		return v1alpha1.ExWCreatingPhase, ""
	case workflow.WorkflowPending:
		return v1alpha1.ExWPendingPhase, wf.Status.Message
	}

	// 5. Argo runs the Workflow, so its pods decide.
	return workflowRunningStatus(wf, pods)
}

// workflowRunningStatus derives the phase of a Workflow that Argo runs. Once a task has started, the workflow is
// Running until it ends, even while its next tasks start or wait, so that its phase and the time in it won't change on
// every task. Before that, its first pods decide. Only the pod of a task counts as running, so that the pod of a
// resource task, which creates a group's PodGroup or Service, won't make the workflow Running, while any pod counts as
// starting or waiting, so that a resource task's pod that waits isn't hidden.
func workflowRunningStatus(wf *workflow.Workflow, pods []corev1.Pod) (v1alpha1.ExternalWorkloadPhase, string) {
	switch {
	// a task's pod can be ready a moment before Argo moves the task past Pending
	case anyTaskStarted(wf) || anyTaskPodReady(pods):
		return v1alpha1.ExWRunningPhase, ""
	case anyPodInitializing(pods):
		return v1alpha1.ExWInitializingPhase, statuscontract.MsgInitializingSinglePod
	case anyPodUnschedulable(pods):
		return v1alpha1.ExWPendingPhase, ""
	default:
		return v1alpha1.ExWCreatingPhase, ""
	}
}

const (
	msgWorkflowTaskFailed = "Task %s failed: %s"
	// msgWorkflowTaskOutOfRetries is the message of a task whose last attempt ended as Error, which Argo retries.
	msgWorkflowTaskOutOfRetries = "Task %s ran out of retries: %s"
	// msgCommandExited replaces Argo's message of an attempt that the wrapper rescheduled, which is the failure of
	// Argo's wait container on the missing dont-reschedule. The wrapper reschedules a command that a stop signal ended
	// as well, so the exit code is all that tells why.
	msgCommandExited = "the command exited with code %d."
	// The messages of an attempt that the wrapper rescheduled for its group, or before its command started.
	msgStoppedForRestart              = "stopped for the group's restart, when %s asked to be rescheduled."
	msgStoppedForRestartOfStoppedTask = "stopped for the group's restart, when %s was stopped."
	msgSyncStartTimeout               = "the group's other tasks did not answer within the synchronized start's timeout: %s."
	msgRescheduledBeforeCommand       = "rescheduled before the command started."
	msgGroupObjectExists              = "Group %s can't start: its %s %s already exists, probably for a group of another workflow " +
		"in the project, since the PodGroup and the Service of a group of several tasks are named " +
		"<workflow>-<group>. Rename the group or the workflow."
	msgGroupObjectFailed = "Group %s can't start: creating its %s failed: %s"
	// argoMainContainerPrefix starts Argo's message when the task's own container fails, while the failures of
	// Argo's containers, such as wait, start with their names.
	argoMainContainerPrefix = "main: "
	// kubectlAlreadyExists is in kubectl's error when the object that a resource task creates exists.
	kubectlAlreadyExists = "(AlreadyExists)"
	// exitCodeParameter is the task's output in which the wrapper reports the exit code of the task's command and its
	// action, such as "6:RESCHEDULE".
	exitCodeParameter    = "runai-exit-code"
	exitActionReschedule = "RESCHEDULE"
	// The causes that follow the group's tasks in the wrapper's report of a task that it rescheduled for its group.
	causeStopped = "stopped"
	causeTimeout = "timeout"
)

// The indexes of the fields of the wrapper's report, <code>:<action>[:<tasks>[:<cause>]].
const (
	exitFieldCode = iota
	exitFieldAction
	exitFieldTasks
	exitFieldCause
	// exitFields is the number of fields of the wrapper's report, so it stays last.
	exitFields
)

var (
	argoRetrySuffix = regexp.MustCompile(`\(\d+\)$`)
	// kubectlCreateError matches kubectl's error in a resource task's message, after the manifest's path that Argo
	// gave it.
	kubectlCreateError = regexp.MustCompile(`error when creating "[^"]*": (.*)$`)
)

// groupObjectTasks are the prefixes of the templates of the resource tasks that Run:ai adds to a workflow, which create
// the PodGroup and the Service of a group of several tasks, and are named after the group. They're matched by their
// templates rather than by their names, since a workflow that was submitted before these names were reserved may have
// a task of such a name.
var groupObjectTasks = []struct{ prefix, kind string }{
	{prefix: "runai-podgroup-", kind: "PodGroup"},
	{prefix: "runai-service-", kind: "Service"},
}

// workflowFailureMessage returns the message of the attempt that failed first, rather than Argo's status.message,
// which is the message of the Workflow's main DAG and not of the task that failed. An attempt that Argo retried doesn't
// count, since the workflow didn't fail because of it, and neither does an attempt of a task of a group with a leader
// other than the leader, which Argo runs as a daemon whose result doesn't change its group's. It names the task in
// place of the task's container, which the user never named. When there is no such attempt, for example when Argo
// compressed the nodes, it returns Argo's message.
func workflowFailureMessage(wf *workflow.Workflow) string {
	// Argo calls each part of the Workflow's run a node: a node of type Pod is an attempt of a task, while the other
	// nodes are the DAGs and the retries that hold the attempts. The attempt of a group of several tasks is a DAG,
	// which is the boundary of the nodes of its tasks.
	retried, lastAttempts := retryAttempts(wf.Status.Nodes)
	daemons := daemonTemplates(wf)
	firstId := ""
	var first *workflow.NodeStatus
	for id, node := range wf.Status.Nodes {
		if node.Type != workflow.NodeTypePod || (node.Phase != workflow.NodeFailed && node.Phase != workflow.NodeError) ||
			retried.Has(id) || retried.Has(node.BoundaryID) || daemons.Has(node.TemplateName) {
			continue
		}
		if first == nil || node.FinishedAt.Before(&first.FinishedAt) ||
			(node.FinishedAt.Equal(&first.FinishedAt) && node.Name < first.Name) {
			firstId, first = id, &node
		}
	}
	if first == nil {
		return wf.Status.Message
	}

	message := attemptFailureMessage(wf, firstId, *first)
	if message == "" {
		return wf.Status.Message
	}
	task := workflowTaskPath(wf.Name, first.Name)
	if task == "" {
		return message
	}
	if groupMessage, found := groupObjectFailureMessage(wf.Name, first.TemplateName, message); found {
		return groupMessage
	}
	if first.Phase == workflow.NodeError && (lastAttempts.Has(firstId) || lastAttempts.Has(first.BoundaryID)) {
		return fmt.Sprintf(msgWorkflowTaskOutOfRetries, task, message)
	}
	return fmt.Sprintf(msgWorkflowTaskFailed, task, message)
}

// retryAttempts returns the attempts of the Workflow's Retry nodes, split into those that Argo retried and the last
// ones. Argo starts an attempt only after the previous one ended, so each attempt of a Retry node but its last was
// retried.
func retryAttempts(nodes workflow.Nodes) (retried, last datastructs.Set[string]) {
	retried, last = datastructs.NewSet[string](), datastructs.NewSet[string]()
	for _, node := range nodes {
		if node.Type != workflow.NodeTypeRetry || len(node.Children) == 0 {
			continue
		}
		retried.Add(node.Children[:len(node.Children)-1]...)
		last.Add(node.Children[len(node.Children)-1])
	}
	return retried, last
}

// RetriedAttempt reports whether Argo retried the attempt of a task's node: the node, or the attempt of the group of
// several tasks whose boundary it is in, isn't the last attempt of its Retry node.
func RetriedAttempt(wf *workflow.Workflow, nodeId string) bool {
	retried, _ := retryAttempts(wf.Status.Nodes)
	return retried.Has(nodeId) || retried.Has(wf.Status.Nodes[nodeId].BoundaryID)
}

// daemonTemplates returns the names of the templates that Argo runs as daemons: the templates of the tasks of a group
// with a leader, other than the leader. Such a task runs until the leader ends, and then Argo stops it.
// For example, if a group has tasks [a, b, c, d] and b is the leader, than [a, c, d] are the daemonTemplates
func daemonTemplates(wf *workflow.Workflow) datastructs.Set[string] {
	daemons := datastructs.NewSet[string]()
	for i := range wf.Spec.Templates {
		if ptr.Deref(wf.Spec.Templates[i].Daemon, false) {
			daemons.Add(wf.Spec.Templates[i].Name)
		}
	}
	return daemons
}

// attemptFailureMessage returns why an attempt failed: the scheduler's message when the scheduler evicted the
// attempt's pod, why the wrapper rescheduled it, or else Argo's message.
func attemptFailureMessage(wf *workflow.Workflow, id string, node workflow.NodeStatus) string {
	if eviction, evicted := WorkflowEvictions(wf)[id]; evicted {
		return eviction
	}
	if message, rescheduled := rescheduledMessage(node); rescheduled {
		return message
	}
	return strings.TrimPrefix(node.Message, argoMainContainerPrefix)
}

// WorkflowEvictions returns the scheduler's messages of the Workflow's pods that the scheduler evicted, by their Argo
// node IDs. An annotation that isn't a JSON object, which only a manual edit can make, is logged and taken as empty.
func WorkflowEvictions(wf metav1.Object) map[string]string {
	evictions := map[string]string{}
	recorded := wf.GetAnnotations()[commonconstants.WorkflowEvictionsAnnotation]
	if recorded == "" {
		return evictions
	}
	if err := json.Unmarshal([]byte(recorded), &evictions); err != nil {
		log.Warn().Msgf("runaistatus: ignoring the evictions of workflow <%s/%s>, which aren't a JSON object: %s",
			wf.GetNamespace(), wf.GetName(), err.Error())
		return map[string]string{}
	}
	// JSON's null unmarshals as a nil map, which the caller can't add to
	if evictions == nil {
		return map[string]string{}
	}
	return evictions
}

// rescheduledMessage returns why the wrapper rescheduled the attempt, when it reported its action as RESCHEDULE:
// <code>:RESCHEDULE[:<tasks>[:<cause>]], whose code is empty when the command didn't run. A task that the wrapper
// rescheduled for its group also has the group's tasks that caused it: the task whose STOP stopped it, followed by
// causeStopped when that task got a stop signal, or the tasks that didn't answer at the synchronized start's barrier,
// separated by commas and followed by causeTimeout.
func rescheduledMessage(node workflow.NodeStatus) (string, bool) {
	if node.Outputs == nil {
		return "", false
	}
	for _, parameter := range node.Outputs.Parameters {
		if parameter.Name != exitCodeParameter {
			continue
		}
		fields := strings.SplitN(parameter.Value, ":", exitFields)
		code, err := strconv.ParseInt(fields[exitFieldCode], 10, 32)
		if len(fields) <= exitFieldAction || fields[exitFieldAction] != exitActionReschedule ||
			(fields[exitFieldCode] != "" && err != nil) {
			return "", false
		}
		var tasks []string
		if len(fields) > exitFieldTasks && fields[exitFieldTasks] != "" {
			tasks = strings.Split(fields[exitFieldTasks], ",")
		}
		cause := ""
		if len(fields) > exitFieldCause {
			cause = fields[exitFieldCause]
		}
		switch {
		case len(tasks) > 0 && cause == causeTimeout:
			return fmt.Sprintf(msgSyncStartTimeout, strings.Join(tasks, ", ")), true
		case len(tasks) > 0 && cause == causeStopped:
			return fmt.Sprintf(msgStoppedForRestartOfStoppedTask, tasks[0]), true
		case len(tasks) > 0 && cause == "":
			return fmt.Sprintf(msgStoppedForRestart, tasks[0]), true
		case fields[exitFieldCode] != "":
			return fmt.Sprintf(msgCommandExited, code), true
		default:
			return msgRescheduledBeforeCommand, true
		}
	}
	return "", false
}

// groupObjectFailureMessage explains the failure of a resource task that creates a group's PodGroup or Service in terms
// of the group, since the user never named the task. When the object exists, it's most likely the object of a group of
// another workflow, whose name and group's name, joined by '-', are the same.
func groupObjectFailureMessage(workflowName, template, message string) (string, bool) {
	for _, object := range groupObjectTasks {
		group, found := strings.CutPrefix(template, object.prefix)
		if !found {
			continue
		}
		if strings.Contains(message, kubectlAlreadyExists) {
			return fmt.Sprintf(msgGroupObjectExists, group, object.kind, workflowName+"-"+group), true
		}
		if match := kubectlCreateError.FindStringSubmatch(message); match != nil {
			message = match[1]
		}
		return fmt.Sprintf(msgGroupObjectFailed, group, object.kind, message), true
	}
	return "", false
}

// workflowTaskPath turns Argo's node name, <workflow>.<group>(<retry>).<task>(<retry>), into group/task, where a
// single task is its own group and a node without a retry strategy has no (<retry>).
func workflowTaskPath(workflowName, nodeName string) string {
	path, found := strings.CutPrefix(nodeName, workflowName+".")
	if !found || path == "" {
		return ""
	}
	elements := strings.Split(path, ".")
	for i := range elements {
		elements[i] = argoRetrySuffix.ReplaceAllString(elements[i], "")
	}
	return strings.Join(elements, "/")
}

func workloadRunnerFailedMessage(wlr *dromosv1alpha1.WorkloadRunner) string {
	if cause := issueCause(wlr, statuscontract.MsgFailedDueToIssueSingular,
		statuscontract.MsgFailedDueToIssuesPlural); cause != "" {
		return cause
	}
	return statuscontract.MsgGenericJobFailed
}

func anyTaskPodReady(pods []corev1.Pod) bool {
	for i := range pods {
		if pods[i].Labels[constants.WorkflowLabelKey] != "" &&
			podPhaseCalc.Calculate(&pods[i]).GetPhase() == podphase.RunaiPhaseReady {
			return true
		}
	}
	return false
}

// anyPodUnschedulable reports whether the scheduler failed to place a pod. A pod that the scheduler hasn't tried yet,
// right after Argo creates it, has no PodScheduled condition, so it doesn't count as waiting.
func anyPodUnschedulable(pods []corev1.Pod) bool {
	for i := range pods {
		for _, condition := range pods[i].Status.Conditions {
			if condition.Type == corev1.PodScheduled && condition.Status == corev1.ConditionFalse {
				return true
			}
		}
	}
	return false
}

// anyTaskStarted reports whether an attempt of a task has started. Argo moves an attempt past Pending once its pod
// runs, while its startedAt is the time that Argo created the pod. The resource tasks that create the PodGroup and the
// Service of a group run in pods too, but their templates aren't a task's, so their nodes don't count.
func anyTaskStarted(wf *workflow.Workflow) bool {
	// Argo compresses the nodes only once the status passes 1 MB, long after the first task started, so the compressed
	// nodes keep the workflow Running rather than Creating without decoding them.
	if wf.Status.CompressedNodes != "" {
		return true
	}
	tasksTemplates := datastructs.NewSet[string]()
	for i := range wf.Spec.Templates {
		if wf.Spec.Templates[i].Metadata.Labels[constants.WorkflowTaskLabelKey] != "" {
			tasksTemplates.Add(wf.Spec.Templates[i].Name)
		}
	}
	for _, node := range wf.Status.Nodes {
		if node.Type == workflow.NodeTypePod && node.Phase != "" && node.Phase != workflow.NodePending &&
			tasksTemplates.Has(node.TemplateName) {
			return true
		}
	}
	return false
}
