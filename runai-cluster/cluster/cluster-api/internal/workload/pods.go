/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workload

import (
	"context"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-api/internal/api"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-api/internal/pods"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/getters"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	"github.com/rs/zerolog/log"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type SelectorFactoryFN func(workload *Workload) Selector

type Pods struct {
	k8sClient          client.Client
	selectorFn         SelectorFactoryFN
	fallbackSelectorFn SelectorFactoryFN
}

func NewPodsSelector(k8sClient client.Client) *Pods {
	log.Debug().Msg("Creating new Pods selector")

	return &Pods{
		k8sClient:          k8sClient,
		selectorFn:         GetSelectorCreator,
		fallbackSelectorFn: FallBackSelectorCreator,
	}
}

func (p *Pods) GetPod(ctx context.Context, workload *Workload, preferredPod string) (*corev1.Pod, error) {
	log.Debug().Str("workload", workload.Name).Str("preferredPod", preferredPod).Msg("Getting pod")

	workloadUID := getWorkloadUID(workload)
	if workloadUID == "" {
		log.Error().Msg("Workload UID is empty")
		return nil, apierrors.NewBadRequest("workload UID is empty")
	}

	pod, err := p.getPod(ctx, workload, preferredPod, workloadUID)
	if err != nil {
		if apierrors.IsNotFound(err) {
			if preferredPod != "" {
				// If the pod isn't found and the user requested a specific pod, return a NotFoundError
				log.Error().Str("podName", preferredPod).Msg("Specific pod not found")
				return nil, api.NewNotFoundError(err.Error())
			}
			// If the pod is not found, we will return a NotReadyError to indicate that the pod is not ready yet
			// but we don't want to return a 404 because the pod might be created later
			log.Warn().Msg("Pod not found, might be created later")

			return nil, api.NewNotReadyError("pod not found")
		}

		log.Error().Err(err).Msg("Failed to get pod")

		return nil, err
	}

	log.Debug().Str("podName", pod.Name).Msg("Pod retrieved successfully")

	return pod, nil
}

func (p *Pods) getPod(ctx context.Context, workload *Workload, preferredPod, workloadUID string) (*corev1.Pod, error) {
	if external, ok := workload.Original.(*v1alpha1.ExternalWorkload); ok &&
		workload.Type == api.External && external.Spec.Type == v1alpha1.WorkflowTaskType && external.Spec.OriginalWorkloadKind == "Pod" {
		return p.getExternalPod(ctx, workload, external, preferredPod)
	}

	if preferredPod != "" {
		return getters.GetPodOfWorkload(ctx, workloadUID, workload.Namespace, preferredPod, p.k8sClient)
	}

	selectorsFn := []SelectorFactoryFN{p.selectorFn, p.fallbackSelectorFn}
	for _, selectorFn := range selectorsFn {
		workloadSelector := selectorFn(workload)
		if workloadSelector == nil {
			log.Debug().Msg("Selector is nil")
			continue
		}

		selector := workloadSelector.CreateSelector()

		podsList, err := pods.GetPodsWithSelector(ctx, p.k8sClient, selector)
		if client.IgnoreNotFound(err) != nil {
			log.Error().Err(err).Msg("Failed to get pods of workload")
			return nil, err
		}

		if len(podsList) > 0 {
			log.Debug().Int("podCount", len(podsList)).Msg("Pods found for workload")
			return &podsList[0], nil
		}

		log.Debug().Msg("No pods found for workload")
	}

	return nil, apierrors.NewNotFound(corev1.Resource("Pod"), "no pods were found for requested workload")
}

func (p *Pods) getExternalPod(ctx context.Context, workload *Workload, external *v1alpha1.ExternalWorkload,
	podName string,
) (*corev1.Pod, error) {
	// A workflow task's top-owner label belongs to the workflow. Its own identity is the pod UID.
	if podName == "" {
		for _, owner := range external.OwnerReferences {
			if owner.APIVersion == corev1.SchemeGroupVersion.String() && owner.Kind == "Pod" && owner.UID == external.Spec.OriginalWorkloadUID {
				podName = owner.Name
				break
			}
		}
	}
	if podName == "" {
		return nil, apierrors.NewNotFound(corev1.Resource("Pod"), "no pod reference found for requested workload")
	}

	pod := &corev1.Pod{}
	if err := p.k8sClient.Get(ctx, client.ObjectKey{Namespace: workload.Namespace, Name: podName}, pod); err != nil {
		return nil, err
	}
	if pod.UID != external.Spec.OriginalWorkloadUID {
		return nil, apierrors.NewNotFound(corev1.Resource("Pod"), "pod not found for workload")
	}
	return pod, nil
}
