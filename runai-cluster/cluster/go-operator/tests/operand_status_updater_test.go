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

	status_updater "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/status-updater"
	status_updater_resources "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/status-updater/resources"
	. "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/tests/utils"
)

func TestStatusUpdaterOperand(t *testing.T) {
	t.Run("Resources", func(t *testing.T) {
		t.Run("should have resources", func(t *testing.T) {
			f := newFixture(t)
			op := status_updater.Operand(f.hybridClient(), f.runaiConfig)
			assert.NotEmpty(t, op.Resources())
		})

		t.Run("should create desired resources", func(t *testing.T) {
			f := newFixture(t)
			op := status_updater.Operand(f.hybridClient(), f.runaiConfig)

			for _, res := range op.Resources() {
				if !res.Enabled() {
					continue
				}
				obj, err := res.Object(f.apiCtx)
				require.NoError(t, err)
				ExpectGetResource(t, f.k8s, obj)
			}
		})

		t.Run("should re-create deleted resources", func(t *testing.T) {
			f := newFixture(t)
			op := status_updater.Operand(f.hybridClient(), f.runaiConfig)

			for _, res := range op.Resources() {
				if !res.Enabled() {
					continue
				}
				obj, err := res.Object(f.apiCtx)
				require.NoError(t, err)
				DeleteAndPollUntilDeleted(t, f.k8s, obj)
			}

			EventuallyWithTimeout(t, func() bool {
				reCreated := true
				for _, res := range op.Resources() {
					if !res.Enabled() {
						continue
					}
					obj, err := res.Object(f.apiCtx)
					if err != nil || !ResourceExists(f.k8s, obj) {
						reCreated = false
					}
				}
				return reCreated
			})
		})

		t.Run("Deployment", func(t *testing.T) {
			t.Run("should reconcile a modified deployment", func(t *testing.T) {
				f := newFixture(t)
				depResource := status_updater_resources.NewDeploymentResource("status-updater", f.hybridClient(), f.runaiConfig)
				deployment, err := depResource.Object(f.apiCtx)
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
