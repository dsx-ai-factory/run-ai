/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package runaistatus

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/constants"
	workflow "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/thirdpartyapi/argo/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
)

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
// group of two tasks with retries, whose attempts also run a resource task, evaluate hasn't started, and report won't
// run since train failed.
func progressWorkflow() *workflow.Workflow {
	return &workflow.Workflow{
		ObjectMeta: metav1.ObjectMeta{Name: "wf"},
		Spec: workflow.WorkflowSpec{
			Entrypoint: "main",
			Templates: []workflow.Template{
				{Name: "main", DAG: &workflow.DAGTemplate{Tasks: []workflow.DAGTask{
					{Name: "prepare", Template: "task-0-prepare"},
					{Name: "train", Template: "group-train", Dependencies: []string{"prepare"}},
					{Name: "evaluate", Template: "task-2-evaluate", Dependencies: []string{"train"}},
					{Name: "report", Template: "task-3-report", Dependencies: []string{"train"}},
				}}},
				{Name: "group-train", DAG: &workflow.DAGTemplate{Tasks: []workflow.DAGTask{
					{Name: "train-podgroup", Template: "podgroup-1"},
					{Name: "worker", Template: "task-1-worker"},
					{Name: "master", Template: "task-1-master"},
				}}},
				{Name: "podgroup-1"},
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
			"wf-train":   progressNode("wf.train", workflow.NodeTypeRetry, workflow.NodeRunning, "wf", "group-train", "wf-train-0", "wf-train-1"),
			"wf-train-0": finished(progressNode("wf.train(0)", workflow.NodeTypeDAG, workflow.NodeFailed, "wf", "group-train"), "child failed", ""),
			"wf-train-0-podgroup": progressNode("wf.train(0).train-podgroup", workflow.NodeTypePod, workflow.NodeSucceeded,
				"wf-train-0", "podgroup-1"),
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

func progressPaths(entries []v1alpha1.WorkflowProgressEntry) []string {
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

var _ = Describe("ComputeWorkflowProgress", func() {
	started := ptr.To(metav1.NewTime(workflowStart))
	ended := ptr.To(metav1.NewTime(workflowStart.Add(time.Minute)))

	It("derives the groups that started, their attempts and their tasks, sorted by their paths", func() {
		pods := []corev1.Pod{nodePod("pod-prepare", "wf-prepare"), nodePod("pod-worker-0", "wf-train-0-worker")}

		entries, err := ComputeWorkflowProgress(progressWorkflow(), pods)

		Expect(err).NotTo(HaveOccurred())
		Expect(entries).To(Equal([]v1alpha1.WorkflowProgressEntry{
			{Path: "prepare", Type: v1alpha1.WorkflowProgressEntryGroup, Name: "prepare", Status: progressCompleted,
				StartedAt: started, FinishedAt: ended},
			{Path: "prepare(0)", Type: v1alpha1.WorkflowProgressEntryAttempt, Name: "prepare", ParentPath: "prepare",
				Attempt: 1, Status: progressCompleted, StartedAt: started, FinishedAt: ended},
			{Path: "prepare(0).prepare", Type: v1alpha1.WorkflowProgressEntryTask, Name: "prepare",
				ParentPath: "prepare(0)", Status: progressCompleted, StartedAt: started, FinishedAt: ended,
				PodUID: "pod-prepare", NodeName: "node-a", ExitCode: ptr.To(int32(0)), Action: exitActionComplete},
			{Path: "report", Type: v1alpha1.WorkflowProgressEntryGroup, Name: "report", DependsOn: []string{"train"},
				Status: progressOmitted, Message: "omitted: depends condition not met"},
			{Path: "train", Type: v1alpha1.WorkflowProgressEntryGroup, Name: "train", DependsOn: []string{"prepare"},
				Status: progressRunning, StartedAt: started},
			{Path: "train(0)", Type: v1alpha1.WorkflowProgressEntryAttempt, Name: "train", ParentPath: "train",
				Attempt: 1, Status: progressFailed, Message: "child failed", StartedAt: started, FinishedAt: ended},
			{Path: "train(0).master", Type: v1alpha1.WorkflowProgressEntryTask, Name: "master", ParentPath: "train(0)",
				Status: progressFailed, StartedAt: started, FinishedAt: ended, ExitCode: ptr.To(int32(143)),
				Action: exitActionFail},
			{Path: "train(0).worker", Type: v1alpha1.WorkflowProgressEntryTask, Name: "worker", ParentPath: "train(0)",
				Status: progressFailed, Message: "Error (exit code 3)", StartedAt: started, FinishedAt: ended,
				PodUID: "pod-worker-0", NodeName: "node-b", ExitCode: ptr.To(int32(3)), Action: exitActionFail},
			{Path: "train(1)", Type: v1alpha1.WorkflowProgressEntryAttempt, Name: "train", ParentPath: "train",
				Attempt: 2, Status: progressRunning, StartedAt: started},
			{Path: "train(1).master", Type: v1alpha1.WorkflowProgressEntryTask, Name: "master", ParentPath: "train(1)",
				Status: progressPending},
			{Path: "train(1).worker", Type: v1alpha1.WorkflowProgressEntryTask, Name: "worker", ParentPath: "train(1)",
				Status: progressRunning, StartedAt: started},
		}))
	})

	It("decodes the nodes that Argo compressed", func() {
		wf := progressWorkflow()
		wf.Status.CompressedNodes = compressNodes(wf.Status.Nodes)
		wf.Status.Nodes = nil

		entries, err := ComputeWorkflowProgress(wf, nil)

		Expect(err).NotTo(HaveOccurred())
		Expect(progressPaths(entries)).To(Equal([]string{"prepare", "prepare(0)", "prepare(0).prepare", "report",
			"train", "train(0)", "train(0).master", "train(0).worker", "train(1)", "train(1).master", "train(1).worker"}))
	})

	It("fails on compressed nodes that it can't decode", func() {
		wf := progressWorkflow()
		wf.Status.CompressedNodes = "not base64"

		_, err := ComputeWorkflowProgress(wf, nil)

		Expect(err).To(HaveOccurred())
	})

	It("has no progress before Argo starts the Workflow", func() {
		wf := progressWorkflow()
		wf.Status.Nodes = nil

		Expect(ComputeWorkflowProgress(wf, nil)).To(BeEmpty())
	})

	It("has no progress for a Workflow without a main DAG", func() {
		wf := progressWorkflow()
		wf.Spec.Entrypoint = "task-0-prepare"

		Expect(ComputeWorkflowProgress(wf, nil)).To(BeEmpty())
	})
})
