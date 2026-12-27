/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package v1alpha1

import (
	"maps"
	"slices"

	"k8s.io/apimachinery/pkg/runtime"
)

func (in *Workflow) DeepCopyInto(out *Workflow) {
	*out = *in
	in.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	in.Spec.DeepCopyInto(&out.Spec)
	in.Status.DeepCopyInto(&out.Status)
}

func (in *Workflow) DeepCopy() *Workflow {
	if in == nil {
		return nil
	}
	out := new(Workflow)
	in.DeepCopyInto(out)
	return out
}

func (in *Workflow) DeepCopyObject() runtime.Object {
	return in.DeepCopy()
}

func (in *WorkflowList) DeepCopyInto(out *WorkflowList) {
	*out = *in
	in.ListMeta.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		out.Items = make([]Workflow, len(in.Items))
		for i := range in.Items {
			in.Items[i].DeepCopyInto(&out.Items[i])
		}
	}
}

func (in *WorkflowList) DeepCopy() *WorkflowList {
	if in == nil {
		return nil
	}
	out := new(WorkflowList)
	in.DeepCopyInto(out)
	return out
}

func (in *WorkflowList) DeepCopyObject() runtime.Object {
	return in.DeepCopy()
}

func (in *WorkflowSpec) DeepCopyInto(out *WorkflowSpec) {
	*out = *in
	if in.Templates != nil {
		out.Templates = make([]Template, len(in.Templates))
		for i := range in.Templates {
			in.Templates[i].DeepCopyInto(&out.Templates[i])
		}
	}
}

func (in *Template) DeepCopyInto(out *Template) {
	*out = *in
	out.Metadata.Labels = maps.Clone(in.Metadata.Labels)
	if in.Daemon != nil {
		daemon := *in.Daemon
		out.Daemon = &daemon
	}
	if in.DAG != nil {
		out.DAG = &DAGTemplate{}
		if in.DAG.Tasks != nil {
			out.DAG.Tasks = make([]DAGTask, len(in.DAG.Tasks))
			for i := range in.DAG.Tasks {
				out.DAG.Tasks[i] = in.DAG.Tasks[i]
				out.DAG.Tasks[i].Dependencies = slices.Clone(in.DAG.Tasks[i].Dependencies)
			}
		}
	}
}

func (in *WorkflowStatus) DeepCopyInto(out *WorkflowStatus) {
	*out = *in
	if in.Nodes != nil {
		out.Nodes = make(Nodes, len(in.Nodes))
		for id, node := range in.Nodes {
			var copied NodeStatus
			node.DeepCopyInto(&copied)
			out.Nodes[id] = copied
		}
	}
}

func (in *NodeStatus) DeepCopyInto(out *NodeStatus) {
	*out = *in
	in.StartedAt.DeepCopyInto(&out.StartedAt)
	in.FinishedAt.DeepCopyInto(&out.FinishedAt)
	if in.Outputs != nil {
		out.Outputs = &Outputs{}
		if in.Outputs.ExitCode != nil {
			exitCode := *in.Outputs.ExitCode
			out.Outputs.ExitCode = &exitCode
		}
		out.Outputs.Parameters = slices.Clone(in.Outputs.Parameters)
	}
	out.Children = slices.Clone(in.Children)
}
