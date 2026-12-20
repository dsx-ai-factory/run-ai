/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package source

import (
	"context"
	"testing"

	. "github.com/onsi/gomega"
	karta "github.com/run-ai/karta/pkg/api/runai/v1alpha1"
	"github.com/run-ai/karta/pkg/resource"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestArgoWorkflowCancellationStatus(t *testing.T) {
	for _, tc := range []struct {
		name     string
		phase    string
		shutdown string
		expected karta.ResourceStatus
	}{
		{"running", "Running", "", karta.RunningStatus},
		{"completed", "Succeeded", "", karta.CompletedStatus},
		{"failed", "Failed", "", karta.FailedStatus},
		{"error", "Error", "", karta.FailedStatus},
		{"creating canceled", "", "Terminate", karta.SuspendingStatus},
		{"pending canceled", "Pending", "Terminate", karta.SuspendingStatus},
		{"running canceled", "Running", "Terminate", karta.SuspendingStatus},
		{"failed after cancel", "Failed", "Terminate", karta.SuspendedStatus},
		{"error after cancel", "Error", "Terminate", karta.SuspendedStatus},
		{"succeeded after cancel", "Succeeded", "Terminate", karta.SuspendedStatus},
		{"stopping YAML workflow", "Running", "Stop", karta.SuspendingStatus},
		{"stopped YAML workflow", "Failed", "Stop", karta.SuspendedStatus},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			object := &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "argoproj.io/v1alpha1", "kind": "Workflow",
				"metadata": map[string]any{"name": "pipeline"},
			}}
			if tc.phase != "" {
				object.Object["status"] = map[string]any{"phase": tc.phase}
			}
			if tc.shutdown != "" {
				object.Object["spec"] = map[string]any{"shutdown": tc.shutdown}
			}
			definition := karta.Karta(BuildArgoWorkflowV1alpha1())
			root, err := resource.NewComponentFactoryFromObject(&definition, object).GetRootComponent()
			g.Expect(err).NotTo(HaveOccurred())
			status, err := root.GetStatus(context.Background())
			g.Expect(err).NotTo(HaveOccurred())
			// A canceled workflow must not also match Failed or Completed, which outrank Suspended.
			g.Expect(status.MatchedStatuses).To(ConsistOf(tc.expected))
		})
	}
}

func TestArgoWorkflowHasNoSuspendDefinition(t *testing.T) {
	g := NewWithT(t)
	definition := karta.Karta(BuildArgoWorkflowV1alpha1())
	g.Expect(karta.NewKartaValidator(&definition).Validate()).To(Succeed())
	g.Expect(definition.Spec.StructureDefinition.RootComponent.SuspendDefinition).To(BeNil())
}
