/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package handlers

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/getters"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/resourceutils/resources"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/handlers/commonparsers"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/handlers/runaistatus"
	workflow "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/thirdpartyapi/argo/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/utils"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	monorepocommonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	topowner "github.com/dsx-ai-factory/run-ai/runai-cluster/common/top-owner"
	"github.com/rs/zerolog/log"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/util/retry"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type ArgoWorkflowTopOwnerHandler struct {
	cachedClient client.Client
}

func NewArgoWorkflowTopOwnerHandler(cachedClient client.Client) *ArgoWorkflowTopOwnerHandler {
	return &ArgoWorkflowTopOwnerHandler{
		cachedClient: cachedClient,
	}
}

func (h *ArgoWorkflowTopOwnerHandler) GetObject(ctx context.Context, name, namespace string) (client.Object, error) {
	return utils.GetObject(ctx, h.cachedClient, name, namespace, func() client.Object {
		// the scheme knows Workflow only as unstructured
		object := &unstructured.Unstructured{}
		object.SetGroupVersionKind(workflow.GroupVersion.WithKind("Workflow"))
		return object
	})
}

// ShouldTriggerTopOwnerHandlerAsWell - since we look at pods to calculate the requested pods and resources of the
// workflow, in case of a pod event, we need to trigger the workflow handler as well
func (h *ArgoWorkflowTopOwnerHandler) ShouldTriggerTopOwnerHandlerAsWell(triggeredOwnedObject client.Object) bool {
	switch triggeredOwnedObject.(type) {
	case *corev1.Pod:
		return true
	}
	return false
}

func (h *ArgoWorkflowTopOwnerHandler) Parse(ctx context.Context, object client.Object,
	externalWorkload *v1alpha1.ExternalWorkload) error {
	marshaled, err := json.Marshal(object)
	if err != nil {
		return fmt.Errorf("failed marshaling workflow.Workflow object: %v", err)
	}
	argoWorkflow := &workflow.Workflow{}
	err = json.Unmarshal(marshaled, argoWorkflow)
	if err != nil {
		return fmt.Errorf("failed unmarshaling workflow.Workflow object: %v", err)
	}

	externalWorkload.Spec.PriorityClassName, externalWorkload.Spec.Preemptibility = commonparsers.CalculatePriorityClassNameAndPreemptibility(ctx, h.cachedClient, argoWorkflow.Labels,
		argoWorkflow.GroupVersionKind().GroupKind(), argoWorkflow.Spec.PodPriorityClassName)

	//TODO: add more parsing. also commit change to ewi so integration tests CI runs.

	externalWorkload.Status.ObservedStatus.Phase = translateWorkflowStatus(argoWorkflow.Status.Phase)
	externalWorkload.Status.ObservedStatus.K8sStatus = string(argoWorkflow.Status.Phase)
	externalWorkload.Status.ObservedStatus.Message = argoWorkflow.Status.Message
	if externalWorkload.Spec.ImageName == "" && len(argoWorkflow.Spec.Templates) > 0 && argoWorkflow.Spec.Templates[0].Container != nil {
		externalWorkload.Spec.ImageName = argoWorkflow.Spec.Templates[0].Container.Image
	}

	workloadId := topowner.GetRunaiWorkloadId(argoWorkflow.UID, argoWorkflow.Annotations)
	pods, err := getters.GetPodsOfWorkload(ctx, workloadId, argoWorkflow.Namespace, h.cachedClient)
	if err != nil {
		return fmt.Errorf("failed listing pods of workflow <%s/%s>: %w", argoWorkflow.Namespace, argoWorkflow.Name, err)
	}
	h.recordEvictions(ctx, object, argoWorkflow, pods)
	setActivePodsAsRequested(pods, externalWorkload)
	h.setRunaiWorkflowStatus(ctx, argoWorkflow, pods, externalWorkload)

	observedConditions := []v1alpha1.ObservedCondition{}
	for _, condition := range argoWorkflow.Status.Conditions {
		observedConditions = append(observedConditions, v1alpha1.ObservedCondition{
			Type:    string(condition.Type),
			Status:  corev1.ConditionStatus(condition.Status),
			Reason:  string(condition.Type),
			Message: condition.Message,
		})
	}
	externalWorkload.Status.ObservedStatus.Conditions = observedConditions

	return nil
}

// recordEvictions adds to the evictions annotation of a Run:ai workflow's Workflow the scheduler's message for each of
// its pods that the scheduler evicted, since the scheduler deletes such a pod right after marking it, and Argo keeps
// nothing of the mark. The patch carries the Workflow's resourceVersion, so that a Workflow read from a stale cache
// can't drop a recorded eviction. Argo keeps updating the Workflow, so a conflict reads the Workflow again and merges
// the evictions into it, rather than leaving them to the next reconcile, which won't find a pod that is gone by then.
func (h *ArgoWorkflowTopOwnerHandler) recordEvictions(ctx context.Context, object client.Object,
	argoWorkflow *workflow.Workflow, pods []corev1.Pod) {
	if argoWorkflow.Labels[monorepocommonconstants.ConvertedFromNativeLabel] != "true" {
		return
	}
	evicted := map[string]string{}
	for i := range pods {
		nodeId := pods[i].Annotations[constants.ArgoNodeIdAnnotationKey]
		if message, found := schedulerEvictionMessage(&pods[i]); nodeId != "" && found {
			evicted[nodeId] = message
		}
	}
	if len(evicted) == 0 {
		return
	}

	latest := object
	err := retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		if latest == nil {
			var err error
			if latest, err = h.GetObject(ctx, object.GetName(), object.GetNamespace()); err != nil {
				return err
			}
		}
		annotations, err := h.addEvictions(ctx, latest, evicted)
		latest = nil
		if annotations != nil {
			argoWorkflow.Annotations = annotations
		}
		return err
	})
	if err != nil {
		log.Warn().Msgf("failed recording the evictions of workflow <%s/%s>: %s",
			argoWorkflow.Namespace, argoWorkflow.Name, err.Error())
	}
}

// addEvictions patches into the Workflow the evictions that it hasn't recorded, and returns the Workflow's annotations
// with them, or nil when it has recorded them all.
func (h *ArgoWorkflowTopOwnerHandler) addEvictions(ctx context.Context, object client.Object,
	evicted map[string]string) (map[string]string, error) {
	evictions := runaistatus.WorkflowEvictions(object)
	added := false
	for nodeId, message := range evicted {
		if _, recorded := evictions[nodeId]; !recorded {
			evictions[nodeId] = message
			added = true
		}
	}
	if !added {
		return nil, nil
	}

	value, err := json.Marshal(evictions)
	if err != nil {
		return nil, fmt.Errorf("marshal the evictions: %w", err)
	}
	updated, ok := object.DeepCopyObject().(client.Object)
	if !ok {
		return nil, fmt.Errorf("copy the Workflow, of type %T", object)
	}
	annotations := updated.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	annotations[monorepocommonconstants.WorkflowEvictionsAnnotation] = string(value)
	updated.SetAnnotations(annotations)
	if err := h.cachedClient.Patch(ctx, updated,
		client.MergeFromWithOptions(object, client.MergeFromWithOptimisticLock{})); err != nil {
		return nil, fmt.Errorf("patch the evictions: %w", err)
	}
	return annotations, nil
}

// schedulerEvictionMessage returns the scheduler's message of a pod that the scheduler evicted. The scheduler marks
// such a pod with a DisruptionTarget condition before it deletes it, when it's set to update the pods' eviction
// condition.
func schedulerEvictionMessage(pod *corev1.Pod) (string, bool) {
	for _, condition := range pod.Status.Conditions {
		if condition.Type == corev1.DisruptionTarget && condition.Status == corev1.ConditionTrue &&
			condition.Reason == corev1.PodReasonPreemptionByScheduler {
			return condition.Message, true
		}
	}
	return "", false
}

// setActivePodsAsRequested sets the requested pods and resources to those of the workflow's pending and running
// pods, since the workflow's tasks don't all run at the same time.
func setActivePodsAsRequested(pods []corev1.Pod, externalWorkload *v1alpha1.ExternalWorkload) {
	activePods := int32(0)
	requestedResources := corev1.ResourceRequirements{}
	for _, pod := range pods {
		if pod.Status.Phase != corev1.PodPending && pod.Status.Phase != corev1.PodRunning {
			continue
		}
		activePods++
		requestedResources = resources.SumResourceRequirements(requestedResources,
			commonparsers.GetPodRequestedResources(&corev1.PodTemplateSpec{ObjectMeta: pod.ObjectMeta, Spec: pod.Spec}))
	}

	externalWorkload.Spec.RequestedPods.Replicas = ptr.To(activePods)
	externalWorkload.Spec.RequestedResources = requestedResources
}

// setRunaiWorkflowStatus replaces Argo's phase and message of a Run:ai workflow with those of ComputeWorkflowStatus,
// and sets the ewi-status annotation so that cluster-sync keeps them rather than the WorkloadRunner's phase. A
// Workflow submitted as YAML keeps Argo's phase, which cluster-sync replaces with the WorkloadRunner's phase.
func (h *ArgoWorkflowTopOwnerHandler) setRunaiWorkflowStatus(ctx context.Context, argoWorkflow *workflow.Workflow,
	pods []corev1.Pod, externalWorkload *v1alpha1.ExternalWorkload) {
	// ewi-status is the standard flag that signals cluster-sync to take the status from the integrator rather than
	// from the WorkloadRunner, so the flag of a previous reconcile is cleared until the status is computed below
	delete(externalWorkload.Annotations, monorepocommonconstants.EwiStatusAnnotation)

	wlrName := externalWorkload.Labels[monorepocommonconstants.WorkloadRunnerNameLabel]
	if argoWorkflow.Labels[monorepocommonconstants.ConvertedFromNativeLabel] != "true" || wlrName == "" {
		return
	}
	wlr := &dromosv1alpha1.WorkloadRunner{}
	// the cached client resolves the type by its GVK
	wlr.SetGroupVersionKind(dromosv1alpha1.SchemeGroupVersion.WithKind(dromosv1alpha1.WorkloadRunnerKind))
	if err := h.cachedClient.Get(ctx, client.ObjectKey{Name: wlrName, Namespace: argoWorkflow.Namespace}, wlr); err != nil {
		log.Warn().Msgf("runaistatus: failed getting WorkloadRunner <%s/%s>: %s",
			argoWorkflow.Namespace, wlrName, err.Error())
		return
	}

	externalWorkload.Status.ObservedStatus.Phase, externalWorkload.Status.ObservedStatus.Message =
		runaistatus.ComputeWorkflowStatus(argoWorkflow, pods, wlr)
	if externalWorkload.Annotations == nil {
		externalWorkload.Annotations = map[string]string{}
	}
	externalWorkload.Annotations[monorepocommonconstants.EwiStatusAnnotation] = "true"
}

func translateWorkflowStatus(argoWorkflowPhase workflow.WorkflowPhase) v1alpha1.ExternalWorkloadPhase {
	switch argoWorkflowPhase {
	case workflow.WorkflowUnknown:
		return v1alpha1.ExWUnknownPhase
	case workflow.WorkflowPending:
		return v1alpha1.ExWPendingPhase
	case workflow.WorkflowRunning:
		return v1alpha1.ExWRunningPhase
	case workflow.WorkflowFailed:
		return v1alpha1.ExWFailedPhase
	case workflow.WorkflowSucceeded:
		return v1alpha1.ExWCompletedPhase
	case workflow.WorkflowError:
		return v1alpha1.ExWFailedPhase
	default:
		return v1alpha1.ExWUnknownPhase
	}
}
