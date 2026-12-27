/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflows

import (
	"fmt"
	"strings"

	wfv1 "github.com/argoproj/argo-workflows/v4/pkg/apis/workflow/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/itemized"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	corev1 "k8s.io/api/core/v1"
)

// composePlacement places the task's pods in its group's node pools and, when the task references a placement profile
// (src), on the profile's nodes. The profile's node affinity is composed first, because it sets the node affinity's
// terms, and the node pools are added to each of them.
func (wc *WorkflowComposer) composePlacement(nodePools []string, placementRef string, src *workloadsApi.WorkflowPlacementProfile,
	template *wfv1.Template,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		affinity := &corev1.Affinity{}
		runner := &composer.StepRunner{}
		if src != nil {
			runner.Batch(
				wc.fc.ComposeNodeAffinity(src.NodeAffinityRequired.Get(), &affinity.NodeAffinity, composer.NodeAffinityRequiredToK8s, nil),
				wc.fc.ComposeTolerations(itemized.TolerationPrefix, src.Tolerations, &template.Tolerations, composer.MapToK8sTolerations, nil),
			)
			if err := runner.Error(); err != nil {
				return workloadsApi.NewError(err.Code, fmt.Sprintf("placement '%s': %s", placementRef, err.Message))
			}
		}

		var nodePoolsAnnotation *string
		if len(nodePools) > 0 {
			nodePoolsAnnotation = convutils.Ref(strings.Join(nodePools, " "))
		}
		runner.Batch(
			wc.fc.ComposeNodePools(&composer.NodePoolsInfo{RequestedNodePools: nodePools, ActualNodePools: wc.actualNodePools},
				&affinity.NodeAffinity, composer.NodePoolsToK8s, nil),
			// KAI takes the node pools of a pod's PodGroup from this annotation.
			wc.fc.CopyString(nodePoolsAnnotation, &template.Metadata.Annotations, composer.StringToMapString, commonconstants.AnnotationNodepools),
		)
		if err := runner.Error(); err != nil {
			return err
		}

		if !composer.IsEmpty(*affinity) {
			template.Affinity = affinity
		}
		return nil
	}
}

// groupNodePools are the group's node pools, or the workflow's when the group has none.
func groupNodePools(spec *workloadsApi.WorkflowSpecSpec, group *workloadsApi.WorkflowGroupsInner) []string {
	if len(group.NodePools) > 0 {
		return group.NodePools
	}
	return spec.NodePools
}
