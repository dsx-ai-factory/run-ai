/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package legacycleanup

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestClusterSafetyChecks(t *testing.T) {
	t.Run("does not require workloads-auth for legacy controller cleanup", func(t *testing.T) {
		k8sClient := safetyClient(t)
		require.NoError(t, validateLegacyWebhookState(context.Background(), k8sClient, nil, false))
	})

	t.Run("does not require ownership handoff webhooks when ownership protection is disabled", func(t *testing.T) {
		k8sClient := safetyClient(t)
		require.NoError(t, validateLegacyWebhookState(
			context.Background(), k8sClient, []resourceDescriptor{legacyWorkloadResources[0]}, false,
		))
	})

	t.Run("rejects a stale ownership webhook when ownership protection is disabled", func(t *testing.T) {
		k8sClient := safetyClient(t, validWorkloadOwnershipValidator())
		require.ErrorContains(t, validateLegacyWebhookState(
			context.Background(), k8sClient, []resourceDescriptor{legacyWorkloadResources[0]}, false,
		), "ownership protection is disabled")
	})

	t.Run("requires ownership handoff webhooks when ownership protection is enabled", func(t *testing.T) {
		k8sClient := safetyClient(t)
		require.ErrorContains(t, validateLegacyWebhookState(
			context.Background(), k8sClient, []resourceDescriptor{legacyWorkloadResources[0]}, true,
		), workloadOwnershipValidationWebhook)
	})

	t.Run("accepts exact ownership handoff webhooks when ownership protection is enabled", func(t *testing.T) {
		k8sClient := safetyClient(t,
			validWorkloadOwnershipValidator(), validWorkloadOwnershipMutator(),
		)
		require.NoError(t, validateLegacyWebhookState(
			context.Background(), k8sClient, []resourceDescriptor{legacyWorkloadResources[0]}, true,
		))
	})

	t.Run("rejects a live retired webhook rule", func(t *testing.T) {
		configuration := &admissionv1.MutatingWebhookConfiguration{
			ObjectMeta: metav1.ObjectMeta{Name: "legacy-workload-mutation"},
			Webhooks: []admissionv1.MutatingWebhook{{Rules: []admissionv1.RuleWithOperations{{
				Rule: admissionv1.Rule{APIGroups: []string{"run.ai"}, Resources: []string{"distributedworkloads"}},
			}}}},
		}
		k8sClient := safetyClient(t, configuration)
		require.ErrorContains(t, validateLegacyWebhookState(context.Background(), k8sClient, nil, false), "legacy-workload-mutation")
	})
}

func safetyClient(t *testing.T, objects ...client.Object) client.Client {
	t.Helper()
	scheme := runtime.NewScheme()
	require.NoError(t, admissionv1.AddToScheme(scheme))
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).Build()
}
