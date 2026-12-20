/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package argoworkflows

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	schedulingv2alpha2 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/scheduling/v2alpha2"
	"gomodules.xyz/jsonpatch/v2"
	admissionv1 "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apiserver/pkg/authentication/serviceaccount"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

const (
	defaultServiceAccount     = "default"
	defaultControllerUsername = "system:serviceaccount:argo:argo"
	legacyWorkflowGroupLabel  = "workflow-group"
)

var (
	workflowGVK   = schema.GroupVersionKind{Group: "argoproj.io", Version: "v1alpha1", Kind: "Workflow"}
	taskResultGVK = workflowGVK.GroupVersion().WithKind("WorkflowTaskResult")
	podGroupGVK   = schedulingv2alpha2.GroupVersion.WithKind("PodGroup")
)

type validator struct {
	reader            client.Reader
	signingKey        []byte
	trustedController string
}

// NewSetup returns manager setup that registers the Argo Workflows endpoints.
func NewSetup() func(context.Context, ctrl.Manager) error {
	return func(_ context.Context, mgr ctrl.Manager) error {
		v := &validator{
			reader:            mgr.GetAPIReader(),
			signingKey:        []byte(os.Getenv(constants.ArgoSetupSigningKeyEnv)),
			trustedController: os.Getenv(constants.ArgoSetupTrustedControllerEnv),
		}
		server := mgr.GetWebhookServer()
		server.Register(constants.ArgoSetupPodMutationPath, &admission.Webhook{Handler: admission.HandlerFunc(v.attestPod)})
		server.Register(constants.ArgoSetupPodValidationPath, &admission.Webhook{Handler: admission.HandlerFunc(v.validatePod)})
		server.Register(constants.ArgoSetupServiceMutationPath, &admission.Webhook{Handler: admission.HandlerFunc(scopeService)})
		server.Register(constants.ArgoSetupResourceValidationPath, &admission.Webhook{Handler: admission.HandlerFunc(v.validateResource)})
		return nil
	}
}

func (v *validator) validatePod(ctx context.Context, req admission.Request) admission.Response {
	var pod corev1.Pod
	if err := json.Unmarshal(req.Object.Raw, &pod); err != nil {
		return admission.Denied("invalid Workflow pod")
	}
	if req.Operation == admissionv1.Update {
		var old corev1.Pod
		if err := json.Unmarshal(req.OldObject.Raw, &old); err != nil {
			return admission.Denied("invalid previous Workflow pod")
		}
		if (hasProtectedIdentity(&pod) || hasProtectedIdentity(&old)) &&
			(pod.Labels[constants.ArgoWorkflowLabel] != old.Labels[constants.ArgoWorkflowLabel] ||
				pod.Labels[constants.ArgoSetupWorkflowUIDLabel] != old.Labels[constants.ArgoSetupWorkflowUIDLabel] ||
				!apiequality.Semantic.DeepEqual(metav1.GetControllerOf(&pod), metav1.GetControllerOf(&old)) ||
				pod.Annotations[constants.ArgoWorkflowNodeIDAnnotation] != old.Annotations[constants.ArgoWorkflowNodeIDAnnotation] ||
				pod.Annotations[constants.ArgoSetupProofAnnotation] != old.Annotations[constants.ArgoSetupProofAnnotation]) {
			return admission.Denied("the Pod's Argo Workflow label, owner, node ID and admission proof are immutable")
		}
		return admission.Allowed("")
	}
	if !hasProtectedIdentity(&pod) {
		return admission.Allowed("")
	}

	trusted, err := v.isTrustedController(ctx, req.UserInfo.Username)
	if err != nil {
		return admission.Denied(err.Error())
	}
	if !trusted {
		return admission.Denied("only the trusted Argo controller can set the protected Workflow Pod identity")
	}
	if pod.Namespace == "" {
		pod.Namespace = req.Namespace
	}
	workflow, err := v.workflowForPod(ctx, &pod)
	if err != nil {
		return admission.Denied(err.Error())
	}
	if pod.Labels[constants.ArgoSetupWorkflowUIDLabel] != string(workflow.GetUID()) {
		return admission.Denied("the Pod's protected selector must match its Workflow UID")
	}
	if usesProjectAccount(&pod) && !v.hasPodProof(&pod) {
		return admission.Denied("Argo Workflow Pod is missing its admission proof")
	}
	return admission.Allowed("")
}

func hasProtectedIdentity(pod *corev1.Pod) bool {
	_, scoped := pod.Labels[constants.ArgoSetupWorkflowUIDLabel]
	_, attested := pod.Annotations[constants.ArgoSetupProofAnnotation]
	return scoped || attested
}

// scopeService adds an identity that independent Argo installations cannot claim on their Pods.
// The validating webhook verifies the owner and caller after mutation.
func scopeService(_ context.Context, req admission.Request) admission.Response {
	var service corev1.Service
	if err := json.Unmarshal(req.Object.Raw, &service); err != nil {
		return admission.Denied("invalid Workflow Service")
	}
	if len(service.OwnerReferences) != 1 || !isWorkflowOwner(&service.OwnerReferences[0]) || len(service.Spec.Selector) == 0 {
		return admission.Allowed("")
	}
	return admission.Patched("", jsonpatch.NewOperation("add", "/spec/selector/"+escapeKey(constants.ArgoSetupWorkflowUIDLabel),
		string(service.OwnerReferences[0].UID)))
}

func (v *validator) validateResource(ctx context.Context, req admission.Request) admission.Response {
	names, uids := req.UserInfo.Extra[serviceaccount.PodNameKey], req.UserInfo.Extra[serviceaccount.PodUIDKey]
	if len(names) != 1 || len(uids) != 1 || names[0] == "" || uids[0] == "" {
		return admission.Denied("Argo Workflow resources require a pod-bound service account token")
	}
	pod := &corev1.Pod{}
	if err := v.reader.Get(ctx, client.ObjectKey{Namespace: req.Namespace, Name: names[0]}, pod); err != nil {
		return admission.Denied("cannot verify the calling Pod")
	}
	if string(pod.UID) != uids[0] || pod.Spec.ServiceAccountName != defaultServiceAccount {
		return admission.Denied("the calling Pod identity does not match the project default service account token")
	}
	workflow, err := v.workflowForPod(ctx, pod)
	if err != nil {
		return admission.Denied(err.Error())
	}
	if !v.hasPodProof(pod) {
		return admission.Denied("the calling Argo Workflow Pod was not verified at creation")
	}
	resource := &unstructured.Unstructured{}
	if err := resource.UnmarshalJSON(req.Object.Raw); err != nil {
		return admission.Denied("invalid Argo Workflow resource")
	}
	if err := v.validateWorkflowResource(ctx, resource, workflow, pod); err != nil {
		return admission.Denied(err.Error())
	}
	if req.Operation == admissionv1.Update && resource.GroupVersionKind() == taskResultGVK {
		previous := &unstructured.Unstructured{}
		if err := previous.UnmarshalJSON(req.OldObject.Raw); err != nil {
			return admission.Denied("invalid previous Argo Workflow task result")
		}
		if err := v.validateWorkflowResource(ctx, previous, workflow, pod); err != nil {
			return admission.Denied("the existing task result must belong to the calling Pod's Argo node and Workflow")
		}
	}
	return admission.Allowed("")
}

func (v *validator) workflowForPod(ctx context.Context, pod *corev1.Pod) (*unstructured.Unstructured, error) {
	owner := metav1.GetControllerOf(pod)
	name := pod.Labels[constants.ArgoWorkflowLabel]
	if name == "" || !isWorkflowOwner(owner) || owner.Name != name {
		return nil, fmt.Errorf("the calling Pod does not belong to an Argo Workflow")
	}
	workflow := &unstructured.Unstructured{}
	workflow.SetGroupVersionKind(workflowGVK)
	if err := v.reader.Get(ctx, client.ObjectKey{Namespace: pod.Namespace, Name: name}, workflow); err != nil {
		return nil, fmt.Errorf("get the Pod's Argo Workflow: %w", err)
	}
	if workflow.GetUID() != owner.UID {
		return nil, fmt.Errorf("the Pod's Argo Workflow owner UID does not match")
	}
	return workflow, nil
}

func isWorkflowOwner(owner *metav1.OwnerReference) bool {
	return owner != nil && owner.UID != "" && owner.APIVersion == workflowGVK.GroupVersion().String() && owner.Kind == workflowGVK.Kind
}

func (v *validator) validateWorkflowResource(ctx context.Context, resource, workflow *unstructured.Unstructured, pod *corev1.Pod) error {
	owners := resource.GetOwnerReferences()
	if len(owners) != 1 || owners[0].UID != workflow.GetUID() || owners[0].Name != workflow.GetName() ||
		owners[0].APIVersion != workflowGVK.GroupVersion().String() || owners[0].Kind != workflowGVK.Kind {
		return fmt.Errorf("the resource must be owned by the calling Pod's Argo Workflow")
	}
	if resource.GroupVersionKind() == taskResultGVK {
		nodeID := pod.Annotations[constants.ArgoWorkflowNodeIDAnnotation]
		if nodeID == "" || resource.GetName() != nodeID || resource.GetLabels()[constants.ArgoWorkflowLabel] != workflow.GetName() {
			return fmt.Errorf("a Workflow task result must match the calling Pod's Argo node and Workflow")
		}
		return nil
	}
	group, scoped := strings.CutPrefix(resource.GetName(), workflow.GetName()+"-")
	if !scoped || group == "" {
		return fmt.Errorf("the resource name must identify a group of the calling Pod's Argo Workflow")
	}
	switch resource.GroupVersionKind() {
	case corev1.SchemeGroupVersion.WithKind("Service"):
		var service corev1.Service
		if err := runtime.DefaultUnstructuredConverter.FromUnstructured(resource.Object, &service); err != nil {
			return fmt.Errorf("decode Workflow Service: %w", err)
		}
		spec := service.Spec
		groupSelector := spec.Selector[constants.ArgoWorkflowGroupLabel]
		if groupSelector == "" {
			groupSelector = spec.Selector[legacyWorkflowGroupLabel]
		}
		if spec.ClusterIP != corev1.ClusterIPNone || (spec.Type != "" && spec.Type != corev1.ServiceTypeClusterIP) ||
			len(spec.ExternalIPs) != 0 || spec.Selector[constants.ArgoWorkflowLabel] != workflow.GetName() ||
			spec.Selector[constants.ArgoSetupWorkflowUIDLabel] != string(workflow.GetUID()) || groupSelector != group {
			return fmt.Errorf("the Service must be headless and select only its Argo Workflow group")
		}
	case podGroupGVK:
		project := &corev1.Namespace{}
		if err := v.reader.Get(ctx, client.ObjectKey{Name: pod.Namespace}, project); err != nil {
			return fmt.Errorf("get the PodGroup's project namespace: %w", err)
		}
		queue, _, err := unstructured.NestedString(resource.Object, "spec", "queue")
		if err != nil || queue == "" || queue != project.Labels[constants.RunaiQueueLabel] {
			return fmt.Errorf("the PodGroup must use the calling Pod's project queue")
		}
	default:
		return fmt.Errorf("unsupported Argo Workflow resource %s", resource.GroupVersionKind())
	}
	return nil
}
