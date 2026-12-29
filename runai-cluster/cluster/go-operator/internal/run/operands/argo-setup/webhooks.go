/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package argosetup

import (
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/utils"
	schedulingv2alpha2 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/scheduling/v2alpha2"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

const (
	ArgoSetupMutationName           = "runai-argo-setup-pod"
	ArgoSetupPermissionResource     = "argoworkflowsetups"
	ArgoSetupPodMutationPath        = "/mutate-argo-setup-pod"
	ArgoSetupPodValidationPath      = "/validate-argo-setup-pod"
	ArgoSetupProofAnnotation        = "run.ai/argo-pod-admission-proof"
	ArgoSetupResourceValidationPath = "/validate-argo-setup-resource-v3"
	ArgoSetupServiceMutationPath    = "/mutate-argo-setup-service"
	ArgoSetupValidationName         = "runai-argo-setup"
	ArgoSetupWorkflowUIDLabel       = "run.ai/argo-setup-workflow-uid" // #nosec G101 -- Label key, not a credential.
	ArgoWorkflowLabel               = "workflows.argoproj.io/workflow"
	LabelApp                        = "app"
	RunaiAnyworkloadControllerName  = "anyworkload-controller"
)

func validatingWebhook(namespace string) *admissionv1.ValidatingWebhookConfiguration {
	common := admissionv1.ValidatingWebhook{
		AdmissionReviewVersions: []string{"v1"},
		NamespaceSelector:       utils.NamespaceSelectorRunaiQueue(),
		FailurePolicy:           ptr.To(admissionv1.Fail),
		SideEffects:             ptr.To(admissionv1.SideEffectClassNone),
		MatchPolicy:             ptr.To(admissionv1.Equivalent),
		TimeoutSeconds:          ptr.To(int32(5)),
	}
	pod := common
	pod.Name = "argo-setup-pod.run.ai"
	pod.ClientConfig = webhookClient(namespace, ArgoSetupPodValidationPath)
	pod.MatchConditions = []admissionv1.MatchCondition{{
		Name: "protected-pod-identity",
		Expression: hasMetadataKey("object", "labels", ArgoSetupWorkflowUIDLabel) + " || " +
			hasMetadataKey("object", "annotations", ArgoSetupProofAnnotation) + " || (oldObject != null && (" +
			hasMetadataKey("oldObject", "labels", ArgoSetupWorkflowUIDLabel) + " || " +
			hasMetadataKey("oldObject", "annotations", ArgoSetupProofAnnotation) + "))",
	}}
	pod.Rules = []admissionv1.RuleWithOperations{
		argoSetupRule([]admissionv1.OperationType{admissionv1.Create, admissionv1.Update}, "", "v1", "pods"),
	}
	resource := common
	resource.Name = "argo-setup-resource.run.ai"
	resource.ClientConfig = webhookClient(namespace, ArgoSetupResourceValidationPath)
	resource.MatchConditions = projectGrantConditions()
	resource.Rules = []admissionv1.RuleWithOperations{
		argoSetupRule([]admissionv1.OperationType{admissionv1.Create}, "", "v1", "services"),
		argoSetupRule([]admissionv1.OperationType{admissionv1.Create}, schedulingv2alpha2.GroupVersion.Group, schedulingv2alpha2.GroupVersion.Version, "podgroups"),
		argoSetupRule([]admissionv1.OperationType{admissionv1.Create, admissionv1.Update}, "argoproj.io", "v1alpha1", "workflowtaskresults"),
	}
	return &admissionv1.ValidatingWebhookConfiguration{
		TypeMeta:   metav1.TypeMeta{APIVersion: admissionv1.SchemeGroupVersion.String(), Kind: "ValidatingWebhookConfiguration"},
		ObjectMeta: webhookMetadata(ArgoSetupValidationName),
		Webhooks:   []admissionv1.ValidatingWebhook{pod, resource},
	}
}

func mutatingWebhook(namespace string, validator admissionv1.ValidatingWebhook) *admissionv1.MutatingWebhookConfiguration {
	pod := admissionv1.MutatingWebhook{
		Name:                    "argo-setup-pod-mutation.run.ai",
		ClientConfig:            webhookClient(namespace, ArgoSetupPodMutationPath),
		NamespaceSelector:       validator.NamespaceSelector,
		FailurePolicy:           validator.FailurePolicy,
		SideEffects:             validator.SideEffects,
		TimeoutSeconds:          validator.TimeoutSeconds,
		AdmissionReviewVersions: validator.AdmissionReviewVersions,
		MatchConditions: []admissionv1.MatchCondition{{
			Name: "argo-workflow-label",
			Expression: hasMetadataKey("object", "labels", ArgoWorkflowLabel) +
				" && has(object.metadata.ownerReferences) && object.metadata.ownerReferences.exists(ref, " +
				"has(ref.controller) && ref.controller && ref.apiVersion == 'argoproj.io/v1alpha1' && ref.kind == 'Workflow')",
		}},
		Rules: []admissionv1.RuleWithOperations{argoSetupRule([]admissionv1.OperationType{admissionv1.Create}, "", "v1", "pods")},
	}
	service := pod
	service.Name = "argo-setup-service-mutation.run.ai"
	service.ClientConfig = webhookClient(namespace, ArgoSetupServiceMutationPath)
	service.MatchConditions = projectGrantConditions()
	service.Rules = []admissionv1.RuleWithOperations{argoSetupRule([]admissionv1.OperationType{admissionv1.Create}, "", "v1", "services")}
	return &admissionv1.MutatingWebhookConfiguration{
		TypeMeta:   metav1.TypeMeta{APIVersion: admissionv1.SchemeGroupVersion.String(), Kind: "MutatingWebhookConfiguration"},
		ObjectMeta: webhookMetadata(ArgoSetupMutationName),
		Webhooks:   []admissionv1.MutatingWebhook{pod, service},
	}
}

func projectGrantConditions() []admissionv1.MatchCondition {
	return []admissionv1.MatchCondition{
		{Name: "project-default-account", Expression: "request.userInfo.username == 'system:serviceaccount:' + request.namespace + ':default'"},
		{Name: "argo-setup-grant", Expression: "authorizer.group('run.ai').resource('" + ArgoSetupPermissionResource + "').namespace(request.namespace).check('use').allowed()"},
	}
}

func hasMetadataKey(object, field, key string) string {
	path := object + ".metadata." + field
	return "(has(" + path + ") && '" + key + "' in " + path + ")"
}

func webhookMetadata(name string) metav1.ObjectMeta {
	// init-ca prunes configurations labeled app=runai that are absent from its input.
	return metav1.ObjectMeta{Name: name, Labels: map[string]string{LabelApp: operandName}}
}

func webhookClient(namespace, path string) admissionv1.WebhookClientConfig {
	return admissionv1.WebhookClientConfig{Service: &admissionv1.ServiceReference{
		Namespace: namespace, Name: RunaiAnyworkloadControllerName, Path: &path, Port: ptr.To(int32(443)),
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
