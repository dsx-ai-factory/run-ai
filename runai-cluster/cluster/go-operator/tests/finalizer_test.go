/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/api/errors"

	controller "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/controllers/run"
	cutils "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/controller-utils"
	. "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/tests/utils"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
)

func TestFinalizer(t *testing.T) {
	t.Run("RunaiConfig is active", func(t *testing.T) {
		t.Run("should have a finalizer", func(t *testing.T) {
			f := newFixture(t)
			EventuallyWithTimeout(t, func() bool {
				runaiConfig, err := getRunaiConfig(f)
				if err != nil {
					return false
				}
				f.runaiConfig = runaiConfig
				return cutils.HasFinalizer(runaiConfig, runaiv1.Finalizer)
			})
		})

		t.Run("should reinstate finalizer if removed", func(t *testing.T) {
			f := newFixture(t)
			f.runaiConfig.SetFinalizers(nil)
			EventuallyUpdateResource(t, f.k8s, f.runaiConfig)

			EventuallyWithTimeout(t, func() bool {
				runaiConfig, err := getRunaiConfig(f)
				if err != nil {
					return false
				}
				f.runaiConfig = runaiConfig
				return cutils.HasFinalizer(runaiConfig, runaiv1.Finalizer)
			})
		})
	})

	t.Run("RunaiConfig is pending deletion", func(t *testing.T) {
		t.Run("should remove all resources, and only then allow deletion", func(t *testing.T) {
			f := newFixture(t)
			PollForTrueCondition(t, f.k8s, runaiv1.ConditionTypeDeployed, f.runaiConfig)

			ExpectDeleteResource(t, f.k8s, f.runaiConfig)

			EventuallyWithTimeout(t, func() bool {
				hybridClient := f.hybridClient()
				managedOperands := controller.NewManagedOperands(f.apiCtx, hybridClient, hybridClient, f.runaiConfig)
				finalized := true
				resources, err := controller.ResourcesForOperands(f.apiCtx,
					managedOperands.GetRemoteClusterEnabled())
				if err != nil {
					return false
				}

				res := append(resources.CreateOrUpdate, resources.Delete...)

				for _, resource := range res {
					obj, err := resource.Object(f.apiCtx)
					if err != nil {
						return false
					}
					err = f.k8s.Get(f.apiCtx, NamespacedNameFor(obj), obj)
					if err != nil {
						if !errors.IsNotFound(err) {
							return false
						}
					} else {
						if policy, found := obj.GetAnnotations()[runaiv1.DeletionPolicyAnnotationKey]; found {
							if policy == string(runaiv1.DeletionPolicyRetain) {
								continue
							}
						}
						finalized = false
						break
					}
				}

				return finalized
			})

			PollUntilDeleted(t, f.k8s, f.runaiConfig)

			// Re-create so the fixture cleanup has something to delete.
			f.runaiConfig = CreateTestingRunaiConfig(t, f.k8s)
			assert.NotNil(t, f.runaiConfig)
			require.NotEmpty(t, f.runaiConfig.GetName())
		})
	})
}
