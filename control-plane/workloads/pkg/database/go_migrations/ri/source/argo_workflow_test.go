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
		name      string
		phase     string
		shutdown  string
		suspended bool
		native    bool
		expected  karta.ResourceStatus
	}{
		{"YAML running", "Running", "", false, false, karta.RunningStatus},
		{"YAML suspended", "Running", "", true, false, karta.SuspendedStatus},
		{"YAML completed", "Succeeded", "", false, false, karta.CompletedStatus},
		{"YAML failed", "Failed", "", false, false, karta.FailedStatus},
		{"YAML error", "Error", "", false, false, karta.FailedStatus},
		{"YAML manually terminated", "Failed", "Terminate", false, false, karta.FailedStatus},
		{"native creating canceled", "", "Terminate", false, true, karta.SuspendingStatus},
		{"native pending canceled", "Pending", "Terminate", false, true, karta.SuspendingStatus},
		{"native running canceled", "Running", "Terminate", false, true, karta.SuspendingStatus},
		{"native failed after cancel", "Failed", "Terminate", false, true, karta.SuspendedStatus},
		{"native error after cancel", "Error", "Terminate", false, true, karta.SuspendedStatus},
		{"native succeeded after cancel", "Succeeded", "Terminate", false, true, karta.SuspendedStatus},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			object := &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "argoproj.io/v1alpha1", "kind": "Workflow",
				"metadata": map[string]any{"name": "pipeline"},
			}}
			if tc.native {
				object.SetLabels(map[string]string{"run.ai/converted-from-native": "true"})
			}
			if tc.phase != "" {
				object.Object["status"] = map[string]any{"phase": tc.phase}
			}
			object.Object["spec"] = map[string]any{"shutdown": tc.shutdown, "suspend": tc.suspended}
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

func TestArgoWorkflowSuspendResumeDefinition(t *testing.T) {
	g := NewWithT(t)
	definition := karta.Karta(BuildArgoWorkflowV1alpha1())
	g.Expect(karta.NewKartaValidator(&definition).Validate()).To(Succeed())
	suspend := definition.Spec.StructureDefinition.RootComponent.SuspendDefinition
	g.Expect(suspend).NotTo(BeNil())
	g.Expect(suspend.SuspendActions).To(ConsistOf(karta.SuspendAction{Path: ".spec.suspend", Value: "true"}))
	g.Expect(suspend.ResumeActions).To(ConsistOf(karta.SuspendAction{Path: ".spec.suspend", Value: "false"}))
}
