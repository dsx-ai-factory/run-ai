/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package argosetup

import (
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	schedulingv2alpha2 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/scheduling/v2alpha2"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

func validatingWebhook(namespace string) *admissionv1.ValidatingWebhookConfiguration {
	setupNamespace := &metav1.LabelSelector{
		MatchExpressions: []metav1.LabelSelectorRequirement{{
			Key: constants.RunaiQueueLabel, Operator: metav1.LabelSelectorOpExists,
		}},
	}
	common := admissionv1.ValidatingWebhook{
		AdmissionReviewVersions: []string{"v1"},
		NamespaceSelector:       setupNamespace,
		FailurePolicy:           ptr.To(admissionv1.Fail),
		SideEffects:             ptr.To(admissionv1.SideEffectClassNone),
		MatchPolicy:             ptr.To(admissionv1.Equivalent),
		TimeoutSeconds:          ptr.To(int32(5)),
	}
	pod := common
	pod.Name = "argo-setup-pod.run.ai"
	pod.ClientConfig = webhookClient(namespace, constants.ArgoSetupPodValidationPath)
	pod.MatchConditions = []admissionv1.MatchCondition{{
		Name: "protected-pod-identity",
		Expression: hasMetadataKey("object", "labels", constants.ArgoSetupWorkflowUIDLabel) + " || " +
			hasMetadataKey("object", "annotations", constants.ArgoSetupProofAnnotation) + " || (oldObject != null && (" +
			hasMetadataKey("oldObject", "labels", constants.ArgoSetupWorkflowUIDLabel) + " || " +
			hasMetadataKey("oldObject", "annotations", constants.ArgoSetupProofAnnotation) + "))",
	}}
	pod.Rules = []admissionv1.RuleWithOperations{
		argoSetupRule([]admissionv1.OperationType{admissionv1.Create, admissionv1.Update}, "", "v1", "pods"),
	}
	resource := common
	resource.Name = "argo-setup-resource.run.ai"
	resource.ClientConfig = webhookClient(namespace, constants.ArgoSetupResourceValidationPath)
	resource.MatchConditions = projectGrantConditions()
	resource.Rules = []admissionv1.RuleWithOperations{
		argoSetupRule([]admissionv1.OperationType{admissionv1.Create}, "", "v1", "services"),
		argoSetupRule([]admissionv1.OperationType{admissionv1.Create}, schedulingv2alpha2.GroupVersion.Group, schedulingv2alpha2.GroupVersion.Version, "podgroups"),
		argoSetupRule([]admissionv1.OperationType{admissionv1.Create, admissionv1.Update}, constants.ArgoWorkflowAPIGroup, constants.ArgoWorkflowAPIVersion, "workflowtaskresults"),
	}
	return &admissionv1.ValidatingWebhookConfiguration{
		TypeMeta:   metav1.TypeMeta{APIVersion: admissionv1.SchemeGroupVersion.String(), Kind: "ValidatingWebhookConfiguration"},
		ObjectMeta: webhookMetadata(constants.ArgoSetupValidationName),
		Webhooks:   []admissionv1.ValidatingWebhook{pod, resource},
	}
}

func mutatingWebhook(namespace string, validator admissionv1.ValidatingWebhook) *admissionv1.MutatingWebhookConfiguration {
	pod := admissionv1.MutatingWebhook{
		Name:                    "argo-setup-pod-mutation.run.ai",
		ClientConfig:            webhookClient(namespace, constants.ArgoSetupPodMutationPath),
		NamespaceSelector:       validator.NamespaceSelector,
		FailurePolicy:           validator.FailurePolicy,
		SideEffects:             validator.SideEffects,
		TimeoutSeconds:          validator.TimeoutSeconds,
		AdmissionReviewVersions: validator.AdmissionReviewVersions,
		MatchConditions: []admissionv1.MatchCondition{{
			Name: "argo-workflow-label",
			Expression: hasMetadataKey("object", "labels", constants.ArgoWorkflowLabel) +
				" && has(object.metadata.ownerReferences) && object.metadata.ownerReferences.exists(ref, " +
				"has(ref.controller) && ref.controller && ref.apiVersion == '" + constants.ArgoWorkflowAPIGroup + "/" + constants.ArgoWorkflowAPIVersion +
				"' && ref.kind == '" + constants.ArgoWorkflowKind + "')",
		}},
		Rules: []admissionv1.RuleWithOperations{argoSetupRule([]admissionv1.OperationType{admissionv1.Create}, "", "v1", "pods")},
	}
	service := pod
	service.Name = "argo-setup-service-mutation.run.ai"
	service.ClientConfig = webhookClient(namespace, constants.ArgoSetupServiceMutationPath)
	service.MatchConditions = projectGrantConditions()
	service.Rules = []admissionv1.RuleWithOperations{argoSetupRule([]admissionv1.OperationType{admissionv1.Create}, "", "v1", "services")}
	return &admissionv1.MutatingWebhookConfiguration{
		TypeMeta:   metav1.TypeMeta{APIVersion: admissionv1.SchemeGroupVersion.String(), Kind: "MutatingWebhookConfiguration"},
		ObjectMeta: webhookMetadata(constants.ArgoSetupMutationName),
		Webhooks:   []admissionv1.MutatingWebhook{pod, service},
	}
}

func projectGrantConditions() []admissionv1.MatchCondition {
	return []admissionv1.MatchCondition{
		{Name: "project-default-account", Expression: "request.userInfo.username == 'system:serviceaccount:' + request.namespace + ':" + constants.DefaultServiceAccountName + "'"},
		{Name: "argo-setup-grant", Expression: "authorizer.group('run.ai').resource('" + constants.ArgoSetupPermissionResource + "').namespace(request.namespace).check('use').allowed()"},
	}
}

func hasMetadataKey(object, field, key string) string {
	path := object + ".metadata." + field
	return "(has(" + path + ") && '" + key + "' in " + path + ")"
}

func webhookMetadata(name string) metav1.ObjectMeta {
	// init-ca prunes configurations labeled app=runai that are absent from its input.
	return metav1.ObjectMeta{Name: name, Labels: map[string]string{constants.LabelApp: operandName}}
}

func webhookClient(namespace, path string) admissionv1.WebhookClientConfig {
	return admissionv1.WebhookClientConfig{Service: &admissionv1.ServiceReference{
		Namespace: namespace, Name: constants.RunaiAnyworkloadControllerName, Path: &path, Port: ptr.To(int32(443)),
	}}
}

func argoSetupRule(operations []admissionv1.OperationType, group, version, resource string) admissionv1.RuleWithOperations {
	return admissionv1.RuleWithOperations{
		Operations: operations,
		Rule: admissionv1.Rule{
			APIGroups: []string{group}, APIVersions: []string{version}, Resources: []string{resource},
			Scope: ptr.To(admissionv1.NamespacedScope),
		},
	}
}
