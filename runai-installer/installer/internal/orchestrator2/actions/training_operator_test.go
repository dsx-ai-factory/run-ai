/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package actions

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-installer/installer/component-tests/harness"
	"github.com/dsx-ai-factory/run-ai/runai-installer/installer/internal/orchestrator2"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type conflictTrainingOperatorExecutor struct {
	*harness.FakeK8sExecutor
	replacement *unstructured.Unstructured
	attempts    int
}

func (e *conflictTrainingOperatorExecutor) Patch(ctx context.Context, obj client.Object, patch client.Patch) error {
	e.attempts++
	if e.attempts == 1 {
		e.SeedObject(e.replacement)
		return apierrors.NewConflict(appsv1.Resource("deployments"), obj.GetName(), errors.New("simulated concurrent update"))
	}

	return e.FakeK8sExecutor.Patch(ctx, obj, patch)
}

func TestTrainingOperatorMPICoexistence_RefreshesImageOnConflict(t *testing.T) {
	const (
		namespace = "kubeflow"
		name      = "training-operator"
	)

	deployment := &appsv1.Deployment{
		TypeMeta:   metav1.TypeMeta{APIVersion: "apps/v1", Kind: "Deployment"},
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, ResourceVersion: "1"},
		Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: name, Image: "registry.example.test/operator:v1-04f9f13"}},
		}}},
	}
	object, err := runtime.DefaultUnstructuredConverter.ToUnstructured(deployment)
	require.NoError(t, err)

	deployment.ResourceVersion = "2"
	deployment.Spec.Template.Spec.Containers[0].Image = "registry.example.test/operator:v1-93c5489"
	replacement, err := runtime.DefaultUnstructuredConverter.ToUnstructured(deployment)
	require.NoError(t, err)

	executor := &conflictTrainingOperatorExecutor{
		FakeK8sExecutor: &harness.FakeK8sExecutor{},
		replacement:     &unstructured.Unstructured{Object: replacement},
	}
	executor.SeedObject(&unstructured.Unstructured{Object: object})

	action := TrainingOperatorMPICoexistence{Namespace: namespace, Name: name}

	_, err = action.Execute(context.Background(), orchestrator2.Deps{K8sExecutor: executor})
	require.NoError(t, err)
	require.Equal(t, 2, executor.attempts)
	patches := executor.CallsByVerb("patch")
	require.Len(t, patches, 1)

	var patched appsv1.Deployment

	require.NoError(t, json.Unmarshal(patches[0].PatchData, &patched))
	require.Equal(t, "2", patched.ResourceVersion)
	require.Contains(t, patched.Spec.Template.Spec.Containers[0].Args, "--enable-scheme=jaxjob")
}

func TestTrainingOperatorMPICoexistence_UnknownImageIsNotPatched(t *testing.T) {
	const namespace = "kubeflow"

	const name = "training-operator"

	deployment := &appsv1.Deployment{
		TypeMeta:   metav1.TypeMeta{APIVersion: "apps/v1", Kind: "Deployment"},
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: name, Image: "registry.example.test/operator:v1-unknown"}},
		}}},
	}
	object, err := runtime.DefaultUnstructuredConverter.ToUnstructured(deployment)
	require.NoError(t, err)

	k8s := &harness.FakeK8sExecutor{SeededObjects: map[client.ObjectKey]*unstructured.Unstructured{
		{Namespace: namespace, Name: name}: {Object: object},
	}}
	action := TrainingOperatorMPICoexistence{Namespace: namespace, Name: name}

	_, err = action.Execute(context.Background(), orchestrator2.Deps{K8sExecutor: k8s})
	require.Error(t, err)
	require.Empty(t, k8s.CallsByVerb("patch"))
}
