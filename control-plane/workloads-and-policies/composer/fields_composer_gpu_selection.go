/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package composer

import (
	"fmt"
	"net/http"

	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	k8shelper "k8s.io/kubernetes/pkg/apis/core/v1/helper"
)

const NvidiaProductLabel = "nvidia.com/gpu.product"

// RequestedAccelerator returns the effective override for compute composition.
// A model-only request explicitly selects the default accelerator; this matters
// when checking for duplicate quantities in extendedResources.
func RequestedAccelerator(model *string, accelerator *workloadsApi.AcceleratorSelection) *workloadsApi.AcceleratorSelection {
	if model != nil && accelerator == nil {
		return &workloadsApi.AcceleratorSelection{}
	}
	return accelerator
}

// ResolveGPUSelection uses the NVIDIA defaults unless the caller overrides them.
// Unavailable label values are valid placement requirements.
func ResolveGPUSelection(model *string, accelerator *workloadsApi.AcceleratorSelection) (string, *corev1.NodeSelectorRequirement, *workloadsApi.Error) {
	resourceName := NvidiaResourceName
	var labelKey *string
	if accelerator != nil {
		resourceName = convutils.Deref(accelerator.ResourceName.Get(), NvidiaResourceName)
		labelKey = accelerator.DeviceLabelKey.Get()
	}
	if !k8shelper.IsExtendedResourceName(corev1.ResourceName(resourceName)) {
		return "", nil, workloadsApi.NewError(http.StatusBadRequest, fmt.Sprintf("accelerator.resourceName %q is not a Kubernetes extended resource name", resourceName))
	}
	if labelKey != nil && len(*labelKey) > 63 {
		return "", nil, workloadsApi.NewError(http.StatusBadRequest, "accelerator.deviceLabelKey must be at most 63 characters including the prefix and slash")
	}
	if labelKey != nil && len(validation.IsQualifiedName(*labelKey)) > 0 {
		return "", nil, workloadsApi.NewError(http.StatusBadRequest, "accelerator.deviceLabelKey must be a valid Kubernetes label key")
	}
	if model == nil {
		return resourceName, nil, nil
	}
	if *model == "" || len(validation.IsValidLabelValue(*model)) > 0 {
		return "", nil, workloadsApi.NewError(http.StatusBadRequest, "gpuType must be a nonempty Kubernetes label value")
	}
	if labelKey == nil {
		if resourceName != NvidiaResourceName {
			return "", nil, workloadsApi.NewError(http.StatusBadRequest, "accelerator.deviceLabelKey is required when selecting a model for a non-NVIDIA resource")
		}
		labelKey = convutils.Ref(NvidiaProductLabel)
	}
	return resourceName, &corev1.NodeSelectorRequirement{Key: *labelKey, Operator: corev1.NodeSelectorOpIn, Values: []string{*model}}, nil
}

// ComposeGPUPlacement resolves the model label and the selected pools for the workload.
func (fc *FieldsComposer) ComposeGPUPlacement(model *string, accelerator *workloadsApi.AcceleratorSelection, pools []string,
	target any, setter FnGPUPlacementSetter, cookie any,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if model == nil && accelerator == nil {
			return nil
		}
		_, requirement, err := ResolveGPUSelection(model, accelerator)
		if err != nil {
			return err
		}
		if requirement != nil && !fc.Options.NodeAffinitySupported {
			return workloadsApi.NewError(http.StatusBadRequest, "GPU model selection requires node affinity support")
		}

		return setter(&GPUPlacementInfo{ModelRequirement: requirement, NodePools: pools}, target, cookie)
	}
}
