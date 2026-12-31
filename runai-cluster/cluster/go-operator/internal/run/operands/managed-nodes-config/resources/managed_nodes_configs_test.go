/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	runv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	kaiv1alpha1 "github.com/kai-scheduler/kai-resource-management-api/kai/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	rclient "sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

const (
	// UseKaiNodePools selects which NodePool CRD the consumers read. When true they read the
	// KAI NodePool CRD (kai.resources/v1alpha1) instead of the legacy run.ai one.
	// Temporary dev-process toggle for the resource-management migration; flipped by the cutover release.
	UseKaiNodePools = true
)

const nodeLabelKey = "example.com/managed"

var inclusionCriteria = corev1.NodeSelector{
	NodeSelectorTerms: []corev1.NodeSelectorTerm{{
		MatchExpressions: []corev1.NodeSelectorRequirement{{
			Key:      nodeLabelKey,
			Operator: corev1.NodeSelectorOpExists,
		}},
	}},
}

type managedNodesConfigFixture struct {
	ctx         context.Context
	runaiConfig *runv1.RunaiConfig
	scheme      *runtime.Scheme
}

func newManagedNodesConfigFixture(t *testing.T) *managedNodesConfigFixture {
	t.Helper()
	scheme := runtime.NewScheme()
	require.NoError(t, runv1alpha1.AddToScheme(scheme))
	require.NoError(t, kaiv1alpha1.AddToScheme(scheme))

	runaiConfig := &runv1.RunaiConfig{
		ObjectMeta: metav1.ObjectMeta{Name: runv1.DefaultName, Namespace: runv1.DefaultNamespace},
	}
	runaiConfig.SetDefaultsWhereNeeded()
	runaiConfig.Spec.Global.ManagedNodes.InclusionCriteria = &inclusionCriteria
	return &managedNodesConfigFixture{ctx: context.Background(), runaiConfig: runaiConfig, scheme: scheme}
}

// clientWithConditions seeds both CRDs' singletons with the same conditions, so the
// status result does not depend on which one the const selects.
func (f *managedNodesConfigFixture) clientWithConditions(conditions []metav1.Condition) rclient.Client {
	return fake.NewClientBuilder().WithScheme(f.scheme).WithObjects(
		&runv1alpha1.ManagedNodesConfig{
			ObjectMeta: metav1.ObjectMeta{Name: ManagedNodesConfigName},
			Status:     runv1alpha1.ManagedNodesConfigStatus{Conditions: conditions},
		},
		&kaiv1alpha1.ManagedNodesConfig{
			ObjectMeta: metav1.ObjectMeta{Name: ManagedNodesConfigName},
			Status:     kaiv1alpha1.ManagedNodesConfigStatus{Conditions: conditions},
		},
	).Build()
}

func appliedCondition(status metav1.ConditionStatus, reason string) []metav1.Condition {
	return []metav1.Condition{{
		Type:    appliedConditionType,
		Status:  status,
		Reason:  reason,
		Message: "some message",
	}}
}

func containsSubstring(t *testing.T, reasons []string, substr string) {
	t.Helper()
	for _, r := range reasons {
		if strings.Contains(r, substr) {
			return
		}
	}
	t.Errorf("no reason contains %q: %v", substr, reasons)
}

// UseKaiNodePools is a compile-time const, so only one branch of the operand is
// reachable in any given build. The status tests follow the nodepool-utils convention:
// every fixture is written to BOTH CRDs with identical content, so those assertions hold
// whichever value the const has. Only the API group differs between the branches - the
// object name is the same either way - so just the type assertion is selected off the
// const. Delete the legacy fixtures and branches alongside the else branch.
func TestManagedNodesConfig(t *testing.T) {
	t.Run("rendering", func(t *testing.T) {
		t.Run("renders into the CRD group the flag selects", func(t *testing.T) {
			f := newManagedNodesConfigFixture(t)
			obj, err := ManagedNodesConfigForRunaiConfig(f.ctx, f.clientWithConditions(nil), f.runaiConfig)

			require.NoError(t, err)
			if UseKaiNodePools {
				assert.IsType(t, &kaiv1alpha1.ManagedNodesConfig{}, obj)
			} else {
				assert.IsType(t, &runv1alpha1.ManagedNodesConfig{}, obj)
			}
		})

		// The name must not change with the group: go-operator pins it for the deployed
		// controller via --managed-nodes-config-name, so a renamed object would be written
		// by the operand and read by nobody.
		t.Run("names the object the same in either group, carrying the inclusion criteria", func(t *testing.T) {
			f := newManagedNodesConfigFixture(t)
			obj, err := ManagedNodesConfigForRunaiConfig(f.ctx, f.clientWithConditions(nil), f.runaiConfig)

			require.NoError(t, err)
			assert.Equal(t, ManagedNodesConfigName, obj.GetName())
			switch mnc := obj.(type) {
			case *kaiv1alpha1.ManagedNodesConfig:
				assert.Equal(t, inclusionCriteria, mnc.Spec.InclusionCriteria)
			case *runv1alpha1.ManagedNodesConfig:
				assert.Equal(t, inclusionCriteria, mnc.Spec.InclusionCriteria)
			}
		})
	})

	t.Run("status", func(t *testing.T) {
		t.Run("is not ready when the managed-nodes-config is missing", func(t *testing.T) {
			f := newManagedNodesConfigFixture(t)
			emptyClient := fake.NewClientBuilder().WithScheme(f.scheme).Build()

			status, err := ManagedNodesConfigStatus(f.ctx, emptyClient, f.runaiConfig)

			require.NoError(t, err)
			assert.False(t, status.Ready)
			containsSubstring(t, status.Reasons, "is missing")
		})

		t.Run("is not ready when the applied condition has not been reported yet", func(t *testing.T) {
			f := newManagedNodesConfigFixture(t)
			status, err := ManagedNodesConfigStatus(f.ctx, f.clientWithConditions(nil), f.runaiConfig)

			require.NoError(t, err)
			assert.False(t, status.Ready)
			containsSubstring(t, status.Reasons, "no applied condition")
		})

		t.Run("is ready when the config is applied", func(t *testing.T) {
			f := newManagedNodesConfigFixture(t)
			conditions := appliedCondition(metav1.ConditionTrue, string(runv1alpha1.MNCConditionReasonAllNodesIncludedCorrectly))

			status, err := ManagedNodesConfigStatus(f.ctx, f.clientWithConditions(conditions), f.runaiConfig)

			require.NoError(t, err)
			assert.True(t, status.Ready)
		})

		// Nodes still waiting to be excluded are the steady state while the controller
		// drains them, so this reason must not hold the operand back.
		t.Run("is ready when the config is not applied only because nodes are still to be excluded", func(t *testing.T) {
			f := newManagedNodesConfigFixture(t)
			conditions := appliedCondition(metav1.ConditionFalse, toBeExcludedNodesReason)

			status, err := ManagedNodesConfigStatus(f.ctx, f.clientWithConditions(conditions), f.runaiConfig)

			require.NoError(t, err)
			assert.True(t, status.Ready)
		})

		t.Run("is not ready when the config failed to apply for any other reason", func(t *testing.T) {
			f := newManagedNodesConfigFixture(t)
			conditions := appliedCondition(metav1.ConditionFalse, "SomeOtherReason")

			status, err := ManagedNodesConfigStatus(f.ctx, f.clientWithConditions(conditions), f.runaiConfig)

			require.NoError(t, err)
			assert.False(t, status.Ready)
			containsSubstring(t, status.Reasons, "is not applied: some message")
		})
	})
}
