/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package legacycleanup

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func TestCurrentWebhookConfigurations(t *testing.T) {
	t.Run("removes retired resources from the pod-controller mutation rules and keeps the rest", func(t *testing.T) {
		webhook := currentPodControllerMutatorWithRetiredResource()
		k8sClient := runnerClient(t, webhook)

		require.NoError(t, stripRetiredResourcesFromCurrentWebhooks(context.Background(), k8sClient))

		stored := &admissionv1.MutatingWebhookConfiguration{}
		require.NoError(t, k8sClient.Get(context.Background(), client.ObjectKey{Name: webhook.Name}, stored))
		require.Len(t, stored.Webhooks[0].Rules, 1)
		assert.Equal(t, []string{"statefulsets", "jobs", "deployments"}, stored.Webhooks[0].Rules[0].Resources)
		assert.Equal(t, []string{"*"}, stored.Webhooks[0].Rules[0].APIGroups)
		assert.Equal(t, []admissionv1.OperationType{admissionv1.Create, admissionv1.Update}, stored.Webhooks[0].Rules[0].Operations)
	})

	t.Run("drops a rule that only targeted retired resources", func(t *testing.T) {
		webhook := currentPodControllerMutatorWithRetiredResource()
		webhook.Webhooks[0].Rules = append(webhook.Webhooks[0].Rules, admissionv1.RuleWithOperations{
			Operations: []admissionv1.OperationType{admissionv1.Create},
			Rule:       admissionv1.Rule{APIGroups: []string{"run.ai"}, APIVersions: []string{"v1"}, Resources: []string{"runaijobs"}},
		})
		k8sClient := runnerClient(t, webhook)

		require.NoError(t, stripRetiredResourcesFromCurrentWebhooks(context.Background(), k8sClient))

		stored := &admissionv1.MutatingWebhookConfiguration{}
		require.NoError(t, k8sClient.Get(context.Background(), client.ObjectKey{Name: webhook.Name}, stored))
		require.Len(t, stored.Webhooks[0].Rules, 1)
		assert.Equal(t, []string{"statefulsets", "jobs", "deployments"}, stored.Webhooks[0].Rules[0].Resources)
	})

	t.Run("does not update a pod-controller mutation webhook that is already clean", func(t *testing.T) {
		webhook := currentPodControllerMutatorWithRetiredResource()
		webhook.Webhooks[0].Rules[0].Resources = []string{"statefulsets", "jobs", "deployments"}
		k8sClient := runnerClient(t, webhook)
		before := &admissionv1.MutatingWebhookConfiguration{}
		require.NoError(t, k8sClient.Get(context.Background(), client.ObjectKey{Name: webhook.Name}, before))

		require.NoError(t, stripRetiredResourcesFromCurrentWebhooks(context.Background(), k8sClient))

		after := &admissionv1.MutatingWebhookConfiguration{}
		require.NoError(t, k8sClient.Get(context.Background(), client.ObjectKey{Name: webhook.Name}, after))
		assert.Equal(t, before.ResourceVersion, after.ResourceVersion)
	})

	t.Run("succeeds when the pod-controller mutation webhook does not exist", func(t *testing.T) {
		require.NoError(t, stripRetiredResourcesFromCurrentWebhooks(context.Background(), runnerClient(t)))
	})

	t.Run("leaves webhook configurations outside the current allowlist untouched", func(t *testing.T) {
		unknown := legacyRetiredWebhookMutator("custom-retired-workload-mutation")
		k8sClient := runnerClient(t, unknown)

		require.NoError(t, stripRetiredResourcesFromCurrentWebhooks(context.Background(), k8sClient))

		stored := &admissionv1.MutatingWebhookConfiguration{}
		require.NoError(t, k8sClient.Get(context.Background(), client.ObjectKey{Name: unknown.Name}, stored))
		assert.Equal(t, []string{"distributedinferenceworkloads"}, stored.Webhooks[0].Rules[0].Resources)
	})

	t.Run("lists only the pod-controller mutation webhook as a current webhook", func(t *testing.T) {
		require.Len(t, currentWebhookConfigurations, 1)
		assert.Equal(t, "MutatingWebhookConfiguration", currentWebhookConfigurations[0].kind)
		assert.Equal(t, []string{"runai-pod-controller-mutation"}, currentWebhookConfigurations[0].names)
	})
}
