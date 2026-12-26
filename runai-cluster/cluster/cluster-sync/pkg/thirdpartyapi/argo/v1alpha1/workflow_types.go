/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const WorkflowKind = "Workflow"

type Workflow struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   WorkflowSpec   `json:"spec"`
	Status WorkflowStatus `json:"status,omitempty"`
}

type WorkflowList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Workflow `json:"items"`
}

type WorkflowSpec struct {
	Entrypoint string     `json:"entrypoint,omitempty"`
	Templates  []Template `json:"templates,omitempty"`
	// Shutdown is set to stop the Workflow: Terminate stops its running pods, and Stop lets them end first.
	Shutdown string `json:"shutdown,omitempty"`
}

type Template struct {
	Name     string       `json:"name,omitempty"`
	Metadata Metadata     `json:"metadata,omitempty"`
	DAG      *DAGTemplate `json:"dag,omitempty"`
	// Daemon is set on the tasks of a group with a leader other than the leader, which Argo stops once the leader ends.
	Daemon *bool `json:"daemon,omitempty"`
}

type Metadata struct {
	Labels map[string]string `json:"labels,omitempty"`
}

type DAGTemplate struct {
	Tasks []DAGTask `json:"tasks"`
}

type DAGTask struct {
	Name         string   `json:"name"`
	Template     string   `json:"template,omitempty"`
	Dependencies []string `json:"dependencies,omitempty"`
}

type WorkflowStatus struct {
	// Nodes is empty once Argo compresses them into CompressedNodes, for a status of over 1 MB.
	Nodes           Nodes  `json:"nodes,omitempty"`
	CompressedNodes string `json:"compressedNodes,omitempty"`
}

// Nodes are Argo's entries of the Workflow's DAGs, tasks and attempts, by their IDs.
type Nodes map[string]NodeStatus

type NodeType string

const (
	// NodeTypePod is the type of an attempt that runs in a pod.
	NodeTypePod NodeType = "Pod"
	// NodeTypeDAG is the type of a DAG's run, such as the attempt of a group of several tasks.
	NodeTypeDAG NodeType = "DAG"
	// NodeTypeRetry is the type of a task that has a retry strategy, whose children are its attempts.
	NodeTypeRetry NodeType = "Retry"
	// NodeTypeSkipped is the type of a task that Argo won't run, since a task that it depends on failed.
	NodeTypeSkipped NodeType = "Skipped"
)

type NodePhase string

const (
	NodeRunning   NodePhase = "Running"
	NodeSucceeded NodePhase = "Succeeded"
	NodeSkipped   NodePhase = "Skipped"
	NodeFailed    NodePhase = "Failed"
	NodeError     NodePhase = "Error"
	NodeOmitted   NodePhase = "Omitted"
)

type NodeStatus struct {
	Name         string    `json:"name,omitempty"`
	Type         NodeType  `json:"type,omitempty"`
	TemplateName string    `json:"templateName,omitempty"`
	Phase        NodePhase `json:"phase,omitempty"`
	// BoundaryID is the ID of the DAG node that the node is a task of.
	BoundaryID   string      `json:"boundaryID,omitempty"`
	Message      string      `json:"message,omitempty"`
	StartedAt    metav1.Time `json:"startedAt,omitempty"`
	FinishedAt   metav1.Time `json:"finishedAt,omitempty"`
	HostNodeName string      `json:"hostNodeName,omitempty"`
	Outputs      *Outputs    `json:"outputs,omitempty"`
	// Children are the IDs of the nodes that the node started: the attempts of a Retry node, or the tasks that a DAG
	// starts first.
	Children []string `json:"children,omitempty"`
}

type Outputs struct {
	ExitCode *string `json:"exitCode,omitempty"`
	// Parameters include the exit code of the task's command and its action, which the wrapper reports.
	Parameters []Parameter `json:"parameters,omitempty"`
}

type Parameter struct {
	Name  string `json:"name"`
	Value string `json:"value,omitempty"`
}
