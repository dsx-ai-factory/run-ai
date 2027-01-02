/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ccontroller "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/controllers/run"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/utils"
	. "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/tests/utils"
	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
)

const (
	// NamespacedNameAnnotation is an annotation whose value encodes the name and namespace of a resource to
	// reconcile when a resource containing this annotation changes. Valid values are of the form
	// `<namespace>/<name>` for namespace-scoped owners and `<name>` for cluster-scoped owners.
	NamespacedNameAnnotation = "operator-sdk/primary-resource"
	// TypeAnnotation is an annotation whose value encodes the group and kind of a resource to reconcil when a
	// resource containing this annotation changes. Valid values are of the form `<Kind>` for resource in the
	// core group, and `<Kind>.<group>` for all other resources.
	TypeAnnotation = "operator-sdk/primary-resource-type"
)

func TestOwnerReference(t *testing.T) {
	t.Run("cluster-scoped resources should have owner annotations", func(t *testing.T) {
		f := newFixture(t)
		hybridClient := f.hybridClient()
		runaiConfig := GetTestingRunaiConfig(t, f.k8s)
		WaitForDeployedCondition(t, f.k8s, runaiConfig)
		managedOperands := ccontroller.NewManagedOperands(f.apiCtx, hybridClient, hybridClient, runaiConfig)
		resources, err := ccontroller.ResourcesForOperands(f.apiCtx,
			managedOperands.GetRemoteClusterEnabled())
		require.NoError(t, err)

		for _, resource := range resources.CreateOrUpdate {
			obj, err := resource.Object(f.apiCtx)
			require.NoError(t, err)
			EventuallyWithTimeout(t, func() bool {
				return f.k8s.Get(f.apiCtx, utils.NamespacedNameFor(obj), obj) == nil
			})

			if obj.GetNamespace() == "" {
				t.Logf("checking owner annotations for cluster-scoped resource: %s", utils.ResourceUniqueID(obj))

				require.NotEmpty(t, obj.GetAnnotations())
				assert.NotEmpty(t, obj.GetAnnotations()[runv1.NamespacedNameAnnotation])
				assert.NotEmpty(t, obj.GetAnnotations()[runv1.TypeAnnotation])
			}
		}
	})

	t.Run("resources in RunaiConfig's namespace should have owner reference", func(t *testing.T) {
		f := newFixture(t)
		hybridClient := f.hybridClient()
		managedOperands := ccontroller.NewManagedOperands(f.apiCtx, hybridClient, hybridClient, f.runaiConfig)
		resources, err := ccontroller.ResourcesForOperands(f.apiCtx,
			managedOperands.GetRemoteClusterEnabled())
		require.NoError(t, err)

		for _, resource := range resources.CreateOrUpdate {
			obj, err := resource.Object(f.apiCtx)
			require.NoError(t, err)
			ExpectGetResource(t, f.k8s, obj)

			if obj.GetNamespace() == f.runaiConfig.GetNamespace() {
				t.Logf("checking owner annotations for namespaced resource: %s", utils.ResourceUniqueID(obj))

				require.NotEmpty(t, obj.GetOwnerReferences())
				assert.Equal(t, f.runaiConfig.GetUID(), obj.GetOwnerReferences()[0].UID)
			}
		}
	})

	t.Run("resources in a different namespace than RunaiConfig should have owner annotations", func(t *testing.T) {
		f := newFixture(t)
		hybridClient := f.hybridClient()
		managedOperands := ccontroller.NewManagedOperands(f.apiCtx, hybridClient, hybridClient, f.runaiConfig)
		resources, err := ccontroller.ResourcesForOperands(f.apiCtx,
			managedOperands.GetRemoteClusterEnabled())
		require.NoError(t, err)

		for _, resource := range resources.CreateOrUpdate {
			obj, err := resource.Object(f.apiCtx)
			require.NoError(t, err)
			ExpectGetResource(t, f.k8s, obj)

			if obj.GetNamespace() != f.runaiConfig.GetNamespace() &&
				obj.GetNamespace() != "" {
				t.Logf("checking owner annotations for namespaced resource: %s", utils.ResourceUniqueID(obj))

				require.NotEmpty(t, obj.GetAnnotations())
				assert.NotEmpty(t, obj.GetAnnotations()[NamespacedNameAnnotation])
				assert.NotEmpty(t, obj.GetAnnotations()[TypeAnnotation])
			}
		}
	})
}
