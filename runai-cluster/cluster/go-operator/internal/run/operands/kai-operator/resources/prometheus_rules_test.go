/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"strings"
	"testing"

	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestPrometheusRuleStatus(t *testing.T) {
	newClient := func(t *testing.T, objects ...client.Object) client.Client {
		testScheme := runtime.NewScheme()
		require.NoError(t, monitoringv1.AddToScheme(testScheme))
		return fake.NewClientBuilder().WithScheme(testScheme).WithObjects(objects...).Build()
	}

	t.Run("is not ready when the live rule is missing", func(t *testing.T) {
		status, err := PrometheusRuleStatus(context.Background(), newClient(t), defaultRunaiConfig())
		require.NoError(t, err)
		assert.False(t, status.Ready)
		assert.Condition(t, func() bool { return anyContains(status.Reasons, "is missing") })
	})

	t.Run("is not ready when the live rule is stale", func(t *testing.T) {
		runaiConfig := defaultRunaiConfig()
		rule := desiredPrometheusRule(runaiConfig)
		rule.UID = types.UID("existing")
		rule.Spec.Groups = nil

		status, err := PrometheusRuleStatus(context.Background(), newClient(t, rule), runaiConfig)
		require.NoError(t, err)
		assert.False(t, status.Ready)
		assert.Condition(t, func() bool { return anyContains(status.Reasons, "is out of date") })
	})

	t.Run("is ready when the live rule matches the desired state", func(t *testing.T) {
		runaiConfig := defaultRunaiConfig()
		rule := desiredPrometheusRule(runaiConfig)
		rule.UID = types.UID("existing")

		status, err := PrometheusRuleStatus(context.Background(), newClient(t, rule), runaiConfig)
		require.NoError(t, err)
		assert.True(t, status.Ready)
		assert.Empty(t, status.Reasons)
	})
}

func anyContains(items []string, substr string) bool {
	for _, item := range items {
		if strings.Contains(item, substr) {
			return true
		}
	}
	return false
}
