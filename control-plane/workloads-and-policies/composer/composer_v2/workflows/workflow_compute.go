/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflows

import (
	"context"
	"fmt"
	"strings"

	wfv1 "github.com/argoproj/argo-workflows/v4/pkg/apis/workflow/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/itemized"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// composeCompute composes the compute profile that the task references into the task's container and pod. The shared
// compute functions locate their errors as "compute.<field>", while a workflow's profile is located by its name.
func (wc *WorkflowComposer) composeCompute(name string, src *workloadsApi.WorkflowComputeProfile, template *wfv1.Template,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		container := template.Container
		annotations := &template.Metadata.Annotations
		var sizing composer.GpuSizingInfo
		var volumesAndMounts composer.VolumesAndMounts

		runner := &composer.StepRunner{}
		runner.Batch(
			wc.fc.ComposeCpuCoreRequest(src.CpuCoreRequest.Get(), &container.Resources.Requests, composer.FloatToK8sResourceList, composer.ResourceCpu),
			wc.fc.ComposeCpuCoreLimit(src.CpuCoreLimit.Get(), src.CpuCoreRequest.Get(), &container.Resources.Limits, composer.FloatToK8sResourceList, composer.ResourceCpu),
			wc.fc.ComposeCpuMemoryRequest(src.CpuMemoryRequest.Get(), &container.Resources.Requests, composer.StringToK8sResourceList, composer.ResourceMemory),
			wc.fc.ComposeCpuMemoryLimit(src.CpuMemoryLimit.Get(), src.CpuMemoryRequest.Get(), &container.Resources.Limits, composer.StringToK8sResourceList, composer.ResourceMemory),
			wc.composeEphemeralStorageRequest(src.EphemeralStorageRequest.Get(), &container.Resources.Requests, composer.StringToK8sResourceList,
				string(corev1.ResourceEphemeralStorage)),
			// The request is also the limit, so that a task can't fill the node's disk and get the node's other pods evicted.
			wc.fc.CopyString(src.EphemeralStorageRequest.Get(), &container.Resources.Limits, composer.StringToK8sResourceList,
				string(corev1.ResourceEphemeralStorage)),

			wc.fc.ComposeGpuRequestsAndLimits(context.TODO(), src.GpuDevicesRequest.Get(), src.GpuRequestType.Get(),
				src.GpuMemoryPortionRequest.Get(), src.GpuMemoryPortionLimit.Get(),
				src.GpuMemoryRequest.Get(), src.GpuMemoryLimit.Get(), composer.WholeGpusToK8sResources,
				&container.Resources, nil, &sizing),
			wc.fc.ComposeExtendedResources(itemized.ExtendedResourceNickPrefix, src.ExtendedResources,
				&container.Resources, composer.ExtendedResourcesToK8sResources, nil),
			wc.fc.ComposeLargeShm(src.LargeShmRequest.Get(), &volumesAndMounts, composer.MapEmptyDirToK8sVol, nil),
		)

		runner.Batch(
			wc.fc.ComposeGpuComputeMode(composer.EnumToString(src.GpuComputeMode.Get()), &sizing, container.Name, annotations, composer.StringToMapString),
			wc.fc.ComposeMemoryLimitEnv(&sizing, &container.Env, composer.StringToEnvVar, composer.GpuMemoryLimitEnvVar),
			wc.fc.ComposePortionLimitEnv(&sizing, &container.Env, composer.StringToEnvVar, composer.GpuPortionLimitEnvVar),
			wc.fc.ComposeMemoryLimitAnnotation(&sizing, container.Name, annotations, composer.StringToMapString),
			wc.fc.ComposePortionLimitAnnotation(&sizing, container.Name, annotations, composer.StringToMapString),
			wc.fc.ComposeMemoryReqAnnotation(&sizing, container.Name, annotations, composer.GpuMemoryRequestToAnnotations),
			wc.fc.ComposePortionReqAnnotation(&sizing, annotations, composer.StringToMapString, composer.GpuFractionAnnotation),
			wc.fc.ComposeNumDevicesAnnotation(&sizing, annotations, composer.StringToMapString, composer.GpuFractionDevicesAnnotation),
		)

		// KAI gives a GPU fraction, and checks its portion limit, against the pod's first container, which in an Argo
		// pod is Argo's wait container.
		if sizing.IsFractionalPortion() || sizing.MemoryRequest != nil {
			runner.Run(wc.fc.CopyString(&container.Name, annotations, composer.StringToMapString, composer.GpuFractionContainerNameAnnotation))
		}

		if err := runner.Error(); err != nil {
			return workloadsApi.NewError(err.Code, fmt.Sprintf("compute '%s': %s", name, strings.TrimPrefix(err.Message, "compute.")))
		}

		container.VolumeMounts = append(container.VolumeMounts, volumesAndMounts.VolumeMount...)
		template.Volumes = append(template.Volumes, volumesAndMounts.Volume...)

		if sizing.MemoryLimit != nil || sizing.PortionLimit != nil {
			wc.WorkloadRequirements.GpuOptimization = true
		}
		return nil
	}
}

func (wc *WorkflowComposer) composeEphemeralStorageRequest(src *string, target any, setter composer.FnStringSetter, cookie any,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if src == nil {
			return nil
		}

		quantity, parseErr := resource.ParseQuantity(*src)
		if parseErr != nil {
			return badRequest(fmt.Sprintf(composer.MemoryFormatError, "ephemeralStorageRequest"))
		}
		if quantity.Sign() < 0 {
			return badRequest("compute.ephemeralStorageRequest must be no less than zero")
		}

		return setter(src, target, cookie)
	}
}

func computeProfilesByName(profiles []workloadsApi.WorkflowComputeProfile) map[string]*workloadsApi.WorkflowComputeProfile {
	byName := make(map[string]*workloadsApi.WorkflowComputeProfile, len(profiles))
	for index := range profiles {
		byName[convutils.Deref(profiles[index].Name.Get(), "")] = &profiles[index]
	}
	return byName
}
