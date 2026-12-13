/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package pod_mutators

import (
	"k8s.io/api/admission/v1beta1"
	v1 "k8s.io/api/core/v1"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/admission-controller/pkg/patch"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/admission-controller/pkg/types"
	clusterconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
)

func (pm *PodMutator) mutateInGuestDcgmExporterLabel(pod *v1.Pod, _ *v1beta1.AdmissionRequest) error {
	if !pm.params.InGuestGpuMetrics || !podRequestsGpu(pod) {
		return nil
	}

	patch.AddLabelToObjectMeta(&pod.ObjectMeta, clusterconstants.LabelInGuestDcgmExporter, "true")
	return nil
}

func podRequestsGpu(pod *v1.Pod) bool {
	containers := append(append([]v1.Container{}, pod.Spec.InitContainers...), pod.Spec.Containers...)
	for _, container := range containers {
		for _, resources := range []v1.ResourceList{container.Resources.Limits, container.Resources.Requests} {
			if quantity, found := resources[types.GpuResource]; found && !quantity.IsZero() {
				return true
			}
		}
	}

	return false
}
