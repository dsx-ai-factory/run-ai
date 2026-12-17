/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflows

import (
	"context"
	"maps"
	"time"

	wfv1 "github.com/argoproj/argo-workflows/v4/pkg/apis/workflow/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	kaiconstants "github.com/kai-scheduler/KAI-scheduler/pkg/common/constants"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	// The tasks that Run:ai adds to the main DAG begin with this prefix, which the names of groups and tasks can't
	// begin with, so that these tasks can't take the name of a group or a task. Their templates have the same names,
	// which the prefixes of the other templates keep apart.
	runaiTaskPrefix    = "runai-"
	podGroupTaskPrefix = runaiTaskPrefix + "podgroup-"
	serviceTaskPrefix  = runaiTaskPrefix + "service-"

	// noStalenessEviction turns off KAI's eviction of a stale PodGroup, one with fewer running pods than its minMember
	// and none of them succeeded. Otherwise KAI would evict the running tasks of a group a grace period after one of
	// them fails, or while it's retried, rather than keep them until Argo ends the group. It has to be in the spec,
	// since only the pod-grouper, which the group's pods skip, reads it from an annotation.
	noStalenessEviction = -time.Second
)

// kaiPodGroup is the part of KAI's PodGroup that the composer sets. KAI's own type isn't used, since its package brings
// controller-runtime's manager into the services that compose workflows.
type kaiPodGroup struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata"`
	Spec              kaiPodGroupSpec `json:"spec"`
}

type kaiPodGroupSpec struct {
	MinMember            int32           `json:"minMember"`
	Queue                string          `json:"queue"`
	PriorityClassName    string          `json:"priorityClassName,omitempty"`
	Preemptibility       string          `json:"preemptibility,omitempty"`
	StalenessGracePeriod metav1.Duration `json:"stalenessGracePeriod"`
}

// composeGroupPodGroup composes the resource task that creates the PodGroup of a group of several tasks, so that KAI
// schedules them as a gang: it starts them only when it can place all of them. The PodGroup gets the project's queue,
// which the cluster's admission requires, and KRM's pod-group-assigner then moves it to the project's queue in the node
// pool of its pods. KAI takes the priority class and preemptibility from the spec as they are.
func (wc *WorkflowComposer) composeGroupPodGroup(src *workloadsApi.WorkflowSpecSpec, group *workloadsApi.WorkflowGroupsInner,
	workflow *wfv1.Workflow, template *wfv1.Template,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		podGroup := &kaiPodGroup{
			TypeMeta:   metav1.TypeMeta{APIVersion: "scheduling.run.ai/v2alpha2", Kind: "PodGroup"},
			ObjectMeta: groupObjectMeta(workflow, group),
			Spec: kaiPodGroupSpec{
				MinMember:            int32(len(group.Tasks)),
				Queue:                wc.fc.ProjectName,
				StalenessGracePeriod: metav1.Duration{Duration: noStalenessEviction},
			},
		}

		runner := &composer.StepRunner{}
		runner.Batch(
			wc.fc.CopyString(src.PriorityClass.Get(), &podGroup.Spec.PriorityClassName, composer.StringToString, nil),
			wc.fc.ComposePreemptibility(context.TODO(), src.Preemptibility.Get(), &podGroup.Spec.Preemptibility,
				composer.StringToString, nil),
			wc.composeResourceTemplate(podGroupTaskPrefix+groupName(group), podGroup, template),
		)
		return runner.Error()
	}
}

// composeGroupService composes the resource task that creates the headless Service of a group of several tasks, through
// which the group's tasks will reach each other by their names. The Service publishes the pods also before they're
// ready, since a task may wait for another one to answer before it gets ready.
func (wc *WorkflowComposer) composeGroupService(group *workloadsApi.WorkflowGroupsInner, workflow *wfv1.Workflow,
	template *wfv1.Template,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		service := &corev1.Service{
			TypeMeta:   metav1.TypeMeta{APIVersion: corev1.SchemeGroupVersion.String(), Kind: "Service"},
			ObjectMeta: groupObjectMeta(workflow, group),
			Spec: corev1.ServiceSpec{
				ClusterIP:                corev1.ClusterIPNone,
				PublishNotReadyAddresses: true,
				// The cluster's admission requires a selector of the group's pods by Argo's workflow label, and adds the
				// Workflow's UID to it.
				Selector: map[string]string{
					constants.ArgoWorkflowLabel: wc.fc.WorkloadName,
					workflowGroupLabel:          groupName(group),
				},
			},
		}
		return wc.composeResourceTemplate(serviceTaskPrefix+groupName(group), service, template)()
	}
}

// composeResourceTemplate composes the template of a resource task that creates the object. The task's pod gets an
// empty run.ai/workflow label, over the label that every pod of the workflow gets, so that the integrator doesn't take
// it for a task of the workflow.
func (wc *WorkflowComposer) composeResourceTemplate(name string, object any, template *wfv1.Template) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		runner := &composer.StepRunner{}
		runner.Batch(
			wc.fc.CopyString(&name, &template.Name, composer.StringToString, nil),
			wc.fc.CopyString(convutils.Ref(""), &template.Metadata.Labels, composer.StringToMapString, workflowPodLabel),
		)
		if err := runner.Error(); err != nil {
			return err
		}
		return resourceToTemplate(object, template, nil)
	}
}

// composeJoinPodGroup makes the pods of a task in a group of several tasks skip KAI's pod-grouper, which would give each
// of them a PodGroup of its own, and join the group's PodGroup instead.
func (wc *WorkflowComposer) composeJoinPodGroup(group *workloadsApi.WorkflowGroupsInner, target any) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if len(group.Tasks) == 1 {
			return nil
		}
		runner := &composer.StepRunner{}
		runner.Batch(
			wc.fc.CopyBoolean(convutils.Ref(true), target, composer.BoolToMapString, kaiconstants.SkipPodGrouperAnnotation),
			wc.fc.CopyString(convutils.Ref(groupObjectName(wc.fc.WorkloadName, group)), target, composer.StringToMapString,
				commonconstants.PodGroupAnnotationForPod),
		)
		return runner.Error()
	}
}

// groupObjectMeta is the metadata of the PodGroup and the Service of a group of several tasks. They get the Workflow's
// labels and submitter, as the PodGroups that the pod-grouper creates get them, since cluster-sync finds the workload
// of a PodGroup by its labels, and the labels of the group's pods that identify their workflow and group.
//
// The Workflow owns them, so that they're deleted with it, and the cluster's admission allows the workflow's pods to
// create only objects that the Workflow owns. The owner is set here rather than by Argo's setOwnerReference, which also
// sets blockOwnerDeletion: a cluster that enforces the permissions of owner references, as OpenShift does, then requires
// the permission to update the Workflow's finalizers, which the project's role doesn't grant.
func groupObjectMeta(workflow *wfv1.Workflow, group *workloadsApi.WorkflowGroupsInner) metav1.ObjectMeta {
	labels := map[string]string{
		workflowPodLabel:   workflow.Name,
		workflowGroupLabel: groupName(group),
	}
	maps.Copy(labels, workflow.Labels)
	return metav1.ObjectMeta{
		Name:        groupObjectName(workflow.Name, group),
		Labels:      labels,
		Annotations: map[string]string{composer.SubmittedByAnnotation: workflow.Annotations[composer.SubmittedByAnnotation]},
		OwnerReferences: []metav1.OwnerReference{{
			APIVersion: wfv1.SchemeGroupVersion.String(),
			Kind:       wfv1.WorkflowSchemaGroupVersionKind.Kind,
			Name:       workflow.Name,
			// Argo puts the Workflow's UID in the manifest when it runs the task
			UID:        "{{workflow.uid}}",
			Controller: convutils.Ref(true),
		}},
	}
}

// groupObjectName is the name of the PodGroup and the Service of a group of several tasks. The cluster's admission
// allows the workflow's pods to create only objects with this name.
func groupObjectName(workflowName string, group *workloadsApi.WorkflowGroupsInner) string {
	return workflowName + "-" + groupName(group)
}
