/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package argoworkflows

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"gomodules.xyz/jsonpatch/v2"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

func (v *validator) attestPod(ctx context.Context, req admission.Request) admission.Response {
	var pod corev1.Pod
	if err := json.Unmarshal(req.Object.Raw, &pod); err != nil {
		return admission.Denied("invalid Workflow pod")
	}
	owner := metav1.GetControllerOf(&pod)
	if pod.Labels[constants.ArgoWorkflowLabel] == "" || !isWorkflowOwner(owner) {
		return admission.Allowed("")
	}
	trusted, err := v.isTrustedController(ctx, req.UserInfo.Username)
	if err != nil {
		return admission.Denied(err.Error())
	}
	if !trusted {
		return admission.Allowed("")
	}
	if pod.Namespace == "" {
		pod.Namespace = req.Namespace
	}
	patches := []jsonpatch.JsonPatchOperation{jsonpatch.NewOperation("add",
		"/metadata/labels/"+escapeKey(constants.ArgoSetupWorkflowUIDLabel), string(owner.UID))}
	if !usesProjectAccount(&pod) {
		return admission.Patched("", patches...)
	}
	proof := v.podProof(&pod)
	if proof == "" {
		return admission.Denied("cannot attest the Argo Workflow Pod")
	}
	if pod.Annotations == nil {
		patches = append(patches, jsonpatch.NewOperation("add", "/metadata/annotations", map[string]string{constants.ArgoSetupProofAnnotation: proof}))
	} else {
		patches = append(patches, jsonpatch.NewOperation("add", "/metadata/annotations/"+escapeKey(constants.ArgoSetupProofAnnotation), proof))
	}
	return admission.Patched("", patches...)
}

func (v *validator) isTrustedController(ctx context.Context, username string) (bool, error) {
	controller, err := trustedControllerUsername(ctx, v.reader, v.trustedController)
	return username == controller, err
}

func trustedControllerUsername(ctx context.Context, reader client.Reader, override string) (string, error) {
	if override != "" {
		return override, nil
	}
	installation := &corev1.Namespace{}
	if err := reader.Get(ctx, client.ObjectKey{Name: constants.NamespaceRunAi}, installation); err != nil {
		return "", fmt.Errorf("cannot read the trusted Argo controller configuration: %w", err)
	}
	controller := installation.Annotations[constants.ArgoSetupControllerAnnotation]
	if controller == "" {
		controller = defaultControllerUsername
	}
	return controller, nil
}

func escapeKey(key string) string {
	return strings.ReplaceAll(key, "/", "~1")
}

func usesProjectAccount(pod *corev1.Pod) bool {
	return pod.Spec.ServiceAccountName == "" || pod.Spec.ServiceAccountName == defaultServiceAccount
}

func (v *validator) hasPodProof(pod *corev1.Pod) bool {
	want := v.podProof(pod)
	return want != "" && hmac.Equal([]byte(want), []byte(pod.Annotations[constants.ArgoSetupProofAnnotation]))
}

func (v *validator) podProof(pod *corev1.Pod) string {
	owner := metav1.GetControllerOf(pod)
	if len(v.signingKey) == 0 || owner == nil || pod.Name == "" || owner.UID == "" {
		return ""
	}
	// Kubernetes assigns the Pod UID after mutation. Bind the proof to the namespaced Pod name
	// and Workflow UID instead. The validating endpoint protects the proof on Pod updates.
	identity := strings.Join([]string{pod.Namespace, pod.Name, string(owner.UID), pod.Annotations[constants.ArgoWorkflowNodeIDAnnotation]}, "\x00")
	mac := hmac.New(sha256.New, v.signingKey)
	if _, err := mac.Write([]byte(identity)); err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
