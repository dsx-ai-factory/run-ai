/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package legacycleanup

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/stretchr/testify/require"
)

func TestLegacyWorkloadCleanupGates(t *testing.T) {
	t.Run("accepts one reconciled and available RunaiConfig readiness marker", func(t *testing.T) {
		config := readyRunaiConfig(7)
		require.NoError(t, validateReadinessMarker(config))
	})

	cases := []struct {
		name           string
		mutate         func(*runaiv1.RunaiConfig)
		errorSubstring string
	}{
		{"stale observed generation", func(config *runaiv1.RunaiConfig) {
			config.Status.ObservedGeneration = 6
		}, "observed generation"},
		{"stale reconciled condition generation", func(config *runaiv1.RunaiConfig) {
			config.Status.Conditions[0].ObservedGeneration = 6
		}, "Reconciled condition observed generation"},
		{"stale available condition generation", func(config *runaiv1.RunaiConfig) {
			config.Status.Conditions[1].ObservedGeneration = 6
		}, "Available condition observed generation"},
		{"missing reconciled condition", func(config *runaiv1.RunaiConfig) {
			config.Status.Conditions = config.Status.Conditions[1:]
		}, "Reconciled"},
		{"failed reconciled condition", func(config *runaiv1.RunaiConfig) {
			config.Status.Conditions[0].Status = metav1.ConditionFalse
		}, "Reconciled"},
		{"missing available condition", func(config *runaiv1.RunaiConfig) {
			config.Status.Conditions = config.Status.Conditions[:1]
		}, "Available"},
		{"failed available condition", func(config *runaiv1.RunaiConfig) {
			config.Status.Conditions[1].Status = metav1.ConditionFalse
		}, "Available"},
	}
	for _, tc := range cases {
		t.Run("rejects a stale or unhealthy readiness marker: "+tc.name, func(t *testing.T) {
			config := readyRunaiConfig(7)
			tc.mutate(config)
			require.ErrorContains(t, validateReadinessMarker(config), tc.errorSubstring)
		})
	}
}

func readyRunaiConfig(generation int64) *runaiv1.RunaiConfig {
	return &runaiv1.RunaiConfig{
		ObjectMeta: metav1.ObjectMeta{Generation: generation},
		Status: runaiv1.RunaiConfigStatus{
			RunaiCustomTypeStatus: runaiv1.RunaiCustomTypeStatus{
				ObservedGeneration: generation,
				Conditions: []metav1.Condition{
					{Type: string(runaiv1.ConditionTypeReconciled), Status: metav1.ConditionTrue, ObservedGeneration: generation},
					{Type: string(runaiv1.ConditionTypeAvailable), Status: metav1.ConditionTrue, ObservedGeneration: generation},
				},
			},
		},
	}
}
