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
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/workflowprogress"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	monorepocommonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	topowner "github.com/dsx-ai-factory/run-ai/runai-cluster/common/top-owner"
	"github.com/rs/zerolog/log"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// maxWorkflowProgressSize is the size of the largest progress that the integrator writes. The progress is in the
// ExternalWorkload's status, and Kubernetes limits the size of an object to 1.5 MiB by default. Argo handles a Workflow
// that grows over 1 MB by compressing its nodes, but for now the control plane supports a progress of up to 1 MB.
const maxWorkflowProgressSize = 1_000_000

const msgWorkflowProgressTooLarge = "The workflow has too many tasks and attempts to track, since its progress is over 1 MB"

type ArgoWorkflowTopOwnerHandler struct {
	cachedClient    client.Client
	progressUpdater *workflowprogress.ProgressUpdater
}

func NewArgoWorkflowTopOwnerHandler(cachedClient client.Client,
	progressUpdater *workflowprogress.ProgressUpdater) *ArgoWorkflowTopOwnerHandler {
	return &ArgoWorkflowTopOwnerHandler{
		cachedClient:    cachedClient,
		progressUpdater: progressUpdater,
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
	setActivePodsAsRequested(pods, externalWorkload)
	// before the status, since a workflow whose progress is too large fails
	if err := h.setWorkflowProgress(ctx, argoWorkflow, pods, externalWorkload); err != nil {
		return err
	}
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

// setWorkflowProgress has the progress of a Run:ai workflow written to its ExternalWorkload once it changes. A Workflow
// submitted as YAML has no groups and tasks of Run:ai, so it has no progress. It returns an error only when it fails to
// terminate a workflow whose progress is too large, so that the parse fails and the termination is retried.
func (h *ArgoWorkflowTopOwnerHandler) setWorkflowProgress(ctx context.Context, argoWorkflow *workflow.Workflow,
	pods []corev1.Pod, externalWorkload *v1alpha1.ExternalWorkload) error {
	if h.progressUpdater == nil || argoWorkflow.Labels[monorepocommonconstants.ConvertedFromNativeLabel] != "true" {
		return nil
	}
	entries, err := runaistatus.ComputeWorkflowProgress(argoWorkflow, pods)
	if err != nil {
		log.Warn().Msgf("workflow progress: failed computing the progress of workflow <%s/%s>: %s",
			argoWorkflow.Namespace, argoWorkflow.Name, err.Error())
		return nil
	}

	key := client.ObjectKeyFromObject(externalWorkload)
	var written []v1alpha1.WorkflowProgressEntry
	if externalWorkload.Status.WorkflowProgress != nil {
		written = externalWorkload.Status.WorkflowProgress.Entries
	}
	if equality.Semantic.DeepEqual(entries, written) {
		h.progressUpdater.Cancel(key)
		return nil
	}

	marshaled, err := json.Marshal(entries)
	if err != nil {
		log.Warn().Msgf("workflow progress: failed marshaling the progress of workflow <%s/%s>: %s",
			argoWorkflow.Namespace, argoWorkflow.Name, err.Error())
		return nil
	}
	// Phase 1: a workflow whose progress is over the limit fails, as Argo fails a Workflow whose compressed nodes
	// don't fit in its status, and the progress keeps its last entries. This should be addressed later, for example
	// by keeping only the latest attempts of each group, so that such a workflow can run to its end.
	if len(marshaled) > maxWorkflowProgressSize {
		return h.failWorkflow(ctx, argoWorkflow, msgWorkflowProgressTooLarge)
	}
	h.progressUpdater.Update(externalWorkload, argoWorkflow.UID, entries)
	return nil
}

// failWorkflow terminates a Workflow, as a cancel does, and sets the reason that keeps the workflow Failed rather than
// Stopped. A failure to patch is returned, so that the task is retried with backoff, and the ExternalWorkload isn't
// written until the Workflow is terminated. A Workflow that was replaced by another one with the same name isn't
// terminated, since the parsed object can be the queued one when fetching the latest fails.
func (h *ArgoWorkflowTopOwnerHandler) failWorkflow(ctx context.Context, argoWorkflow *workflow.Workflow,
	reason string) error {
	if argoWorkflow.Annotations[constants.WorkflowFailureAnnotationKey] != "" {
		return nil
	}
	patchBytes, err := json.Marshal(map[string]any{
		"metadata": map[string]any{
			// the UID is immutable, so the API server rejects the patch of a replacement as invalid
			"uid":         argoWorkflow.UID,
			"annotations": map[string]string{constants.WorkflowFailureAnnotationKey: reason},
		},
		"spec": map[string]any{
			"shutdown": workflow.ShutdownTerminate,
		},
	})
	if err != nil {
		return fmt.Errorf("failed marshaling the termination of workflow <%s/%s>: %w", argoWorkflow.Namespace,
			argoWorkflow.Name, err)
	}
	object := &unstructured.Unstructured{}
	object.SetGroupVersionKind(workflow.GroupVersion.WithKind("Workflow"))
	object.SetName(argoWorkflow.Name)
	object.SetNamespace(argoWorkflow.Namespace)
	if err := h.cachedClient.Patch(ctx, object, client.RawPatch(types.MergePatchType, patchBytes)); err != nil {
		if apierrors.IsInvalid(err) {
			log.Info().Msgf("workflow progress: not terminating workflow <%s/%s>, since it was replaced: %s",
				argoWorkflow.Namespace, argoWorkflow.Name, err.Error())
			return nil
		}
		return fmt.Errorf("failed terminating workflow <%s/%s>: %w", argoWorkflow.Namespace, argoWorkflow.Name, err)
	}
	log.Info().Msgf("workflow progress: terminated workflow <%s/%s>: %s",
		argoWorkflow.Namespace, argoWorkflow.Name, reason)

	// so that the status is computed for the terminated Workflow
	if argoWorkflow.Annotations == nil {
		argoWorkflow.Annotations = map[string]string{}
	}
	argoWorkflow.Annotations[constants.WorkflowFailureAnnotationKey] = reason
	argoWorkflow.Spec.Shutdown = workflow.ShutdownTerminate
	return nil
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
