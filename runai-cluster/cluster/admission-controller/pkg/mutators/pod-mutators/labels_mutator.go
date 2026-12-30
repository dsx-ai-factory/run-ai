/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package pod_mutators

import (
	"github.com/rs/zerolog/log"
	"k8s.io/api/admission/v1beta1"
	v1 "k8s.io/api/core/v1"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/admission-controller/pkg/mutators/utils"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/admission-controller/pkg/patch"
)

func (pm *PodMutator) mutateProjectNameLabel(pod *v1.Pod, request *v1beta1.AdmissionRequest) error {
	_, found := pod.Labels["project"]
	if found {
		return nil
	}

	namespace := getDestinationNamespace(pod, request)
	projectName := utils.GetDesiredProjectName(pm.client, namespace, pod.Spec.Containers)

	if projectName == "" {
		log.Warn().Msg("Could not identify the runai project related to this pod")
		return nil
	}

	patch.AddLabelToObjectMeta(&pod.ObjectMeta, "project", projectName)
	return nil
}
