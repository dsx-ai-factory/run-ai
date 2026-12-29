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
	"testing"
	"time"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/constants"
	workflow "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/thirdpartyapi/argo/v1alpha1"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
)

func TestWorkflowProgress(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Workflow Progress Suite")
}

var workflowStart = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func taskTemplate(name, group, task string) workflow.Template {
	return workflow.Template{Name: name, Metadata: workflow.Metadata{Labels: map[string]string{
		constants.WorkflowGroupLabelKey: group,
		constants.WorkflowTaskLabelKey:  task,
	}}}
}

func progressNode(name string, nodeType workflow.NodeType, phase workflow.NodePhase, boundaryID, template string,
	children ...string) workflow.NodeStatus {
	return workflow.NodeStatus{
		Name:         name,
		Type:         nodeType,
		Phase:        phase,
		BoundaryID:   boundaryID,
		TemplateName: template,
		StartedAt:    metav1.NewTime(workflowStart),
		Children:     children,
	}
}

func finished(node workflow.NodeStatus, message, exitCode string) workflow.NodeStatus {
	node.FinishedAt = metav1.NewTime(workflowStart.Add(time.Minute))
	node.Message = message
	node.Outputs = &workflow.Outputs{ExitCode: ptr.To(exitCode)}
	return node
}

func onNode(node workflow.NodeStatus, hostNodeName string) workflow.NodeStatus {
	node.HostNodeName = hostNodeName
	return node
}

func nodePod(uid types.UID, nodeId string) corev1.Pod {
	return corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		UID:         uid,
		Annotations: map[string]string{constants.ArgoNodeIdAnnotationKey: nodeId},
	}}
}

// progressWorkflow is composed as the composer composes a workflow: prepare is a group of a single task, train is a
// group of two tasks with retries, which runs after the resource tasks that create its PodGroup and its Service,
// evaluate hasn't started, and report won't run since train failed.
func progressWorkflow() *workflow.Workflow {
	return &workflow.Workflow{
		ObjectMeta: metav1.ObjectMeta{Name: "wf"},
		Spec: workflow.WorkflowSpec{
			Entrypoint: "main",
			Templates: []workflow.Template{
				{Name: "main", DAG: &workflow.DAGTemplate{Tasks: []workflow.DAGTask{
					{Name: "prepare", Template: "task-0-prepare"},
					{Name: "runai-podgroup-train", Template: "runai-podgroup-train", Dependencies: []string{"prepare"}},
					{Name: "runai-service-train", Template: "runai-service-train", Dependencies: []string{"prepare"}},
					{
						Name:         "train",
						Template:     "group-train",
						Dependencies: []string{"prepare", "runai-podgroup-train", "runai-service-train"},
					},
					{Name: "evaluate", Template: "task-2-evaluate", Dependencies: []string{"train"}},
					{Name: "report", Template: "task-3-report", Dependencies: []string{"train"}},
				}}},
				{Name: "group-train", DAG: &workflow.DAGTemplate{Tasks: []workflow.DAGTask{
					{Name: "worker", Template: "task-1-worker"},
					{Name: "master", Template: "task-1-master"},
				}}},
				{Name: "runai-podgroup-train"},
				{Name: "runai-service-train"},
				taskTemplate("task-0-prepare", "prepare", "prepare"),
				taskTemplate("task-1-worker", "train", "worker"),
				taskTemplate("task-1-master", "train", "master"),
				taskTemplate("task-2-evaluate", "evaluate", "evaluate"),
				taskTemplate("task-3-report", "report", "report"),
			},
		},
		Status: workflow.WorkflowStatus{Nodes: workflow.Nodes{
			"wf":         progressNode("wf", workflow.NodeTypeDAG, workflow.NodeRunning, "", "main", "wf-prepare"),
			"wf-prepare": onNode(finished(progressNode("wf.prepare", workflow.NodeTypePod, workflow.NodeSucceeded, "wf", "task-0-prepare"), "", "0"), "node-a"),
			"wf-podgroup-train": progressNode("wf.runai-podgroup-train", workflow.NodeTypePod, workflow.NodeSucceeded, "wf",
				"runai-podgroup-train"),
			"wf-service-train": progressNode("wf.runai-service-train", workflow.NodeTypePod, workflow.NodeSucceeded, "wf",
				"runai-service-train"),
			"wf-train":   progressNode("wf.train", workflow.NodeTypeRetry, workflow.NodeRunning, "wf", "group-train", "wf-train-0", "wf-train-1"),
			"wf-train-0": finished(progressNode("wf.train(0)", workflow.NodeTypeDAG, workflow.NodeFailed, "wf", "group-train"), "child failed", ""),
			"wf-train-0-worker": onNode(finished(progressNode("wf.train(0).worker", workflow.NodeTypePod, workflow.NodeFailed,
				"wf-train-0", "task-1-worker"), "main: Error (exit code 3)", "3"), "node-b"),
			"wf-train-0-master": finished(progressNode("wf.train(0).master", workflow.NodeTypePod, workflow.NodeFailed,
				"wf-train-0", "task-1-master"), "", "143"),
			"wf-train-1": progressNode("wf.train(1)", workflow.NodeTypeDAG, workflow.NodeRunning, "wf", "group-train"),
			"wf-train-1-worker": progressNode("wf.train(1).worker", workflow.NodeTypePod, workflow.NodeRunning,
				"wf-train-1", "task-1-worker"),
			"wf-train-1-master": {Name: "wf.train(1).master", Type: workflow.NodeTypePod, BoundaryID: "wf-train-1",
				TemplateName: "task-1-master"},
			"wf-report": {Name: "wf.report", Type: workflow.NodeTypeSkipped, Phase: workflow.NodeOmitted, BoundaryID: "wf",
				TemplateName: "task-3-report", Message: "omitted: depends condition not met"},
		}},
	}
}

func progressPaths(entries []ProgressEntry) []string {
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		paths = append(paths, entry.Path)
	}
	return paths
}

func compressNodes(nodes workflow.Nodes) string {
	marshaled, err := json.Marshal(nodes)
	Expect(err).NotTo(HaveOccurred())
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	_, err = writer.Write(marshaled)
	Expect(err).NotTo(HaveOccurred())
	Expect(writer.Close()).To(Succeed())
	return base64.StdEncoding.EncodeToString(compressed.Bytes())
}

var _ = Describe("Compute", func() {
	started := ptr.To(metav1.NewTime(workflowStart))
	ended := ptr.To(metav1.NewTime(workflowStart.Add(time.Minute)))

	It("derives the groups that started, their attempts and their tasks, sorted by their paths", func() {
		pods := []corev1.Pod{nodePod("pod-prepare", "wf-prepare"), nodePod("pod-worker-0", "wf-train-0-worker")}

		entries, err := Compute(progressWorkflow(), pods)

		Expect(err).NotTo(HaveOccurred())
		Expect(entries).To(Equal([]ProgressEntry{
			{Path: "prepare", Type: EntryGroup, Name: "prepare", Status: progressCompleted, StartedAt: started,
				FinishedAt: ended},
			{Path: "prepare(1)", Type: EntryAttempt, Name: "prepare", ParentPath: "prepare", Attempt: 1,
				Status: progressCompleted, StartedAt: started, FinishedAt: ended},
			{Path: "prepare(1).prepare", Type: EntryTask, Name: "prepare", ParentPath: "prepare(1)",
				Status: progressCompleted, StartedAt: started, FinishedAt: ended, PodUID: "pod-prepare",
				NodeName: "node-a", ExitCode: ptr.To(int32(0)), Action: exitActionComplete},
			{Path: "report", Type: EntryGroup, Name: "report", DependsOn: []string{"train"}, Status: progressOmitted,
				Message: "omitted: depends condition not met"},
			{Path: "train", Type: EntryGroup, Name: "train", DependsOn: []string{"prepare"}, Status: progressRunning,
				StartedAt: started},
			{Path: "train(1)", Type: EntryAttempt, Name: "train", ParentPath: "train", Attempt: 1,
				Status: progressFailed, Message: "child failed", StartedAt: started, FinishedAt: ended},
			{Path: "train(1).master", Type: EntryTask, Name: "master", ParentPath: "train(1)", Status: progressFailed,
				StartedAt: started, FinishedAt: ended, ExitCode: ptr.To(int32(143)), Action: exitActionFail},
			{Path: "train(1).worker", Type: EntryTask, Name: "worker", ParentPath: "train(1)", Status: progressFailed,
				Message: "Error (exit code 3)", StartedAt: started, FinishedAt: ended, PodUID: "pod-worker-0",
				NodeName: "node-b", ExitCode: ptr.To(int32(3)), Action: exitActionFail},
			{Path: "train(2)", Type: EntryAttempt, Name: "train", ParentPath: "train", Attempt: 2,
				Status: progressRunning, StartedAt: started},
			{Path: "train(2).master", Type: EntryTask, Name: "master", ParentPath: "train(2)",
				Status: progressPending},
			{Path: "train(2).worker", Type: EntryTask, Name: "worker", ParentPath: "train(2)",
				Status: progressRunning, StartedAt: started},
		}))
	})

	It("decodes the nodes that Argo compressed", func() {
		wf := progressWorkflow()
		wf.Status.CompressedNodes = compressNodes(wf.Status.Nodes)
		wf.Status.Nodes = nil

		entries, err := Compute(wf, nil)

		Expect(err).NotTo(HaveOccurred())
		Expect(progressPaths(entries)).To(Equal([]string{"prepare", "prepare(1)", "prepare(1).prepare", "report",
			"train", "train(1)", "train(1).master", "train(1).worker", "train(2)", "train(2).master", "train(2).worker"}))
	})

	It("fails on compressed nodes that it can't decode", func() {
		wf := progressWorkflow()
		wf.Status.CompressedNodes = "not base64"

		_, err := Compute(wf, nil)

		Expect(err).To(HaveOccurred())
	})

	It("has no progress before Argo starts the Workflow", func() {
		wf := progressWorkflow()
		wf.Status.Nodes = nil

		Expect(Compute(wf, nil)).To(BeEmpty())
	})

	It("has no progress for a Workflow without a main DAG", func() {
		wf := progressWorkflow()
		wf.Spec.Entrypoint = "task-0-prepare"

		Expect(Compute(wf, nil)).To(BeEmpty())
	})
})

// reported are the outputs of a task whose wrapper reported the command's exit code and its action.
func reported(containerExitCode, result string) *workflow.Outputs {
	return &workflow.Outputs{
		ExitCode:   ptr.To(containerExitCode),
		Parameters: []workflow.Parameter{{Name: exitCodeParameter, Value: result}},
	}
}

var _ = DescribeTable("a task's exit code and action",
	func(phase workflow.NodePhase, outputs *workflow.Outputs, expectedExitCode *int32, expectedAction string) {
		node := progressNode("wf.prepare", workflow.NodeTypePod, phase, "wf", "task-0-prepare")
		node.Outputs = outputs

		exit := taskExit(node)

		Expect(exit.exitCode).To(Equal(expectedExitCode))
		Expect(exit.action).To(Equal(expectedAction))
	},
	Entry("come from the wrapper on a RESCHEDULE, which Argo ends as Error", workflow.NodeError, reported("0", "6:RESCHEDULE"),
		ptr.To(int32(6)), exitActionReschedule),
	Entry("come from the wrapper on a RESCHEDULE for the group's restart", workflow.NodeError,
		reported("0", "143:RESCHEDULE:monitor:stopped"), ptr.To(int32(143)), exitActionReschedule),
	Entry("come from the wrapper without an exit code when the command didn't run", workflow.NodeError,
		reported("0", ":RESCHEDULE:sim,monitor:timeout"), nil, exitActionReschedule),
	Entry("come from the wrapper on a success exit code, for which the wrapper exits with 0", workflow.NodeSucceeded,
		reported("0", "9:COMPLETE"), ptr.To(int32(9)), exitActionComplete),
	Entry("come from Argo when the wrapper was killed before it reported them, as a RESCHEDULE, since Argo retries an Error",
		workflow.NodeError, reported("137", "none"), ptr.To(int32(137)), exitActionReschedule),
	Entry("come from Argo without the wrapper's report", workflow.NodeFailed, &workflow.Outputs{ExitCode: ptr.To("3")},
		ptr.To(int32(3)), exitActionFail),
	Entry("are unknown while the task runs", workflow.NodeRunning, nil, nil, ""),
)

const (
	preemptedMessage = "Pod team-a/wf-worker was preempted by higher priority workload team-a/serve"
	// dontRescheduleMessage is Argo's message of an attempt that the wrapper rescheduled.
	dontRescheduleMessage = "wait: Error (exit code 64): open /mainctrfs/runai/dont-reschedule: no such file or directory"
)

// endAsError ends a node as Error with the wrapper's report.
func endAsError(wf *workflow.Workflow, nodeId, result string) {
	node := wf.Status.Nodes[nodeId]
	node.Phase, node.Message, node.Outputs = workflow.NodeError, dontRescheduleMessage, reported("0", result)
	wf.Status.Nodes[nodeId] = node
}

func withEvictions(wf *workflow.Workflow, evictions map[string]string) {
	marshaled, err := json.Marshal(evictions)
	Expect(err).NotTo(HaveOccurred())
	wf.Annotations = map[string]string{commonconstants.WorkflowEvictionsAnnotation: string(marshaled)}
}

func entriesByPath(entries []ProgressEntry) map[string]ProgressEntry {
	byPath := make(map[string]ProgressEntry, len(entries))
	for _, entry := range entries {
		byPath[entry.Path] = entry
	}
	return byPath
}

var _ = Describe("Compute of rescheduled and preempted attempts", func() {
	It("explains an attempt that the wrapper rescheduled by its command's exit code", func() {
		wf := progressWorkflow()
		endAsError(wf, "wf-train-0-worker", "6:RESCHEDULE")

		entries, err := Compute(wf, nil)

		Expect(err).NotTo(HaveOccurred())
		worker := entriesByPath(entries)["train(1).worker"]
		Expect(worker.Status).To(Equal(progressFailed))
		Expect(worker.Message).To(Equal("Rescheduled: the command exited with code 6."))
		Expect(worker.Action).To(Equal(exitActionReschedule))
	})

	It("explains the attempt and the group of a single task that the wrapper rescheduled the same way, since they're "+
		"the pod's node too", func() {
		wf := progressWorkflow()
		endAsError(wf, "wf-prepare", "6:RESCHEDULE")

		entries, err := Compute(wf, nil)

		Expect(err).NotTo(HaveOccurred())
		byPath := entriesByPath(entries)
		for _, path := range []string{"prepare", "prepare(1)", "prepare(1).prepare"} {
			Expect(byPath[path].Message).To(Equal("Rescheduled: the command exited with code 6."), path)
		}
	})

	It("shows a task whose pod the scheduler evicted as Preempted with the scheduler's message, once Argo ends it", func() {
		wf := progressWorkflow()
		endAsError(wf, "wf-train-0-worker", "143:RESCHEDULE")
		// the pod of the next attempt's worker is evicted too, and still stops
		withEvictions(wf, map[string]string{"wf-train-0-worker": preemptedMessage, "wf-train-1-worker": preemptedMessage})

		entries, err := Compute(wf, nil)

		Expect(err).NotTo(HaveOccurred())
		byPath := entriesByPath(entries)
		Expect(byPath["train(1).worker"].Status).To(Equal(progressPreempted))
		Expect(byPath["train(1).worker"].Message).To(Equal(preemptedMessage))
		Expect(byPath["train(1).worker"].Action).To(Equal(exitActionReschedule))
		// the attempt of a group of several tasks is a DAG of its own, which fails since its task did
		Expect(byPath["train(1)"].Status).To(Equal(progressFailed))
		Expect(byPath["train(2).worker"].Status).To(Equal(progressRunning))
	})

	It("shows the attempt and the group of a single task whose pod the scheduler evicted as Preempted, since they're "+
		"the pod's node too", func() {
		wf := progressWorkflow()
		endAsError(wf, "wf-prepare", "143:RESCHEDULE")
		withEvictions(wf, map[string]string{"wf-prepare": preemptedMessage})

		entries, err := Compute(wf, nil)

		Expect(err).NotTo(HaveOccurred())
		byPath := entriesByPath(entries)
		for _, path := range []string{"prepare", "prepare(1)", "prepare(1).prepare"} {
			Expect(byPath[path].Status).To(Equal(progressPreempted), path)
			Expect(byPath[path].Message).To(Equal(preemptedMessage), path)
		}
	})

	It("ignores evictions that aren't a JSON object", func() {
		wf := progressWorkflow()
		wf.Annotations = map[string]string{commonconstants.WorkflowEvictionsAnnotation: "not json"}

		expected, err := Compute(progressWorkflow(), nil)
		Expect(err).NotTo(HaveOccurred())
		entries, err := Compute(wf, nil)

		Expect(err).NotTo(HaveOccurred())
		Expect(entries).To(Equal(expected))
	})
})

var _ = DescribeTable("Compute of an attempt that the wrapper rescheduled for its group, or before its command started",
	func(result, expectedMessage string, expectedExitCode *int32) {
		wf := progressWorkflow()
		endAsError(wf, "wf-train-0-worker", result)

		entries, err := Compute(wf, nil)

		Expect(err).NotTo(HaveOccurred())
		worker := entriesByPath(entries)["train(1).worker"]
		Expect(worker.Status).To(Equal(progressFailed))
		Expect(worker.Message).To(Equal(expectedMessage))
		Expect(worker.ExitCode).To(Equal(expectedExitCode))
		Expect(worker.Action).To(Equal(exitActionReschedule))
	},
	Entry("explains a task that the STOP of a rescheduled task stopped", "143:RESCHEDULE:monitor",
		"Stopped for the group's restart, when monitor asked to be rescheduled.", ptr.To(int32(143))),
	Entry("explains a task that the STOP of a task that got a stop signal stopped", "143:RESCHEDULE:monitor:stopped",
		"Stopped for the group's restart, when monitor was stopped.", ptr.To(int32(143))),
	Entry("explains a task that a STOP stopped at the synchronized start's barrier, without an exit code",
		":RESCHEDULE:monitor", "Stopped for the group's restart, when monitor asked to be rescheduled.", nil),
	Entry("names the tasks that didn't answer at the synchronized start's barrier", ":RESCHEDULE:sim,monitor:timeout",
		"Rescheduled: the group's other tasks did not answer within the synchronized start's timeout: sim, monitor.", nil),
	Entry("explains a task that a stop signal rescheduled at the synchronized start's barrier", ":RESCHEDULE",
		"Rescheduled before the command started.", nil),
)

// terminatedMessage is Argo's message of a node that it failed when the Workflow was terminated.
const terminatedMessage = "Stopped with strategy 'Terminate'"

// cancelTrain cancels progressWorkflow while train's second attempt runs: Argo stops the worker, whose wrapper
// reschedules the command that the stop signal ended, and fails the master, which hasn't started, the attempt and the
// group.
func cancelTrain(wf *workflow.Workflow) {
	wf.Spec.Shutdown = "Terminate"
	endAsError(wf, "wf-train-1-worker", "143:RESCHEDULE")
	for _, nodeId := range []string{"wf-train-1-master", "wf-train-1", "wf-train"} {
		node := wf.Status.Nodes[nodeId]
		node.Phase, node.Message = workflow.NodeFailed, terminatedMessage
		wf.Status.Nodes[nodeId] = node
	}
}

var _ = Describe("Compute of a canceled workflow", func() {
	It("shows the attempt that the cancel ended, its tasks and its group as Stopped, and the attempt that Argo retried "+
		"before the cancel as it was", func() {
		wf := progressWorkflow()
		cancelTrain(wf)

		entries, err := Compute(wf, nil)

		Expect(err).NotTo(HaveOccurred())
		byPath := entriesByPath(entries)
		for _, path := range []string{"train", "train(2)", "train(2).worker", "train(2).master"} {
			Expect(byPath[path].Status).To(Equal(progressStopped), path)
			Expect(byPath[path].Message).To(Equal(msgCanceled), path)
		}
		Expect(byPath["train(2).worker"].Action).To(Equal(exitActionReschedule))
		Expect(byPath["train(1)"].Status).To(Equal(progressFailed))
		Expect(byPath["train(1).worker"].Status).To(Equal(progressFailed))
		Expect(byPath["prepare"].Status).To(Equal(progressCompleted))
	})

	It("keeps a task whose command failed before the cancel Failed, and with it its attempt and its group", func() {
		wf := progressWorkflow()
		cancelTrain(wf)
		worker := wf.Status.Nodes["wf-train-1-worker"]
		worker.Phase, worker.Message, worker.Outputs = workflow.NodeFailed, "main: Error (exit code 3)", reported("3", "3:FAIL")
		wf.Status.Nodes["wf-train-1-worker"] = worker

		entries, err := Compute(wf, nil)

		Expect(err).NotTo(HaveOccurred())
		byPath := entriesByPath(entries)
		Expect(byPath["train(2).worker"].Status).To(Equal(progressFailed))
		Expect(byPath["train(2).worker"].Message).To(Equal("Error (exit code 3)"))
		Expect(byPath["train(2).master"].Status).To(Equal(progressStopped))
		Expect(byPath["train(2)"].Status).To(Equal(progressFailed))
		Expect(byPath["train"].Status).To(Equal(progressFailed))
	})

	It("shows the attempt and the group of a single task that the cancel ended as Stopped, since they're the pod's "+
		"node too", func() {
		wf := progressWorkflow()
		wf.Spec.Shutdown = "Terminate"
		endAsError(wf, "wf-prepare", "143:RESCHEDULE")

		entries, err := Compute(wf, nil)

		Expect(err).NotTo(HaveOccurred())
		byPath := entriesByPath(entries)
		for _, path := range []string{"prepare", "prepare(1)", "prepare(1).prepare"} {
			Expect(byPath[path].Status).To(Equal(progressStopped), path)
			Expect(byPath[path].Message).To(Equal(msgCanceled), path)
		}
	})
})

// leaderWorkflow is progressWorkflow whose train group has worker as its leader, so that master is a daemon.
func leaderWorkflow() *workflow.Workflow {
	wf := progressWorkflow()
	for i := range wf.Spec.Templates {
		if wf.Spec.Templates[i].Name == "task-1-master" {
			wf.Spec.Templates[i].Daemon = ptr.To(true)
		}
	}
	return wf
}

var _ = DescribeTable("Compute of a task of a group with a leader other than the leader, which Argo runs as a daemon",
	func(phase workflow.NodePhase, message string, outputs *workflow.Outputs, evicted bool, expected ProgressEntry) {
		wf := leaderWorkflow()
		master := wf.Status.Nodes["wf-train-0-master"]
		master.Phase, master.Message, master.Outputs = phase, message, outputs
		wf.Status.Nodes["wf-train-0-master"] = master
		if evicted {
			withEvictions(wf, map[string]string{"wf-train-0-master": preemptedMessage})
		}

		entries, err := Compute(wf, nil)

		Expect(err).NotTo(HaveOccurred())
		entry := entriesByPath(entries)["train(1).master"]
		Expect(entry.Status).To(Equal(expected.Status))
		Expect(entry.Message).To(Equal(expected.Message))
		Expect(entry.ExitCode).To(Equal(expected.ExitCode))
		Expect(entry.Action).To(Equal(expected.Action))
	},
	Entry("is Completed when Argo stopped it once the leader ended, without the exit code of the stop",
		workflow.NodeSucceeded, "", reported("0", "143:RESCHEDULE"), false,
		ProgressEntry{Status: progressCompleted, Message: msgStoppedByLeader}),
	Entry("is Completed when its command succeeded, although Argo ends it as Failed",
		workflow.NodeFailed, "", reported("0", "0:COMPLETE"), false,
		ProgressEntry{Status: progressCompleted, ExitCode: ptr.To(int32(0)), Action: exitActionComplete}),
	Entry("fails with Argo's message when its command failed, also once the wrapper ran out of retries",
		workflow.NodeFailed, "main: Error (exit code 5)", reported("5", "5:FAIL"), false,
		ProgressEntry{Status: progressFailed, Message: "Error (exit code 5)", ExitCode: ptr.To(int32(5)), Action: exitActionFail}),
	Entry("fails when its pod was deleted, which stopped its container",
		workflow.NodeError, "pod deleted", reported("0", "143:RESCHEDULE"), false,
		ProgressEntry{Status: progressFailed, Message: msgPodDeleted, ExitCode: ptr.To(int32(143)), Action: exitActionReschedule}),
	Entry("fails when its pod was deleted at the synchronized start's barrier, without an exit code",
		workflow.NodeError, "pod deleted", reported("0", ":RESCHEDULE"), false,
		ProgressEntry{Status: progressFailed, Message: msgPodDeleted, Action: exitActionReschedule}),
	Entry("fails with the names of the tasks that didn't answer at the synchronized start's barrier",
		workflow.NodeFailed, "", reported("0", ":RESCHEDULE:sim:timeout"), false,
		ProgressEntry{
			Status:  progressFailed,
			Message: "Rescheduled: the group's other tasks did not answer within the synchronized start's timeout: sim.",
			Action:  exitActionReschedule,
		}),
	Entry("fails with Argo's message when it ended as Error before the wrapper reported its exit",
		workflow.NodeError, "init: Error (exit code 1)", nil, false,
		ProgressEntry{Status: progressFailed, Message: "init: Error (exit code 1)", Action: exitActionReschedule}),
	Entry("is Preempted when the scheduler evicted its pod",
		workflow.NodeFailed, "", reported("0", "143:RESCHEDULE"), true,
		ProgressEntry{Status: progressPreempted, Message: preemptedMessage, ExitCode: ptr.To(int32(143)), Action: exitActionReschedule}),
	Entry("is Preempted when the scheduler evicted its pod as its command completed",
		workflow.NodeFailed, "", reported("0", "0:COMPLETE"), true,
		ProgressEntry{Status: progressPreempted, Message: preemptedMessage, ExitCode: ptr.To(int32(0)), Action: exitActionComplete}),
	Entry("runs while Argo runs it", workflow.NodeRunning, "", nil, false, ProgressEntry{Status: progressRunning}),
)

func afterStart(duration time.Duration) *metav1.Time {
	return ptr.To(metav1.NewTime(workflowStart.Add(duration)))
}

// In the table, Argo records the time that master got ready, 5 seconds after it started, as its end, and its group's
// attempt ends after a minute.
var _ = DescribeTable("the end of a task of a group with a leader other than the leader",
	func(phase workflow.NodePhase, podPhase corev1.PodPhase, podEndedAfter time.Duration, expected *metav1.Time) {
		wf := leaderWorkflow()
		master := wf.Status.Nodes["wf-train-0-master"]
		master.Phase, master.FinishedAt = phase, *afterStart(5 * time.Second)
		wf.Status.Nodes["wf-train-0-master"] = master
		var pods []corev1.Pod
		if podPhase != "" {
			pod := nodePod("pod-master", "wf-train-0-master")
			pod.Status.Phase = podPhase
			pod.Status.ContainerStatuses = []corev1.ContainerStatus{
				{Name: "main", State: corev1.ContainerState{
					Terminated: &corev1.ContainerStateTerminated{FinishedAt: *afterStart(podEndedAfter - time.Second)},
				}},
				{Name: "wait", State: corev1.ContainerState{
					Terminated: &corev1.ContainerStateTerminated{FinishedAt: *afterStart(podEndedAfter)},
				}},
			}
			pods = []corev1.Pod{pod}
		}

		entries, err := Compute(wf, pods)

		Expect(err).NotTo(HaveOccurred())
		Expect(entriesByPath(entries)["train(1).master"].FinishedAt).To(Equal(expected))
	},
	Entry("comes from its pod's last container, when it ended on its own",
		workflow.NodeFailed, corev1.PodFailed, 40*time.Second, afterStart(40*time.Second)),
	Entry("comes from its pod's last container, when Argo stopped it once the leader ended",
		workflow.NodeSucceeded, corev1.PodSucceeded, 65*time.Second, afterStart(65*time.Second)),
	Entry("is its group's attempt's end, when Argo stopped it and its pod is gone",
		workflow.NodeSucceeded, corev1.PodPhase(""), time.Duration(0), afterStart(time.Minute)),
	Entry("is unknown while it runs", workflow.NodeRunning, corev1.PodPhase(""), time.Duration(0), (*metav1.Time)(nil)),
)
