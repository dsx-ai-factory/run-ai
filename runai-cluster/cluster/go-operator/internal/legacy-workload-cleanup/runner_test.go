/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package legacycleanup

import (
	"context"
	"testing"

	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	globalconfig "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/global"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestLegacyWorkloadCleanupTransaction(t *testing.T) {
	t.Run("deletes legacy deployments without source annotations or controller flags", func(t *testing.T) {
		deployment := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{
			Namespace: runaiv1.DefaultNamespace,
			Name:      "workload-controller",
		}}
		k8sClient := runnerClient(t, deployment)

		require.NoError(t, testRunner(k8sClient, allowAllReviewer{}).Run(context.Background()))
		err := k8sClient.Get(context.Background(), client.ObjectKey{
			Namespace: runaiv1.DefaultNamespace,
			Name:      "workload-controller",
		}, &appsv1.Deployment{})
		assert.True(t, apierrors.IsNotFound(err))
	})

	t.Run("checks every permission before deleting a deployment", func(t *testing.T) {
		deployment := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{
			Namespace: runaiv1.DefaultNamespace,
			Name:      "workload-controller",
		}}
		k8sClient := runnerClient(t, deployment)

		require.ErrorContains(t, testRunner(k8sClient, denyAllReviewer{}).Run(context.Background()), "permission denied")
		require.NoError(t, k8sClient.Get(context.Background(), client.ObjectKey{
			Namespace: runaiv1.DefaultNamespace, Name: "workload-controller",
		}, &appsv1.Deployment{}))
	})

	t.Run("does not repeat the Operator readiness gate inside the cleanup Job", func(t *testing.T) {
		k8sClient := runnerClient(t)

		require.NoError(t, testRunner(k8sClient, allowAllReviewer{}).Run(context.Background()))
	})

	t.Run("removes known legacy webhook configurations before validating the remaining webhook state", func(t *testing.T) {
		validating := legacyRetiredWebhookValidator("runai-distributed-inference-workload-validation")
		mutating := legacyRetiredWebhookMutator("runai-distributed-inference-workload-mutation")
		k8sClient := runnerClient(t, validating, mutating)

		require.NoError(t, testRunner(k8sClient, allowAllReviewer{}).Run(context.Background()))
		err := k8sClient.Get(context.Background(), client.ObjectKey{Name: validating.Name},
			&admissionv1.ValidatingWebhookConfiguration{})
		assert.True(t, apierrors.IsNotFound(err))
		err = k8sClient.Get(context.Background(), client.ObjectKey{Name: mutating.Name},
			&admissionv1.MutatingWebhookConfiguration{})
		assert.True(t, apierrors.IsNotFound(err))
	})

	t.Run("strips retired resources from the current pod-controller mutation webhook before validating", func(t *testing.T) {
		webhook := currentPodControllerMutatorWithRetiredResource()
		k8sClient := runnerClient(t, webhook)

		require.NoError(t, testRunner(k8sClient, allowAllReviewer{}).Run(context.Background()))
		stored := &admissionv1.MutatingWebhookConfiguration{}
		require.NoError(t, k8sClient.Get(context.Background(), client.ObjectKey{Name: webhook.Name}, stored))
		require.Len(t, stored.Webhooks, 1)
		require.Len(t, stored.Webhooks[0].Rules, 1)
		assert.Equal(t, []string{"statefulsets", "jobs", "deployments"}, stored.Webhooks[0].Rules[0].Resources)
		assert.Equal(t, "runai-admission-controller", stored.Webhooks[0].ClientConfig.Service.Name)
	})

	t.Run("still rejects an unknown webhook configuration that targets a retired API", func(t *testing.T) {
		k8sClient := runnerClient(t, legacyRetiredWebhookValidator("custom-retired-workload-validation"))

		require.ErrorContains(t, testRunner(k8sClient, allowAllReviewer{}).Run(context.Background()), "custom-retired-workload-validation still targets a retired API")
	})

	t.Run("succeeds when retried after workload preparation already removed the finalizer", func(t *testing.T) {
		k8sClient := runnerClient(t,
			validWorkloadOwnershipValidator(), validWorkloadOwnershipMutator())
		config := &runaiv1.RunaiConfig{}
		require.NoError(t, k8sClient.Get(context.Background(), client.ObjectKey{Namespace: "runai", Name: "runai"}, config))
		config.Spec.Global = &globalconfig.Global{EnableWorkloadOwnershipProtection: ptr.To(true)}
		require.NoError(t, k8sClient.Update(context.Background(), config))
		workload := newObject("run.ai/v2alpha1", "TrainingWorkload", "project-a", "training", "training-uid")
		workload.SetFinalizers([]string{"foreign.example/finalizer"})
		listKinds := map[schema.GroupVersionResource]string{
			legacyWorkloadResources[0].GVR:                                                "TrainingWorkloadList",
			{Version: "v1", Resource: "pods"}:                                             "PodList",
			{Version: "v1", Resource: "services"}:                                         "ServiceList",
			{Version: "v1", Resource: "persistentvolumeclaims"}:                           "PersistentVolumeClaimList",
			{Version: "v1", Resource: "secrets"}:                                          "SecretList",
			{Version: "v1", Resource: "configmaps"}:                                       "ConfigMapList",
			{Group: "networking.k8s.io", Version: "v1", Resource: "ingresses"}:            "IngressList",
			{Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "rolebindings"}: "RoleBindingList",
		}
		dynamicClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), listKinds,
			servedCRD(t, legacyWorkloadResources[0].CRDName, legacyWorkloadResources[0].GVR.Version, true), workload)
		runner := testRunner(k8sClient, allowAllReviewer{})
		runner.WorkloadDynamic = dynamicClient

		require.NoError(t, runner.Run(context.Background()))
		require.NoError(t, runner.Run(context.Background()))
	})

}

type allowAllReviewer struct{}

func (allowAllReviewer) Review(context.Context, requiredPermission) (bool, string, error) {
	return true, "", nil
}

type denyAllReviewer struct{}

func (denyAllReviewer) Review(context.Context, requiredPermission) (bool, string, error) {
	return false, "test denial", nil
}

func testRunner(k8sClient client.Client, reviewer permissionReviewer) *Runner {
	dynamicClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{
			{Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "rolebindings"}: "RoleBindingList",
		})
	return &Runner{
		ManagementClient:   k8sClient,
		WorkloadClient:     k8sClient,
		WorkloadDynamic:    dynamicClient,
		ManagementReviewer: reviewer,
		WorkloadReviewer:   reviewer,
	}
}

func runnerClient(t *testing.T, objects ...client.Object) client.Client {
	t.Helper()
	scheme := runtime.NewScheme()
	require.NoError(t, corev1.AddToScheme(scheme))
	require.NoError(t, admissionv1.AddToScheme(scheme))
	require.NoError(t, appsv1.AddToScheme(scheme))
	require.NoError(t, rbacv1.AddToScheme(scheme))
	require.NoError(t, runaiv1.AddToScheme(scheme))

	config := &runaiv1.RunaiConfig{ObjectMeta: metav1.ObjectMeta{
		Namespace: runaiv1.DefaultNamespace, Name: runaiv1.DefaultName,
	}}
	allObjects := []client.Object{config}
	allObjects = append(allObjects, objects...)
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(allObjects...).Build()
}

func validWorkloadOwnershipValidator() *admissionv1.ValidatingWebhookConfiguration {
	return &admissionv1.ValidatingWebhookConfiguration{
		ObjectMeta: metav1.ObjectMeta{Name: workloadOwnershipValidationWebhook},
		Webhooks: []admissionv1.ValidatingWebhook{{
			ClientConfig: admissionv1.WebhookClientConfig{Service: &admissionv1.ServiceReference{
				Namespace: "runai", Name: "anyworkload-controller",
			}},
			Rules: []admissionv1.RuleWithOperations{{
				Operations: []admissionv1.OperationType{admissionv1.Update, admissionv1.Delete},
				Rule:       admissionv1.Rule{APIGroups: []string{"run.ai"}, APIVersions: []string{"v2alpha1"}, Resources: []string{"trainingworkloads"}},
			}},
		}},
	}
}

func validWorkloadOwnershipMutator() *admissionv1.MutatingWebhookConfiguration {
	return &admissionv1.MutatingWebhookConfiguration{
		ObjectMeta: metav1.ObjectMeta{Name: workloadOwnershipMutationWebhook},
		Webhooks: []admissionv1.MutatingWebhook{{
			ClientConfig: admissionv1.WebhookClientConfig{Service: &admissionv1.ServiceReference{
				Namespace: "runai", Name: "anyworkload-controller",
			}},
			Rules: []admissionv1.RuleWithOperations{{
				Operations: []admissionv1.OperationType{admissionv1.Update},
				Rule:       admissionv1.Rule{APIGroups: []string{"run.ai"}, APIVersions: []string{"v2alpha1"}, Resources: []string{"trainingworkloads"}},
			}},
		}},
	}
}

func legacyRetiredWebhookValidator(name string) *admissionv1.ValidatingWebhookConfiguration {
	return &admissionv1.ValidatingWebhookConfiguration{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Webhooks: []admissionv1.ValidatingWebhook{{Rules: []admissionv1.RuleWithOperations{{
			Rule: admissionv1.Rule{APIGroups: []string{"run.ai"}, APIVersions: []string{"v1alpha1"}, Resources: []string{"distributedinferenceworkloads"}},
		}}}},
	}
}

func legacyRetiredWebhookMutator(name string) *admissionv1.MutatingWebhookConfiguration {
	return &admissionv1.MutatingWebhookConfiguration{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Webhooks: []admissionv1.MutatingWebhook{{Rules: []admissionv1.RuleWithOperations{{
			Rule: admissionv1.Rule{APIGroups: []string{"run.ai"}, APIVersions: []string{"v1alpha1"}, Resources: []string{"distributedinferenceworkloads"}},
		}}}},
	}
}

func currentPodControllerMutatorWithRetiredResource() *admissionv1.MutatingWebhookConfiguration {
	return &admissionv1.MutatingWebhookConfiguration{
		ObjectMeta: metav1.ObjectMeta{Name: "runai-pod-controller-mutation"},
		Webhooks: []admissionv1.MutatingWebhook{{
			Name: "runai-admission-controller.runai.svc.cluster.local",
			ClientConfig: admissionv1.WebhookClientConfig{Service: &admissionv1.ServiceReference{
				Namespace: "runai", Name: "runai-admission-controller", Path: ptr.To("/mutate-pod-controller"),
			}},
			Rules: []admissionv1.RuleWithOperations{{
				Operations: []admissionv1.OperationType{admissionv1.Create, admissionv1.Update},
				Rule: admissionv1.Rule{
					APIGroups: []string{"*"}, APIVersions: []string{"*"},
					Resources: []string{"statefulsets", "jobs", "runaijobs", "deployments"},
				},
			}},
		}},
	}
}
