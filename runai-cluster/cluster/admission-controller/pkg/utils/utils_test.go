/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package utils

import (
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"github.com/stretchr/testify/assert"
	v1 "k8s.io/api/core/v1"
)

func TestGetRunaiContainerIndex(t *testing.T) {
	for _, tc := range []struct {
		name       string
		labels     map[string]string
		containers []string
		index      int
	}{
		{"a single container", map[string]string{constants.ArgoWorkflowLabel: "wf"}, []string{"wait"}, 0},
		{"several containers", nil, []string{"app", "sidecar"}, 0},
		{"an Argo pod", map[string]string{constants.ArgoWorkflowLabel: "wf"}, []string{"wait", "main"}, 1},
		{"an Argo pod with a sidecar", map[string]string{constants.ArgoWorkflowLabel: "wf"}, []string{"wait", "sidecar", "main"}, 2},
		{"an Argo pod without a main container", map[string]string{constants.ArgoWorkflowLabel: "wf"}, []string{"wait", "app"}, 0},
		{"a Kubeflow pipelines pod", map[string]string{"pipelines.kubeflow.org/pipeline-sdk-type": "kfp"}, []string{"wait", "main"}, 1},
		{"main without an Argo label", nil, []string{"wait", "main"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var containers []v1.Container
			for _, name := range tc.containers {
				containers = append(containers, v1.Container{Name: name})
			}
			assert.Equal(t, tc.index, GetRunaiContainerIndex(tc.labels, containers))
		})
	}
}
