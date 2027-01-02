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

	cluster_sync "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/cluster-sync"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/cluster-sync/resources"
	. "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/tests/utils"
)

func TestClusterSyncOperand(t *testing.T) {
	t.Run("Resources", func(t *testing.T) {
		t.Run("should have resources", func(t *testing.T) {
			f := newFixture(t)
			op := cluster_sync.Operand(f.hybridClient(), f.runaiConfig)
			assert.NotEmpty(t, op.Resources())
		})

		t.Run("should create desired resources", func(t *testing.T) {
			f := newFixture(t)
			op := cluster_sync.Operand(f.hybridClient(), f.runaiConfig)
			for _, res := range op.Resources() {
				obj, err := res.Object(f.apiCtx)
				require.NoError(t, err)
				if obj != nil {
					ExpectGetResource(t, f.k8s, obj)
				}
			}
		})

		t.Run("should re-create deleted resources", func(t *testing.T) {
			f := newFixture(t)
			op := cluster_sync.Operand(f.hybridClient(), f.runaiConfig)
			for _, res := range op.Resources() {
				obj, err := res.Object(f.apiCtx)
				require.NoError(t, err)
				if obj != nil && res.Enabled() {
					DeleteAndPollUntilDeleted(t, f.k8s, obj)
				}
			}

			EventuallyWithTimeout(t, func() bool {
				reCreated := true
				for _, res := range op.Resources() {
					obj, _ := res.Object(f.apiCtx)
					if obj != nil && res.Enabled() {
						if !ResourceExists(f.k8s, obj) {
							reCreated = false
						}
					}
				}
				return reCreated
			})
		})

		t.Run("Deployment", func(t *testing.T) {
			t.Run("should reconcile a modified deployment", func(t *testing.T) {
				f := newFixture(t)
				deployRes := resources.NewDeploymentResource("cluster-sync", f.hybridClient(), f.runaiConfig)
				deployment, err := deployRes.Object(f.apiCtx)
				require.NoError(t, err)

				changedScheduler := "run.ai/test"
				deployment.(*appsv1.Deployment).Spec.
					Template.Spec.SchedulerName = changedScheduler

				EventuallyUpdateResource(t, f.k8s, deployment)

				// The operator is expected to revert the change.
				EventuallyWithTimeout(t, func() bool {
					if GetResourceE(f.k8s, deployment) != nil {
						return false
					}
					return deployment.(*appsv1.Deployment).Spec.
						Template.Spec.SchedulerName != changedScheduler
				})
			})
		})
	})
}
