/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package utils

import (
	"context"
	"fmt"

	kc "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/kube-client"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	ArgoSetupMutationName           = "runai-argo-setup-pod"
	ArgoSetupPodMutationPath        = "/mutate-argo-setup-pod"
	ArgoSetupPodValidationPath      = "/validate-argo-setup-pod"
	ArgoSetupResourceValidationPath = "/validate-argo-setup-resource-v3"
	ArgoSetupServiceMutationPath    = "/mutate-argo-setup-service"
	ArgoSetupValidationName         = "runai-argo-setup"
	ArgoWorkflowRole                = "runai-argo-workflow"
	RunaiAnyworkloadControllerName  = "anyworkload-controller"
)

func ArgoSetupEnabled(config *runaiv1.RunaiConfig) bool {
	aw := config.Spec.AnyworkloadController
	project := config.Spec.ProjectController
	return aw != nil && ptr.Deref(aw.Enabled, true) && project != nil &&
		ptr.Deref(project.Enabled, true) && ptr.Deref(project.CreateRoleBindings, true)
}

func ArgoSetupAdmissionReady(ctx context.Context, reader client.Reader, namespace string) (bool, error) {
	reader = argoSetupAPIReader(reader)
	validators := &admissionv1.ValidatingWebhookConfiguration{}
	if err := reader.Get(ctx, client.ObjectKey{Name: ArgoSetupValidationName}, validators); err != nil {
		if errors.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("get Argo validating webhook configuration: %w", err)
	}
	podValidation, resourceValidation := false, false
	for _, webhook := range validators.Webhooks {
		config := webhook.ClientConfig
		podValidation = podValidation || argoWebhookReady(config, webhook.FailurePolicy, namespace, ArgoSetupPodValidationPath)
		resourceValidation = resourceValidation || argoWebhookReady(config, webhook.FailurePolicy, namespace, ArgoSetupResourceValidationPath)
	}
	if !podValidation || !resourceValidation {
		return false, nil
	}
	mutators := &admissionv1.MutatingWebhookConfiguration{}
	if err := reader.Get(ctx, client.ObjectKey{Name: ArgoSetupMutationName}, mutators); err != nil {
		if errors.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("get Argo mutating webhook configuration: %w", err)
	}
	podMutation, serviceMutation := false, false
	for _, webhook := range mutators.Webhooks {
		podMutation = podMutation || argoWebhookReady(webhook.ClientConfig, webhook.FailurePolicy, namespace, ArgoSetupPodMutationPath)
		serviceMutation = serviceMutation || argoWebhookReady(webhook.ClientConfig, webhook.FailurePolicy, namespace, ArgoSetupServiceMutationPath)
	}
	return podMutation && serviceMutation, nil
}

func argoWebhookReady(config admissionv1.WebhookClientConfig, policy *admissionv1.FailurePolicyType, namespace, path string) bool {
	return len(config.CABundle) > 0 && ptr.Deref(policy, admissionv1.Ignore) == admissionv1.Fail &&
		config.Service != nil && config.Service.Namespace == namespace && config.Service.Name == RunaiAnyworkloadControllerName &&
		ptr.Deref(config.Service.Path, "") == path
}

func ArgoSetupBindingsPending(ctx context.Context, reader client.Reader, namespace string) (bool, error) {
	reader = argoSetupAPIReader(reader)
	// KRM first removes the template. Its project controller then prunes the bindings it already provisioned.
	template := &corev1.ConfigMap{}
	key := client.ObjectKey{Namespace: namespace, Name: "project-controller-rolebindings-plugin"}
	if err := reader.Get(ctx, key, template); err != nil && !errors.IsNotFound(err) {
		return false, fmt.Errorf("get KRM project role binding templates: %w", err)
	}
	if _, present := template.Data[ArgoWorkflowRole+".yaml"]; present {
		return true, nil
	}
	bindings := &rbacv1.RoleBindingList{}
	if err := reader.List(ctx, bindings, client.MatchingFields{"metadata.name": ArgoWorkflowRole}); err != nil {
		return false, fmt.Errorf("list Argo project role bindings: %w", err)
	}
	for _, binding := range bindings.Items {
		if binding.RoleRef.APIGroup != rbacv1.GroupName || binding.RoleRef.Kind != "ClusterRole" || binding.RoleRef.Name != ArgoWorkflowRole {
			continue
		}
		for _, subject := range binding.Subjects {
			if subject.Kind == rbacv1.ServiceAccountKind && subject.Name == "default" &&
				(subject.Namespace == "" || subject.Namespace == binding.Namespace) {
				return true, nil
			}
		}
	}
	return false, nil
}

// ArgoSetupAdmissionInstalled keeps the backend up while even one fail-closed configuration remains.
func ArgoSetupAdmissionInstalled(ctx context.Context, reader client.Reader) (bool, error) {
	reader = argoSetupAPIReader(reader)
	for _, object := range []client.Object{&admissionv1.ValidatingWebhookConfiguration{}, &admissionv1.MutatingWebhookConfiguration{}} {
		name := ArgoSetupValidationName
		if _, mutating := object.(*admissionv1.MutatingWebhookConfiguration); mutating {
			name = ArgoSetupMutationName
		}
		err := reader.Get(ctx, client.ObjectKey{Name: name}, object)
		if err == nil {
			return true, nil
		}
		if !errors.IsNotFound(err) {
			return false, fmt.Errorf("get Argo admission configuration %s: %w", name, err)
		}
	}
	return false, nil
}

func argoSetupAPIReader(reader client.Reader) client.Reader {
	if hybrid, ok := reader.(kc.HybridClient); ok {
		return hybrid.Uncached()
	}
	return reader
}
