/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/utils/ptr"

	accessrule_controller "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/accessrule-controller"
	accessrule_controller_resources "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/accessrule-controller/resources"
	. "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/tests/utils"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
)

// newAccessRuleFixture enables the access rule controller for the test and disables it afterwards.
func newAccessRuleFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)

	// Registered after newFixture's cleanup so it runs first (AfterEach before config deletion).
	t.Cleanup(func() {
		f.runaiConfig.Spec.AccessRuleController.Enabled = ptr.To[bool](false)
		EventuallyUpdateResource(t, f.k8s, f.runaiConfig)
		PollForTrueCondition(t, f.k8s, runaiv1.ConditionTypeDeployed, f.runaiConfig)
	})

	f.runaiConfig.Spec.AccessRuleController.Enabled = ptr.To[bool](true)
	EventuallyUpdateResource(t, f.k8s, f.runaiConfig)
	PollForTrueCondition(t, f.k8s, runaiv1.ConditionTypeDeployed, f.runaiConfig)

	return f
}

func TestAccessRuleControllerOperand(t *testing.T) {
	operand := accessrule_controller.Operand()

	t.Run("Resources", func(t *testing.T) {
		t.Run("should have resources", func(t *testing.T) {
			f := newAccessRuleFixture(t)
			resources, err := operand.ResourcesForRunaiConfig(f.apiCtx, f.hybridClient(), f.runaiConfig)
			require.NoError(t, err)
			assert.NotEmpty(t, resources)
		})

		t.Run("should create desired resources", func(t *testing.T) {
			f := newAccessRuleFixture(t)
			resources, err := operand.ResourcesForRunaiConfig(f.apiCtx, f.hybridClient(), f.runaiConfig)
			require.NoError(t, err)

			for _, resource := range resources {
				ExpectGetResource(t, f.k8s, resource.Object)
			}
		})

		t.Run("should re-create deleted resources", func(t *testing.T) {
			f := newAccessRuleFixture(t)
			resources, err := operand.ResourcesForRunaiConfig(f.apiCtx, f.hybridClient(), f.runaiConfig)
			require.NoError(t, err)

			for _, resource := range resources {
				DeleteAndPollUntilDeleted(t, f.k8s, resource.Object)
			}

			EventuallyWithTimeout(t, func() bool {
				reCreated := true
				for _, resource := range resources {
					if !ResourceExists(f.k8s, resource.Object) {
						reCreated = false
					}
				}

				return reCreated
			})
		})

		t.Run("Deployment", func(t *testing.T) {
			t.Run("should reconcile a modified deployment", func(t *testing.T) {
				f := newAccessRuleFixture(t)
				deployment, err := accessrule_controller_resources.DeploymentForRunaiConfig(f.apiCtx, f.hybridClient(), f.runaiConfig)
				require.NoError(t, err)

				badServiceAccountName := "bad-service-account-name"

				deployment.(*appsv1.Deployment).Spec.
					Template.Spec.ServiceAccountName = badServiceAccountName

				EventuallyUpdateResource(t, f.k8s, deployment)

				// The operator is expected to revert the change.
				EventuallyWithTimeout(t, func() bool {
					if GetResourceE(f.k8s, deployment) != nil {
						return false
					}
					return deployment.(*appsv1.Deployment).Spec.
						Template.Spec.ServiceAccountName != badServiceAccountName
				})
			})
		})
	})
}
