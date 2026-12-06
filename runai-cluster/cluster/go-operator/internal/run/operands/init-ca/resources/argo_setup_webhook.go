/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

func argoSetupWebhook(namespace, service string, labels map[string]string) *admissionv1.ValidatingWebhookConfiguration {
	setupNamespace := &metav1.LabelSelector{
		MatchExpressions: []metav1.LabelSelectorRequirement{{
			Key: constants.RunaiQueueLabel, Operator: metav1.LabelSelectorOpExists,
		}},
	}
	common := admissionv1.ValidatingWebhook{
		AdmissionReviewVersions: []string{"v1"},
		NamespaceSelector:       setupNamespace,
		FailurePolicy:           failurePolicyTypeFail(),
		SideEffects:             sideEffectsNone(),
		MatchPolicy:             ptr.To(admissionv1.Equivalent),
		TimeoutSeconds:          ptr.To(int32(5)),
	}
	pod := common
	pod.Name = "argo-setup-pod.run.ai"
	pod.ClientConfig = clientConfigWithNamespaceServiceAndPath(namespace, service, constants.ArgoSetupPodValidationPath)
	pod.MatchConditions = []admissionv1.MatchCondition{argoWorkflowLabelCondition()}
	pod.Rules = []admissionv1.RuleWithOperations{
		argoSetupRule([]admissionv1.OperationType{admissionv1.Create, admissionv1.Update}, "", "v1", "pods"),
	}
	resource := common
	resource.Name = "argo-setup-resource.run.ai"
	resource.ClientConfig = clientConfigWithNamespaceServiceAndPath(namespace, service, constants.ArgoSetupResourceValidationPath)
	resource.MatchConditions = []admissionv1.MatchCondition{{
		Name:       "project-default-account",
		Expression: "request.userInfo.username == 'system:serviceaccount:' + request.namespace + ':default'",
	}}
	resource.Rules = []admissionv1.RuleWithOperations{
		argoSetupRule([]admissionv1.OperationType{admissionv1.Create}, "", "v1", "services"),
		argoSetupRule([]admissionv1.OperationType{admissionv1.Create}, "scheduling.run.ai", "v2alpha2", "podgroups"),
		argoSetupRule([]admissionv1.OperationType{admissionv1.Create, admissionv1.Update}, "argoproj.io", "v1alpha1", "workflowtaskresults"),
	}
	return &admissionv1.ValidatingWebhookConfiguration{
		TypeMeta:   metav1.TypeMeta{APIVersion: admissionv1.SchemeGroupVersion.String(), Kind: "ValidatingWebhookConfiguration"},
		ObjectMeta: metav1.ObjectMeta{Name: constants.ArgoSetupValidationName, Labels: labels},
		Webhooks:   []admissionv1.ValidatingWebhook{pod, resource},
	}
}

func argoSetupPodMutationWebhook(namespace, service string, labels map[string]string) *admissionv1.MutatingWebhookConfiguration {
	validator := argoSetupWebhook(namespace, service, labels).Webhooks[0]
	return &admissionv1.MutatingWebhookConfiguration{
		TypeMeta:   metav1.TypeMeta{APIVersion: admissionv1.SchemeGroupVersion.String(), Kind: "MutatingWebhookConfiguration"},
		ObjectMeta: metav1.ObjectMeta{Name: constants.ArgoSetupMutationName, Labels: labels},
		Webhooks: []admissionv1.MutatingWebhook{{
			Name:                    "argo-setup-pod-mutation.run.ai",
			ClientConfig:            clientConfigWithNamespaceServiceAndPath(namespace, service, constants.ArgoSetupPodMutationPath),
			NamespaceSelector:       validator.NamespaceSelector,
			FailurePolicy:           validator.FailurePolicy,
			SideEffects:             validator.SideEffects,
			TimeoutSeconds:          validator.TimeoutSeconds,
			AdmissionReviewVersions: validator.AdmissionReviewVersions,
			MatchConditions:         []admissionv1.MatchCondition{argoWorkflowLabelCondition()},
			Rules:                   []admissionv1.RuleWithOperations{argoSetupRule([]admissionv1.OperationType{admissionv1.Create}, "", "v1", "pods")},
		}},
	}
}

func argoWorkflowLabelCondition() admissionv1.MatchCondition {
	return admissionv1.MatchCondition{
		Name: "argo-workflow-label",
		Expression: "(has(object.metadata.labels) && '" + constants.ArgoWorkflowLabel + "' in object.metadata.labels) || " +
			"(oldObject != null && has(oldObject.metadata.labels) && '" + constants.ArgoWorkflowLabel + "' in oldObject.metadata.labels)",
	}
}

func argoSetupRule(operations []admissionv1.OperationType, group, version, resource string) admissionv1.RuleWithOperations {
	return admissionv1.RuleWithOperations{
		Operations: operations,
		Rule: admissionv1.Rule{
			APIGroups: []string{group}, APIVersions: []string{version}, Resources: []string{resource},
			Scope: scopeTypeNamespaced(),
		},
	}
}
