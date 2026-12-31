/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"

	templates "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/templates"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/operands/utils"
	. "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/tests/utils"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
)

func TestTemplatesOperand(t *testing.T) {
	t.Run("Resources", func(t *testing.T) {
		t.Run("should have resources", func(t *testing.T) {
			f := newFixture(t)
			resources := templates.Operand(f.k8s, *f.runaiConfig).Resources()
			assert.NotEmpty(t, resources)
		})

		t.Run("should create desired resources", func(t *testing.T) {
			f := newFixture(t)
			resources := templates.Operand(f.k8s, *f.runaiConfig).Resources()

			for _, resource := range utils.GetEnabled(&resources) {
				obj, err := resource.Object(f.apiCtx)
				require.NoError(t, err)
				ExpectGetResource(t, f.k8s, obj)
			}
		})

		t.Run("should re-create deleted resources", func(t *testing.T) {
			f := newFixture(t)
			resources := templates.Operand(f.k8s, *f.runaiConfig).Resources()
			resources = utils.GetEnabled(&resources)

			for _, resource := range resources {
				obj, err := resource.Object(f.apiCtx)
				require.NoError(t, err)
				DeleteAndPollUntilDeleted(t, f.k8s, obj)
			}

			EventuallyWithTimeout(t, func() bool {
				reCreated := true
				for _, resource := range resources {
					obj, err := resource.Object(f.apiCtx)
					if err != nil || !ResourceExists(f.k8s, obj) {
						reCreated = false
					}
				}

				return reCreated
			})
		})
	})

	// The original "Monitoring namespace" context only held a BeforeEach and no specs, so the
	// setup below is never exercised by an assertion; it is kept as a fixture for parity.
	_ = func(t *testing.T) {
		f := newFixture(t)
		f.runaiConfig.Spec.Global.HTTPProxy.Enabled = true
		f.runaiConfig.Spec.Global.HTTPProxy.TLSCertSecret = &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: "test-tls-secret"},
			Key:                  "tls.crt",
		}
		EventuallyUpdateResource(t, f.hybridClient(), f.runaiConfig)
		PollForTrueCondition(t, f.k8s, runaiv1.ConditionTypeDeployed, f.runaiConfig)
	}
}
