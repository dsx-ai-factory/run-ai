/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package runaistatus

import (
	"time"

	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/constants"
	workflow "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/thirdpartyapi/argo/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	statuscontract "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/workload-common/status/contract"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

const argoMessage = "argo message"

var workflowStart = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func taskTemplate(name, group, task string) workflow.Template {
	return workflow.Template{Name: name, Metadata: workflow.Metadata{Labels: map[string]string{
		constants.WorkflowGroupLabelKey: group,
		constants.WorkflowTaskLabelKey:  task,
	}}}
}

// workflowWith returns a Workflow of a group a of a single task and of a group b of several tasks, whose PodGroup a
// resource task creates.
func workflowWith(phase workflow.WorkflowPhase, shutdown string, nodes workflow.Nodes) *workflow.Workflow {
	return &workflow.Workflow{
		ObjectMeta: metav1.ObjectMeta{Name: "wf"},
		Spec: workflow.WorkflowSpec{
			Shutdown: shutdown,
			Templates: []workflow.Template{
				taskTemplate("task-0-a", "a", "a"),
				{Name: "runai-podgroup-b"},
			},
		},
		Status: workflow.WorkflowStatus{
			Phase:   phase,
			Message: argoMessage,
			Nodes:   nodes,
		},
	}
}

func node(name string, nodeType workflow.NodeType, phase workflow.NodePhase, message string,
	finishedAfter time.Duration) workflow.NodeStatus {
	return workflow.NodeStatus{
		Name:       name,
		Type:       nodeType,
		Phase:      phase,
		Message:    message,
		FinishedAt: metav1.NewTime(workflowStart.Add(finishedAfter)),
	}
}

func withTemplate(status workflow.NodeStatus, template string) workflow.NodeStatus {
	status.TemplateName = template
	return status
}

// dontRescheduleMessage is Argo's message of an attempt that the wrapper rescheduled.
const dontRescheduleMessage = "wait: Error (exit code 64): open /mainctrfs/runai/dont-reschedule: no such file or directory"

const preemptedMessage = "Pod team-a/wf-a was preempted by higher priority workload team-a/serve"

func retryNode(name string, phase workflow.NodePhase, attempts ...string) workflow.NodeStatus {
	return workflow.NodeStatus{Name: name, Type: workflow.NodeTypeRetry, Phase: phase, Children: attempts}
}

// rescheduled is an attempt that the wrapper rescheduled with the command's exit code.
func rescheduled(name, exitCode string, finishedAfter time.Duration) workflow.NodeStatus {
	return rescheduledWith(name, exitCode+":"+exitActionReschedule, finishedAfter)
}

// rescheduledWith is an attempt that the wrapper rescheduled with its report, such as for the attempt's group.
func rescheduledWith(name, report string, finishedAfter time.Duration) workflow.NodeStatus {
	status := node(name, workflow.NodeTypePod, workflow.NodeError, dontRescheduleMessage, finishedAfter)
	status.Outputs = &workflow.Outputs{Parameters: []workflow.Parameter{
		{Name: exitCodeParameter, Value: report},
	}}
	return status
}

// groupOutOfRetries is a Workflow whose group b of several tasks ran out of retries, once the wrapper rescheduled its
// worker with its report.
func groupOutOfRetries(report string) *workflow.Workflow {
	return workflowWith(workflow.WorkflowFailed, "", workflow.Nodes{
		"b":          retryNode("wf.b", workflow.NodeFailed, "b-0"),
		"b-0":        node("wf.b(0)", "DAG", workflow.NodeFailed, "child failed", time.Minute),
		"b-0-worker": inAttempt(rescheduledWith("wf.b(0).worker", report, time.Minute), "b-0"),
	})
}

// inAttempt makes a node a task of the attempt of a group of several tasks.
func inAttempt(status workflow.NodeStatus, attemptId string) workflow.NodeStatus {
	status.BoundaryID = attemptId
	return status
}

// withDaemon adds the template of a task of a group with a leader other than the leader, which Argo runs as a daemon.
func withDaemon(wf *workflow.Workflow, template string) *workflow.Workflow {
	wf.Spec.Templates = append(wf.Spec.Templates, workflow.Template{Name: template, Daemon: ptr.To(true)})
	return wf
}

func withEvictions(wf *workflow.Workflow, evictions string) *workflow.Workflow {
	wf.Annotations = map[string]string{commonconstants.WorkflowEvictionsAnnotation: evictions}
	return wf
}

func taskPod(pod corev1.Pod) corev1.Pod {
	pod.Labels = map[string]string{constants.WorkflowLabelKey: "wf"}
	return pod
}

func unschedulablePod() corev1.Pod {
	return corev1.Pod{Status: corev1.PodStatus{
		Phase: corev1.PodPending,
		Conditions: []corev1.PodCondition{{
			Type:   corev1.PodScheduled,
			Status: corev1.ConditionFalse,
			Reason: corev1.PodReasonUnschedulable,
		}},
	}}
}

var (
	noTaskStarted = workflow.Nodes{
		"dag": {Type: "DAG", Phase: "Running"},
		"a":   {Type: workflow.NodeTypePod, Phase: workflow.NodePending, TemplateName: "task-0-a"},
	}
	taskStarted = workflow.Nodes{
		"a": {Type: workflow.NodeTypePod, Phase: "Running", TemplateName: "task-0-a"},
	}
	resourceTaskStarted = workflow.Nodes{
		"dag":      {Type: "DAG", Phase: "Running"},
		"podgroup": {Type: workflow.NodeTypePod, Phase: "Succeeded", TemplateName: "runai-podgroup-b"},
	}
)

var _ = Describe("ComputeWorkflowStatus", func() {
	DescribeTable("derives the Run:ai phase and message from the Workflow, its pods and its WorkloadRunner",
		func(wf *workflow.Workflow, pods []corev1.Pod, wlr *dromosv1alpha1.WorkloadRunner,
			wantPhase v1alpha1.ExternalWorkloadPhase, wantMessage string) {
			gotPhase, gotMessage := ComputeWorkflowStatus(wf, pods, wlr)
			Expect(gotPhase).To(Equal(wantPhase))
			Expect(gotMessage).To(Equal(wantMessage))
		},
		Entry("succeeded -> Completed",
			workflowWith(workflow.WorkflowSucceeded, "", nil), nil, nil,
			v1alpha1.ExWCompletedPhase, ""),
		Entry("failed -> Failed with the task and the message of the attempt that failed first",
			workflowWith(workflow.WorkflowFailed, "", workflow.Nodes{
				"dag": node("wf", "DAG", workflow.NodeFailed, "child failed", 0),
				"a":   node("wf.a", workflow.NodeTypePod, workflow.NodeFailed, "main: Error (exit code 1)", 2*time.Minute),
				"b":   node("wf.b", workflow.NodeTypePod, workflow.NodeFailed, "main: Error (exit code 3)", time.Minute),
			}), nil, nil,
			v1alpha1.ExWFailedPhase, "Task b failed: Error (exit code 3)"),
		Entry("failed in Argo's container -> Failed with the container's name",
			workflowWith(workflow.WorkflowFailed, "", workflow.Nodes{
				"w": node("wf.train(0).worker(1)", workflow.NodeTypePod, workflow.NodeError, "wait: Error (exit code 1)", 0),
			}), nil, nil,
			v1alpha1.ExWFailedPhase, "Task train/worker failed: wait: Error (exit code 1)"),
		Entry("failed after a task ran out of retries on RESCHEDULE -> Failed with the exit code of its last attempt",
			workflowWith(workflow.WorkflowFailed, "", workflow.Nodes{
				"a":   retryNode("wf.a", workflow.NodeFailed, "a-0", "a-1"),
				"a-0": rescheduled("wf.a(0)", "6", time.Minute),
				"a-1": rescheduled("wf.a(1)", "7", 2*time.Minute),
			}), nil, nil,
			v1alpha1.ExWFailedPhase, "Task a ran out of retries: the command exited with code 7."),
		Entry("failed after a group of several tasks ran out of retries -> Failed with its task's last attempt",
			workflowWith(workflow.WorkflowFailed, "", workflow.Nodes{
				"b":          retryNode("wf.b", workflow.NodeFailed, "b-0", "b-1"),
				"b-0":        node("wf.b(0)", "DAG", workflow.NodeFailed, "child failed", time.Minute),
				"b-0-worker": inAttempt(rescheduled("wf.b(0).worker", "6", time.Minute), "b-0"),
				"b-1":        node("wf.b(1)", "DAG", workflow.NodeFailed, "child failed", 2*time.Minute),
				"b-1-worker": inAttempt(rescheduled("wf.b(1).worker", "9", 2*time.Minute), "b-1"),
			}), nil, nil,
			v1alpha1.ExWFailedPhase, "Task b/worker ran out of retries: the command exited with code 9."),
		Entry("failed after the STOP of a rescheduled task stopped a task's last attempt -> Failed with the task that sent it",
			groupOutOfRetries("143:RESCHEDULE:monitor"), nil, nil,
			v1alpha1.ExWFailedPhase,
			"Task b/worker ran out of retries: stopped for the group's restart, when monitor asked to be rescheduled."),
		Entry("failed after the STOP of a task that got a stop signal stopped a task's last attempt -> Failed with the task "+
			"that sent it",
			groupOutOfRetries("143:RESCHEDULE:monitor:stopped"), nil, nil,
			v1alpha1.ExWFailedPhase, "Task b/worker ran out of retries: stopped for the group's restart, when monitor was stopped."),
		Entry("failed after a task's last attempt timed out at the synchronized start's barrier -> Failed with the tasks "+
			"that didn't answer",
			groupOutOfRetries(":RESCHEDULE:sim,monitor:timeout"), nil, nil,
			v1alpha1.ExWFailedPhase, "Task b/worker ran out of retries: the group's other tasks did not answer within the "+
				"synchronized start's timeout: sim, monitor."),
		Entry("failed after a stop signal rescheduled a task's last attempt before its command started -> Failed as "+
			"rescheduled before the command started",
			groupOutOfRetries(":RESCHEDULE"), nil, nil,
			v1alpha1.ExWFailedPhase, "Task b/worker ran out of retries: rescheduled before the command started."),
		Entry("failed after the scheduler evicted a task's last attempt -> Failed with the scheduler's message",
			withEvictions(workflowWith(workflow.WorkflowFailed, "", workflow.Nodes{
				"a":   retryNode("wf.a", workflow.NodeFailed, "a-0"),
				"a-0": rescheduled("wf.a(0)", "143", time.Minute),
			}), `{"a-0":"`+preemptedMessage+`"}`), nil, nil,
			v1alpha1.ExWFailedPhase, "Task a ran out of retries: "+preemptedMessage),
		Entry("failed after a task's last attempt ended as Error without the wrapper's report -> Failed with Argo's message",
			workflowWith(workflow.WorkflowFailed, "", workflow.Nodes{
				"a":   retryNode("wf.a", workflow.NodeError, "a-0"),
				"a-0": node("wf.a(0)", workflow.NodeTypePod, workflow.NodeError, "pod deleted", time.Minute),
			}), nil, nil,
			v1alpha1.ExWFailedPhase, "Task a ran out of retries: pod deleted"),
		Entry("failed after a task's attempt was retried and succeeded -> Failed with the task that failed",
			workflowWith(workflow.WorkflowFailed, "", workflow.Nodes{
				"a":   retryNode("wf.a", "Succeeded", "a-0", "a-1"),
				"a-0": rescheduled("wf.a(0)", "6", time.Minute),
				"a-1": node("wf.a(1)", workflow.NodeTypePod, "Succeeded", "", 2*time.Minute),
				"b":   node("wf.b", workflow.NodeTypePod, workflow.NodeFailed, "main: Error (exit code 3)", 3*time.Minute),
			}), nil, nil,
			v1alpha1.ExWFailedPhase, "Task b failed: Error (exit code 3)"),
		Entry("failed after the leader of a group failed -> Failed with the leader, rather than another task of the group "+
			"that failed first",
			withDaemon(workflowWith(workflow.WorkflowFailed, "", workflow.Nodes{
				"b": node("wf.b", "DAG", workflow.NodeFailed, "child failed", 2*time.Minute),
				"b-sim": inAttempt(withTemplate(node("wf.b.sim", workflow.NodeTypePod, workflow.NodeFailed,
					"main: Error (exit code 5)", time.Minute), "task-1-sim"), "b"),
				"b-robot": inAttempt(withTemplate(node("wf.b.robot", workflow.NodeTypePod, workflow.NodeFailed,
					"main: Error (exit code 1)", 2*time.Minute), "task-1-robot"), "b"),
			}), "task-1-sim"), nil, nil,
			v1alpha1.ExWFailedPhase, "Task b/robot failed: Error (exit code 1)"),
		Entry("failed with evictions that aren't a JSON object -> Failed as without them",
			withEvictions(workflowWith(workflow.WorkflowFailed, "", workflow.Nodes{
				"a":   retryNode("wf.a", workflow.NodeFailed, "a-0"),
				"a-0": rescheduled("wf.a(0)", "6", time.Minute),
			}), "not json"), nil, nil,
			v1alpha1.ExWFailedPhase, "Task a ran out of retries: the command exited with code 6."),
		Entry("failed with a node outside the workflow's name -> Failed with Argo's message of the node",
			workflowWith(workflow.WorkflowFailed, "", workflow.Nodes{
				"a": node("other.a", workflow.NodeTypePod, workflow.NodeFailed, "main: Error (exit code 1)", 0),
			}), nil, nil,
			v1alpha1.ExWFailedPhase, "Error (exit code 1)"),
		Entry("failed to create a group's PodGroup that exists -> Failed with the group and the likely cause",
			workflowWith(workflow.WorkflowFailed, "", workflow.Nodes{
				"podgroup": withTemplate(node("wf.runai-podgroup-b-c", workflow.NodeTypePod, workflow.NodeFailed,
					`main: Error (exit code 1): no more retries Error from server (AlreadyExists): error when creating `+
						`"/tmp/manifest.yaml": podgroups.scheduling.run.ai "wf-b-c" already exists`, 0), "runai-podgroup-b-c"),
			}), nil, nil,
			v1alpha1.ExWFailedPhase, "Group b-c can't start: its PodGroup wf-b-c already exists, probably for a group of "+
				"another workflow in the project, since the PodGroup and the Service of a group of several tasks are named "+
				"<workflow>-<group>. Rename the group or the workflow."),
		Entry("failed to create a group's Service -> Failed with the group and kubectl's error",
			workflowWith(workflow.WorkflowFailed, "", workflow.Nodes{
				"service": withTemplate(node("wf.runai-service-b", workflow.NodeTypePod, workflow.NodeFailed,
					`main: Error (exit code 1): no more retries Error from server (Forbidden): error when creating `+
						`"/tmp/manifest.yaml": admission webhook "argo-setup.run.ai" denied the request: not allowed`, 0),
					"runai-service-b"),
			}), nil, nil,
			v1alpha1.ExWFailedPhase, `Group b can't start: creating its Service failed: admission webhook "argo-setup.run.ai" `+
				`denied the request: not allowed`),
		Entry("failed in a task named as a resource task, before such names were reserved -> Failed with the task",
			workflowWith(workflow.WorkflowFailed, "", workflow.Nodes{
				"fetch": withTemplate(node("wf.runai-service-fetch", workflow.NodeTypePod, workflow.NodeFailed,
					"main: Error (exit code 1)", 0), "task-0-runai-service-fetch"),
			}), nil, nil,
			v1alpha1.ExWFailedPhase, "Task runai-service-fetch failed: Error (exit code 1)"),
		Entry("error without nodes -> Failed with Argo's message",
			workflowWith(workflow.WorkflowError, "", nil), nil, nil,
			v1alpha1.ExWFailedPhase, argoMessage),
		Entry("failed after a cancel -> Stopped",
			workflowWith(workflow.WorkflowFailed, "Terminate", nil), nil, nil,
			v1alpha1.ExWStoppedPhase, ""),
		Entry("succeeded after a cancel -> Stopped",
			workflowWith(workflow.WorkflowSucceeded, "Stop", nil), nil, nil,
			v1alpha1.ExWStoppedPhase, ""),
		Entry("failed with a failed WorkloadRunner -> Argo's failure wins",
			workflowWith(workflow.WorkflowFailed, "", workflow.Nodes{
				"a": node("wf.a", workflow.NodeTypePod, workflow.NodeFailed, "main: Error (exit code 1)", 0),
			}), nil,
			wlrWith(dromosv1alpha1.WorkloadRunnerPhaseFailed, "Compute"),
			v1alpha1.ExWFailedPhase, "Task a failed: Error (exit code 1)"),
		Entry("running with a failed WorkloadRunner -> Failed with its issues",
			workflowWith(workflow.WorkflowRunning, "", nil), []corev1.Pod{taskPod(readyPod())},
			wlrWith(dromosv1alpha1.WorkloadRunnerPhaseFailed, "Compute"),
			v1alpha1.ExWFailedPhase, "Workload failed due to a Compute issue"),
		Entry("a failed WorkloadRunner without issues -> Failed with the generic message",
			workflowWith(workflow.WorkflowRunning, "", nil), nil,
			wlrWith(dromosv1alpha1.WorkloadRunnerPhaseFailed),
			v1alpha1.ExWFailedPhase, statuscontract.MsgGenericJobFailed),
		Entry("a degraded WorkloadRunner -> Degraded with its issues",
			workflowWith(workflow.WorkflowRunning, "", nil), []corev1.Pod{taskPod(readyPod())},
			wlrWith(dromosv1alpha1.WorkloadRunnerPhaseDegraded, "Network"),
			v1alpha1.ExWDegradedPhase, "Workload is in degraded state due to a Network issue"),
		Entry("a failed WorkloadRunner during a cancel -> Failed",
			workflowWith(workflow.WorkflowRunning, "Terminate", nil), nil,
			wlrWith(dromosv1alpha1.WorkloadRunnerPhaseFailed, "Compute"),
			v1alpha1.ExWFailedPhase, "Workload failed due to a Compute issue"),
		Entry("running during a cancel -> Stopping",
			workflowWith(workflow.WorkflowRunning, "Terminate", nil), []corev1.Pod{taskPod(readyPod())}, nil,
			v1alpha1.ExWStoppingPhase, ""),
		Entry("held back during a cancel -> Stopping",
			workflowWith(workflow.WorkflowPending, "Stop", nil), nil, nil,
			v1alpha1.ExWStoppingPhase, ""),
		Entry("no phase -> Creating",
			workflowWith(workflow.WorkflowUnknown, "", nil), nil, nil,
			v1alpha1.ExWCreatingPhase, ""),
		Entry("held back by Argo -> Pending with Argo's message",
			workflowWith(workflow.WorkflowPending, "", nil), nil, nil,
			v1alpha1.ExWPendingPhase, argoMessage),
		Entry("a ready task pod while another waits -> Running",
			workflowWith(workflow.WorkflowRunning, "", nil), []corev1.Pod{unschedulablePod(), taskPod(readyPod())}, nil,
			v1alpha1.ExWRunningPhase, ""),
		Entry("a ready pod that isn't a task's, before any task started -> Creating",
			workflowWith(workflow.WorkflowRunning, "", nil), []corev1.Pod{readyPod()}, nil,
			v1alpha1.ExWCreatingPhase, ""),
		Entry("a task pod that isn't ready -> Initializing",
			workflowWith(workflow.WorkflowRunning, "", nil), []corev1.Pod{taskPod(runningNotReadyPod())}, nil,
			v1alpha1.ExWInitializingPhase, statuscontract.MsgInitializingSinglePod),
		Entry("a scheduled pod that hasn't started -> Initializing",
			workflowWith(workflow.WorkflowRunning, "", nil), []corev1.Pod{pendingPod(), scheduledPendingPod()}, nil,
			v1alpha1.ExWInitializingPhase, statuscontract.MsgInitializingSinglePod),
		Entry("a pod that the scheduler couldn't place -> Pending",
			workflowWith(workflow.WorkflowRunning, "", noTaskStarted), []corev1.Pod{taskPod(unschedulablePod())}, nil,
			v1alpha1.ExWPendingPhase, ""),
		Entry("a pod that starts after a task started -> Running",
			workflowWith(workflow.WorkflowRunning, "", taskStarted), []corev1.Pod{taskPod(scheduledPendingPod())}, nil,
			v1alpha1.ExWRunningPhase, ""),
		Entry("a pod that the scheduler couldn't place after a task started -> Running",
			workflowWith(workflow.WorkflowRunning, "", taskStarted), []corev1.Pod{taskPod(unschedulablePod())}, nil,
			v1alpha1.ExWRunningPhase, ""),
		Entry("a pod that the scheduler hasn't tried, before any task started -> Creating",
			workflowWith(workflow.WorkflowRunning, "", noTaskStarted), []corev1.Pod{taskPod(pendingPod())}, nil,
			v1alpha1.ExWCreatingPhase, ""),
		Entry("a pod that the scheduler hasn't tried, after a task started -> Running",
			workflowWith(workflow.WorkflowRunning, "", taskStarted), []corev1.Pod{taskPod(pendingPod())}, nil,
			v1alpha1.ExWRunningPhase, ""),
		Entry("no pods before any task started -> Creating",
			workflowWith(workflow.WorkflowRunning, "", noTaskStarted), nil, nil,
			v1alpha1.ExWCreatingPhase, ""),
		Entry("no pods after only a resource task ran -> Creating",
			workflowWith(workflow.WorkflowRunning, "", resourceTaskStarted), nil, nil,
			v1alpha1.ExWCreatingPhase, ""),
		Entry("a pod that the scheduler couldn't place after only a resource task ran -> Pending",
			workflowWith(workflow.WorkflowRunning, "", resourceTaskStarted), []corev1.Pod{taskPod(unschedulablePod())}, nil,
			v1alpha1.ExWPendingPhase, ""),
		Entry("no pods after Argo compressed the nodes -> Running",
			&workflow.Workflow{Status: workflow.WorkflowStatus{
				Phase:           workflow.WorkflowRunning,
				CompressedNodes: "H4sIAAAAAAAA",
			}}, nil, nil,
			v1alpha1.ExWRunningPhase, ""),
		Entry("no pods after a task started, as between groups -> Running",
			workflowWith(workflow.WorkflowRunning, "", workflow.Nodes{
				"a": {Name: "wf.a", Type: workflow.NodeTypePod, Phase: "Succeeded", TemplateName: "task-0-a"},
			}), nil, nil,
			v1alpha1.ExWRunningPhase, ""),
	)
})
