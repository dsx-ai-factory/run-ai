/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

// Package v1alpha1 is a minimal local stand-in for the subset of
// github.com/argoproj/argo-workflows/v3/pkg/apis/workflow/v1alpha1 that
// external-workload-integrator actually consumes. The handler reads the
// upstream Workflow object via a JSON round-trip, so unknown fields on the
// wire are silently dropped. Only fields read by the handler need to live
// here. If the handler ever needs additional fields, add them with their
// upstream JSON tags.
package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

// the original argo workflow dir had many many vulnerabilities, so we have this instead!
// "github.com/argoproj/argo-workflows/v3/pkg/apis/workflow/v1alpha1"

// Workflow is the partial mirror of argoproj.io/v1alpha1 Workflow used by the
// ArgoWorkflowTopOwnerHandler.
type Workflow struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   WorkflowSpec   `json:"spec"`
	Status WorkflowStatus `json:"status,omitempty"`
}

// WorkflowList is required so Workflow can be registered in a runtime.Scheme
// alongside its list type.
// +kubebuilder:object:root=true
type WorkflowList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Workflow `json:"items"`
}

type WorkflowSpec struct {
	Entrypoint           string     `json:"entrypoint,omitempty"`
	PodPriorityClassName string     `json:"podPriorityClassName,omitempty"`
	Templates            []Template `json:"templates,omitempty"`
	// Shutdown is set to stop the Workflow: Terminate stops its running pods, and Stop lets them end first.
	Shutdown string `json:"shutdown,omitempty"`
}

const ShutdownTerminate = "Terminate"

type Template struct {
	Name      string            `json:"name,omitempty"`
	Metadata  Metadata          `json:"metadata,omitempty"`
	DAG       *DAGTemplate      `json:"dag,omitempty"`
	Container *corev1.Container `json:"container,omitempty"`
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
	Phase      WorkflowPhase `json:"phase,omitempty"`
	Message    string        `json:"message,omitempty"`
	Conditions Conditions    `json:"conditions,omitempty"`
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
	NodePending   NodePhase = "Pending"
	NodeRunning   NodePhase = "Running"
	NodeSucceeded NodePhase = "Succeeded"
	NodeSkipped   NodePhase = "Skipped"
	NodeFailed    NodePhase = "Failed"
	NodeError     NodePhase = "Error"
	NodeOmitted   NodePhase = "Omitted"
)

type NodeStatus struct {
	ID           string    `json:"id,omitempty"`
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
}

type Conditions []Condition

type ConditionType string

type Condition struct {
	Type    ConditionType          `json:"type,omitempty"`
	Status  metav1.ConditionStatus `json:"status,omitempty"`
	Message string                 `json:"message,omitempty"`
}

// DeepCopyObject lets controller-runtime's cache and client clone the object
// when handing it to consumers; without it, *Workflow does not satisfy
// runtime.Object.
func (in *Workflow) DeepCopyObject() runtime.Object {
	if in == nil {
		return nil
	}
	out := new(Workflow)
	in.DeepCopyInto(out)
	return out
}

func (in *WorkflowList) DeepCopyObject() runtime.Object {
	if in == nil {
		return nil
	}
	out := new(WorkflowList)
	in.DeepCopyInto(out)
	return out
}
