/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/utils/ptr"

	init_ca "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/init-ca"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/init-ca/resources"
	. "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/tests/utils"
)

func TestInitCAOperand(t *testing.T) {
	t.Run("Resources", func(t *testing.T) {
		t.Run("should have resources", func(t *testing.T) {
			f := newFixture(t)
			resources, err := init_ca.Operand().ResourcesForRunaiConfig(f.apiCtx, f.hybridClient(), f.runaiConfig)
			require.NoError(t, err)
			require.NotEmpty(t, resources)
		})

		t.Run("should create desired resources", func(t *testing.T) {
			f := newFixture(t)
			resources, err := init_ca.Operand().ResourcesForRunaiConfig(f.apiCtx, f.hybridClient(), f.runaiConfig)
			require.NoError(t, err)

			for _, resource := range resources {
				ExpectGetResource(t, f.k8s, resource.Object)
			}
		})

		t.Run("should re-create deleted resources", func(t *testing.T) {
			f := newFixture(t)
			resources, err := init_ca.Operand().ResourcesForRunaiConfig(f.apiCtx, f.hybridClient(), f.runaiConfig)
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

		t.Run("Should have the enable-workloads-ownership-protection webhook in configmap if needed", func(t *testing.T) {
			webhookInConfigMap := func(f *fixture) bool {
				cm, err := resources.ConfigMapForRunaiConfig(f.apiCtx, f.hybridClient(), f.runaiConfig)
				if err != nil || cm == nil {
					return false
				}

				configMap := &corev1.ConfigMap{}
				if err := f.k8s.Get(f.apiCtx, NamespacedNameFor(cm), configMap); err != nil {
					return false
				}

				return strings.Contains(configMap.Data["webhooks.yaml"], "runai-workload-ownership-protection-validation")
			}

			t.Run("webhook enabled", func(t *testing.T) {
				f := newFixture(t)
				f.runaiConfig.Spec.Global.EnableWorkloadOwnershipProtection = ptr.To[bool](true)
				EventuallyUpdateResource(t, f.hybridClient(), f.runaiConfig)

				EventuallyWithTimeout(t, func() bool { return webhookInConfigMap(f) })
			})

			t.Run("webhook disabled", func(t *testing.T) {
				f := newFixture(t)
				f.runaiConfig.Spec.Global.EnableWorkloadOwnershipProtection = ptr.To[bool](false)
				EventuallyUpdateResource(t, f.hybridClient(), f.runaiConfig)

				// The original spec polled for the absence of the webhook entry.
				EventuallyWithTimeout(t, func() bool {
					cm, err := resources.ConfigMapForRunaiConfig(f.apiCtx, f.hybridClient(), f.runaiConfig)
					if err != nil || cm == nil {
						return false
					}
					configMap := &corev1.ConfigMap{}
					if err := f.k8s.Get(f.apiCtx, NamespacedNameFor(cm), configMap); err != nil {
						return false
					}
					return !strings.Contains(configMap.Data["webhooks.yaml"], "runai-workload-ownership-protection-validation")
				})
			})
		})
	})
}
