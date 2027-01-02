/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"testing"

	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	v1 "k8s.io/api/core/v1"

	admission_controller "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/admission-controller"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/admission-controller/resources"
	. "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/tests/utils"
)

func TestAdmissionControllerOperand(t *testing.T) {
	t.Run("Resources", func(t *testing.T) {
		t.Run("should have resources", func(t *testing.T) {
			f := newFixture(t)
			resources, err := admission_controller.Operand().ResourcesForRunaiConfig(f.apiCtx,
				f.hybridClient(), f.runaiConfig)
			require.NoError(t, err)
			require.NotEmpty(t, resources)
		})

		t.Run("should create desired resources", func(t *testing.T) {
			f := newFixture(t)
			resources, err := admission_controller.Operand().ResourcesForRunaiConfig(f.apiCtx,
				f.hybridClient(), f.runaiConfig)
			require.NoError(t, err)

			for _, resource := range resources {
				ExpectGetResource(t, f.k8s, resource.Object)
			}
		})

		t.Run("should re-create deleted resources", func(t *testing.T) {
			f := newFixture(t)
			resources, err := admission_controller.Operand().ResourcesForRunaiConfig(f.apiCtx,
				f.hybridClient(), f.runaiConfig)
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
				f := newFixture(t)
				deployment, err := resources.DeploymentForRunaiConfig(f.apiCtx, f.hybridClient(), f.runaiConfig)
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

		t.Run("Service", func(t *testing.T) {
			t.Run("should reconcile a modified service", func(t *testing.T) {
				f := newFixture(t)
				svc, err := resources.ServiceForRunaiConfig(f.apiCtx, f.hybridClient(), f.runaiConfig)
				require.NoError(t, err)

				svc.(*v1.Service).Spec.Selector = map[string]string{}

				EventuallyUpdateResource(t, f.k8s, svc)

				EventuallyWithTimeout(t, func() bool {
					if GetResourceE(f.k8s, svc) != nil {
						return false
					}
					return len(svc.(*v1.Service).Spec.Selector) != 0
				})
			})
		})
	})
}
