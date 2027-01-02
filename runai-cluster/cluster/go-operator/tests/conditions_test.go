/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	ccontroller "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/controllers/run"
	. "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/tests/utils"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
)

func TestConditions(t *testing.T) {
	t.Run("Deployed Condition", func(t *testing.T) {
		t.Run("reconciliation completed", func(t *testing.T) {
			t.Run("should report the Deployed condition for a valid config", func(t *testing.T) {
				f := newFixture(t)
				PollForTrueCondition(t, f.k8s, runaiv1.ConditionTypeDeployed, f.runaiConfig)
			})

			t.Run("should report not deployed condition for an invalid config", func(t *testing.T) {
				f := newFixture(t)
				f.runaiConfig.Spec.ClusterSync.Image.PullPolicy = "invalid"
				EventuallyUpdateResource(t, f.k8s, f.runaiConfig)
				PollForFalseCondition(t, f.k8s, runaiv1.ConditionTypeDeployed, f.runaiConfig)
			})
		})
	})

	t.Run("DependenciesFulfilled Condition", func(t *testing.T) {
		t.Run("should report the DependenciesFulfilled condition", func(t *testing.T) {
			f := newFixture(t)
			PollForCondition(t, f.k8s, runaiv1.ConditionDependenciesFulfilled, f.runaiConfig)
		})

		t.Run("should report a True DependenciesFulfilled condition", func(t *testing.T) {
			f := newFixture(t)
			PollForTrueCondition(t, f.k8s, runaiv1.ConditionDependenciesFulfilled, f.runaiConfig)
		})
	})

	// Pending in the original suite (PContext).
	t.Run("Available Condition", func(t *testing.T) {
		t.Skip("pending: Available Condition (PContext in the original Ginkgo suite)")

		t.Run("a resource is not ready", func(t *testing.T) {
			t.Run("should not report Available condition", func(t *testing.T) {
				f := newFixture(t)
				PollForTrueCondition(t, f.k8s, runaiv1.ConditionTypeDeployed, f.runaiConfig)

				hybridClient := f.hybridClient()
				managedOperands := ccontroller.NewManagedOperands(f.apiCtx, hybridClient, hybridClient, f.runaiConfig)
				resources, err := ccontroller.ResourcesForOperands(f.apiCtx, managedOperands.GetRemoteClusterEnabled())
				require.NoError(t, err)

				enabledResources := resources.CreateOrUpdate

				testedResource, err := enabledResources[0].Object(f.apiCtx)
				require.NoError(t, err)

				var wg sync.WaitGroup
				wg.Add(1)
				go func() {
					defer wg.Done()

					PollUntilDeleted(t, f.k8s, testedResource)
					PollForFalseCondition(t, f.k8s, runaiv1.ConditionTypeAvailable, f.runaiConfig)
				}()

				// Delete an arbitrary resource and wait for the controller to report
				// Available = false
				ExpectDeleteResource(t, f.k8s, testedResource)

				wg.Wait()
			})
		})

		t.Run("all resources are ready", func(t *testing.T) {
			// This test should be implemented after all operands were integrated
			t.Skip("pending: should report the Available condition")
		})
	})
}
