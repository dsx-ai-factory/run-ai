/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

// Hand-written deepcopy methods for the slim Workflow stand-in. The file is
// named zz_generated for parity with controller-gen output, but it is no
// longer machine-generated: we only carry the few types the handler reads.
package v1alpha1

import (
	"maps"
	"slices"
)

func (in *Workflow) DeepCopyInto(out *Workflow) {
	*out = *in
	out.TypeMeta = in.TypeMeta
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

func (in *WorkflowList) DeepCopyInto(out *WorkflowList) {
	*out = *in
	out.TypeMeta = in.TypeMeta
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
	if in.Container != nil {
		out.Container = in.Container.DeepCopy()
	}
}

func (in *WorkflowStatus) DeepCopyInto(out *WorkflowStatus) {
	*out = *in
	if in.Conditions != nil {
		out.Conditions = make(Conditions, len(in.Conditions))
		copy(out.Conditions, in.Conditions)
	}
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
	}
	out.Children = slices.Clone(in.Children)
}
