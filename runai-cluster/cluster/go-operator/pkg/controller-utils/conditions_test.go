/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controller_utils_test

import (
	cu "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/controller-utils"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/stretchr/testify/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"testing"
)

func TestRunaiConfig(t *testing.T) {
	t.Run("Status", func(t *testing.T) {
		t.Run("should add a condition", func(t *testing.T) {
			runaiConfig := &runaiv1.RunaiConfig{}
			cu.SetCondition(runaiConfig, runaiv1.ConditionTypeDeployed, metav1.ConditionTrue, "a", "b", runaiConfig.Generation)
			assert.NotEqual(t, 0, len(runaiConfig.Status.Conditions))
		})

		t.Run("should update an existing condition", func(t *testing.T) {
			runaiConfig := &runaiv1.RunaiConfig{}
			cu.SetCondition(runaiConfig, runaiv1.ConditionTypeDeployed, metav1.ConditionTrue, "a", "b", runaiConfig.Generation)
			assert.NotEqual(t, 0, len(runaiConfig.Status.Conditions))

			cu.SetCondition(runaiConfig, runaiv1.ConditionTypeDeployed, metav1.ConditionFalse, "a", "b", runaiConfig.Generation)
			assert.Equal(t, metav1.ConditionFalse, runaiConfig.Status.Conditions[0].Status)
		})
	})
}
