/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package legacycleanup

import (
	"testing"

	admissionv1 "k8s.io/api/admissionregistration/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLegacyWorkloadCleanupSafety(t *testing.T) {
	t.Run("removes only the exact allowlisted finalizer", func(t *testing.T) {
		remaining, changed := withoutFinalizer(
			[]string{"foreign.example/finalizer", legacyWorkloadFinalizer, "run.ai.workload/finalizer-extra"},
			legacyWorkloadFinalizer,
		)
		assert.True(t, changed)
		assert.Equal(t, []string{"foreign.example/finalizer", "run.ai.workload/finalizer-extra"}, remaining)
	})

	t.Run("is idempotent when the allowlisted finalizer is absent", func(t *testing.T) {
		finalizers := []string{"foreign.example/finalizer"}
		remaining, changed := withoutFinalizer(finalizers, legacyWorkloadFinalizer)
		assert.False(t, changed)
		assert.Equal(t, finalizers, remaining)
	})

	t.Run("allows only the four ownership webhook configurations with their exact service and operations", func(t *testing.T) {
		webhook := admissionv1.ValidatingWebhookConfiguration{
			ObjectMeta: metav1.ObjectMeta{Name: workloadOwnershipValidationWebhook},
			Webhooks: []admissionv1.ValidatingWebhook{{
				Name: "ownership.run.ai",
				ClientConfig: admissionv1.WebhookClientConfig{Service: &admissionv1.ServiceReference{
					Namespace: "runai", Name: "anyworkload-controller",
				}},
				Rules: []admissionv1.RuleWithOperations{{
					Operations: []admissionv1.OperationType{admissionv1.Update, admissionv1.Delete},
					Rule:       admissionv1.Rule{APIGroups: []string{"run.ai"}, APIVersions: []string{"v2alpha1"}, Resources: []string{"trainingworkloads"}},
				}},
			}},
		}
		require.NoError(t, validateValidatingWebhooks([]admissionv1.ValidatingWebhookConfiguration{webhook}))
	})

	overbroadCases := []struct {
		name   string
		mutate func(*admissionv1.Rule)
	}{
		{"wildcard resource", func(rule *admissionv1.Rule) { rule.Resources = []string{"*"} }},
		{"RunaiJob", func(rule *admissionv1.Rule) { rule.Resources = []string{"runaijobs"} }},
		{"policy CRD", func(rule *admissionv1.Rule) { rule.Resources = []string{"trainingpolicies"} }},
		{"wrong API version", func(rule *admissionv1.Rule) { rule.APIVersions = []string{"v1alpha1"} }},
		{"extra API group", func(rule *admissionv1.Rule) { rule.APIGroups = []string{"run.ai", "apps"} }},
		{"workload subresource", func(rule *admissionv1.Rule) {
			rule.Resources = []string{"trainingworkloads/status"}
		}},
	}
	for _, tc := range overbroadCases {
		t.Run("rejects overbroad rules in an approved ownership webhook: "+tc.name, func(t *testing.T) {
			webhook := validWorkloadOwnershipValidator()
			tc.mutate(&webhook.Webhooks[0].Rules[0].Rule)
			require.ErrorContains(t, validateValidatingWebhooks([]admissionv1.ValidatingWebhookConfiguration{*webhook}),
				"not an exact ownership handoff rule")
		})
	}

	t.Run("rejects a retired workload rule on an unapproved webhook", func(t *testing.T) {
		webhook := admissionv1.ValidatingWebhookConfiguration{
			ObjectMeta: metav1.ObjectMeta{Name: "legacy-workload-validation"},
			Webhooks: []admissionv1.ValidatingWebhook{{
				Name: "legacy.run.ai",
				Rules: []admissionv1.RuleWithOperations{{
					Operations: []admissionv1.OperationType{admissionv1.Create},
					Rule:       admissionv1.Rule{APIGroups: []string{"run.ai"}, Resources: []string{"trainingworkloads"}},
				}},
			}},
		}
		require.ErrorContains(t, validateValidatingWebhooks([]admissionv1.ValidatingWebhookConfiguration{webhook}), "legacy-workload-validation")
	})

	t.Run("recognizes retired workload subresources in webhook rules", func(t *testing.T) {
		assert.True(t, targetsRetiredResource(admissionv1.Rule{
			APIGroups: []string{"run.ai"}, Resources: []string{"trainingworkloads/status"},
		}))
	})

	t.Run("allows an update-only ownership mutator targeting AnyWorkload", func(t *testing.T) {
		webhook := admissionv1.MutatingWebhookConfiguration{
			ObjectMeta: metav1.ObjectMeta{Name: workloadOwnershipMutationWebhook},
			Webhooks: []admissionv1.MutatingWebhook{{
				Name: "ownership.run.ai",
				ClientConfig: admissionv1.WebhookClientConfig{Service: &admissionv1.ServiceReference{
					Namespace: "runai", Name: "anyworkload-controller",
				}},
				Rules: []admissionv1.RuleWithOperations{{
					Operations: []admissionv1.OperationType{admissionv1.Update},
					Rule:       admissionv1.Rule{APIGroups: []string{"run.ai"}, APIVersions: []string{"v2alpha1"}, Resources: []string{"trainingworkloads"}},
				}},
			}},
		}
		require.NoError(t, validateMutatingWebhooks([]admissionv1.MutatingWebhookConfiguration{webhook}))
	})

	t.Run("rejects create on a retained ownership mutator", func(t *testing.T) {
		webhook := admissionv1.MutatingWebhookConfiguration{
			ObjectMeta: metav1.ObjectMeta{Name: workloadOwnershipMutationWebhook},
			Webhooks: []admissionv1.MutatingWebhook{{
				ClientConfig: admissionv1.WebhookClientConfig{Service: &admissionv1.ServiceReference{
					Namespace: "runai", Name: "anyworkload-controller",
				}},
				Rules: []admissionv1.RuleWithOperations{{
					Operations: []admissionv1.OperationType{admissionv1.Create, admissionv1.Update},
					Rule:       admissionv1.Rule{APIGroups: []string{"run.ai"}, Resources: []string{"trainingworkloads"}},
				}},
			}},
		}
		require.ErrorContains(t, validateMutatingWebhooks([]admissionv1.MutatingWebhookConfiguration{webhook}), "operations")
	})

	t.Run("rejects duplicate operations that omit a required ownership operation", func(t *testing.T) {
		assert.False(t, sameOperations(
			[]admissionv1.OperationType{admissionv1.Update, admissionv1.Update},
			[]admissionv1.OperationType{admissionv1.Update, admissionv1.Delete},
		))
	})

	t.Run("requires both workload ownership handoff webhooks when workload APIs are served", func(t *testing.T) {
		served := []resourceDescriptor{legacyWorkloadResources[0]}
		require.ErrorContains(t, validateOwnershipHandoff(served, nil, nil), workloadOwnershipValidationWebhook)
	})

	t.Run("does not require inference ownership handoff when inference APIs are absent", func(t *testing.T) {
		served := []resourceDescriptor{legacyWorkloadResources[0]}
		validating := []admissionv1.ValidatingWebhookConfiguration{{
			ObjectMeta: metav1.ObjectMeta{Name: workloadOwnershipValidationWebhook},
			Webhooks: []admissionv1.ValidatingWebhook{{
				ClientConfig: admissionv1.WebhookClientConfig{Service: &admissionv1.ServiceReference{Namespace: "runai", Name: "anyworkload-controller"}},
				Rules: []admissionv1.RuleWithOperations{{
					Operations: []admissionv1.OperationType{admissionv1.Update, admissionv1.Delete},
					Rule: admissionv1.Rule{
						APIGroups:   []string{"run.ai"},
						APIVersions: []string{"v2alpha1"},
						Resources:   []string{"trainingworkloads"},
					},
				}},
			}},
		}}
		mutating := []admissionv1.MutatingWebhookConfiguration{{
			ObjectMeta: metav1.ObjectMeta{Name: workloadOwnershipMutationWebhook},
			Webhooks: []admissionv1.MutatingWebhook{{
				ClientConfig: admissionv1.WebhookClientConfig{Service: &admissionv1.ServiceReference{Namespace: "runai", Name: "anyworkload-controller"}},
				Rules: []admissionv1.RuleWithOperations{{
					Operations: []admissionv1.OperationType{admissionv1.Update},
					Rule: admissionv1.Rule{
						APIGroups:   []string{"run.ai"},
						APIVersions: []string{"v2alpha1"},
						Resources:   []string{"trainingworkloads"},
					},
				}},
			}},
		}}
		require.NoError(t, validateOwnershipHandoff(served, validating, mutating))
	})

	t.Run("requires ownership handoff coverage for every served workload resource", func(t *testing.T) {
		served := []resourceDescriptor{legacyWorkloadResources[0], legacyWorkloadResources[1]}
		require.ErrorContains(t, validateOwnershipHandoff(served,
			[]admissionv1.ValidatingWebhookConfiguration{*validWorkloadOwnershipValidator()},
			[]admissionv1.MutatingWebhookConfiguration{*validWorkloadOwnershipMutator()},
		), "interactiveworkloads")
	})

	t.Run("requires ownership handoff coverage for the exact served API version", func(t *testing.T) {
		validator := validWorkloadOwnershipValidator()
		validator.Webhooks[0].Rules[0].APIVersions = []string{"v1alpha1"}
		mutator := validWorkloadOwnershipMutator()
		mutator.Webhooks[0].Rules[0].APIVersions = []string{"v1alpha1"}
		require.ErrorContains(t, validateOwnershipHandoff([]resourceDescriptor{legacyWorkloadResources[0]},
			[]admissionv1.ValidatingWebhookConfiguration{*validator},
			[]admissionv1.MutatingWebhookConfiguration{*mutator},
		), "v2alpha1")
	})
}

func newObject(apiVersion, kind, namespace, name string, uid types.UID) *unstructured.Unstructured {
	object := &unstructured.Unstructured{}
	object.SetAPIVersion(apiVersion)
	object.SetKind(kind)
	object.SetNamespace(namespace)
	object.SetName(name)
	object.SetUID(uid)
	return object
}
