/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

// +kubebuilder:object:generate:=true
package workflow_wrapper

import (
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/common"
	"k8s.io/utils/ptr"
)

// WorkflowWrapper configures the executable delivered to workflow task containers.
// Image configuration alone does not enable injection into workloads.
type WorkflowWrapper struct {
	// Image selects the wrapper artifact, including optional registry, tag and digest overrides.
	// +kubebuilder:validation:Optional
	Image *common.Image `json:"image,omitempty"`
}

// SetDefaultsWhereNeeded follows the cluster's registry and release version.
func (w *WorkflowWrapper) SetDefaultsWhereNeeded(registry string) {
	if w.Image == nil {
		w.Image = &common.Image{}
	}
	w.Image.SetDefaultsWhereNeeded(&common.Image{
		Registry: ptr.To(registry),
		Name:     ptr.To("workflow-wrapper"),
	})
}
